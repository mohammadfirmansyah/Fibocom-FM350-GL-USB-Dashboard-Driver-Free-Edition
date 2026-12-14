// Package device finds the FM350 on the Windows device tree: its AT serial
// port, its USB network adapter (matched by PnP ContainerId, as the original
// scripts did), driver state and problem devices.
package device

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Device setup classes.
var (
	ClassPorts = windows.GUID{Data1: 0x4D36E978, Data2: 0xE325, Data3: 0x11CE, Data4: [8]byte{0xBF, 0xC1, 0x08, 0x00, 0x2B, 0xE1, 0x03, 0x18}}
	ClassNet   = windows.GUID{Data1: 0x4D36E972, Data2: 0xE325, Data3: 0x11CE, Data4: [8]byte{0xBF, 0xC1, 0x08, 0x00, 0x2B, 0xE1, 0x03, 0x18}}
	ClassModem = windows.GUID{Data1: 0x4D36E96D, Data2: 0xE325, Data3: 0x11CE, Data4: [8]byte{0xBF, 0xC1, 0x08, 0x00, 0x2B, 0xE1, 0x03, 0x18}}
)

// Node is one PnP device node of the modem.
type Node struct {
	InstanceID     string `json:"instanceId"`
	Name           string `json:"name"`
	Class          string `json:"class"`
	ContainerID    string `json:"containerId"`
	Service        string `json:"service,omitempty"`
	Status         uint32 `json:"status"`
	Problem        uint32 `json:"problem"`
	HasProblem     bool   `json:"hasProblem"`
	ProblemText    string `json:"problemText,omitempty"`
	Started        bool   `json:"started"`
	PortName       string `json:"portName,omitempty"`
	NetCfgID       string `json:"netCfgId,omitempty"`
	DriverVersion  string `json:"driverVersion,omitempty"`
	DriverProvider string `json:"driverProvider,omitempty"`
	DriverDate     string `json:"driverDate,omitempty"`
	InfPath        string `json:"infPath,omitempty"`
	classGUID      windows.GUID
}

// Info describes the detected modem.
type Info struct {
	Present       bool     `json:"present"`
	USBID         string   `json:"usbId"`
	ContainerID   string   `json:"containerId"`
	ATPort        string   `json:"atPort"`
	ATPortName    string   `json:"atPortName"`
	ATInstanceID  string   `json:"atInstanceId"`
	AdapterGUID   string   `json:"adapterGuid"`
	AdapterName   string   `json:"adapterName"`
	NetMode       string   `json:"netMode"` // RNDIS / MBIM / NCM / ECM
	CompositeID   string   `json:"compositeId"`
	DriverOK      bool     `json:"driverOk"`
	DriverVersion string   `json:"driverVersion"`
	Nodes         []Node   `json:"nodes"`
	Problems      []Node   `json:"problems"`
	Notes         []string `json:"notes,omitempty"`
}

// fm350IDs matches the USB IDs of the FM350 family (MediaTek T700 based)
// and generic Fibocom devices.
var fm350IDs = regexp.MustCompile(`(?i)USB\\VID_0E8D&PID_712[0-9A-F]|USB\\VID_2CB7&PID_`)

var problemText = map[uint32]i18n.Text{
	1:  i18n.T("The device is not configured correctly", "Perangkat tidak dikonfigurasi dengan benar"),
	3:  i18n.T("The driver is damaged or the system is low on memory", "Driver rusak atau kekurangan memori sistem"),
	10: i18n.T("The device cannot start", "Perangkat tidak dapat dimulai"),
	12: i18n.T("Resource conflict", "Konflik sumber daya"),
	18: i18n.T("The driver needs to be reinstalled", "Driver perlu dipasang ulang"),
	19: i18n.T("The registry configuration is damaged", "Konfigurasi registry rusak"),
	21: i18n.T("The device is being removed", "Perangkat sedang dilepas"),
	22: i18n.T("The device is disabled", "Perangkat dinonaktifkan"),
	24: i18n.T("The device is not present or not working", "Perangkat tidak ada / tidak berfungsi"),
	28: i18n.T("The driver is not installed", "Driver belum terpasang"),
	31: i18n.T("The device is not working (the driver failed to load)", "Perangkat tidak berfungsi (driver gagal dimuat)"),
	37: i18n.T("The driver failed to initialize", "Driver gagal diinisialisasi"),
	39: i18n.T("The driver is damaged or missing", "Driver rusak atau hilang"),
	43: i18n.T("The device was stopped because it reported a problem", "Perangkat dihentikan karena melaporkan masalah"),
	45: i18n.T("The device is not connected", "Perangkat tidak terhubung"),
	52: i18n.T("The driver's digital signature cannot be verified", "Tanda tangan digital driver tidak dapat diverifikasi"),
}

