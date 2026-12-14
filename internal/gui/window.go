package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/api"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/setup"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/web"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

const (
	windowMutex  = `Local\FM350Dashboard.Window`
	windowClass  = "webview" // registered by go-webview2
	copyNavigate = 0x464D3335
)

// Window is the dashboard window process.
type Window struct {
	w        webview2.WebView
	hwnd     windows.HWND
	mode     string // service | setup
	setupSrv *setup.Server
	origProc uintptr
	mu       sync.Mutex
	rt       api.Runtime
	restart  *string // page to reopen after the window closes (graphics change)

	iconSmall, iconBig windows.Handle // title bar / taskbar icons (winicon.go)
}

var win *Window

type initData struct {
	Token   string `json:"token"`
	Mode    string `json:"mode"`
	Native  bool   `json:"native"`
	Version string `json:"version"`
	Page    string `json:"page,omitempty"`
	Origin  string `json:"origin"` // the page this data belongs to
	Seq     int64  `json:"seq"`    // newer registrations win
}

var initSeq atomic.Int64

// initScript returns the script that hands the token and mode to the page.
// WebView2 runs every registered script on each new document, oldest first,
// and registers them asynchronously: a script therefore applies only on its
// own origin and never overrides a newer one. (boot.js reloads once when a
// page loaded before its script was registered.)
func initScript(d initData) string {
	d.Seq = initSeq.Add(1)
	b, _ := json.Marshal(d)
	return "(function(d){if(location.origin!==d.origin)return;var c=window.__FM350;if(c&&c.seq>d.seq)return;window.__FM350=Object.freeze(d);})(" + string(b) + ");"
}

// originOf returns scheme://host[:port] of an http URL.
func originOf(u string) string {
	if i := strings.Index(u, "://"); i >= 0 {
		if j := strings.IndexAny(u[i+3:], "/?#"); j >= 0 {
			return u[:i+3+j]
		}
	}
	return u
}

// RunWindow shows the dashboard (or the setup assistant when the application
// is not installed / an update is available) and returns when it is closed.
func RunWindow(page string, forceSetup bool) int {
	release, ok := singleInstance(windowMutex)
	if !ok {
		if h := findWindow(windowClass, appinfo.ProductName); h != 0 {
			if page != "" {
				sendCopyData(h, copyNavigate, page)
			}
			activateWindow(h)
		}
		return 0
	}
	defer release()
	runtime.LockOSThread()
	setDPIAware()
	_ = os.MkdirAll(appinfo.UserDataDir(), 0o755)
	_ = logx.Init(filepath.Join(appinfo.UserDataDir(), "gui.log"), false)
	defer logx.Close()

	ww := &Window{}
	win = ww
	st := setup.QueryState()
	ww.mode = "service"
	if forceSetup || !st.Installed || st.Upgrade {
		ww.mode = "setup"
	}
	var url, token string
	if ww.mode == "service" {
		rt, err := connectService(st)
		if err != nil {
			logx.Warnf("gui", "service unavailable: %v; opening the repair assistant", err)
			ww.mode = "setup"
		} else {
			ww.rt = rt
			url, token = rt.URL(), rt.Token
			EnsureTray()
		}
	}
	if ww.mode == "setup" {
		ww.setupSrv = setup.NewServer(web.FS(), func(args string) error {
			_, err := winapi.RunElevated(uintptr(ww.hwnd), appinfo.ExePath(), args, false)
			return err
		})
		if err := ww.setupSrv.Start(); err != nil {
			winapi.MessageBox(appinfo.ProductName, i18n.S("Could not start the setup assistant: ", "Tidak dapat memulai asisten pemasangan: ")+err.Error(), 0x10)
			return 1
		}
		defer ww.setupSrv.Close()
		url, token = ww.setupSrv.URL(), ww.setupSrv.Token()
	}
	if page != "" {
		url += "#/" + strings.TrimPrefix(page, "/")
	}

	scale := float64(systemDPI()) / 96
	wa := workArea()
	width := min(int(1320*scale), int(float64(wa.Right-wa.Left)*0.94))
	height := min(int(860*scale), int(float64(wa.Bottom-wa.Top)*0.92))
	applyGPUChoice()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     os.Getenv("FM350_DEBUG") == "1",
		DataPath:  filepath.Join(appinfo.UserDataDir(), "WebView2"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: appinfo.ProductName, Width: uint(width), Height: uint(height), IconId: 1, Center: true,
		},
	})
	if w == nil {
		return ww.noWebView(url, token)
	}
	ww.w = w
	ww.hwnd = windows.HWND(uintptr(w.Window()))
	ww.subclass()
	ww.setWindowIcons()
	ww.restorePlacement()
	w.SetSize(int(860*scale), int(560*scale), webview2.HintMin)
	w.Init(initScript(initData{Token: token, Mode: ww.mode, Native: true, Version: appinfo.Version, Page: page, Origin: originOf(url)}))
	ww.bind()
	// navigate from the message loop: the scripts above are registered
	// asynchronously and should be in place before the first page
	w.Dispatch(func() { w.Navigate(url) })
	logx.Infof("gui", "dashboard opened (%s)", ww.mode)
	w.Run()
	ww.mu.Lock()
	again := ww.restart
	ww.mu.Unlock()
	if again != nil {
		relaunchWindow(*again)
	}
	return 0
}

