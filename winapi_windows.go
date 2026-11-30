package main

// Raw Win32 pieces the Gio UI needs: tray icon + menu, clipboard, file
// picker, exe icon extraction, accent color, title-bar colors.

import (
	"image"
	"image/color"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	trayicon "literay/internal/icon"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	uxtheme  = windows.NewLazySystemDLL("uxtheme.dll")

	pRegisterClassEx      = user32.NewProc("RegisterClassExW")
	pCreateWindowEx       = user32.NewProc("CreateWindowExW")
	pDefWindowProc        = user32.NewProc("DefWindowProcW")
	pGetMessage           = user32.NewProc("GetMessageW")
	pTranslateMessage     = user32.NewProc("TranslateMessage")
	pDispatchMessage      = user32.NewProc("DispatchMessageW")
	pPostMessage          = user32.NewProc("PostMessageW")
	pCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	pAppendMenu           = user32.NewProc("AppendMenuW")
	pTrackPopupMenu       = user32.NewProc("TrackPopupMenu")
	pDestroyMenu          = user32.NewProc("DestroyMenu")
	pSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	pGetCursorPos         = user32.NewProc("GetCursorPos")
	pRegisterWindowMsg    = user32.NewProc("RegisterWindowMessageW")
	pCreateIconIndirect   = user32.NewProc("CreateIconIndirect")
	pDestroyIcon          = user32.NewProc("DestroyIcon")
	pDrawIconEx           = user32.NewProc("DrawIconEx")
	pOpenClipboard        = user32.NewProc("OpenClipboard")
	pCloseClipboard       = user32.NewProc("CloseClipboard")
	pGetClipboardData     = user32.NewProc("GetClipboardData")
	pSetClipboardData     = user32.NewProc("SetClipboardData")
	pEmptyClipboard       = user32.NewProc("EmptyClipboard")
	pShowWindow           = user32.NewProc("ShowWindow")
	pIsIconic             = user32.NewProc("IsIconic")
	pShellNotifyIcon      = shell32.NewProc("Shell_NotifyIconW")
	pExtractIconEx        = shell32.NewProc("ExtractIconExW")
	pCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection     = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap         = gdi32.NewProc("CreateBitmap")
	pSelectObject         = gdi32.NewProc("SelectObject")
	pDeleteObject         = gdi32.NewProc("DeleteObject")
	pDeleteDC             = gdi32.NewProc("DeleteDC")
	pGetOpenFileName      = comdlg32.NewProc("GetOpenFileNameW")
	pGlobalAlloc          = kernel32.NewProc("GlobalAlloc")
	pGlobalLock           = kernel32.NewProc("GlobalLock")
	pGlobalUnlock         = kernel32.NewProc("GlobalUnlock")
	pDwmSetWindowAttr     = dwmapi.NewProc("DwmSetWindowAttribute")
	ordSetPreferredAppMod uintptr
	ordFlushMenuThemes    uintptr
)

func init() {
	if uxtheme.Load() == nil {
		h := windows.Handle(uxtheme.Handle())
		ordSetPreferredAppMod, _ = windows.GetProcAddressByOrdinal(h, 135)
		ordFlushMenuThemes, _ = windows.GetProcAddressByOrdinal(h, 136)
	}
}

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

var pAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")

// openURL opens a link in the default browser.
func openURL(url string) {
	windows.ShellExecute(0, u16("open"), u16(url), nil, nil, windows.SW_SHOWNORMAL)
}

// ---------- theme bits ----------

// setMenuMode makes Win32 popup menus (the tray menu) follow the theme.
// mode: 1 = follow Windows, 2 = dark, 3 = light.
func setMenuMode(mode uintptr) {
	if ordSetPreferredAppMod != 0 {
		syscall.SyscallN(ordSetPreferredAppMod, mode)
		if ordFlushMenuThemes != 0 {
			syscall.SyscallN(ordFlushMenuThemes)
		}
	}
}