// wildcard converts a "*MD AT*" style pattern to a case-insensitive regexp.
func wildcard(p string) *regexp.Regexp {
	if p == "" {
		p = "*MD AT*"
	}
	q := regexp.QuoteMeta(p)
	q = strings.ReplaceAll(q, `\*`, ".*")
	q = strings.ReplaceAll(q, `\?`, ".")
	return regexp.MustCompile("(?i)^" + q + "$")
}

func strProp(set windows.DevInfo, d *windows.DevInfoData, p windows.SPDRP) string {
	v, err := set.DeviceRegistryProperty(d, p)
	if err != nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case []string:
		if len(t) > 0 {
			return t[0]
		}
	}
	return ""
}

func regString(set windows.DevInfo, d *windows.DevInfoData, kind windows.DIREG, names ...string) map[string]string {
	out := map[string]string{}
	h, err := set.OpenDevRegKey(d, windows.DICS_FLAG_GLOBAL, 0, kind, windows.KEY_READ)
	if err != nil {
		return out
	}
	k := registry.Key(h)
	defer k.Close()
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil {
			out[n] = v
		}
	}
	return out
}

func className(g windows.GUID) string {
	switch g {
	case ClassPorts:
		return "Ports"
	case ClassNet:
		return "Net"
	case ClassModem:
		return "Modem"
	}
	if n, err := windows.SetupDiClassNameFromGuidEx(&g, ""); err == nil {
		return n
	}
	return g.String()
}

// Enumerate lists present USB device nodes that belong to an FM350 (by USB
// ID) or whose name matches portPattern.
func Enumerate(portPattern string) ([]Node, error) {
	re := wildcard(portPattern)
	set, err := windows.SetupDiGetClassDevsEx(nil, "USB", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil, fmt.Errorf("SetupDiGetClassDevs: %w", err)
	}
	defer set.Close()
	var nodes []Node
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
				break
			}
			continue
		}
		id, err := set.DeviceInstanceID(d)
		if err != nil {
			continue
		}
		name := strProp(set, d, windows.SPDRP_FRIENDLYNAME)
		if name == "" {
			name = strProp(set, d, windows.SPDRP_DEVICEDESC)
		}
		if !fm350IDs.MatchString(id) && !re.MatchString(name) {
			continue
		}
		n := Node{
			InstanceID:  id,
			Name:        name,
			classGUID:   d.ClassGUID,
			Class:       className(d.ClassGUID),
			ContainerID: strings.ToUpper(strProp(set, d, windows.SPDRP_BASE_CONTAINERID)),
			Service:     strProp(set, d, windows.SPDRP_SERVICE),
		}
		var status, problem uint32
		if err := windows.CM_Get_DevNode_Status(&status, &problem, d.DevInst, 0); err == nil {
			n.Status, n.Problem = status, problem
			n.HasProblem = status&windows.DN_HAS_PROBLEM != 0
			n.Started = status&windows.DN_STARTED != 0
			if n.HasProblem {
				n.ProblemText = problemText[problem].String()
				if n.ProblemText == "" {
					n.ProblemText = i18n.F("Problem code %d", "Kode masalah %d", problem)
				}
			}
		}
		switch d.ClassGUID {
		case ClassPorts:
			n.PortName = regString(set, d, windows.DIREG_DEV, "PortName")["PortName"]
			if n.PortName == "" {
				if m := regexp.MustCompile(`\((COM\d+)\)`).FindStringSubmatch(name); m != nil {
					n.PortName = m[1]
				}
			}
		case ClassNet:
			n.NetCfgID = strings.ToUpper(regString(set, d, windows.DIREG_DRV, "NetCfgInstanceId")["NetCfgInstanceId"])
		}
		drv := regString(set, d, windows.DIREG_DRV, "DriverVersion", "ProviderName", "DriverDate", "InfPath")
		n.DriverVersion, n.DriverProvider, n.DriverDate, n.InfPath = drv["DriverVersion"], drv["ProviderName"], drv["DriverDate"], drv["InfPath"]
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].InstanceID < nodes[j].InstanceID })
	return nodes, nil
}