// connectService makes sure the installed service answers (starting it when
// it is stopped — interactive users are allowed to).
func connectService(st setup.State) (api.Runtime, error) {
	if rt, err := setup.PingService(3 * time.Second); err == nil {
		return rt, nil
	}
	if !st.ServiceRunning {
		if err := setup.StartServiceAsUser(); err != nil {
			return api.Runtime{}, i18n.Errorf("starting the service: %w", "memulai layanan: %w", err)
		}
	}
	deadline := time.Now().Add(25 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		rt, err := setup.PingService(2 * time.Second)
		if err == nil {
			return rt, nil
		}
		last = err
		time.Sleep(500 * time.Millisecond)
	}
	return api.Runtime{}, last
}

// noWebView handles a missing Microsoft Edge WebView2 Runtime.
func (ww *Window) noWebView(url, token string) int {
	logx.Errorf("gui", "WebView2 Runtime is not available")
	if ww.mode == "service" {
		winapi.MessageBox(appinfo.ProductName, i18n.S("Microsoft Edge WebView2 was not found, so the dashboard opens in your browser.\n\nFor the app window, install the \"WebView2 Runtime\" from Microsoft's website.",
			"Komponen Microsoft Edge WebView2 tidak ditemukan, sehingga dasbor dibuka di browser.\n\nUntuk jendela aplikasi, pasang \"WebView2 Runtime\" dari situs Microsoft."), 0x40)
		_ = winapi.OpenURL(url + "#token=" + token)
		return 0
	}
	r := winapi.MessageBox(appinfo.ProductName, i18n.F("Microsoft Edge WebView2 was not found.\n\nInstall %s now? The dashboard will open in your browser when it is done.\n\n(Choose No to download the WebView2 Runtime from Microsoft.)",
		"Komponen Microsoft Edge WebView2 tidak ditemukan.\n\nPasang %s sekarang? Dasbor akan dibuka di browser setelah selesai.\n\n(Pilih No untuk mengunduh WebView2 Runtime dari Microsoft.)", appinfo.ProductName), 0x3|0x20)
	switch r {
	case 6: // yes
		code, err := winapi.RunElevated(0, appinfo.ExePath(), "--install --lang "+i18n.Lang(), true)
		if err != nil || code != 0 {
			msg := i18n.S("Installation failed", "Pemasangan gagal")
			if err != nil {
				msg += ": " + err.Error()
			}
			winapi.MessageBox(appinfo.ProductName, msg+i18n.S("\nSee the logs in ", "\nLihat log di ")+appinfo.LogDir(), 0x10)
			return 1
		}
		if rt, err := setup.PingService(5 * time.Second); err == nil {
			_ = winapi.OpenURL(rt.URL() + "#token=" + rt.Token)
		}
	case 7: // no
		_ = winapi.OpenURL("https://developer.microsoft.com/microsoft-edge/webview2/")
	}
	return 0
}

// ----------------------------------------------------------------------------
// Native bridge exposed to the page

