//go:build windows

package main

import (
	"os"
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---- design constants (logical px at 100% scale) ----
const (
	designW   = 1280 // preferred client size
	designH   = 800
	minW      = 760 // smallest client size we allow (UI is height-responsive below this)
	minH      = 460
	fitMargin = 0.92 // never exceed 92% of the monitor work area
)

// ---- Win32 plumbing ----
var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetThreadDpiAwarenessContext  = user32.NewProc("GetThreadDpiAwarenessContext")
	pAreDpiAwarenessContextsEqual  = user32.NewProc("AreDpiAwarenessContextsEqual")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwareness        = shcore.NewProc("SetProcessDpiAwareness")
	pGetDpiForMonitor              = shcore.NewProc("GetDpiForMonitor")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	pAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	pCallWindowProcW               = user32.NewProc("CallWindowProcW")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pDwmSetWindowAttribute         = dwmapi.NewProc("DwmSetWindowAttribute")
	pGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoUninitialize   = ole32.NewProc("CoUninitialize")
)

const (
	wmGetMinMaxInfo = 0x0024
	wmDpiChanged    = 0x02E0

	gwlpWndProc = ^uintptr(3) // -4

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	wsOverlappedWindow = 0x00CF0000

	monitorDefaultToNearest = 2
	monitorDefaultToPrimary = 1
	mdtEffectiveDPI         = 0

	dwmwaBorderColor  = 34
	dwmwaCaptionColor = 35
	dwmwaTextColor    = 36
)

// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == (HANDLE)-4
var dpiCtxPerMonitorV2 = ^uintptr(3)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}
type minMaxInfo struct {
	Reserved     point
	MaxSize      point
	MaxPosition  point
	MinTrackSize point
	MaxTrackSize point
}

// ---------------------------------------------------------------- DPI awareness

// enableDPIAwareness makes the process Per-Monitor V2 aware.
// The embedded manifest already declares it (the normal, preferred way); this call is a
// safety net for builds where the manifest resource is missing. If the manifest has already
// fixed the awareness, we detect it and do nothing (a second call would fail with ACCESS_DENIED).
func enableDPIAwareness() {
	if isPerMonitorV2() {
		return
	}
	if pSetProcessDpiAwarenessContext.Find() == nil { // Windows 10 1703+
		if r, _, _ := pSetProcessDpiAwarenessContext.Call(dpiCtxPerMonitorV2); r != 0 {
			return
		}
	}
	if pSetProcessDpiAwareness.Find() == nil { // Windows 8.1+: per-monitor (v1)
		if hr, _, _ := pSetProcessDpiAwareness.Call(2); hr == 0 {
			return
		}
	}
	if pSetProcessDPIAware.Find() == nil { // Vista+: system DPI
		pSetProcessDPIAware.Call()
	}
}

func isPerMonitorV2() bool {
	if pGetThreadDpiAwarenessContext.Find() != nil || pAreDpiAwarenessContextsEqual.Find() != nil {
		return false
	}
	cur, _, _ := pGetThreadDpiAwarenessContext.Call()
	eq, _, _ := pAreDpiAwarenessContextsEqual.Call(cur, dpiCtxPerMonitorV2)
	return eq != 0
}

// ---------------------------------------------------------------- geometry

type geometry struct {
	outerW, outerH int // window outer size in physical px
	x, y           int // top-left in virtual-screen px
}

func monitorUnderCursor() uintptr {
	var pt point
	if r, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		h, _, _ := pMonitorFromPoint.Call(0, monitorDefaultToPrimary)
		return h
	}
	// POINT is passed by value: pack X (low) and Y (high) into one 64-bit register.
	packed := uintptr(uint64(uint32(pt.Y))<<32 | uint64(uint32(pt.X)))
	h, _, _ := pMonitorFromPoint.Call(packed, monitorDefaultToNearest)
	return h
}

func workArea(hmon uintptr) rect {
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if r, _, _ := pGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return rect{0, 0, 1280, 720}
	}
	return mi.Work
}

func monitorDPI(hmon uintptr) uint32 {
	if pGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if hr, _, _ := pGetDpiForMonitor.Call(hmon, mdtEffectiveDPI,
			uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 && dx != 0 {
			return dx
		}
	}
	return 96
}

func windowDPI(hwnd uintptr) uint32 {
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
			return uint32(d)
		}
	}
	return 96
}

// outerFromClient converts a client size (physical px) to an outer window size at the given DPI.
func outerFromClient(cw, ch int, dpi uint32) (int, int) {
	r := rect{0, 0, int32(cw), int32(ch)}
	if pAdjustWindowRectExForDpi.Find() == nil { // Windows 10 1607+
		pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), wsOverlappedWindow, 0, 0, uintptr(dpi))
	} else {
		pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), wsOverlappedWindow, 0, 0)
	}
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

func scale(v int, dpi uint32) int { return v * int(dpi) / 96 }

