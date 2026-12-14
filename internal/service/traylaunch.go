package service

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// The tray icon used to be started by an HKLM "Run" value. Writing a startup
// value right after copying an executable is exactly what behaviour-based
// antivirus engines flag as a dropper ("Drop.Win64.RegStartupWin"), so the
// service now starts the tray itself: at service start for sessions that are
// already signed in, and on each sign-in (SERVICE_CONTROL_SESSIONCHANGE).
// The tray runs with the user's own (non-elevated) token and honours the
// per-user "start with Windows" preference (gui.TrayAutostart).

const wtsSessionLogon = 0x5

// trayExe is the executable the tray is started from.
func trayExe() string {
	if _, err := os.Stat(appinfo.InstalledExe()); err == nil {
		return appinfo.InstalledExe()
	}
	return appinfo.ExePath()
}

// LaunchTrayInActiveSessions starts the tray in every signed-in session.
func LaunchTrayInActiveSessions() {
	var info *windows.WTS_SESSION_INFO
	var n uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &info, &n); err != nil {
		logx.Warnf("tray", "enumerating sessions: %v", err)
		return
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))
	for _, s := range unsafe.Slice(info, n) {
		if s.SessionID != 0 && s.State == windows.WTSActive {
			LaunchTray(s.SessionID)
		}
	}
}

// trayRunning reports whether a tray process already runs in a session.
func trayRunning(session uint32) bool {
	exe := strings.ToLower(appinfo.ExeName)
	for _, p := range winapi.Processes(true) {
		if strings.ToLower(p.Name) != exe || !strings.Contains(strings.ToLower(p.CommandLine), "--tray") {
			continue
		}
		var sid uint32
		if windows.ProcessIdToSessionId(p.PID, &sid) == nil && sid == session {
			return true
		}
	}
	return false
}

// LaunchTray starts "<exe> --tray" in the given session as its user.
func LaunchTray(session uint32) {
	if !winapi.IsLocalSystem() || trayRunning(session) {
		return
	}
	var tok windows.Token
	if err := windows.WTSQueryUserToken(session, &tok); err != nil {
		return // no user signed in to this session (yet)
	}
	defer tok.Close()
	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, tok, false); err != nil {
		env = nil
	} else {
		defer windows.DestroyEnvironmentBlock(env)
	}
	exe := trayExe()
	cmd := winapi.QuoteArg(exe) + " --tray"
	cmdp, _ := windows.UTF16PtrFromString(cmd)
	exep, _ := windows.UTF16PtrFromString(exe)
	dir, _ := windows.UTF16PtrFromString(strings.TrimSuffix(exe, `\`+appinfo.ExeName))
	desk, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Desktop: desk}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NEW_PROCESS_GROUP)
	if err := windows.CreateProcessAsUser(tok, exep, cmdp, nil, nil, false, flags, env, dir, &si, &pi); err != nil {
		logx.Warnf("tray", "starting the tray in session %d: %v", session, err)
		return
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	logx.Infof("tray", "tray started in session %d (pid %d)", session, pi.ProcessId)
}

// sessionFromEvent extracts the session id of a SESSIONCHANGE notification.
func sessionFromEvent(data uintptr) (uint32, bool) {
	if data == 0 {
		return 0, false
	}
	// the service control manager owns this memory; reinterpret the address
	n := *(**windows.WTSSESSION_NOTIFICATION)(unsafe.Pointer(&data))
	return n.SessionID, true
}

// ServiceRunning reports whether the installed service is running. It only
// needs query rights, which interactive users have.
func ServiceRunning() bool {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(scm)
	name, _ := windows.UTF16PtrFromString(appinfo.ServiceName)
	h, err := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(h)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return false
	}
	return st.CurrentState == windows.SERVICE_RUNNING || st.CurrentState == windows.SERVICE_START_PENDING
}