func (ww *Window) bind() {
	w := ww.w
	_ = w.Bind("fm350_openExternal", func(u string) error {
		l := strings.ToLower(u)
		if !strings.HasPrefix(l, "https://") && !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "mailto:") {
			return i18n.Err("this link is not allowed", "tautan tidak diizinkan")
		}
		return winapi.OpenURL(u)
	})
	_ = w.Bind("fm350_openFolder", func(kind string) error {
		dirs := map[string]string{"logs": appinfo.LogDir(), "data": appinfo.DataDir(), "program": appinfo.InstallDir(), "gui": appinfo.UserDataDir()}
		d, ok := dirs[kind]
		if !ok {
			return i18n.Err("unknown folder", "folder tidak dikenal")
		}
		if _, err := os.Stat(d); err != nil {
			return i18n.Errorf("the folder does not exist yet: %s", "folder belum ada: %s", d)
		}
		return winapi.OpenURL(d)
	})
	_ = w.Bind("fm350_info", func() map[string]any {
		return map[string]any{"mode": ww.mode, "exe": appinfo.ExePath(), "installed": appinfo.IsInstalledCopy(),
			"version": appinfo.Version, "trayAutostart": TrayAutostart(), "windows": winapi.WindowsVersion()}
	})
	_ = w.Bind("fm350_switchToService", func() (map[string]any, error) {
		rt, err := setup.PingService(4 * time.Second)
		if err != nil {
			return nil, i18n.Errorf("the service is not responding yet: %w", "layanan belum merespons: %w", err)
		}
		ww.mu.Lock()
		ww.rt, ww.mode = rt, "service"
		ww.mu.Unlock()
		EnsureTray()
		w.Dispatch(func() {
			w.Init(initScript(initData{Token: rt.Token, Mode: "service", Native: true, Version: appinfo.Version, Origin: originOf(rt.URL())}))
			w.Dispatch(func() { w.Navigate(rt.URL() + "#/ai?welcome=1") })
		})
		if ww.setupSrv != nil {
			go func() { time.Sleep(3 * time.Second); ww.setupSrv.Close() }()
		}
		return map[string]any{"url": rt.URL()}, nil
	})
	_ = w.Bind("fm350_reconnect", func() (map[string]any, error) {
		rt, err := setup.PingService(2 * time.Second)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		ww.mu.Lock()
		changed := rt.Port != ww.rt.Port || rt.Token != ww.rt.Token
		ww.rt = rt
		ww.mu.Unlock()
		if changed {
			w.Dispatch(func() {
				w.Init(initScript(initData{Token: rt.Token, Mode: "service", Native: true, Version: appinfo.Version, Origin: originOf(rt.URL())}))
				w.Dispatch(func() { w.Navigate(rt.URL()) })
			})
		}
		return map[string]any{"ok": true, "changed": changed}, nil
	})
	_ = w.Bind("fm350_startService", func() error {
		go func() { _ = setup.StartServiceAsUser() }()
		return nil
	})
	_ = w.Bind("fm350_uninstall", func() error {
		exe := appinfo.InstalledExe()
		if _, err := os.Stat(exe); err != nil {
			exe = appinfo.ExePath()
		}
		if _, err := winapi.RunElevated(uintptr(ww.hwnd), exe, "--uninstall --lang "+i18n.Lang(), false); err != nil {
			return err
		}
		w.Dispatch(func() { w.Destroy() })
		return nil
	})
	_ = w.Bind("fm350_trayAutostart", func(set *bool) (bool, error) {
		if set != nil {
			if err := SetTrayAutostart(*set); err != nil {
				return TrayAutostart(), err
			}
			if *set {
				EnsureTray()
			} else if h := findWindow(appinfo.TrayWindowClass, ""); h != 0 {
				postMessage(h, wmClose, 0, 0)
			}
		}
		return TrayAutostart(), nil
	})
	_ = w.Bind("fm350_close", func() {
		w.Dispatch(func() { w.Destroy() })
	})
	// graphics adapter (see gpu.go)
	_ = w.Bind("fm350_gpu", func() gpuInfo { return currentGPU() })
	_ = w.Bind("fm350_setGPU", func(mode string) (gpuInfo, error) {
		if !validGPUMode(mode) {
			return currentGPU(), i18n.Err("unknown graphics choice", "pilihan grafis tidak dikenal")
		}
		if err := saveGPUMode(mode); err != nil {
			return currentGPU(), err
		}
		return currentGPU(), nil
	})
	// closes the window and opens it again on the given page
	_ = w.Bind("fm350_restart", func(page string) error {
		if len(page) > 200 || strings.ContainsAny(page, " \"'<>\\r\n\t") {
			return i18n.Err("this page cannot be reopened", "halaman ini tidak dapat dibuka ulang")
		}
		ww.mu.Lock()
		ww.restart = &page
		ww.mu.Unlock()
		w.Dispatch(func() { w.Destroy() })
		return nil
	})
}

