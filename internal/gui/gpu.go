package gui

// Graphics adapter choice for the dashboard window.
//
// The window is drawn by Microsoft Edge WebView2 (Chromium). On a PC with two
// graphics adapters — a laptop with integrated and discrete graphics —
// Chromium renders on the adapter Windows hands every app by default, which
// is usually the power-saving one. The window therefore picks the adapter
// itself: it asks DirectX (DXGI) for the adapters ordered by performance and
// gives the chosen one to WebView2 with Chromium's --use-adapter-luid switch,
// through the WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS variable of this process
// only. Other apps, other WebView2 programs and the Windows graphics settings
// are not touched.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
)

// Adapter choices.
const (
	gpuHigh   = "high"   // the fastest adapter (default)
	gpuPower  = "power"  // the power-saving adapter
	gpuSystem = "system" // let Windows decide
)

const envBrowserArgs = "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"

// gpuAdapter is one hardware graphics adapter.
type gpuAdapter struct {
	Name    string `json:"name"`
	Vendor  string `json:"vendor"`
	VRAMMB  uint64 `json:"vramMB"`            // dedicated video memory
	LUID    string `json:"luid"`              // "<high>,<low>", as Chromium expects it
	Fast    bool   `json:"fast,omitempty"`    // first in the high-performance order
	Saver   bool   `json:"saver,omitempty"`   // first in the power-saving order
	Default bool   `json:"default,omitempty"` // Windows' default adapter (main display)
}

// gpuInfo is what the Settings page shows.
type gpuInfo struct {
	Mode     string       `json:"mode"`             // saved choice
	Started  string       `json:"started"`          // the choice this window started with
	Active   string       `json:"active,omitempty"` // LUID given to WebView2 ("" = Windows' choice)
	Custom   bool         `json:"custom,omitempty"` // the user's own --use-adapter-luid is in effect
	Adapters []gpuAdapter `json:"adapters"`
	Error    string       `json:"error,omitempty"`
}

// what the window started with (set once, before the WebView exists)
var gpuStart struct {
	sync.Mutex
	mode, luid string
	custom     bool
}

func gpuFile() string { return filepath.Join(appinfo.UserDataDir(), "gpu.json") }

func validGPUMode(m string) bool { return m == gpuHigh || m == gpuPower || m == gpuSystem }

// loadGPUMode returns the saved choice; the fastest adapter by default.
func loadGPUMode() string {
	var v struct {
		Mode string `json:"mode"`
	}
	if b, err := os.ReadFile(gpuFile()); err == nil && json.Unmarshal(b, &v) == nil && validGPUMode(v.Mode) {
		return v.Mode
	}
	return gpuHigh
}

func saveGPUMode(m string) error {
	if !validGPUMode(m) {
		return fmt.Errorf("unknown graphics choice %q", m)
	}
	b, _ := json.Marshal(map[string]string{"mode": m})
	return os.WriteFile(gpuFile(), b, 0o644)
}

// applyGPUChoice must run before the WebView is created: WebView2 reads the
// variable when it starts its browser process.
func applyGPUChoice() {
	mode := loadGPUMode()
	gpuStart.Lock()
	defer gpuStart.Unlock()
	gpuStart.mode = mode
	args := os.Getenv(envBrowserArgs)
	if strings.Contains(args, "--use-adapter-luid") {
		gpuStart.custom = true // set by the user: theirs wins
		return
	}
	if mode == gpuSystem {
		return
	}
	pref := dxgiPrefHighPerformance
	if mode == gpuPower {
		pref = dxgiPrefMinimumPower
	}
	list, err := dxgiAdapters(pref)
	if err != nil {
		logx.Warnf("gui", "graphics adapters: %v", err)
		return
	}
	if len(list) < 2 {
		return // a single adapter: nothing to choose
	}
	_ = os.Setenv(envBrowserArgs, strings.TrimSpace(args+" --use-adapter-luid="+list[0].LUID))
	gpuStart.luid = list[0].LUID
	logx.Infof("gui", "drawing on %s (%s choice)", list[0].Name, mode)
}