// computeStartupGeometry: preferred 1280x800 (logical), scaled by the monitor DPI, then clamped so
// the whole window fits 92% of that monitor's work area (taskbar excluded). Centred on the work area.
func computeStartupGeometry() geometry {
	hmon := monitorUnderCursor()
	wa := workArea(hmon)
	dpi := monitorDPI(hmon)
	waW, waH := int(wa.Right-wa.Left), int(wa.Bottom-wa.Top)

	ow, oh := outerFromClient(scale(designW, dpi), scale(designH, dpi), dpi)
	maxW, maxH := int(float64(waW)*fitMargin), int(float64(waH)*fitMargin)
	if ow > maxW {
		ow = maxW
	}
	if oh > maxH {
		oh = maxH
	}
	return geometry{
		outerW: ow, outerH: oh,
		x: int(wa.Left) + (waW-ow)/2,
		y: int(wa.Top) + (waH-oh)/2,
	}
}

func placeWindow(hwnd uintptr, g geometry) {
	pSetWindowPos.Call(hwnd, 0, uintptr(g.x), uintptr(g.y), uintptr(g.outerW), uintptr(g.outerH),
		swpNoZOrder|swpNoActivate)
}

// ---------------------------------------------------------------- window procedure hook

var origWndProc uintptr

// hookWindow subclasses the webview window to add what the library does not do:
//   - WM_DPICHANGED: move to another monitor / change scaling -> adopt Windows' suggested rect,
//     so the window keeps the same logical size instead of becoming tiny or huge.
//   - WM_GETMINMAXINFO: minimum size scaled by the *current* DPI and never larger than the work area.
func hookWindow(hwnd uintptr) {
	cb := windows.NewCallback(wndProc)
	origWndProc, _, _ = pSetWindowLongPtrW.Call(hwnd, gwlpWndProc, cb)
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmDpiChanged:
		if lp != 0 {
			r := *(**rect)(unsafe.Pointer(&lp))
			pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top),
				uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
		}
		return 0
	case wmGetMinMaxInfo:
		ret, _, _ := pCallWindowProcW.Call(origWndProc, hwnd, msg, wp, lp) // let the library fill defaults
		if lp != 0 {
			mmi := *(**minMaxInfo)(unsafe.Pointer(&lp))
			dpi := windowDPI(hwnd)
			mw, mh := outerFromClient(scale(minW, dpi), scale(minH, dpi), dpi)
			hmon, _, _ := pMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
			wa := workArea(hmon)
			if lim := int(wa.Right - wa.Left); mw > lim {
				mw = lim
			}
			if lim := int(wa.Bottom - wa.Top); mh > lim {
				mh = lim
			}
			mmi.MinTrackSize = point{int32(mw), int32(mh)}
		}
		return ret
	}
	r, _, _ := pCallWindowProcW.Call(origWndProc, hwnd, msg, wp, lp)
	return r
}

// ---------------------------------------------------------------- cosmetics / errors

func colorref(r, g, b uint8) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

// applyTitleBarTheme paints the native caption light to match the approved GenAlpha design
// (Windows 11 build 22000+). On older Windows the call fails silently and the default caption stays.
func applyTitleBarTheme(hwnd uintptr) {
	if pDwmSetWindowAttribute.Find() != nil {
		return
	}
	set := func(attr uintptr, c uint32) {
		pDwmSetWindowAttribute.Call(hwnd, attr, uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c))
	}
	set(dwmwaCaptionColor, colorref(0xFB, 0xF9, 0xFF)) // #FBF9FF
	set(dwmwaBorderColor, colorref(0x16, 0x11, 0x2B))  // #16112B
	set(dwmwaTextColor, colorref(0x16, 0x11, 0x2B))
}

func fatalBox(msg string) {
	t, _ := windows.UTF16PtrFromString(appTitle)
	m, _ := windows.UTF16PtrFromString(msg)
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10) // MB_ICONERROR
}

// ---------------------------------------------------------------- native Save As dialog

const (
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnExplorer        = 0x00080000
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// saveFileDialog opens the native Windows "Save As" dialog and writes content to the chosen path.
// Returns "" (nil error) if the user cancels.
func saveFileDialog(hwnd uintptr, defaultName, content, fmtKind string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := pCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
	if hr == 0 || hr == 1 {
		defer pCoUninitialize.Call()
	}

	var filterStr, defExt string
	if fmtKind == "yaml" {
		filterStr = "YAML (*.yaml;*.yml)\x00*.yaml;*.yml\x00All Files (*.*)\x00*.*\x00\x00"
		defExt = "yaml"
	} else {
		filterStr = "Markdown (*.md)\x00*.md\x00All Files (*.*)\x00*.*\x00\x00"
		defExt = "md"
	}

	filter := utf16.Encode([]rune(filterStr))
	defExtPtr, _ := windows.UTF16PtrFromString(defExt)
	titlePtr, _ := windows.UTF16PtrFromString("Save Tuning Packet")

	buf := make([]uint16, 4096)
	if def := utf16.Encode([]rune(defaultName)); len(def) < len(buf) {
		copy(buf, def)
	}

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   hwnd,
		lpstrFilter: &filter[0],
		nFilterIndex: 1,
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  titlePtr,
		flags:       ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
		lpstrDefExt: defExtPtr,
	}

	r, _, _ := pGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", nil // user canceled
	}

	path := windows.UTF16ToString(buf)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", err
	}
	return path, nil
}