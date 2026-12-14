package setup

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/api"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/service"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// Options select optional parts of the installation.
type Options struct {
	Desktop  bool   // desktop shortcut for all users
	Tray     bool   // tray icon at logon for all users
	Progress string // progress file for the GUI ("" = none)
	KeepPID  uint32 // process to leave running (the setup window showing the progress)
	Lang     string // interface language chosen on the setup screen ("" = keep the service's setting)
	Echo     func(string)
}

// serviceSDDL grants interactive users the right to start/stop/query the
// service (so the tray can restart it without a UAC prompt); configuration
// changes stay reserved for administrators and SYSTEM.
const serviceSDDL = "D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWRPWPLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)"

// ErrCancelled is returned when the user declines the uninstall question.
var ErrCancelled = i18n.NewError("cancelled", "dibatalkan")

// Install installs or upgrades the application (requires administrator).
func Install(opt Options) error {
	rep := newReporter(opt.Progress, "install", opt.Echo)
	err := install(opt, rep)
	msg := i18n.S("Installation complete — the service is running and starts automatically with Windows.",
		"Pemasangan selesai — layanan berjalan dan akan mulai otomatis bersama Windows.")
	rep.finish(err, msg)
	return err
}

func install(opt Options, rep *reporter) error {
	if !winapi.IsElevated() {
		return i18n.Err("installation needs administrator rights", "pemasangan memerlukan hak administrator")
	}
	rep.step("prepare", 3, i18n.S("Preparing the data folders and access rights", "Menyiapkan folder data dan izin akses"))
	if err := service.EnsureDataDirs(false); err != nil {
		return i18n.Errorf("creating the data folders: %w", "membuat folder data: %w", err)
	}
	_ = logx.Init(filepath.Join(appinfo.LogDir(), "setup.log"), false)
	logx.Infof("setup", "installing %s %s from %s", appinfo.ProductName, appinfo.Version, appinfo.ExePath())
	if err := service.SecureDataDirs(); err != nil {
		rep.warn(err.Error())
	}

	if l := engine.FindLegacy(); len(l) > 0 {
		rep.step("legacy", 6, i18n.F("Stopping %d old Fibocom Connect scripts that use the modem", "Menghentikan %d skrip Fibocom Connect lama yang memakai modem", len(l)))
		if err := engine.StopLegacy(l); err != nil {
			rep.warn(i18n.S("old scripts: ", "skrip lama: ") + err.Error())
		}
	}

	m, err := mgr.Connect()
	if err != nil {
		return i18n.Errorf("opening the Service Control Manager: %w", "membuka Service Control Manager: %w", err)
	}
	defer m.Disconnect()

	if s, err := openService(m); err == nil {
		rep.step("service-stop", 10, i18n.S("Stopping the previous version's service", "Menghentikan layanan versi sebelumnya"))
		if err := stopService(s, 30*time.Second); err != nil {
			rep.warn(i18n.S("stopping the old service: ", "menghentikan layanan lama: ") + err.Error())
		}
		s.Close()
	}

	rep.step("copy", 18, i18n.S("Copying the app to ", "Menyalin aplikasi ke ")+appinfo.InstallDir())
	closeOtherInstances(opt.KeepPID)
	if err := copySelf(); err != nil {
		return i18n.Errorf("copying the app: %w", "menyalin aplikasi: %w", err)
	}
	if opt.Lang != "" {
		// the service (stopped above) starts in the language chosen on the setup screen
		if store, err := config.OpenDefault(); err == nil {
			if _, err := store.Update(func(c *config.Config) error { c.Language = i18n.Normalize(opt.Lang); return nil }); err != nil {
				logx.Warnf("setup", "saving the interface language: %v", err)
			}
		} else {
			logx.Warnf("setup", "opening the settings to save the language: %v", err)
		}
	}

	rep.step("driver", 28, i18n.F("Installing the modem driver (MediaTek USB Port %s)", "Memasang driver modem (MediaTek USB Port %s)", driverpkg.Version))
	if out, err := driverpkg.Install(appinfo.DriverDir()); err != nil {
		rep.warn(i18n.F("the modem driver is not installed yet: %s — the service tries again when the modem is detected",
			"driver modem belum terpasang: %s — layanan akan mencoba lagi saat modem terdeteksi", err.Error()))
	} else {
		logx.Infof("setup", "driver: %s", strings.TrimSpace(out))
	}

	rep.step("service", 55, i18n.S("Setting up the Windows service (starts with Windows, starts again after a failure)", "Menyiapkan layanan Windows (mulai bersama Windows, menyala lagi bila gagal)"))
	if err := installService(m); err != nil {
		return i18n.Errorf("setting up the service: %w", "menyiapkan layanan: %w", err)
	}

	rep.step("shortcuts", 65, i18n.S("Creating the Start menu shortcut and the Apps & features entry", "Membuat pintasan Start Menu dan entri Apps & features"))
	if err := writeUninstallEntry(); err != nil {
		rep.warn("Apps & features: " + err.Error())
	}
	// No startup registry value is written any more: the service starts the
	// tray in each user session (service.LaunchTray). Remove the value older
	// versions created, and store the tray preference for this user.
	removeRunEntry()
	if err := SetTrayAutostart(opt.Tray); err != nil {
		rep.warn(i18n.S("tray preference: ", "preferensi tray: ") + err.Error())
	}
	if err := createShortcuts(opt.Desktop); err != nil {
		rep.warn(i18n.S("shortcuts: ", "pintasan: ") + err.Error())
	}

	rep.step("start", 75, i18n.S("Starting the service", "Memulai layanan"))
	s, err := openService(m)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return i18n.Errorf("starting the service: %w", "memulai layanan: %w", err)
	}
	rep.step("verify", 85, i18n.S("Waiting for the service to be ready", "Menunggu layanan siap"))
	rt, err := waitService(s, 45*time.Second)
	if err != nil {
		return i18n.Errorf("the service is not responding: %w (see the logs in %s)", "layanan tidak merespons: %w (lihat log di %s)", err, appinfo.LogDir())
	}
	rep.setPort(rt.Port)
	rep.step("verify", 95, i18n.F("Service running (local API port %d)", "Layanan aktif (API lokal port %d)", rt.Port))
	return nil
}

