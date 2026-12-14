// Dashboard Fibocom FM350 GL — a single Windows executable for the Fibocom
// FM350-GL 5G USB modem: Windows service (auto-connect, watchdog, usage
// limits, statistics), automatic driver installation, local dashboard and
// Smart AI assistant.
//
// Modes:
//
//	(no arguments)            dashboard window; setup assistant when not installed
//	--window [--page P]       dashboard window (--after PID: a restart that waits
//	                          for the previous window to close)
//	--setup                   setup assistant (install / repair / update)
//	--tray                    notification-area icon (started by the service at sign-in)
//	--service                 Windows service (started by the SCM)
//	--console [--data DIR]    run the service in this console (refused while the
//	                          installed service runs, unless --no-modem)
//	--no-modem                with --console: UI/API preview without modem access
//	--install [options]       install (administrator; asks UAC when needed)
//	                          --no-desktop --no-tray --progress FILE --keep-pid PID
//	--uninstall [--quiet] [--purge]
//	--version
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/gui"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/service"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/setup"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

func main() {
	if service.IsWindowsService() {
		if err := service.RunService(); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet(appinfo.ExeName, flag.ContinueOnError)
	var (
		fService   = fs.Bool("service", false, "run as the Windows service")
		fConsole   = fs.Bool("console", false, "run the service in this console")
		fNoModem   = fs.Bool("no-modem", false, "console mode without modem access (UI preview)")
		fData      = fs.String("data", "", "data folder (console mode)")
		fInstall   = fs.Bool("install", false, "install the app")
		fUninstall = fs.Bool("uninstall", false, "uninstall the app")
		fQuiet     = fs.Bool("quiet", false, "no questions")
		fPurge     = fs.Bool("purge", false, "also delete the app data")
		fNoDesktop = fs.Bool("no-desktop", false, "no desktop shortcut")
		fNoTray    = fs.Bool("no-tray", false, "do not show the tray icon at sign-in")
		fProgress  = fs.String("progress", "", "installation progress file")
		fKeepPID   = fs.Uint("keep-pid", 0, "setup window process to keep open")
		fTray      = fs.Bool("tray", false, "notification-area icon")
		fWindow    = fs.Bool("window", false, "dashboard window")
		fSetup     = fs.Bool("setup", false, "setup assistant")
		fPage      = fs.String("page", "", "dashboard page to open")
		fAfter     = fs.Uint("after", 0, "window process to wait for (restart)")
		fVersion   = fs.Bool("version", false, "show the version")
		fLang      = fs.String("lang", "", "interface language: en or id (default: the last one used)")
	)
	fs.SetOutput(new(strings.Builder))
	if err := fs.Parse(args); err != nil {
		winapi.EnsureConsole()
		fmt.Fprintf(os.Stderr, "%s %s\n\nUnknown argument: %v\n\n", appinfo.ProductName, appinfo.Version, err)
		fs.SetOutput(os.Stderr)
		fs.PrintDefaults()
		return 2
	}
	// interface language: --lang, else the user's last choice (the service
	// switches to its configured language when it starts)
	if *fLang != "" {
		i18n.Set(*fLang)
	} else {
		i18n.Set(setup.UILang())
	}

	switch {
	case *fVersion:
		winapi.EnsureConsole()
		fmt.Printf("%s %s (build %s, %s)\n", appinfo.ProductName, appinfo.Version, appinfo.BuildTime, appinfo.Commit)
		fmt.Println(consoleCopyright())
		return 0

	case *fService:
		// started by hand with --service: run like the console host
		fallthrough
	case *fConsole:
		// The installed service owns the modem port. A second engine would
		// fight it for COM-port access (the service then reports the modem
		// as busy) and would overwrite the service's runtime.json. Preview
		// runs therefore need --no-modem and get their own data folder.
		if service.ServiceRunning() {
			if !*fNoModem {
				winapi.EnsureConsole()
				fmt.Fprintf(os.Stderr, "The %s service is running and owns the modem.\n"+
					"Use the dashboard window, or start a UI preview with: --console --no-modem [--data DIR]\n", appinfo.ServiceName)
				return 3
			}
			if *fData == "" {
				*fData = filepath.Join(os.TempDir(), "FM350Dashboard-preview")
			}
		}
		if *fData != "" {
			appinfo.SetDataDir(*fData)
		}
		if err := service.RunConsole(*fNoModem); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			return 1
		}
		return 0

	case *fInstall:
		return runInstall(args, setup.Options{Desktop: !*fNoDesktop, Tray: !*fNoTray, Progress: *fProgress, KeepPID: uint32(*fKeepPID), Lang: *fLang}, *fQuiet)

	case *fUninstall:
		return runUninstall(args, setup.UninstallOptions{Quiet: *fQuiet, Purge: *fPurge, Progress: *fProgress})

	case *fTray:
		return gui.RunTray(true)

	case *fSetup:
		return gui.RunWindow(*fPage, true)

	case *fWindow:
		if *fAfter != 0 {
			gui.WaitWindowClosed(uint32(*fAfter))
		}
		return gui.RunWindow(*fPage, false)
	}

	// default launch: prefer the installed copy unless this file is newer
	st := setup.QueryState()
	if st.Installed && !st.RunningInstalled && !st.Upgrade {
		if err := startDetached(appinfo.InstalledExe(), "--window", "--page", *fPage); err == nil {
			return 0
		}
	}
	return gui.RunWindow(*fPage, false)
}

