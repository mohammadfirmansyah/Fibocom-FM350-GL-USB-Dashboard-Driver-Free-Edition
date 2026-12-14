package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/ai"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/api"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// Server is the local server of the setup experience (runs inside the GUI
// process, without administrator rights, until the service is installed).
type Server struct {
	ui      fs.FS
	elevate func(args string) error // starts the elevated installer
	token   string
	port    int
	srv     *http.Server

	mu       sync.Mutex
	progress string // current progress file
	launched time.Time
}

// NewServer creates the setup server. elevate runs this executable with
// the given arguments through UAC (non-blocking).
func NewServer(ui fs.FS, elevate func(args string) error) *Server {
	return &Server{ui: ui, elevate: elevate, token: api.NewToken()}
}

// Start listens on a free loopback port.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.port = ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	s.routes(mux)
	api.Fallbacks(mux, s.ui)
	s.srv = &http.Server{Handler: api.Guard(mux, func() int { return s.port }, func() string { return s.token }),
		ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	return nil
}

// URL is the setup page address.
func (s *Server) URL() string { return fmt.Sprintf("http://127.0.0.1:%d/", s.port) }

// Token is the access token injected into the page.
func (s *Server) Token() string { return s.token }

// Close stops the server.
func (s *Server) Close() {
	if s.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.srv.Shutdown(ctx)
	}
}

type env struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
	Code  string `json:"code,omitempty"`
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		code := ""
		status := http.StatusUnprocessableEntity
		if errors.Is(err, winapi.ErrElevationCancelled) {
			code, status = "elevation_cancelled", http.StatusForbidden
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(env{Error: err.Error(), Code: code})
		return
	}
	_ = json.NewEncoder(w).Encode(env{OK: true, Data: v})
}

func (s *Server) routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"product": appinfo.ProductName, "version": appinfo.Version, "mode": "setup"}, nil)
	})
	m.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"product": appinfo.ProductName, "version": appinfo.Version, "mode": "setup",
			"windows": winapi.WindowsVersion(), "exe": appinfo.ExePath(), "installedExe": appinfo.InstalledExe(),
			"driverVersion": driverpkg.Version, "lang": i18n.Lang()}, nil)
	})
	// the setup screen's EN/ID switch: the GUI process, the assistant and the
	// installer it launches all follow it, and it is remembered for this user
	m.HandleFunc("POST /api/setup/lang", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Lang string `json:"lang"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			reply(w, nil, i18n.Err("invalid request", "permintaan tidak valid"))
			return
		}
		i18n.Set(req.Lang)
		_ = SetUILang(i18n.Lang())
		reply(w, map[string]any{"lang": i18n.Lang()}, nil)
	})
	// the glossary, so the setup screen explains its terms like the dashboard
	m.HandleFunc("GET /api/ai/glossary", func(w http.ResponseWriter, r *http.Request) {
		reply(w, ai.GlossaryIn(r.URL.Query().Get("lang")), nil)
	})
	m.HandleFunc("GET /api/setup/status", func(w http.ResponseWriter, r *http.Request) {
		reply(w, Preflight(), nil)
	})
	m.HandleFunc("POST /api/setup/install", s.handleInstall)
	m.HandleFunc("GET /api/setup/progress", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		path, launched := s.progress, s.launched
		s.mu.Unlock()
		if path == "" {
			reply(w, map[string]any{"running": false}, nil)
			return
		}
		p, err := ReadProgress(path)
		if err != nil {
			// the elevated process may not have written the file yet
			if time.Since(launched) < 60*time.Second {
				reply(w, Progress{Action: "install", Step: "elevate", Percent: 1, Message: i18n.S("Waiting for administrator approval (UAC)…", "Menunggu persetujuan administrator (UAC)…"), Log: []string{}}, nil)
				return
			}
			reply(w, nil, i18n.Err("the installer is not running (the administrator prompt was declined or closed)", "pemasang tidak berjalan (persetujuan administrator ditolak atau ditutup)"))
			return
		}
		if p.Done {
			s.mu.Lock()
			s.progress = ""
			s.mu.Unlock()
			_ = os.Remove(path)
		}
		reply(w, p, nil)
	})
	m.HandleFunc("POST /api/setup/chat", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Choice string `json:"choice"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			reply(w, nil, i18n.Err("invalid request", "permintaan tidak valid"))
			return
		}
		ans, err := Answer(req.Choice, Preflight())
		reply(w, ans, err)
	})
	m.HandleFunc("POST /api/setup/start-service", func(w http.ResponseWriter, r *http.Request) {
		if err := StartServiceAsUser(); err != nil {
			reply(w, nil, i18n.Errorf("starting the service: %w", "memulai layanan: %w", err))
			return
		}
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := PingService(2 * time.Second); err == nil {
				reply(w, map[string]any{"message": i18n.S("Service running", "Layanan berjalan")}, nil)
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		reply(w, nil, i18n.Err("the service started but is not responding yet", "layanan dimulai tetapi belum merespons"))
	})
}