// copySelf places this executable in the program folder. A running older
// copy cannot be overwritten but can be renamed aside (removed later).
func copySelf() error {
	src := appinfo.ExePath()
	dst := appinfo.InstalledExe()
	if err := os.MkdirAll(appinfo.InstallDir(), 0o755); err != nil {
		return err
	}
	if strings.EqualFold(filepath.Clean(src), filepath.Clean(dst)) {
		return nil // re-registering from the installed copy
	}
	if fileExists(dst) {
		if err := os.Remove(dst); err != nil {
			_ = os.Remove(dst + ".old")
			if err := os.Rename(dst, dst+".old"); err != nil {
				return i18n.Errorf("the old file is in use: %w", "berkas lama sedang dipakai: %w", err)
			}
		}
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func installService(m *mgr.Mgr) error {
	exe := appinfo.InstalledExe()
	s, err := openService(m)
	if err == nil {
		cfg, err := s.Config()
		if err != nil {
			s.Close()
			return err
		}
		cfg.BinaryPathName = syscall.EscapeArg(exe) + " --service"
		cfg.StartType = mgr.StartAutomatic
		cfg.DelayedAutoStart = false
		cfg.DisplayName = appinfo.ServiceDisplayName
		cfg.Description = appinfo.ServiceDescription
		cfg.ErrorControl = mgr.ErrorNormal
		if err := s.UpdateConfig(cfg); err != nil {
			s.Close()
			return err
		}
	} else {
		s, err = m.CreateService(appinfo.ServiceName, exe, mgr.Config{
			StartType:    mgr.StartAutomatic,
			ErrorControl: mgr.ErrorNormal,
			DisplayName:  appinfo.ServiceDisplayName,
			Description:  appinfo.ServiceDescription,
		}, "--service")
		if err != nil {
			return err
		}
	}
	defer s.Close()
	actions := []mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
	}
	if err := s.SetRecoveryActions(actions, 86400); err != nil {
		logx.Warnf("setup", "service recovery actions: %v", err)
	}
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		logx.Warnf("setup", "non-crash recovery: %v", err)
	}
	if err := setServiceSecurity(s.Handle, serviceSDDL); err != nil {
		logx.Warnf("setup", "service permissions: %v", err)
	}
	return nil
}