// currentGPU describes the adapters and the choices.
func currentGPU() gpuInfo {
	gpuStart.Lock()
	in := gpuInfo{Mode: loadGPUMode(), Started: gpuStart.mode, Active: gpuStart.luid, Custom: gpuStart.custom, Adapters: []gpuAdapter{}}
	gpuStart.Unlock()
	fast, err := dxgiAdapters(dxgiPrefHighPerformance)
	if err != nil {
		in.Error = err.Error()
		return in
	}
	saver, _ := dxgiAdapters(dxgiPrefMinimumPower)
	sys, _ := dxgiAdapters(dxgiPrefNone)
	for i, a := range fast {
		a.Fast = i == 0 && len(fast) > 1
		a.Saver = len(saver) > 1 && saver[0].LUID == a.LUID
		a.Default = len(sys) > 0 && sys[0].LUID == a.LUID
		in.Adapters = append(in.Adapters, a)
	}
	return in
}

// ----------------------------------------------------------------------------
// DXGI through its COM interfaces (no cgo)

var (
	modDXGI             = windows.NewLazySystemDLL("dxgi.dll")
	pCreateDXGIFactory1 = modDXGI.NewProc("CreateDXGIFactory1")

	iidIDXGIFactory1 = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidIDXGIFactory6 = windows.GUID{Data1: 0xc1b6694f, Data2: 0xff09, Data3: 0x44a9, Data4: [8]byte{0xb0, 0x3c, 0x77, 0x90, 0x0a, 0x0a, 0x1d, 0x17}}
	iidIDXGIAdapter1 = windows.GUID{Data1: 0x29038f61, Data2: 0x3839, Data3: 0x4626, Data4: [8]byte{0x91, 0xfd, 0x08, 0x68, 0x79, 0x01, 0x1a, 0x05}}
)

// vtable slots and constants (dxgi.h, dxgi1_6.h)
const (
	vtQueryInterface             = 0
	vtRelease                    = 2
	vtGetDesc1                   = 10 // IDXGIAdapter1
	vtEnumAdapters1              = 12 // IDXGIFactory1
	vtEnumAdapterByGpuPreference = 29 // IDXGIFactory6 (Windows 10 1803+)
	dxgiErrorNotFound            = 0x887A0002
	dxgiAdapterFlagSoftware      = 2
	dxgiPrefNone                 = -1 // the system order (EnumAdapters1)
	dxgiPrefMinimumPower         = 1
	dxgiPrefHighPerformance      = 2
	dxgiVendorMicrosoft          = 0x1414
	dxgiDeviceBasicRender        = 0x8c
)

// DXGI_ADAPTER_DESC1
type dxgiAdapterDesc1 struct {
	Description           [128]uint16
	VendorID              uint32
	DeviceID              uint32
	SubSysID              uint32
	Revision              uint32
	DedicatedVideoMemory  uintptr
	DedicatedSystemMemory uintptr
	SharedSystemMemory    uintptr
	LUIDLow               uint32
	LUIDHigh              int32
	Flags                 uint32
}