// handleInstall launches the elevated installer.
func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Desktop *bool `json:"desktop"`
		Tray    *bool `json:"tray"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
	s.mu.Lock()
	if s.progress != "" && time.Since(s.launched) < 10*time.Minute {
		// still running, or still waiting for the UAC answer: a second click
		// must not open a second administrator prompt
		p, err := ReadProgress(s.progress)
		if (err == nil && !p.Done) || (err != nil && time.Since(s.launched) < 60*time.Second) {
			s.mu.Unlock()
			reply(w, map[string]any{"started": true, "already": true}, nil)
			return
		}
	}
	path := NewProgressPath()
	s.progress, s.launched = path, time.Now()
	s.mu.Unlock()

	// --keep-pid: the installer closes other windows of the app, but not
	// this setup window, which shows the progress and opens the dashboard
	args := []string{"--install", "--progress", winapi.QuoteArg(path), "--keep-pid", strconv.Itoa(os.Getpid()), "--lang", i18n.Lang()}
	if req.Desktop != nil && !*req.Desktop {
		args = append(args, "--no-desktop")
	}
	if req.Tray != nil && !*req.Tray {
		args = append(args, "--no-tray")
	}
	if err := s.elevate(strings.Join(args, " ")); err != nil {
		s.mu.Lock()
		s.progress = ""
		s.mu.Unlock()
		reply(w, nil, err)
		return
	}
	reply(w, map[string]any{"started": true}, nil)
}

// ----------------------------------------------------------------------------
// Preflight

// Check is one preflight item.
type Check struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // ok | info | warn | fail
	Detail string `json:"detail"`
}

// PreflightReport is what the setup assistant knows about this computer.
type PreflightReport struct {
	State   State                  `json:"state"`
	Windows string                 `json:"windows"`
	Admin   bool                   `json:"admin"`
	Device  device.Info            `json:"device"`
	Legacy  []engine.LegacyProcess `json:"legacy"`
	Checks  []Check                `json:"checks"`
	Ready   bool                   `json:"ready"` // nothing blocks the installation
	Mode    string                 `json:"mode"`  // install | upgrade | reinstall | downgrade
}

// Preflight inspects the computer (no elevation needed).
func Preflight() PreflightReport {
	rep := PreflightReport{State: QueryState(), Windows: winapi.WindowsVersion(), Admin: winapi.IsElevated(), Ready: true}
	add := func(id, title, status, detail string) {
		rep.Checks = append(rep.Checks, Check{id, title, status, detail})
	}
	switch {
	case rep.State.Upgrade:
		rep.Mode = "upgrade"
	case rep.State.Downgrade:
		rep.Mode = "downgrade"
	case rep.State.Installed:
		rep.Mode = "reinstall"
	default:
		rep.Mode = "install"
	}

	maj, _, build := windowsVersion()
	if maj < 10 || build < 17763 {
		add("windows", "Windows", "fail", rep.Windows+i18n.S(" — Windows 10 version 1809 or later is required", " — diperlukan Windows 10 versi 1809 atau lebih baru"))
		rep.Ready = false
	} else {
		add("windows", "Windows", "ok", rep.Windows)
	}

	modemTitle := i18n.S("FM350-GL modem", "Modem FM350-GL")
	driverTitle := i18n.S("Modem driver", "Driver modem")
	info, err := device.Detect("*MD AT*")
	rep.Device = info
	switch {
	case err != nil:
		add("modem", modemTitle, "warn", i18n.S("USB check failed: ", "Pemeriksaan USB gagal: ")+err.Error())
	case !info.Present:
		add("modem", modemTitle, "info", i18n.S("Not detected yet — you can install now; the modem is recognised automatically when it is plugged in",
			"Belum terdeteksi — boleh dipasang sekarang; modem akan dikenali otomatis saat dicolokkan"))
	default:
		d := i18n.S("Detected on USB", "Terdeteksi di USB")
		if info.NetMode != "" {
			d += i18n.S(" • USB network mode ", " • mode jaringan USB ") + info.NetMode
		}
		if info.ATPort != "" {
			d += i18n.S(" • AT port ", " • port AT ") + info.ATPort
		}
		add("modem", modemTitle, "ok", d)
	}
	switch {
	case info.Present && info.DriverOK && (info.DriverVersion == "" || info.DriverVersion == driverpkg.Version):
		add("driver", driverTitle, "ok", i18n.F("Working%s — the same as the driver included with the app",
			"Sudah berfungsi%s — sama dengan driver yang disertakan aplikasi", verSuffix(info.DriverVersion)))
	case info.Present && info.DriverOK:
		add("driver", driverTitle, "ok", i18n.F("Working%s — the included driver %s will also be registered",
			"Sudah berfungsi%s — driver %s yang disertakan aplikasi juga akan didaftarkan", verSuffix(info.DriverVersion), driverpkg.Version))
	case info.Present:
		add("driver", driverTitle, "info", i18n.F("Incomplete — driver %s (already inside the app) will be installed automatically",
			"Belum lengkap — driver %s (sudah ada di dalam aplikasi) akan dipasang otomatis", driverpkg.Version))
	default:
		add("driver", driverTitle, "info", i18n.F("Driver %s is included and will be installed automatically",
			"Driver %s disertakan dan akan dipasang otomatis", driverpkg.Version))
	}
	rep.Legacy = engine.FindLegacy()
	if n := len(rep.Legacy); n > 0 {
		add("legacy", i18n.S("Old Fibocom Connect scripts", "Skrip Fibocom Connect lama"), "warn",
			i18n.F("%d old scripts are running — they are stopped automatically so they don't fight over the modem's port",
				"%d skrip lama sedang berjalan — akan dihentikan otomatis agar tidak berebut port modem", n))
	}
	verTitle := i18n.S("Installed version", "Versi terpasang")
	switch rep.Mode {
	case "upgrade":
		add("version", verTitle, "info", i18n.F("Version %s will be updated to %s (settings & history are kept)",
			"Versi %s akan diperbarui ke %s (pengaturan & riwayat tetap)", rep.State.InstalledVersion, appinfo.Version))
	case "downgrade":
		add("version", verTitle, "warn", i18n.F("The installed version (%s) is newer than this file (%s)",
			"Versi terpasang (%s) lebih baru dari berkas ini (%s)", rep.State.InstalledVersion, appinfo.Version))
	case "reinstall":
		add("version", verTitle, "info", i18n.S("The same version is already installed — reinstalling repairs the service, the driver and the shortcuts",
			"Versi yang sama sudah terpasang — pemasangan ulang akan memperbaiki layanan, driver dan pintasan"))
	}
	if rep.State.Installed && !rep.State.ServiceRunning {
		add("service", i18n.S("Service", "Layanan"), "warn", i18n.F("Installed but not running (%s)", "Terpasang tetapi tidak berjalan (%s)", rep.State.ServiceState))
	}
	add("rights", i18n.S("Administrator rights", "Hak administrator"), "info",
		i18n.S("Windows asks for approval (UAC) once to install the service and the driver", "Windows akan meminta persetujuan (UAC) satu kali untuk memasang layanan dan driver"))
	if rep.Checks == nil {
		rep.Checks = []Check{}
	}
	if rep.Legacy == nil {
		rep.Legacy = []engine.LegacyProcess{}
	}
	return rep
}

func windowsVersion() (maj, min, build uint32) { return windows.RtlGetNtVersionNumbers() }

func verSuffix(v string) string {
	if v == "" {
		return ""
	}
	return i18n.F(" (version %s)", " (versi %s)", v)
}
