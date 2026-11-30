// LiteRay: a small Windows TUN client for sing-box share links with
// per-app bypass, with a Material You (Material 3) interface.
package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"time"

	"gioui.org/app"
	"golang.org/x/sys/windows"

	"literay/internal/core"
	"literay/internal/store"
	"literay/internal/update"
	"literay/internal/winutil"
)

// version is this build's release; bump it with each GitHub release tag.
var version = "1.2.2"

func msgBox(text string) {
	windows.MessageBox(0, u16(text), u16("LiteRay"), 0x40) // MB_ICONINFORMATION
}

func main() {
	// Trade a little CPU for a smaller heap; this is a long-running tray app.
	debug.SetGCPercent(50)

	// After an in-app update the old process is still exiting; wait for it.
	single := winutil.SingleInstance()
	for i := 0; !single && i < 50 && slices.Contains(os.Args[1:], "--updated"); i++ {
		time.Sleep(200 * time.Millisecond)
		single = winutil.SingleInstance()
	}
	// LITERAY_SCREEN is the UI-preview switch; previews may run next to the real app.
	if !single && os.Getenv("LITERAY_SCREEN") == "" {
		pAllowSetForegroundWindow.Call(^uintptr(0)) // ASFW_ANY: let the running copy take focus
		if !winutil.SendShowSignal() {
			msgBox("LiteRay is already running. Look for its icon in the system tray.")
		}
		return
	}
	autostart, logFile := false, false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--autostart":
			autostart = true
		case "--log-file":
			logFile = true
		}
	}
	dir := store.Dir()
	if exe, err := os.Executable(); err == nil {
		update.Cleanup(exe)
	}
	st, err := store.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		msgBox("Can't read config.json:\n" + err.Error())
		return
	}
	a := newApp(st, dir)
	if logFile {
		a.logFile, _ = os.Create(filepath.Join(dir, "literay.log"))
	}
	a.tray = NewTray(a.openWindow, a.trayMenu)
	a.refreshTray()
	core.SetLogger(a.appendLog)
	go a.speedLoop()
	go a.checkUpdate(false)
	go winutil.OnShowSignal(a.openWindow)
	go func() {
		if winutil.WaitQuitSignal() {
			a.exit()
		}
	}()

	cfg := st.Get()
	if cfg.UpdateSubsOnStart && len(cfg.Subs) > 0 {
		a.updateSubs()
	}
	if cfg.AutoConnect && cfg.Active != "" {
		a.connect(cfg.Active)
	}
	if autostart {
		winutil.TrimMemory()
	} else {
		a.openWindow()
	}
	app.Main()
}
