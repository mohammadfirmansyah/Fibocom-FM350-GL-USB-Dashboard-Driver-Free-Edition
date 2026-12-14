// Package gui is the desktop front-end: a lightweight tray process that
// lives for the whole Windows session (status icon, menu, notifications)
// and the dashboard window (WebView2), which is a separate process that
// exits completely when closed so the browser engine never idles in memory.
package gui

import (
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassExW         = user32.NewProc("RegisterClassExW")
	pCreateWindowExW          = user32.NewProc("CreateWindowExW")
	pDefWindowProcW           = user32.NewProc("DefWindowProcW")
	pDestroyWindow            = user32.NewProc("DestroyWindow")
	pGetMessageW              = user32.NewProc("GetMessageW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pDispatchMessageW         = user32.NewProc("DispatchMessageW")
	pPostQuitMessage          = user32.NewProc("PostQuitMessage")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pSendMessageW             = user32.NewProc("SendMessageW")
	pCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	pAppendMenuW              = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	pDestroyMenu              = user32.NewProc("DestroyMenu")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	pFindWindowW              = user32.NewProc("FindWindowW")
	pShowWindow               = user32.NewProc("ShowWindow")
	pIsIconic                 = user32.NewProc("IsIconic")
	pSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	pCallWindowProcW          = user32.NewProc("CallWindowProcW")
	pGetWindowPlacement       = user32.NewProc("GetWindowPlacement")
	pSetWindowPlacement       = user32.NewProc("SetWindowPlacement")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pGetDpiForSystem          = user32.NewProc("GetDpiForSystem")
	pSystemParametersInfoW    = user32.NewProc("SystemParametersInfoW")
	pCreateIconIndirect       = user32.NewProc("CreateIconIndirect")
	pDestroyIcon              = user32.NewProc("DestroyIcon")
	pGetDC                    = user32.NewProc("GetDC")
	pReleaseDC                = user32.NewProc("ReleaseDC")
	pAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	pBringWindowToTop         = user32.NewProc("BringWindowToTop")
	pFlashWindow              = user32.NewProc("FlashWindow")
	pSetProcessDpiAwarenessCx = user32.NewProc("SetProcessDpiAwarenessContext")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	pCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap     = gdi32.NewProc("CreateBitmap")
	pDeleteObject     = gdi32.NewProc("DeleteObject")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

// Window messages and constants.
const (
	wmNull          = 0x0000
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmQueryEndSess  = 0x0011
	wmEndSession    = 0x0016
	wmCopyData      = 0x004A
	wmContextMenu   = 0x007B
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmApp           = 0x8000

	wmTrayCallback = wmApp + 1
	wmTrayRefresh  = wmApp + 2
	wmTrayNotify   = wmApp + 3

	ninSelect           = 0x0400
	ninKeySelect        = 0x0401
	ninBalloonUserClick = 0x0405

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4

	nifMessage  = 0x01
	nifIcon     = 0x02
	nifTip      = 0x04
	nifInfo     = 0x10
	nifShowTip  = 0x80
	niifInfo    = 0x01
	niifWarning = 0x02
	niifError   = 0x03
	niifQuiet   = 0x80 // NIIF_RESPECT_QUIET_TIME
	niVersion4  = 4

	mfString    = 0x0000
	mfGrayed    = 0x0001
	mfChecked   = 0x0008
	mfSeparator = 0x0800

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmNoNotify    = 0x0080
	tpmBottomAlign = 0x0020

	swHide    = 0
	swShow    = 5
	swRestore = 9

	smCxSmIcon = 49
	smCySmIcon = 50

	spiGetWorkArea = 0x0030

	gwlpWndProc = -4
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type notifyIconData struct {
	Size            uint32
	Wnd             windows.HWND
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            windows.Handle
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32 // union with uTimeout
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     windows.Handle
}

type windowPlacement struct {
	Length         uint32
	Flags          uint32
	ShowCmd        uint32
	MinPosition    point
	MaxPosition    point
	NormalPosition rect
}

type copyDataStruct struct {
	Data uintptr
	Size uint32
	Ptr  unsafe.Pointer
}

// osPointer converts a pointer handed over by Windows in a message
// parameter (memory owned by the system, not the Go heap).
func osPointer(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func utf16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func moduleHandle() windows.Handle {
	h, _, _ := pGetModuleHandleW.Call(0)
	return windows.Handle(h)
}

func findWindow(class, title string) windows.HWND {
	var c, t *uint16
	if class != "" {
		c = utf16(class)
	}
	if title != "" {
		t = utf16(title)
	}
	h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)))
	return windows.HWND(h)
}

func postMessage(h windows.HWND, m uint32, w, l uintptr) {
	pPostMessageW.Call(uintptr(h), uintptr(m), w, l)
}

// activateWindow restores and focuses a window of another process.
func activateWindow(h windows.HWND) {
	if r, _, _ := pIsIconic.Call(uintptr(h)); r != 0 {
		pShowWindow.Call(uintptr(h), swRestore)
	} else {
		pShowWindow.Call(uintptr(h), swShow)
	}
	pBringWindowToTop.Call(uintptr(h))
	if r, _, _ := pSetForegroundWindow.Call(uintptr(h)); r == 0 {
		pFlashWindow.Call(uintptr(h), 1)
	}
}

// sendCopyData delivers a string to another window (WM_COPYDATA).
func sendCopyData(h windows.HWND, tag uintptr, s string) {
	b := []byte(s)
	if len(b) == 0 {
		b = []byte{0}
	}
	cds := copyDataStruct{Data: tag, Size: uint32(len(b)), Ptr: unsafe.Pointer(&b[0])}
	pSendMessageW.Call(uintptr(h), wmCopyData, 0, uintptr(unsafe.Pointer(&cds)))
}

func systemDPI() int {
	if pGetDpiForSystem.Find() == nil {
		if r, _, _ := pGetDpiForSystem.Call(); r != 0 {
			return int(r)
		}
	}
	return 96
}

func workArea() rect {
	var r rect
	pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	return r
}

func smallIconSize() int {
	r, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	if r == 0 {
		return 16
	}
	return int(r)
}

// setDPIAware makes the process per-monitor DPI aware (v2) when the
// manifest did not already do it (development builds).
func setDPIAware() {
	if pSetProcessDpiAwarenessCx.Find() == nil {
		const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
		pSetProcessDpiAwarenessCx.Call(perMonitorV2)
	}
}

// ----------------------------------------------------------------------------
// Icons

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type iconInfo struct {
	Icon     int32
	XHotspot uint32
	YHotspot uint32
	Mask     windows.Handle
	Color    windows.Handle
}

// hicon converts an image into an icon handle (32-bit with alpha).
func hicon(img *image.NRGBA) (windows.Handle, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bi := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	dc, _, _ := pGetDC.Call(0)
	var bits unsafe.Pointer
	hbm, _, e := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	pReleaseDC.Call(0, dc)
	if hbm == 0 || bits == nil {
		return 0, e
	}
	defer pDeleteObject.Call(hbm)
	px := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < w*h; i++ {
		s := img.Pix[i*4 : i*4+4]
		px[i*4+0], px[i*4+1], px[i*4+2], px[i*4+3] = s[2], s[1], s[0], s[3]
	}
	mask, _, _ := pCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if mask != 0 {
		defer pDeleteObject.Call(mask)
	}
	ii := iconInfo{Icon: 1, Mask: windows.Handle(mask), Color: windows.Handle(hbm)}
	r, _, e := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if r == 0 {
		return 0, e
	}
	return windows.Handle(r), nil
}

func destroyIcon(h windows.Handle) {
	if h != 0 {
		pDestroyIcon.Call(uintptr(h))
	}
}

// ----------------------------------------------------------------------------
// Single instance

// singleInstance creates a named mutex; ok=false when another instance owns it.
func singleInstance(name string) (release func(), ok bool) {
	h, err := windows.CreateMutex(nil, false, utf16(name))
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		if err == windows.ERROR_ALREADY_EXISTS {
			return func() {}, false
		}
		return func() {}, true // cannot tell: allow
	}
	return func() { windows.CloseHandle(h) }, true
}