// Detect finds the modem and its AT port / network adapter.
func Detect(portPattern string) (Info, error) {
	nodes, err := Enumerate(portPattern)
	if err != nil {
		return Info{}, err
	}
	info := Info{Nodes: nodes}
	re := wildcard(portPattern)

	// AT port: a working Ports node whose name matches the pattern
	var at *Node
	for i := range nodes {
		n := &nodes[i]
		if n.classGUID == ClassPorts && re.MatchString(n.Name) && n.PortName != "" && !n.HasProblem {
			at = n
			break
		}
	}
	if at == nil { // fallback: a matching port even with a problem (reported below)
		for i := range nodes {
			n := &nodes[i]
			if n.classGUID == ClassPorts && re.MatchString(n.Name) && n.PortName != "" {
				at = n
				break
			}
		}
	}
	if at != nil {
		info.ATPort, info.ATPortName, info.ATInstanceID, info.ContainerID = at.PortName, at.Name, at.InstanceID, at.ContainerID
		info.DriverVersion = at.DriverVersion
		info.DriverOK = !at.HasProblem && at.Started
	}

	// container of the modem (from AT port, else from any FM350 node)
	if info.ContainerID == "" {
		for _, n := range nodes {
			if fm350IDs.MatchString(n.InstanceID) && n.ContainerID != "" {
				info.ContainerID = n.ContainerID
				break
			}
		}
	}
	for _, n := range nodes {
		if n.ContainerID != info.ContainerID && info.ContainerID != "" {
			continue
		}
		if fm350IDs.MatchString(n.InstanceID) {
			info.Present = true
			if m := regexp.MustCompile(`(?i)VID_[0-9A-F]{4}&PID_[0-9A-F]{4}`).FindString(n.InstanceID); m != "" && info.USBID == "" {
				info.USBID = strings.ToUpper(m)
			}
			if !strings.Contains(strings.ToUpper(n.InstanceID), "&MI_") {
				info.CompositeID = n.InstanceID
			}
		}
		if n.classGUID == ClassNet && n.NetCfgID != "" && info.AdapterGUID == "" {
			info.AdapterGUID, info.AdapterName = n.NetCfgID, n.Name
			up := strings.ToUpper(n.Name)
			switch {
			case strings.Contains(up, "REMOTE NDIS") || strings.Contains(up, "RNDIS"):
				info.NetMode = "RNDIS"
			case strings.Contains(up, "MOBILE BROADBAND") || strings.Contains(up, "MBIM"):
				info.NetMode = "MBIM"
			case strings.Contains(up, "NCM"):
				info.NetMode = "NCM"
			default:
				info.NetMode = "Ethernet (USB)"
			}
		}
		if n.HasProblem {
			info.Problems = append(info.Problems, n)
		}
	}
	if at != nil {
		info.Present = true
	}
	if info.Present && at == nil {
		info.Notes = append(info.Notes, i18n.S("The modem's AT port was not found; the MediaTek serial driver is probably not installed yet.",
			"Port AT modem tidak ditemukan — kemungkinan driver serial MediaTek belum terpasang."))
	}
	if info.NetMode == "MBIM" {
		info.Notes = append(info.Notes, i18n.S("The modem is in MBIM mode; this app needs RNDIS mode (AT+GTUSBMODE).",
			"Modem dalam mode MBIM; aplikasi ini memerlukan mode RNDIS (AT+GTUSBMODE)."))
	}
	return info, nil
}

// NeedsDriver reports whether the serial driver should be (re)installed.
func (i Info) NeedsDriver() bool {
	if !i.Present {
		return false
	}
	if i.ATPort == "" {
		return true
	}
	for _, p := range i.Problems {
		if p.classGUID == ClassPorts || p.Problem == 28 || p.Problem == 18 || p.Problem == 39 || p.Problem == 31 {
			return true
		}
		if strings.Contains(strings.ToUpper(p.InstanceID), "&MI_06") || strings.Contains(strings.ToUpper(p.InstanceID), "&MI_04") {
			return true
		}
	}
	return false
}