// runInstall installs, asking for elevation first when needed.
func runInstall(args []string, opt setup.Options, quiet bool) int {
	if !winapi.IsElevated() {
		return relaunchElevated(args)
	}
	if opt.Progress == "" {
		winapi.EnsureConsole()
		opt.Echo = func(s string) { fmt.Println(s) }
		fmt.Printf("%s %s\n%s\n\n", appinfo.ProductName, appinfo.Version, consoleCopyright())
	}
	if err := setup.Install(opt); err != nil {
		if opt.Progress == "" && !quiet {
			winapi.MessageBox(appinfo.ProductName, i18n.S("Installation failed:\n", "Pemasangan gagal:\n")+err.Error(), 0x10)
		}
		return 1
	}
	return 0
}

func runUninstall(args []string, opt setup.UninstallOptions) int {
	if !winapi.IsElevated() {
		return relaunchElevated(args)
	}
	if opt.Quiet {
		winapi.EnsureConsole()
		opt.Echo = func(s string) { fmt.Println(s) }
		fmt.Printf("%s %s\n%s\n\n", appinfo.ProductName, appinfo.Version, consoleCopyright())
	}
	if err := setup.Uninstall(opt); err != nil {
		if errors.Is(err, setup.ErrCancelled) {
			return 1223 // ERROR_CANCELLED
		}
		return 1
	}
	return 0
}

// relaunchElevated runs this executable again through UAC with the same
// arguments and returns its exit code.
func relaunchElevated(args []string) int {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = winapi.QuoteArg(a)
	}
	code, err := winapi.RunElevated(0, appinfo.ExePath(), strings.Join(quoted, " "), true)
	if err != nil {
		if errors.Is(err, winapi.ErrElevationCancelled) {
			return 1223
		}
		winapi.MessageBox(appinfo.ProductName, i18n.S("Could not request administrator rights: ", "Tidak dapat meminta hak administrator: ")+err.Error(), 0x10)
		return 1
	}
	return int(code)
}

// startDetached launches another program without waiting ("--page" with an
// empty value is dropped).
func startDetached(exe string, args ...string) error {
	var clean []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--page" && (i+1 >= len(args) || args[i+1] == "") {
			i++
			continue
		}
		clean = append(clean, args[i])
	}
	cmd := exec.Command(exe, clean...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// consoleCopyright is the distributor line for console output ("(c)" shows
// on every console code page).
func consoleCopyright() string {
	return strings.ReplaceAll(appinfo.Copyright, "©", "(c)") + " - " + appinfo.ProjectURL
}