// ----------------------------------------------------------------------------
// Window procedure hook: placement memory and navigation requests

func windowSubProc(hwnd windows.HWND, m uint32, wp, lp uintptr) uintptr {
	ww := win
	if ww != nil {
		switch m {
		case wmClose:
			ww.savePlacement()
		case wmDpiChanged:
			ww.onDPIChanged(lp)
			return 0
		case wmCopyData:
			cds := (*copyDataStruct)(osPointer(lp))
			if cds != nil && cds.Data == copyNavigate && cds.Size > 0 && cds.Size < 512 && cds.Ptr != nil {
				page := string(unsafe.Slice((*byte)(cds.Ptr), cds.Size))
				b, _ := json.Marshal(page)
				ww.w.Dispatch(func() {
					ww.w.Eval("window.fm350Navigate&&window.fm350Navigate(" + string(b) + ")")
				})
				return 1
			}
		}
		if ww.origProc != 0 {
			r, _, _ := pCallWindowProcW.Call(ww.origProc, uintptr(hwnd), uintptr(m), wp, lp)
			return r
		}
	}
	r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(m), wp, lp)
	return r
}

var subProcCallback = windows.NewCallback(windowSubProc)

func (ww *Window) subclass() {
	gwl := int32(gwlpWndProc)
	r, _, _ := pSetWindowLongPtrW.Call(uintptr(ww.hwnd), uintptr(gwl), subProcCallback)
	ww.origProc = r
}

type savedPlacement struct {
	ShowCmd uint32 `json:"showCmd"`
	Left    int32  `json:"left"`
	Top     int32  `json:"top"`
	Right   int32  `json:"right"`
	Bottom  int32  `json:"bottom"`
	DPI     int    `json:"dpi"`
}

func placementFile() string { return filepath.Join(appinfo.UserDataDir(), "window.json") }

func (ww *Window) savePlacement() {
	wp := windowPlacement{}
	wp.Length = uint32(unsafe.Sizeof(wp))
	if r, _, _ := pGetWindowPlacement.Call(uintptr(ww.hwnd), uintptr(unsafe.Pointer(&wp))); r == 0 {
		return
	}
	sp := savedPlacement{ShowCmd: wp.ShowCmd, Left: wp.NormalPosition.Left, Top: wp.NormalPosition.Top,
		Right: wp.NormalPosition.Right, Bottom: wp.NormalPosition.Bottom, DPI: systemDPI()}
	if b, err := json.Marshal(sp); err == nil {
		_ = os.WriteFile(placementFile(), b, 0o644)
	}
}

func (ww *Window) restorePlacement() {
	b, err := os.ReadFile(placementFile())
	if err != nil {
		return
	}
	var sp savedPlacement
	if json.Unmarshal(b, &sp) != nil || sp.DPI != systemDPI() {
		return
	}
	wa := workArea()
	w, h := sp.Right-sp.Left, sp.Bottom-sp.Top
	if w < 400 || h < 300 || sp.Left < wa.Left-50 || sp.Top < wa.Top-50 || sp.Right > wa.Right+50 || sp.Bottom > wa.Bottom+50 {
		return // monitor layout changed
	}
	wp := windowPlacement{ShowCmd: swShow, NormalPosition: rect{sp.Left, sp.Top, sp.Right, sp.Bottom}}
	if sp.ShowCmd == 3 { // SW_SHOWMAXIMIZED
		wp.ShowCmd = 3
	}
	wp.Length = uint32(unsafe.Sizeof(wp))
	pSetWindowPlacement.Call(uintptr(ww.hwnd), uintptr(unsafe.Pointer(&wp)))
}
