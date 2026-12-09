//go:build windows

// plan2md - offline SQL + execution plan -> Markdown tuning packet.
// Thin Go host: WebView2 window + embedded single-file UI (ui/index.html).
// All parsing logic lives in the page's JavaScript and works fully offline.
package main

import (
	_ "embed"
	"os"
	"runtime"

	"github.com/jchv/go-webview2"
)

//go:embed ui/index.html
var indexHTML string

const (
	appTitle = "plan2md"
	iconID   = 1 // RT_GROUP_ICON id in plan2md.rc
)

func main() {
	// WebView2 and the Win32 message loop must stay on one OS thread.
	runtime.LockOSThread()

	// 1) DPI: must happen before the first window exists.
	enableDPIAwareness()

	// 2) Pick the monitor under the cursor and size the window to fit its work area.
	geo := computeStartupGeometry()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  appTitle,
			Width:  uint(geo.outerW),
			Height: uint(geo.outerH),
			IconId: iconID,
			Center: false, // positioned by placeWindow() on the chosen monitor
		},
	})
	if w == nil {
		fatalBox("plan2md could not start the WebView2 runtime.\n\n" +
			"Install the \"Microsoft Edge WebView2 Runtime\" (Evergreen) and run plan2md again.")
		os.Exit(1)
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	placeWindow(hwnd, geo)   // centre on the chosen monitor
	applyTitleBarTheme(hwnd) // light caption/border (Windows 11); ignored elsewhere
	hookWindow(hwnd)         // WM_DPICHANGED + DPI/work-area aware min size

	_ = w.Bind("nativeSaveFile", func(defaultName, content, fmtKind string) (string, error) {
		return saveFileDialog(hwnd, defaultName, content, fmtKind)
	})

	w.SetHtml(indexHTML)
	w.Run()
}