var procSetServiceObjectSecurity = windows.NewLazySystemDLL("advapi32.dll").NewProc("SetServiceObjectSecurity")

func setServiceSecurity(h windows.Handle, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	r, _, e := procSetServiceObjectSecurity.Call(uintptr(h), uintptr(windows.DACL_SECURITY_INFORMATION), uintptr(unsafe.Pointer(sd)))
	if r == 0 {
		return e
	}
	return nil
}

func stopService(s *mgr.Service, timeout time.Duration) error {
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State == svc.Stopped {
		return nil
	}
	if st.State != svc.StopPending {
		if _, err := s.Control(svc.Stop); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if st, err = s.Query(); err != nil {
			return err
		}
		if st.State == svc.Stopped {
			time.Sleep(300 * time.Millisecond) // let the process exit and release the exe
			return nil
		}
	}
	return i18n.Err("the service did not stop in time", "layanan tidak berhenti dalam batas waktu")
}

// waitService waits until the service process publishes runtime.json and
// answers on its API.
func waitService(s *mgr.Service, timeout time.Duration) (api.Runtime, error) {
	deadline := time.Now().Add(timeout)
	var last = i18n.Err("not ready yet", "belum siap")
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		st, err := s.Query()
		if err != nil {
			return api.Runtime{}, err
		}
		if st.State == svc.Stopped {
			return api.Runtime{}, i18n.Err("the service stopped right after it started", "layanan berhenti segera setelah dimulai")
		}
		if st.State != svc.Running {
			continue
		}
		rt, err := api.ReadRuntime("")
		if err != nil || rt.PID != int(st.ProcessId) {
			last = i18n.Err("waiting for the local API", "menunggu API lokal")
			continue
		}
		if _, err := PingService(2 * time.Second); err != nil {
			last = err
			continue
		}
		return rt, nil
	}
	return api.Runtime{}, last
}

// ----------------------------------------------------------------------------
// Registry & shortcuts

func writeUninstallEntry() error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, appinfo.UninstallKey, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	defer k.Close()
	exe := appinfo.InstalledExe()
	q := syscall.EscapeArg(exe)
	size := uint32(0)
	if st, err := os.Stat(exe); err == nil {
		size = uint32(st.Size() / 1024)
	}
	vals := map[string]string{
		"DisplayName":          appinfo.ProductName,
		"DisplayVersion":       appinfo.Version,
		"Publisher":            appinfo.Publisher,
		"DisplayIcon":          exe + ",0",
		"InstallLocation":      appinfo.InstallDir(),
		"UninstallString":      q + " --uninstall",
		"QuietUninstallString": q + " --uninstall --quiet",
		"InstallDate":          time.Now().Format("20060102"),
		"Comments":             appinfo.ServiceDescription,
		// the distributor's project page: support, update and info links
		"URLInfoAbout":  appinfo.ProjectURL,
		"HelpLink":      appinfo.ProjectURL + "/issues",
		"URLUpdateInfo": appinfo.ProjectURL + "/releases/latest",
	}
	for n, v := range vals {
		if err := k.SetStringValue(n, v); err != nil {
			return err
		}
	}
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	_ = k.SetDWordValue("EstimatedSize", size)
	return nil
}

// removeRunEntry deletes the HKLM Run value written by versions before
// 2026.12.2 (the service starts the tray now).
func removeRunEntry() {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, appinfo.RunKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if err := k.DeleteValue(appinfo.RunValue); err == nil {
		logx.Infof("setup", "removed the old startup value %s", appinfo.RunValue)
	}
}

func shortcutPaths() (startMenu, desktop string) {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_CommonPrograms, 0); err == nil {
		startMenu = filepath.Join(p, appinfo.ProductName+".lnk")
	}
	if p, err := windows.KnownFolderPath(windows.FOLDERID_PublicDesktop, 0); err == nil {
		desktop = filepath.Join(p, appinfo.ProductName+".lnk")
	}
	return
}

