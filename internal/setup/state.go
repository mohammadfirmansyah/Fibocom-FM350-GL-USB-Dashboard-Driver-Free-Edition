// Package setup installs, upgrades and removes the application (service,
// driver, shortcuts, autostart, Apps & features entry) and hosts the
// first-run setup experience guided by the Smart AI.
package setup

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/api"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// State describes what is installed on this computer.
type State struct {
	Installed        bool   `json:"installed"`        // uninstall entry and installed exe present
	InstalledVersion string `json:"installedVersion"` // from the Apps & features entry
	ServiceExists    bool   `json:"serviceExists"`
	ServiceRunning   bool   `json:"serviceRunning"`
	ServiceState     string `json:"serviceState"`
	APIAlive         bool   `json:"apiAlive"`
	RunningInstalled bool   `json:"runningInstalled"` // this process is the installed copy
	ThisVersion      string `json:"thisVersion"`
	Upgrade          bool   `json:"upgrade"` // this exe is newer than the installed one
	Downgrade        bool   `json:"downgrade"`
}

// QueryState inspects registry, service and API (no elevation needed).
func QueryState() State {
	st := State{ThisVersion: appinfo.Version, RunningInstalled: appinfo.IsInstalledCopy()}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, appinfo.UninstallKey, registry.QUERY_VALUE); err == nil {
		st.InstalledVersion, _, _ = k.GetStringValue("DisplayVersion")
		k.Close()
	}
	st.ServiceState, st.ServiceExists, st.ServiceRunning = serviceStatus()
	st.Installed = st.InstalledVersion != "" && fileExists(appinfo.InstalledExe()) && st.ServiceExists
	if st.Installed && !st.RunningInstalled {
		c := CompareVersions(appinfo.Version, st.InstalledVersion)
		st.Upgrade, st.Downgrade = c > 0, c < 0
	}
	if st.ServiceRunning {
		_, err := PingService(2 * time.Second)
		st.APIAlive = err == nil
	}
	return st
}

// serviceStatus queries the SCM with minimal rights.
func serviceStatus() (state string, exists, running bool) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "unknown", false, false
	}
	defer windows.CloseServiceHandle(h)
	name, _ := windows.UTF16PtrFromString(appinfo.ServiceName)
	s, err := windows.OpenService(h, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return "absent", false, false
	}
	defer windows.CloseServiceHandle(s)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s, &st); err != nil {
		return "unknown", true, false
	}
	switch svc.State(st.CurrentState) {
	case svc.Running:
		return "running", true, true
	case svc.StartPending:
		return "starting", true, false
	case svc.StopPending:
		return "stopping", true, false
	case svc.Stopped:
		return "stopped", true, false
	}
	return "unknown", true, false
}

// StartServiceAsUser starts the installed service; the installer grants
// interactive users the right to start it, so no elevation is needed.
func StartServiceAsUser() error {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(h)
	name, _ := windows.UTF16PtrFromString(appinfo.ServiceName)
	s, err := windows.OpenService(h, name, windows.SERVICE_START|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(s)
	if err := windows.StartService(s, 0, nil); err != nil && err != windows.ERROR_SERVICE_ALREADY_RUNNING {
		return err
	}
	return nil
}

// PingService checks that the installed service answers on its API.
func PingService(timeout time.Duration) (api.Runtime, error) {
	rt, err := api.ReadRuntime("")
	if err != nil {
		return rt, err
	}
	c := http.Client{Timeout: timeout}
	req, _ := http.NewRequest("GET", rt.URL()+"api/info", nil)
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	resp, err := c.Do(req)
	if err != nil {
		return rt, err
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return rt, &statusErr{resp.StatusCode}
	}
	return rt, nil
}

type statusErr struct{ code int }

func (e *statusErr) Error() string {
	return i18n.S("the service answered HTTP ", "layanan menjawab HTTP ") + strconv.Itoa(e.code)
}

// CompareVersions compares dotted numeric versions (a<b: -1, a==b: 0, a>b: 1).
func CompareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.TrimFunc(pa[i], notDigit))
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.TrimFunc(pb[i], notDigit))
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func notDigit(r rune) bool { return r < '0' || r > '9' }

// openService opens the service with full access (administrator).
func openService(m *mgr.Mgr) (*mgr.Service, error) { return m.OpenService(appinfo.ServiceName) }
