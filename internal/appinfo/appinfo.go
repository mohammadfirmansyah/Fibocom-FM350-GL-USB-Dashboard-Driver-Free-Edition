// Package appinfo holds application-wide names, versions and filesystem paths.
package appinfo

import (
	"os"
	"path/filepath"
	"strings"
)

// Version information (overridden at build time via -ldflags -X).
var (
	Version   = "2026.12.7"
	BuildTime = "dev"
	Commit    = "local"
)

const (
	// ProductName is the user-visible product name (also the window title).
	ProductName = "Dashboard Fibocom FM350 GL"
	// ExeName is the installed executable file name.
	ExeName = "Dashboard Fibocom FM350 GL.exe"
	// Publisher is the distributor, shown in "Apps & features" (the same
	// name as the copyright in the version information and the app footer).
	Publisher = "mohammadfirmansyah"
	// Copyright is the distributor's copyright line.
	Copyright = "Copyright © 2026 mohammadfirmansyah"
	// ProjectURL is the project's home on GitHub (support, updates, source).
	ProjectURL = "https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition"

	// ServiceName is the Windows service key name.
	ServiceName = "FM350Dashboard"
	// ServiceDisplayName is the service display name.
	ServiceDisplayName = "Dashboard Fibocom FM350 GL Service"
	// ServiceDescription explains the service in services.msc.
	ServiceDescription = "Manages the Fibocom FM350-GL USB modem: automatic detection and driver, auto-connect, signal monitoring, data usage limits and the Smart AI assistant. Also opens the tray icon when a user signs in."

	// UninstallKey under HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall.
	UninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\FM350Dashboard`
	// RunKey is the per-machine autostart key. Versions before 2026.12.2 wrote
	// a value there; the installer now only removes it (the service starts the
	// tray in user sessions instead, see service.TrayLauncher).
	RunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	// RunValue is the value name older versions used under RunKey.
	RunValue = "FM350Dashboard"

	// DefaultAPIPort is the preferred localhost port of the service API.
	DefaultAPIPort = 47350

	// TrayWindowClass identifies the GUI's hidden tray window (single instance).
	TrayWindowClass = "FM350DashboardTray"
	// MainWindowClass is the dashboard window class.
	MainWindowClass = "FM350DashboardWindow"
	// GUIMutex guards a single GUI instance per session.
	GUIMutex = `Local\FM350Dashboard.GUI`
)

var dataDirOverride string

// SetDataDir overrides the data directory (developer/console mode).
func SetDataDir(dir string) { dataDirOverride = dir }

// DataDir is the machine-wide data directory (C:\ProgramData\Dashboard Fibocom FM350 GL).
func DataDir() string {
	if dataDirOverride != "" {
		return dataDirOverride
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, ProductName)
}

// PrivateDir holds secrets/config (ACL: SYSTEM + Administrators only).
func PrivateDir() string { return filepath.Join(DataDir(), "private") }

// LogDir holds log files.
func LogDir() string { return filepath.Join(DataDir(), "logs") }

// DriverDir is where the embedded driver package is extracted.
func DriverDir() string { return filepath.Join(DataDir(), "drivers") }

// RuntimeFile publishes the service API port and token to the GUI.
func RuntimeFile() string { return filepath.Join(DataDir(), "runtime.json") }

// ConfigFile is the persistent configuration.
func ConfigFile() string { return filepath.Join(PrivateDir(), "config.json") }

// UsageFile stores data-usage accounting.
func UsageFile() string { return filepath.Join(PrivateDir(), "usage.json") }

// StatsFile stores long-term statistics (signal/throughput history, speed tests).
func StatsFile() string { return filepath.Join(PrivateDir(), "stats.json") }

// SMSFile stores read-flags and sent messages.
func SMSFile() string { return filepath.Join(PrivateDir(), "sms.json") }

// AchievementsFile stores unlocked achievements, XP and the app timeline.
func AchievementsFile() string { return filepath.Join(PrivateDir(), "achievements.json") }

// NumbersFile stores the subscriber numbers learned per SIM / eSIM profile.
func NumbersFile() string { return filepath.Join(PrivateDir(), "numbers.json") }

// AIProgressFile stores Smart AI discovery progress (visited questions, XP).
func AIProgressFile() string { return filepath.Join(PrivateDir(), "ai-progress.json") }

// InstallDir is the default program folder.
func InstallDir() string {
	pf := os.Getenv("ProgramW6432")
	if pf == "" {
		pf = os.Getenv("ProgramFiles")
	}
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, ProductName)
}

// InstalledExe is the default installed executable path.
func InstalledExe() string { return filepath.Join(InstallDir(), ExeName) }

// UserDataDir is per-user GUI data (WebView2 profile, GUI log).
func UserDataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, ProductName)
}

// ExePath returns the running executable path.
func ExePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

// IsInstalledCopy reports whether the running exe is the installed one.
func IsInstalledCopy() bool {
	return strings.EqualFold(filepath.Clean(ExePath()), filepath.Clean(InstalledExe()))
}