// styleTitleBar colors the native title bar to match the app surface
// (Windows 11; dark-mode flag also works on Windows 10).
func styleTitleBar(hwnd uintptr, dark bool, caption, text color.NRGBA) {
	v := int32(0)
	if dark {
		v = 1
	}
	pDwmSetWindowAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&v)), 4)
	cr := func(c color.NRGBA) uint32 { return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 }
	c, t := cr(caption), cr(text)
	pDwmSetWindowAttr.Call(hwnd, 35, uintptr(unsafe.Pointer(&c)), 4)
	pDwmSetWindowAttr.Call(hwnd, 36, uintptr(unsafe.Pointer(&t)), 4)
}

func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// windowsAccent returns the Windows accent color (Settings > Colors).
func windowsAccent() (color.NRGBA, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err != nil {
		return color.NRGBA{}, false
	}
	defer k.Close()
	if v, _, err := k.GetIntegerValue("AccentColor"); err == nil { // 0xAABBGGRR
		return color.NRGBA{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16), A: 255}, true
	}
	if v, _, err := k.GetIntegerValue("ColorizationColor"); err == nil { // 0xAARRGGBB
		return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, true
	}
	return color.NRGBA{}, false
}


// setWindowIcon gives the window LiteRay's own icon (title bar + taskbar).
func setWindowIcon(hwnd uintptr) {
	small := imageToHICON(trayicon.Draw(16, trayicon.On))
	big := imageToHICON(trayicon.Draw(32, trayicon.On))
	// PostMessage, not SendMessage: this runs inside Gio's event handler while
	// the window thread waits on it, so a blocking send would deadlock.
	pPostMessage.Call(hwnd, 0x80, 0, small) // WM_SETICON, ICON_SMALL
	pPostMessage.Call(hwnd, 0x80, 1, big)   // ICON_BIG
}

func restoreWindow(hwnd uintptr) {
	if r, _, _ := pIsIconic.Call(hwnd); r != 0 {
		pShowWindow.Call(hwnd, 9) // SW_RESTORE
	}
	pSetForegroundWindow.Call(hwnd)
}

// ---------- clipboard ----------

func clipboardText() string {
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(h)
	return windows.UTF16PtrToString((*uint16)(unsafe.Pointer(p)))
}

func setClipboardText(s string) {
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	u, _ := windows.UTF16FromString(s)
	h, _, _ := pGlobalAlloc.Call(0x0002, uintptr(len(u)*2)) // GMEM_MOVEABLE
	if h == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(h)
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
	pGlobalUnlock.Call(h)
	pSetClipboardData.Call(13, h)
}

// ---------- file picker ----------

type openFileName struct {
	structSize      uint32
	owner           uintptr
	instance        uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustomFilter uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defExt          *uint16
	custData        uintptr
	hook            uintptr
	templateName    *uint16
	reserved        uintptr
	reserved2       uint32
	flagsEx         uint32
}