func createShortcuts(desktop bool) error {
	sm, dt := shortcutPaths()
	exe := appinfo.InstalledExe()
	var errs []string
	if sm != "" {
		if err := createShortcut(sm, exe, "", appinfo.ServiceDescription); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if dt != "" {
		if desktop {
			if err := createShortcut(dt, exe, "", appinfo.ServiceDescription); err != nil {
				errs = append(errs, err.Error())
			}
		} else {
			_ = os.Remove(dt)
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// createShortcut writes a .lnk with the Shell Link COM object (native, no
// script host).
func createShortcut(lnk, target, args, desc string) error {
	return winapi.CreateShortcut(lnk, target, args, filepath.Dir(target), target, 0, desc)
}

// ----------------------------------------------------------------------------
// Other instances

// closeOtherInstances asks the tray and dashboard windows of this session to
// close, then terminates remaining processes running the installed exe.
// keepPID (the setup window that shows the progress) is left alone.
func closeOtherInstances(keepPID uint32) {
	posted := false
	for _, w := range []struct{ class, title string }{{appinfo.TrayWindowClass, ""}, {"webview", appinfo.ProductName}} {
		for _, h := range windowsOf(w.class, w.title, keepPID) {
			postMessage(h, 0x0010 /*WM_CLOSE*/)
			posted = true
		}
	}
	if posted {
		time.Sleep(1500 * time.Millisecond)
	}
	killByPath(appinfo.InstalledExe(), keepPID)
}

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procFindWindowExW            = user32.NewProc("FindWindowExW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procPostMessageW             = user32.NewProc("PostMessageW")
)

// windowsOf lists the top-level windows of a class (and title, when given)
// that do not belong to keepPID.
func windowsOf(class, title string, keepPID uint32) []uintptr {
	var c, t *uint16
	if class != "" {
		c, _ = windows.UTF16PtrFromString(class)
	}
	if title != "" {
		t, _ = windows.UTF16PtrFromString(title)
	}
	var out []uintptr
	var after uintptr
	for i := 0; i < 64; i++ {
		h, _, _ := procFindWindowExW.Call(0, after, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)))
		if h == 0 {
			break
		}
		after = h
		var pid uint32
		procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
		if keepPID != 0 && pid == keepPID {
			continue
		}
		out = append(out, h)
	}
	return out
}

func postMessage(h uintptr, msg uint32) { procPostMessageW.Call(h, uintptr(msg), 0, 0) }

// processesByPath lists PIDs whose image is path (excluding this process).
func processesByPath(path string) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	self := uint32(os.Getpid())
	base := strings.ToLower(filepath.Base(path))
	var out []uint32
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if pe.ProcessID == self || strings.ToLower(windows.UTF16ToString(pe.ExeFile[:])) != base {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, windows.MAX_LONG_PATH)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil &&
			strings.EqualFold(filepath.Clean(windows.UTF16ToString(buf[:n])), filepath.Clean(path)) {
			out = append(out, pe.ProcessID)
		}
		windows.CloseHandle(h)
	}
	return out
}

func killByPath(path string, keepPID uint32) {
	for _, pid := range processesByPath(path) {
		if keepPID != 0 && pid == keepPID {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			continue
		}
		_ = windows.TerminateProcess(h, 0)
		_, _ = windows.WaitForSingleObject(h, 3000)
		windows.CloseHandle(h)
	}
}

// ----------------------------------------------------------------------------
// Uninstall

// UninstallOptions control removal.
type UninstallOptions struct {
	Quiet    bool // no questions (keeps data unless Purge)
	Purge    bool // also remove configuration, usage history and logs
	Progress string
	Echo     func(string)
}