// comInvoke calls method slot of a COM object. Pointer arguments stay valid
// for the whole call (uintptrescapes keeps their objects on the heap).
//
//go:uintptrescapes
func comInvoke(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// dxgiAdapters lists the hardware adapters in the given order (the system
// order when the preference order is not available).
func dxgiAdapters(pref int) ([]gpuAdapter, error) {
	if err := pCreateDXGIFactory1.Find(); err != nil {
		return nil, err
	}
	var f1 unsafe.Pointer
	if hr, _, _ := pCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidIDXGIFactory1)), uintptr(unsafe.Pointer(&f1))); hr != 0 || f1 == nil {
		return nil, fmt.Errorf("CreateDXGIFactory1: 0x%08X", uint32(hr))
	}
	defer comInvoke(f1, vtRelease)
	var f6 unsafe.Pointer
	if pref != dxgiPrefNone {
		if hr := comInvoke(f1, vtQueryInterface, uintptr(unsafe.Pointer(&iidIDXGIFactory6)), uintptr(unsafe.Pointer(&f6))); hr != 0 {
			f6 = nil
		}
		if f6 != nil {
			defer comInvoke(f6, vtRelease)
		}
	}
	var out []gpuAdapter
	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		var a unsafe.Pointer
		var hr uintptr
		if f6 != nil {
			hr = comInvoke(f6, vtEnumAdapterByGpuPreference, uintptr(i), uintptr(pref), uintptr(unsafe.Pointer(&iidIDXGIAdapter1)), uintptr(unsafe.Pointer(&a)))
		} else {
			hr = comInvoke(f1, vtEnumAdapters1, uintptr(i), uintptr(unsafe.Pointer(&a)))
		}
		if uint32(hr) == dxgiErrorNotFound {
			break
		}
		if hr != 0 || a == nil {
			return out, fmt.Errorf("enumerating adapters: 0x%08X", uint32(hr))
		}
		var d dxgiAdapterDesc1
		hr = comInvoke(a, vtGetDesc1, uintptr(unsafe.Pointer(&d)))
		comInvoke(a, vtRelease)
		if hr != 0 || d.Flags&dxgiAdapterFlagSoftware != 0 || (d.VendorID == dxgiVendorMicrosoft && d.DeviceID == dxgiDeviceBasicRender) {
			continue // WARP / Basic Render Driver: not a graphics card
		}
		luid := fmt.Sprintf("%d,%d", d.LUIDHigh, d.LUIDLow)
		if seen[luid] {
			continue
		}
		seen[luid] = true
		out = append(out, gpuAdapter{
			Name:   strings.TrimSpace(windows.UTF16ToString(d.Description[:])),
			Vendor: gpuVendor(d.VendorID),
			VRAMMB: uint64(d.DedicatedVideoMemory) >> 20,
			LUID:   luid,
		})
	}
	return out, nil
}

func gpuVendor(id uint32) string {
	switch id {
	case 0x10DE:
		return "NVIDIA"
	case 0x1002, 0x1022:
		return "AMD"
	case 0x8086:
		return "Intel"
	case 0x5143, 0x4D4F4351:
		return "Qualcomm"
	case 0x13B5:
		return "Arm"
	case 0x1414:
		return "Microsoft"
	case 0x15AD:
		return "VMware"
	case 0x80EE:
		return "VirtualBox"
	case 0x1AB8:
		return "Parallels"
	}
	return fmt.Sprintf("0x%04X", id)
}

// ----------------------------------------------------------------------------
// Restart: a new adapter takes effect when WebView2 starts again

// WaitWindowClosed is called by a restarted window: it waits until the
// previous window process and its WebView2 browser process have exited, so
// the new one can reuse the same WebView2 profile with other options.
func WaitWindowClosed(pid uint32) {
	deadline := time.Now().Add(15 * time.Second)
	wait := func(h windows.Handle) {
		left := time.Until(deadline)
		if left <= 0 {
			return
		}
		_, _ = windows.WaitForSingleObject(h, uint32(left/time.Millisecond))
	}
	if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid); err == nil {
		wait(h)
		windows.CloseHandle(h)
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ParentProcessID != pid || !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "msedgewebview2.exe") {
			continue
		}
		if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, e.ProcessID); err == nil {
			wait(h)
			windows.CloseHandle(h)
		}
	}
}

// relaunchWindow starts a new window that waits for this one to close.
func relaunchWindow(page string) {
	args := []string{"--window", "--after", fmt.Sprint(os.Getpid())}
	if page != "" {
		args = append(args, "--page", page)
	}
	pAllowSetForegroundWindow.Call(uintptr(^uint32(0))) // ASFW_ANY: the new window may come to the front
	cmd := exec.Command(appinfo.ExePath(), args...)
	if err := cmd.Start(); err != nil {
		logx.Errorf("gui", "restarting the window: %v", err)
		return
	}
	_ = cmd.Process.Release()
}