// pickExes shows the Windows "Open" dialog for one or more .exe files.
func pickExes(owner uintptr) []string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	buf := make([]uint16, 32*1024)
	filter, _ := windows.UTF16FromString("Programs (*.exe)\x00*.exe\x00")
	filter = append(filter, 0)
	ofn := openFileName{
		owner: owner, filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)),
		title: u16("Choose apps"),
		// OFN_EXPLORER | OFN_ALLOWMULTISELECT | OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
		flags: 0x00080000 | 0x00000200 | 0x00001000 | 0x00000800 | 0x00000008,
	}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := pGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return nil
	}
	var parts []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			parts = append(parts, windows.UTF16ToString(buf[start:i]))
			start = i + 1
		}
	}
	if len(parts) == 1 {
		return parts
	}
	var out []string
	for _, f := range parts[1:] {
		out = append(out, strings.TrimRight(parts[0], `\`)+`\`+f)
	}
	return out
}

// ---------- icons ----------

type bitmapInfoHeader struct {
	size          uint32
	width, height int32
	planes, bits  uint16
	compression   uint32
	sizeImage     uint32
	xppm, yppm    int32
	clrUsed       uint32
	clrImportant  uint32
}

var (
	exeIconMu    sync.Mutex
	exeIconCache = map[string]image.Image{}
)

// exeIcon returns the 32x32 icon of an executable (cached), or nil.
func exeIcon(path string) image.Image {
	exeIconMu.Lock()
	defer exeIconMu.Unlock()
	if img, ok := exeIconCache[path]; ok {
		return img
	}
	var large uintptr
	pExtractIconEx.Call(uintptr(unsafe.Pointer(u16(path))), 0, uintptr(unsafe.Pointer(&large)), 0, 1)
	var img image.Image
	if large != 0 {
		img = iconToImage(large, 32)
		pDestroyIcon.Call(large)
	}
	exeIconCache[path] = img
	return img
}

func iconToImage(hicon uintptr, size int) image.Image {
	dc, _, _ := pCreateCompatibleDC.Call(0)
	defer pDeleteDC.Call(dc)
	bi := bitmapInfoHeader{width: int32(size), height: -int32(size), planes: 1, bits: 32}
	bi.size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return nil
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(dc, bmp)
	pDrawIconEx.Call(dc, 0, 0, hicon, uintptr(size), uintptr(size), 0, 0, 3) // DI_NORMAL
	pSelectObject.Call(dc, old)
	src := unsafe.Slice((*byte)(bits), size*size*4)
	img := image.NewRGBA(image.Rect(0, 0, size, size)) // DIB is premultiplied BGRA
	hasAlpha := false
	for i := 0; i < size*size; i++ {
		b, g, r, a := src[i*4], src[i*4+1], src[i*4+2], src[i*4+3]
		if a != 0 {
			hasAlpha = true
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = r, g, b, a
	}
	if !hasAlpha { // old icons without alpha: treat as opaque
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

// imageToHICON builds a Windows icon from an RGBA image (for the tray).
func imageToHICON(img *image.RGBA) uintptr {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bi := bitmapInfoHeader{width: int32(w), height: -int32(h), planes: 1, bits: 32}
	bi.size = uint32(unsafe.Sizeof(bi))
	dc, _, _ := pCreateCompatibleDC.Call(0)
	defer pDeleteDC.Call(dc)
	var bits unsafe.Pointer
	color, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	dst := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < w*h; i++ {
		dst[i*4], dst[i*4+1], dst[i*4+2], dst[i*4+3] = img.Pix[i*4+2], img.Pix[i*4+1], img.Pix[i*4], img.Pix[i*4+3]
	}
	mask, _, _ := pCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	ii := iconInfo{fIcon: 1, hbmMask: mask, hbmColor: color}
	hicon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(color)
	pDeleteObject.Call(mask)
	return hicon
}

// ---------- tray ----------

type notifyIconData struct {
	size            uint32
	wnd             uintptr
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            uintptr
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	timeoutVersion  uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guidItem        windows.GUID
	balloonIcon     uintptr
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

const (
	wmTray       = 0x8000 + 1 // WM_APP+1
	wmTrayUpdate = 0x8000 + 2
	wmTrayInfo   = 0x8000 + 3
)

// MenuItem is one entry of the tray menu; Sub makes a submenu.
type MenuItem struct {
	Label    string
	Checked  bool
	Disabled bool
	Sep      bool
	Sub      []MenuItem
	Do       func()
}

// Tray owns the notification-area icon. All Win32 calls happen on its own
// locked thread; other goroutines talk to it through PostMessage.
type Tray struct {
	hwnd    uintptr
	ready   chan struct{}
	onClick func()
	menu    func() []MenuItem

	mu         sync.Mutex
	icon       uintptr
	tip        string
	infoTitle  string
	infoText   string
	taskbarMsg uint32
}

func NewTray(onClick func(), menu func() []MenuItem) *Tray {
	t := &Tray{ready: make(chan struct{}), onClick: onClick, menu: menu}
	go t.loop()
	<-t.ready
	return t
}

func (t *Tray) loop() {
	runtime.LockOSThread()
	cls := u16("LiteRayTray")
	wc := wndClassEx{wndProc: syscall.NewCallback(t.wndProc), className: cls}
	wc.size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	t.hwnd, _, _ = pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	r, _, _ := pRegisterWindowMsg.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	t.taskbarMsg = uint32(r)
	t.add()
	close(t.ready)
	var m msgT
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *Tray) data() notifyIconData {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := notifyIconData{wnd: t.hwnd, id: 1, flags: 0x1 | 0x2 | 0x4, callbackMessage: wmTray, icon: t.icon} // MESSAGE|ICON|TIP
	d.size = uint32(unsafe.Sizeof(d))
	copy(d.tip[:127], windows.StringToUTF16(t.tip))
	return d
}

func (t *Tray) add() {
	d := t.data()
	pShellNotifyIcon.Call(0, uintptr(unsafe.Pointer(&d))) // NIM_ADD
}

func (t *Tray) wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch {
	case msg == wmTray:
		switch lp & 0xffff {
		case 0x0202: // WM_LBUTTONUP
			go t.onClick()
		case 0x0205: // WM_RBUTTONUP
			t.showMenu()
		}
		return 0
	case msg == wmTrayUpdate:
		d := t.data()
		pShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d))) // NIM_MODIFY
		return 0
	case msg == wmTrayInfo:
		d := t.data()
		d.flags = 0x10 // NIF_INFO
		t.mu.Lock()
		copy(d.infoTitle[:63], windows.StringToUTF16(t.infoTitle))
		copy(d.info[:255], windows.StringToUTF16(t.infoText))
		t.mu.Unlock()
		d.infoFlags = 0x2 // NIIF_WARNING
		pShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d)))
		return 0
	case msg == t.taskbarMsg && msg != 0: // Explorer restarted
		t.add()
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func (t *Tray) showMenu() {
	items := t.menu()
	var actions []func()
	var build func(items []MenuItem) uintptr
	build = func(items []MenuItem) uintptr {
		m, _, _ := pCreatePopupMenu.Call()
		for _, it := range items {
			switch {
			case it.Sep:
				pAppendMenu.Call(m, 0x800, 0, 0) // MF_SEPARATOR
			case it.Sub != nil:
				sub := build(it.Sub)
				pAppendMenu.Call(m, 0x10, sub, uintptr(unsafe.Pointer(u16(it.Label)))) // MF_POPUP
			default:
				flags := uintptr(0)
				if it.Checked {
					flags |= 0x8
				}
				if it.Disabled {
					flags |= 0x3 // MF_GRAYED|MF_DISABLED
				}
				actions = append(actions, it.Do)
				pAppendMenu.Call(m, flags, uintptr(len(actions)), uintptr(unsafe.Pointer(u16(strings.ReplaceAll(it.Label, "&", "&&")))))
			}
		}
		return m
	}
	m := build(items)
	defer pDestroyMenu.Call(m)
	var pt struct{ x, y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(t.hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(m, 0x0100|0x0020, uintptr(pt.x), uintptr(pt.y), 0, t.hwnd, 0) // RETURNCMD|BOTTOMALIGN
	if cmd > 0 && int(cmd) <= len(actions) && actions[cmd-1] != nil {
		go actions[cmd-1]()
	}
}

// Set updates icon and tooltip from any goroutine.
func (t *Tray) Set(img *image.RGBA, tip string) {
	h := imageToHICON(img)
	t.mu.Lock()
	old := t.icon
	t.icon, t.tip = h, tip
	t.mu.Unlock()
	pPostMessage.Call(t.hwnd, wmTrayUpdate, 0, 0)
	if old != 0 {
		pDestroyIcon.Call(old)
	}
}

// Notify shows a balloon notification.
func (t *Tray) Notify(title, text string) {
	t.mu.Lock()
	t.infoTitle, t.infoText = title, text
	t.mu.Unlock()
	pPostMessage.Call(t.hwnd, wmTrayInfo, 0, 0)
}

// Remove deletes the tray icon (on exit).
func (t *Tray) Remove() {
	d := t.data()
	pShellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&d))) // NIM_DELETE
}