// Uninstall removes the application (requires administrator).
func Uninstall(opt UninstallOptions) error {
	if !opt.Quiet {
		if winapi.MessageBox(appinfo.ProductName, i18n.F("Remove %s from this computer?\n\nThe modem service, the shortcuts and the tray icon will be removed. The modem driver stays installed.",
			"Hapus %s dari komputer ini?\n\nLayanan modem, pintasan dan ikon tray akan dihapus. Driver modem tetap terpasang.", appinfo.ProductName),
			0x4|0x20 /*MB_YESNO|MB_ICONQUESTION*/) != 6 /*IDYES*/ {
			return ErrCancelled
		}
		opt.Purge = winapi.MessageBox(appinfo.ProductName, i18n.S("Also delete the app's data?\n\n• Settings (APN, Smart AI API key)\n• Data usage history & statistics\n• SMS archive\n\nChoose \"No\" to keep it if you will install again.",
			"Hapus juga data aplikasi?\n\n• Pengaturan (APN, kunci API Smart AI)\n• Riwayat pemakaian data & statistik\n• Arsip SMS\n\nPilih \"No\" untuk menyimpannya bila Anda akan memasang ulang."),
			0x4|0x20|0x100 /*MB_DEFBUTTON2*/) == 6
	}
	rep := newReporter(opt.Progress, "uninstall", opt.Echo)
	err := uninstall(opt, rep)
	removed := i18n.F("%s has been removed.", "%s telah dihapus.", appinfo.ProductName)
	rep.finish(err, removed)
	if !opt.Quiet {
		if err != nil {
			winapi.MessageBox(appinfo.ProductName, i18n.S("The removal did not fully succeed:\n", "Penghapusan tidak sepenuhnya berhasil:\n")+err.Error(), 0x10)
		} else {
			winapi.MessageBox(appinfo.ProductName, removed, 0x40)
		}
	}
	return err
}

func uninstall(opt UninstallOptions, rep *reporter) error {
	if !winapi.IsElevated() {
		return i18n.Err("removal needs administrator rights", "penghapusan memerlukan hak administrator")
	}
	_ = logx.Init(filepath.Join(appinfo.LogDir(), "setup.log"), false)
	rep.step("disconnect", 10, i18n.S("Disconnecting the modem cleanly", "Memutuskan koneksi modem dengan rapi"))
	disconnectViaAPI()

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := openService(m); err == nil {
		rep.step("service", 30, i18n.S("Stopping and removing the service", "Menghentikan dan menghapus layanan"))
		if err := stopService(s, 30*time.Second); err != nil {
			rep.warn(err.Error())
		}
		if err := s.Delete(); err != nil {
			rep.warn(i18n.S("removing the service: ", "hapus layanan: ") + err.Error())
		}
		s.Close()
	}

	rep.step("processes", 50, i18n.S("Closing the tray icon and the dashboard window", "Menutup ikon tray dan jendela dasbor"))
	closeOtherInstances(0)

	rep.step("registry", 65, i18n.S("Removing shortcuts and the Apps & features entry", "Menghapus pintasan dan entri Apps & features"))
	removeRunEntry()
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, appinfo.UninstallKey)
	sm, dt := shortcutPaths()
	for _, p := range []string{sm, dt} {
		if p != "" {
			_ = os.Remove(p)
		}
	}

	rep.step("files", 80, i18n.S("Removing program files", "Menghapus berkas program"))
	if removeDirLater(appinfo.InstallDir()) {
		rep.warn(i18n.S("The running program file is removed automatically when Windows restarts.",
			"Berkas program yang sedang berjalan dihapus otomatis saat Windows dimulai ulang."))
	}
	_ = os.Remove(appinfo.RuntimeFile())
	if opt.Purge {
		rep.step("data", 90, i18n.S("Removing app data", "Menghapus data aplikasi"))
		logx.Close()
		removeDirLater(appinfo.DataDir())
		removeDirLater(appinfo.UserDataDir())
	}
	return nil
}

// disconnectViaAPI asks the running service to disconnect so the modem and
// the Windows adapter are left clean.
func disconnectViaAPI() {
	rt, err := api.ReadRuntime("")
	if err != nil {
		return
	}
	c := http.Client{Timeout: 40 * time.Second}
	req, _ := http.NewRequest("POST", rt.URL()+"api/disconnect", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	req.Header.Set("Content-Type", "application/json")
	if resp, err := c.Do(req); err == nil {
		resp.Body.Close()
	}
}

// removeDirLater deletes a folder now; files that are still in use (the
// running uninstaller lives inside the program folder) are scheduled for
// deletion at the next Windows restart with MoveFileEx, the documented
// mechanism, instead of a detached shell command. It reports whether
// anything waits for the restart.
func removeDirLater(dir string) bool {
	if dir == "" || len(dir) < 8 {
		return false
	}
	return winapi.RemoveAllOrOnReboot(dir)
}
