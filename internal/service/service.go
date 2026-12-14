// Package service hosts the engine, the Smart AI and the local API, either
// as the Windows service (LocalSystem, automatic start) or in a console.
package service

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/ai"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/api"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/web"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// Host is a running service instance.
type Host struct {
	Engine *engine.Engine
	AI     *ai.Assistant
	API    *api.Server
	cancel context.CancelFunc
}

// EnsureDataDirs creates the data folders. On first creation by an
// administrator the folders get their access rules: users may read the
// data folder (runtime.json, logs) while the private folder (configuration,
// usage, SMS) is reserved for SYSTEM and administrators.
func EnsureDataDirs(secure bool) error {
	_, statErr := os.Stat(appinfo.DataDir())
	fresh := os.IsNotExist(statErr)
	for _, d := range []string{appinfo.DataDir(), appinfo.PrivateDir(), appinfo.LogDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if secure && (fresh || os.Getenv("FM350_FIX_ACL") == "1") {
		return SecureDataDirs()
	}
	return nil
}

// SecureDataDirs applies the access rules of EnsureDataDirs.
func SecureDataDirs() error {
	if err := winapi.AllowUsersRead(appinfo.DataDir()); err != nil {
		return i18n.Errorf("data folder permissions: %w", "izin folder data: %w", err)
	}
	if err := winapi.RestrictToAdmins(appinfo.PrivateDir()); err != nil {
		return i18n.Errorf("private folder permissions: %w", "izin folder privat: %w", err)
	}
	return nil
}

// Start brings up engine, assistant and API. mode is "service" or "console".
// noModem runs everything except modem access (UI preview / development).
func Start(mode string, noModem bool) (*Host, error) {
	elevated := winapi.IsElevated()
	if err := EnsureDataDirs(elevated && !customDataDir()); err != nil {
		return nil, i18n.Errorf("data folder: %w", "folder data: %w", err)
	}
	_ = logx.Init(filepath.Join(appinfo.LogDir(), "service.log"), mode == "console")
	logx.Infof("service", "%s %s (%s) starting in %s mode • %s • admin=%v SYSTEM=%v", appinfo.ProductName, appinfo.Version,
		appinfo.BuildTime, mode, winapi.WindowsVersion(), elevated, winapi.IsLocalSystem())
	cleanupOldBinary()

	cfg, err := config.OpenDefault()
	if err != nil {
		logx.Warnf("service", "%v", err)
	}
	i18n.Set(cfg.Get().Language)
	e := engine.New(cfg, engine.Options{Elevated: elevated, Service: mode == "service", NoModem: noModem})
	a := ai.New(e)
	ctx, cancel := context.WithCancel(context.Background())
	e.Start(ctx)
	a.Start(ctx)
	srv := api.New(api.Options{Engine: e, AI: a, UI: web.FS(), Mode: mode})
	if err := srv.Start(ctx); err != nil {
		cancel()
		e.Stop()
		return nil, err
	}
	return &Host{Engine: e, AI: a, API: srv, cancel: cancel}, nil
}

func customDataDir() bool {
	def := filepath.Join(os.Getenv("ProgramData"), appinfo.ProductName)
	return !strings.EqualFold(filepath.Clean(appinfo.DataDir()), filepath.Clean(def))
}

// cleanupOldBinary removes the copy renamed aside during an upgrade.
func cleanupOldBinary() {
	old := appinfo.InstalledExe() + ".old"
	if _, err := os.Stat(old); err == nil {
		if err := os.Remove(old); err == nil {
			logx.Infof("service", "old version file removed")
		}
	}
}

// Stop shuts everything down (the modem connection itself stays up).
func (h *Host) Stop() {
	logx.Infof("service", "stopping the service")
	h.API.Close()
	h.cancel()
	h.Engine.Stop()
	logx.Infof("service", "service stopped")
	logx.Close()
}

// ----------------------------------------------------------------------------
// Windows service

// IsWindowsService reports whether the process was started by the SCM.
func IsWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

// RunService runs under the service control manager until stopped.
func RunService() error {
	return svc.Run(appinfo.ServiceName, &handler{})
}

type handler struct{}

// power broadcast event types
const (
	pbtAPMSuspend         = 0x4
	pbtAPMResumeSuspend   = 0x7
	pbtAPMResumeAutomatic = 0x12
)

func (*handler) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending, WaitHint: 30000}
	h, err := Start("service", false)
	if err != nil {
		logx.Errorf("service", "start failed: %v", err)
		logx.Close()
		return true, 1 // non-zero: the SCM recovery actions restart the service
	}
	const accepts = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPowerEvent | svc.AcceptSessionChange
	s <- svc.Status{State: svc.Running, Accepts: accepts}
	go func() {
		time.Sleep(4 * time.Second) // let the API come up first
		LaunchTrayInActiveSessions()
	}()
	for c := range r {
		switch c.Cmd {
		case svc.Interrogate:
			s <- c.CurrentStatus
		case svc.SessionChange:
			if c.EventType == wtsSessionLogon {
				if sid, ok := sessionFromEvent(c.EventData); ok {
					go func() {
						time.Sleep(3 * time.Second) // the desktop must exist
						LaunchTray(sid)
					}()
				}
			}
			s <- c.CurrentStatus
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending, WaitHint: 20000}
			done := make(chan struct{})
			go func() { h.Stop(); close(done) }()
			select {
			case <-done:
			case <-time.After(18 * time.Second):
				logx.Warnf("service", "stopping took longer than the time limit")
			}
			return false, 0
		case svc.PowerEvent:
			switch c.EventType {
			case pbtAPMSuspend:
				h.Engine.Suspend()
			case pbtAPMResumeSuspend, pbtAPMResumeAutomatic:
				h.Engine.Resume()
			}
			s <- c.CurrentStatus
		default:
			s <- c.CurrentStatus
		}
	}
	return false, 0
}

// ----------------------------------------------------------------------------
// Console

// RunConsole runs in the foreground until Ctrl+C (developer / portable use).
func RunConsole(noModem bool) error {
	winapi.EnsureConsole()
	h, err := Start("console", noModem)
	if err != nil {
		return err
	}
	fmt.Printf("\n%s %s is running in console mode.\n", appinfo.ProductName, appinfo.Version)
	fmt.Printf("Dashboard: http://127.0.0.1:%d/#token=%s\n", h.API.Port(), h.API.Token())
	fmt.Printf("Data     : %s\n", appinfo.DataDir())
	if noModem {
		fmt.Println("Preview  : modem access disabled (--no-modem)")
	}
	if !winapi.IsElevated() {
		fmt.Println("Note: without administrator rights, adapter IP settings and driver installation are unavailable.")
	}
	fmt.Println("Press Ctrl+C to stop.")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
	fmt.Println("Stopping…")
	h.Stop()
	return nil
}
