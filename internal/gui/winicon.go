package gui

// Window icons: the title bar, Alt+Tab and the taskbar button show the app
// icon drawn for the window's own DPI, so it stays sharp at every display
// scale and is redrawn when the window moves to a monitor with another one.

import (
	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/iconart"
)

var (
	pLoadImageW             = user32.NewProc("LoadImageW")
	pGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	pGetSystemMetricsForDpi = user32.NewProc("GetSystemMetricsForDpi")
	pSetWindowPos           = user32.NewProc("SetWindowPos")
)

const (
	wmSetIcon     = 0x0080
	wmDpiChanged  = 0x02E0
	iconSmallKind = 0 // ICON_SMALL: title bar
	iconBigKind   = 1 // ICON_BIG: Alt+Tab, taskbar
	smCxIcon      = 11
	imageIcon     = 1
	appIconID     = 1 // the RT_GROUP_ICON "#1" in winres/winres.json
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
)

// windowDPI is the DPI of the monitor a window is on.
func windowDPI(h windows.HWND) int {
	if pGetDpiForWindow.Find() == nil {
		if r, _, _ := pGetDpiForWindow.Call(uintptr(h)); r != 0 {
			return int(r)
		}
	}
	return systemDPI()
}

// metricForDPI is GetSystemMetrics for a given DPI (Windows 10 1607+).
func metricForDPI(index, dpi int) int {
	if pGetSystemMetricsForDpi.Find() == nil {
		if r, _, _ := pGetSystemMetricsForDpi.Call(uintptr(index), uintptr(dpi)); r != 0 {
			return int(r)
		}
	}
	r, _, _ := pGetSystemMetrics.Call(uintptr(index))
	return int(r)
}

// appIcon returns the app icon at a size in pixels: the closest image of the
// embedded icon group (scaled by Windows), or the same artwork drawn here
// when the executable carries no icon (a development build).
func appIcon(size int) windows.Handle {
	if size <= 0 {
		size = 16
	}
	if r, _, _ := pLoadImageW.Call(uintptr(moduleHandle()), appIconID, imageIcon, uintptr(size), uintptr(size), 0); r != 0 {
		return windows.Handle(r)
	}
	h, _ := hicon(iconart.AppIcon(size))
	return h
}

// setWindowIcons gives the window the app icon in both sizes for its DPI.
// The icons belong to the window; the previous ones are released.
func (ww *Window) setWindowIcons() {
	dpi := windowDPI(ww.hwnd)
	for _, v := range []struct {
		kind   uintptr
		metric int
		slot   *windows.Handle
	}{
		{iconSmallKind, smCxSmIcon, &ww.iconSmall},
		{iconBigKind, smCxIcon, &ww.iconBig},
	} {
		h := appIcon(metricForDPI(v.metric, dpi))
		if h == 0 {
			continue
		}
		pSendMessageW.Call(uintptr(ww.hwnd), wmSetIcon, v.kind, uintptr(h))
		destroyIcon(*v.slot)
		*v.slot = h
	}
}

// onDPIChanged applies the size Windows suggests for the new monitor (the
// window keeps its physical size) and redraws the icons for its scale.
func (ww *Window) onDPIChanged(lp uintptr) {
	if lp != 0 {
		r := (*rect)(osPointer(lp))
		pSetWindowPos.Call(uintptr(ww.hwnd), 0, uintptr(r.Left), uintptr(r.Top),
			uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
	}
	ww.setWindowIcons()
}
