package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"literay/internal/link"
	"literay/internal/store"
	"literay/internal/usage"
	"literay/internal/winutil"
)

type dlgKind int

const (
	dlgNone dlgKind = iota
	dlgRename
	dlgDetails
	dlgDelete
	dlgSubs
	dlgAddSub
	dlgPickApps
	dlgUsage
	dlgResetUsage
	dlgAddSite
)

// UI is one open window. It is thrown away when the window closes.
type UI struct {
	a    *App
	w    *app.Window
	hwnd uintptr
	m    M3

	themeKey string // detects theme changes to restyle the title bar

	tab     int
	tabT    time.Time // when the page last changed, for its enter animation
	railCl  [5]widget.Clickable
	fabCl   widget.Clickable
	scrimCl widget.Clickable

	// servers
	pasteCl, testCl, subsCl, statusCl widget.Clickable
	srvList                           widget.List
	rowCl                             map[string]*widget.Clickable
	actCl                             [9]widget.Clickable
	selID                             string    // selection the chips last animated for
	selT                              time.Time // when it changed

	// apps
	modeCl            [2]widget.Clickable
	addRunCl, browseCl widget.Clickable
	appList           widget.List
	appSw, appDel     []widget.Clickable
	appMatch          []widget.Clickable

	// websites
	addSiteCl widget.Clickable
	siteList  widget.List
	siteDel   []widget.Clickable

	// settings
	setList                        widget.List
	themeCl                        [3]widget.Clickable
	stackCl                        [3]widget.Clickable
	swatchCl                       [8]widget.Clickable
	egyptCl, autoCl, connCl, subCl widget.Clickable
	remoteEd, directEd             widget.Editor
	dnsSaveCl                      widget.Clickable
	updCl                          widget.Clickable

	// log
	logList  widget.List
	clearCl  widget.Clickable

	// dialogs
	dlg              dlgKind
	dlgID            string
	dlgName          string    // server name at open, shown while a dialog fades out after a delete
	dlgT             time.Time // start of the dialog's enter (or exit) animation
	closing          bool      // dialog is playing its exit animation
	focused          bool
	ed1, ed2         widget.Editor
	detailsEd        widget.Editor
	okCl, cancelCl   widget.Clickable
	extraCl          widget.Clickable
	dlgList          widget.List
	subDelCl         []widget.Clickable
	procs            []winutil.Proc
	procChecked      map[string]bool
	procCl           []widget.Clickable
	filterEd         widget.Editor

	imgMu    sync.Mutex
	imgCache map[string]*paint.ImageOp

	snackMu    sync.Mutex
	snackMsg   string
	snackFrom  time.Time
	snackUntil time.Time
}

func newUI(a *App) *UI {
	u := &UI{a: a, rowCl: map[string]*widget.Clickable{}, imgCache: map[string]*paint.ImageOp{}}
	u.w = new(app.Window)
	u.srvList.Axis = layout.Vertical
	u.appList.Axis = layout.Vertical
	u.siteList.Axis = layout.Vertical
	u.setList.Axis = layout.Vertical
	u.logList.Axis = layout.Vertical
	u.logList.ScrollToEnd = true
	u.dlgList.Axis = layout.Vertical
	u.remoteEd.SingleLine, u.remoteEd.Submit = true, true
	u.directEd.SingleLine, u.directEd.Submit = true, true
	u.ed1.SingleLine, u.ed1.Submit = true, true
	u.ed2.SingleLine, u.ed2.Submit = true, true
	u.filterEd.SingleLine = true
	u.detailsEd.ReadOnly = true
	cfg := a.st.Get()
	u.remoteEd.SetText(cfg.RemoteDNS)
	u.directEd.SetText(cfg.DirectDNS)
	u.debugScreen(os.Getenv("LITERAY_SCREEN"))
	return u
}

// debugScreen opens a page or dialog directly (for UI screenshots).
func (u *UI) debugScreen(s string) {
	switch s {
	case "apps":
		u.tab = 1
	case "sites":
		u.tab = 2
	case "settings":
		u.tab = 3
	case "log":
		u.tab = 4
	case "subs":
		u.open(dlgSubs, "")
	case "usage":
		if cfg := u.a.st.Get(); len(cfg.Servers) > 0 {
			u.open(dlgUsage, cfg.Servers[0].ID)
		}
	case "pick":
		u.tab = 1
		u.procs = winutil.RunningApps()
		u.procChecked = map[string]bool{}
		if len(u.procs) > 1 {
			u.procChecked[u.procs[1].Path] = true
		}
		u.open(dlgPickApps, "")
	case "edit":
		if cfg := u.a.st.Get(); len(cfg.Servers) > 0 {
			go u.a.openEditor(cfg.Servers[0].ID) // newUI runs under uiMu
		}
	case "rename":
		cfg := u.a.st.Get()
		if len(cfg.Servers) > 0 {
			u.ed1.SetText(cfg.Servers[0].Name)
			u.open(dlgRename, cfg.Servers[0].ID)
		}
	}
}

func (u *UI) raise() {
	if u.hwnd != 0 {
		restoreWindow(u.hwnd)
	}
}

func (u *UI) snack(msg string) {
	u.snackMu.Lock()
	now := time.Now()
	if u.snackMsg == "" || now.After(u.snackUntil) {
		u.snackFrom = now // only slide in when nothing is showing yet
	}
	u.snackMsg, u.snackUntil = msg, now.Add(4*time.Second)
	u.snackMu.Unlock()
	u.w.Invalidate()
}

// scheme resolves theme + seed into a Material scheme.
func (u *UI) scheme() *Scheme { return u.a.scheme() }

func (a *App) scheme() *Scheme {
	cfg := a.st.Get()
	dark := systemDark()
	switch cfg.Theme {
	case "dark":
		dark = true
	case "light":
		dark = false
	}
	seed := color.NRGBA{0x1f, 0xb3, 0x6b, 255}
	if c, ok := parseHex(cfg.Accent); ok {
		seed = c
	} else if c, ok := windowsAccent(); ok {
		seed = c
	}
	return NewScheme(seed, dark)
}

func parseHex(s string) (color.NRGBA, bool) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, true
}

func hexOf(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func (u *UI) run() {
	u.w.Option(app.Title("LiteRay"), app.Size(940, 640), app.MinSize(640, 460))
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(loadFonts()))
	th := material.NewTheme()
	th.Shaper = sh
	th.Face = uiFace
	u.m = M3{s: u.scheme(), sh: sh, th: th}
	menuMode := func() {
		switch u.a.st.Get().Theme {
		case "dark":
			setMenuMode(2)
		case "light":
			setMenuMode(3)
		default:
			setMenuMode(1)
		}
	}
	menuMode()
	var ops op.Ops
	for {
		switch e := u.w.Event().(type) {
		case app.DestroyEvent:
			return
		case app.Win32ViewEvent:
			u.hwnd = e.HWND
			u.themeKey = ""
			setWindowIcon(u.hwnd)
		case app.ConfigEvent:
			// Focus changes: pick up Windows theme/accent changes.
			u.m.s = u.scheme()
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if key := fmt.Sprint(u.m.s.Dark, u.m.s.Surface); key != u.themeKey && u.hwnd != 0 {
				u.themeKey = key
				styleTitleBar(u.hwnd, u.m.s.Dark, u.m.s.SurfaceContainer, u.m.s.OnSurface)
				menuMode()
			}
			u.frame(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// ---------- frame ----------

func (u *UI) frame(gtx C) {
	m := &u.m
	s := m.s
	paint.Fill(gtx.Ops, s.SurfaceContainer)

	for i := range u.railCl {
		if u.railCl[i].Clicked(gtx) && u.tab != i {
			u.tab, u.tabT = i, gtx.Now
		}
	}
	if u.fabCl.Clicked(gtx) {
		u.a.toggleConnect()
	}

	layout.Flex{}.Layout(gtx,
		layout.Rigid(u.rail),
		layout.Flexed(1, func(gtx C) D {
			return layout.Inset{Top: 8, Right: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
				return layout.Background{}.Layout(gtx, func(gtx C) D {
					rrect(gtx, gtx.Constraints.Min, gtx.Dp(24), s.Surface)
					return D{Size: gtx.Constraints.Min}
				}, func(gtx C) D {
					gtx.Constraints.Min = gtx.Constraints.Max
					return layout.Inset{Top: 20, Left: 24, Right: 24, Bottom: 8}.Layout(gtx, func(gtx C) D {
						// New page fades in and rises a little.
						p := fadeIn(gtx, u.tabT, durMedium+60*time.Millisecond)
						o, t := pushFade(gtx, p, int((1-p)*float32(gtx.Dp(16))))
						defer o.Pop()
						defer t.Pop()
						switch u.tab {
						case 1:
							return u.appsPage(gtx)
						case 2:
							return u.sitesPage(gtx)
						case 3:
							return u.settingsPage(gtx)
						case 4:
							return u.logPage(gtx)
						}
						return u.serversPage(gtx)
					})
				})
			})
		}),
	)

	u.drawDialog(gtx)

	u.snackMu.Lock()
	msg, from, until := u.snackMsg, u.snackFrom, u.snackUntil
	u.snackMu.Unlock()
	if msg != "" && gtx.Now.Before(until) {
		// Slide up + fade in, fade out over the last moments.
		p := fadeIn(gtx, from, durMedium)
		a := p
		if left := until.Sub(gtx.Now); left < durExit {
			a = min(a, float32(left)/float32(durExit))
			gtx.Execute(op.InvalidateCmd{})
		} else {
			gtx.Execute(op.InvalidateCmd{At: until.Add(-durExit)})
		}
		o, t := pushFade(gtx, a, int((1-p)*float32(gtx.Dp(24))))
		m.snackbar(gtx, msg)
		t.Pop()
		o.Pop()
	}
}

// drawDialog draws the scrim and the open dialog with its enter/exit
// animation: it scales up from 92% while fading in, and fades out (no longer
// taking input) after it is closed.
func (u *UI) drawDialog(gtx C) {
	m := &u.m
	shown := u.dlg != dlgNone && !u.closing
	if a := m.animF(gtx, &u.scrimCl, "scrim", boolF(shown), durMedium); a > 0.005 {
		scrim(gtx, &u.scrimCl, m.s, a, shown)
	}
	center := image.Pt(gtx.Constraints.Max.X/2, gtx.Constraints.Max.Y/2)
	for pass := 0; pass < 2; pass++ {
		kind, closing := u.dlg, u.closing
		if kind == dlgNone {
			return
		}
		dg := gtx
		var alpha, scale float32
		if closing {
			p := progress(gtx, u.dlgT, durExit)
			if p >= 1 {
				u.dlg, u.closing = dlgNone, false
				return
			}
			e := easeOut(p)
			alpha, scale = 1-e, 1-0.04*e
			dg = gtx.Disabled()
		} else {
			e := fadeIn(gtx, u.dlgT, durDialog)
			alpha, scale = min(1, e*1.4), lerp(0.92, 1, e)
		}
		if pass > 0 {
			dg = gtx.Disabled() // input was handled by the first pass
		}
		mac := op.Record(gtx.Ops)
		o := paint.PushOpacity(gtx.Ops, alpha)
		t := pushScale(gtx, scale, center)
		u.dialog(dg)
		t.Pop()
		o.Pop()
		call := mac.Stop()
		if u.dlg == kind && u.closing == closing {
			call.Add(gtx.Ops)
			return
		}
		// A button closed or switched the dialog mid-layout: draw the new state
		// instead, so no frame goes without a dialog.
	}
}

func (u *UI) rail(gtx C) D {
	m := &u.m
	st := u.a.state()
	gtx.Constraints.Min.X = gtx.Dp(80)
	gtx.Constraints.Max.X = gtx.Dp(80)
	bg, fg := m.s.PrimaryContainer, m.s.OnPrimaryContainer
	if st.connected {
		bg, fg = m.s.Primary, m.s.OnPrimary
	}
	items := []struct {
		ic    *widget.Icon
		label string
	}{{icServers, "Servers"}, {icApps, "Apps"}, {icSites, "Websites"}, {icSettings, "Settings"}, {icLog, "Log"}}
	children := []layout.FlexChild{
		vgap(20),
		layout.Rigid(func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D { return m.fab(gtx, &u.fabCl, icPower, bg, fg) })
		}),
		vgap(6),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(80)
			label := "Connect"
			if st.busy != "" {
				label = strings.TrimSuffix(st.busy, "…")
			} else if st.connected {
				label = "On"
			}
			return m.textAlign(gtx, label, 12, font.SemiBold, m.s.OnSurfaceVariant, 1, text.Middle)
		}),
		vgap(28),
	}
	for i, it := range items {
		i, it := i, it
		children = append(children, layout.Rigid(func(gtx C) D {
			return m.railItem(gtx, &u.railCl[i], it.ic, it.label, u.tab == i)
		}), vgap(12))
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
}

// pageHeader draws a headline with trailing actions.
func (u *UI) pageHeader(gtx C, title string, actions ...layout.FlexChild) D {
	return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx C) D {
		ch := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return u.m.text(gtx, title, 28, font.Normal, u.m.s.OnSurface, 1) }),
			layout.Flexed(1, layout.Spacer{}.Layout),
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(ch, actions...)...)
	})
}

// ---------- servers ----------

var protoShort = map[string]string{"vless": "VL", "vmess": "VM", "trojan": "TR", "shadowsocks": "SS", "hysteria2": "H2", "tuic": "TU"}

func (u *UI) serversPage(gtx C) D {
	m := &u.m
	a := u.a
	cfg := a.st.Get()
	st := a.state()

	if u.pasteCl.Clicked(gtx) {
		a.pasteLinks()
	}
	if u.testCl.Clicked(gtx) {
		a.testServers(nil)
	}
	if u.subsCl.Clicked(gtx) {
		u.open(dlgSubs, "")
	}
	if u.statusCl.Clicked(gtx) {
		a.toggleConnect()
	}
	// selected server actions
	sel := cfg.Active
	if sel != u.selID {
		u.selID, u.selT = sel, gtx.Now
	}
	acts := []func(){
		func() { a.connect(sel) },
		func() { a.testServers([]string{sel}) },
		func() { a.speedTest(sel) },
		func() { a.openEditor(sel) },
		func() {
			for _, e := range cfg.Servers {
				if e.ID == sel {
					u.ed1.SetText(e.Name)
					n := len([]rune(e.Name))
					u.ed1.SetCaret(n, 0) // select the whole name
				}
			}
			u.open(dlgRename, sel)
		},
		func() { a.copyLink(sel) },
		func() {
			_, body := a.serverDetails(sel)
			u.detailsEd.SetText(body)
			u.open(dlgDetails, sel)
		},
		func() { u.open(dlgUsage, sel) },
		func() { u.open(dlgDelete, sel) },
	}
	for i := range u.actCl {
		if u.actCl[i].Clicked(gtx) && sel != "" {
			acts[i]()
		}
	}

	testLabel := "Test all"
	if st.testing {
		testLabel = "Testing…"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return u.pageHeader(gtx, "Servers",
				layout.Rigid(func(gtx C) D { return m.button(gtx, &u.pasteCl, btnTonal, icPaste, "Paste links") }),
				hgap(8),
				layout.Rigid(func(gtx C) D { return m.button(gtx, &u.testCl, btnOutlined, icSpeed, testLabel) }),
				hgap(4),
				layout.Rigid(func(gtx C) D { return m.iconButton(gtx, &u.subsCl, icRSS, m.s.OnSurfaceVariant) }),
			)
		}),
		layout.Rigid(func(gtx C) D { return u.statusCard(gtx, cfg, st) }),
		vgap(20),
		layout.Flexed(1, func(gtx C) D {
			if len(cfg.Servers) == 0 {
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return icon(gtx, icServers, 48, m.s.OnSurfaceVariant) }),
						vgap(12),
						layout.Rigid(func(gtx C) D { return m.titleMedium(gtx, "No servers yet", m.s.OnSurface) }),
						vgap(4),
						layout.Rigid(func(gtx C) D {
							return m.body(gtx, "Copy a vless:// (or vmess, trojan, ss, hy2, tuic) link, then press Paste links.", m.s.OnSurfaceVariant)
						}),
					)
				})
			}
			return m.list(gtx, &u.srvList, len(cfg.Servers), func(gtx C, i int) D {
				return layout.Inset{Bottom: 6, Right: 10}.Layout(gtx, func(gtx C) D {
					return u.serverRow(gtx, cfg.Servers[i], cfg.Servers[i].ID == sel, st)
				})
			})
		}),
	)
}

func (u *UI) statusCard(gtx C, cfg store.Config, st connState) D {
	m := &u.m
	name := ""
	for _, e := range cfg.Servers {
		if e.ID == cfg.Active {
			name = e.Name
		}
		if st.connected && e.ID == st.activeID {
			name = e.Name
		}
	}
	bg, fg, sub := m.s.SurfaceContainerHigh, m.s.OnSurface, m.s.OnSurfaceVariant
	title, btn, kind := "Not connected", "Connect", btnFilled
	if st.connected {
		bg, fg, sub = m.s.PrimaryContainer, m.s.OnPrimaryContainer, m.s.OnPrimaryContainer
		title, btn, kind = "Connected", "Disconnect", btnOutlined
	}
	if st.busy != "" {
		title = st.busy
	}
	bg = m.animC(gtx, &u.statusCl, "card", bg, durMedium+80*time.Millisecond)
	fg = m.animC(gtx, &u.statusCl, "fg", fg, durMedium+80*time.Millisecond)
	sub = m.animC(gtx, &u.statusCl, "sub", sub, durMedium+80*time.Millisecond)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return card(gtx, bg, 24, 20, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				sz := gtx.Dp(48)
				c := m.s.SurfaceContainerHighest
				ic := m.s.OnSurfaceVariant
				if st.connected {
					c, ic = m.s.Primary, m.s.OnPrimary
				}
				c, ic = m.animC(gtx, &u.statusCl, "lock", c, durMedium), m.animC(gtx, &u.statusCl, "lockfg", ic, durMedium)
				rrect(gtx, image.Pt(sz, sz), sz/2, c)
				off := (sz - gtx.Dp(24)) / 2
				defer op.Offset(image.Pt(off, off)).Push(gtx.Ops).Pop()
				icon(gtx, icLock, 24, ic)
				return D{Size: image.Pt(sz, sz)}
			}),
			hgap(16),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return m.titleLarge(gtx, title, fg) }),
					vgap(2),
					layout.Rigid(func(gtx C) D {
						if name == "" {
							return m.body1(gtx, "Pick a server below", sub)
						}
						return m.body1(gtx, name, sub)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				if !st.connected {
					return D{}
				}
				return layout.Inset{Right: 20}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return u.speedLine(gtx, icDown, size(st.down)+"/s", fg) }),
						layout.Rigid(func(gtx C) D { return u.speedLine(gtx, icUp, size(st.up)+"/s", fg) }),
						layout.Rigid(func(gtx C) D {
							ue, _ := u.a.usage.Get(st.activeID)
							today := ue.Day(time.Now()).Total()
							return m.text(gtx, "Today "+size(today)+" · Session "+size(st.sessDown+st.sessUp), 12, font.Normal, sub, 1)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.statusCl, kind, icPower, btn) }),
		)
	})
}

func (u *UI) speedLine(gtx C, ic *widget.Icon, s string, c color.NRGBA) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return icon(gtx, ic, 16, c) }),
		hgap(4),
		layout.Rigid(func(gtx C) D { return u.m.text(gtx, s, 14, font.SemiBold, c, 1) }),
	)
}

func (u *UI) serverRow(gtx C, e store.ServerEntry, selected bool, st connState) D {
	m := &u.m
	cl := u.rowCl[e.ID]
	if cl == nil {
		cl = new(widget.Clickable)
		u.rowCl[e.ID] = cl
	}
	for {
		click, ok := cl.Update(gtx)
		if !ok {
			break
		}
		u.a.selectServer(e.ID)
		if click.NumClicks >= 2 {
			u.a.connect(e.ID)
		}
	}
	srv, perr := link.Parse(e.Link)
	active := st.connected && st.activeID == e.ID
	bg := m.s.SurfaceContainerLow
	if selected {
		bg = m.s.SecondaryContainer
	}
	bg = m.animC(gtx, cl, "bg", bg, durMedium)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Background{}.Layout(gtx, func(gtx C) D {
		rrect(gtx, gtx.Constraints.Min, gtx.Dp(16), bg)
		return D{Size: gtx.Constraints.Min}
	}, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return cl.Layout(gtx, func(gtx C) D {
					return layout.Background{}.Layout(gtx, func(gtx C) D {
						if a := m.animF(gtx, cl, "hover", boolF(cl.Hovered() && !selected), durFast); a > 0.01 {
							rrect(gtx, gtx.Constraints.Min, gtx.Dp(16), withAlpha(m.s.OnSurface, 0.05*a))
						}
						return D{Size: gtx.Constraints.Min}
					}, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Left: 16, Right: 16, Top: 12, Bottom: 12}.Layout(gtx, func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									sz := gtx.Dp(40)
									c, fg := m.s.TertiaryContainer, m.s.OnTertiaryContainer
									if active {
										c, fg = m.s.Primary, m.s.OnPrimary
									}
									rrect(gtx, image.Pt(sz, sz), sz/2, c)
									gtx.Constraints = layout.Exact(image.Pt(sz, sz))
									if active {
										off := (sz - gtx.Dp(22)) / 2
										defer op.Offset(image.Pt(off, off)).Push(gtx.Ops).Pop()
										icon(gtx, icCheck, 22, fg)
										return D{Size: image.Pt(sz, sz)}
									}
									short := "?"
									if perr == nil {
										short = protoShort[srv.Type]
									}
									return layout.Center.Layout(gtx, func(gtx C) D { return m.text(gtx, short, 14, font.SemiBold, fg, 1) })
								}),
								hgap(16),
								layout.Flexed(1, func(gtx C) D {
									sub := ""
									if perr != nil {
										sub = "Invalid link: " + perr.Error()
									} else {
										sub = srv.Type + " · " + srv.Address()
									}
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return m.bodyLarge(gtx, e.Name, m.s.OnSurface) }),
										layout.Rigid(func(gtx C) D { return m.body1(gtx, sub, m.s.OnSurfaceVariant) }),
									)
								}),
								layout.Rigid(func(gtx C) D {
									ue, _ := u.a.usage.Get(e.ID)
									if ue.Total() == 0 {
										return D{}
									}
									return layout.Inset{Right: 8}.Layout(gtx, func(gtx C) D {
										return m.badge(gtx, size(ue.Total()), m.s.SurfaceContainerHighest, m.s.OnSurfaceVariant)
									})
								}),
								layout.Rigid(func(gtx C) D {
									sp := u.a.speedOf(e.ID)
									if sp == "" {
										return D{}
									}
									bg, fg := m.s.SurfaceContainerHighest, m.s.OnSurfaceVariant
									if strings.HasSuffix(sp, "Mbps") {
										bg, fg = withAlpha(m.s.Good, 0.16), m.s.Good
									} else if sp != "…" {
										bg, fg = m.s.ErrorContainer, m.s.OnErrorContainer
									}
									return layout.Inset{Right: 8}.Layout(gtx, func(gtx C) D { return m.badge(gtx, sp, bg, fg) })
								}),
								layout.Rigid(func(gtx C) D {
									lat := u.a.latencyOf(e.ID)
									if lat == "" {
										return D{}
									}
									bg, fg := withAlpha(m.s.Good, 0.16), m.s.Good
									if !strings.HasSuffix(lat, "ms") {
										bg, fg = m.s.SurfaceContainerHighest, m.s.OnSurfaceVariant
										if lat != "…" {
											bg, fg = m.s.ErrorContainer, m.s.OnErrorContainer
										}
									} else if ms, _ := strconv.Atoi(strings.TrimSuffix(lat, " ms")); ms > 800 {
										bg, fg = m.s.TertiaryContainer, m.s.OnTertiaryContainer
									}
									return m.badge(gtx, lat, bg, fg)
								}),
							)
						})
					})
				})
			}),
			layout.Rigid(func(gtx C) D {
				if !selected {
					return D{}
				}
				labels := []string{"Connect", "Test", "Speed", "Edit", "Rename", "Copy link", "Details", "Usage", "Delete"}
				ics := []*widget.Icon{icPower, icSpeed, icDown, icEdit, icTitle, icCopy, icInfo, icUsage, icDelete}
				if active {
					labels[0] = "Reconnect"
				}
				ws := make([]layout.Widget, len(labels))
				for i := range labels {
					i := i
					ws[i] = func(gtx C) D { return m.chip(gtx, &u.actCl[i], ics[i], labels[i]) }
				}
				// Action chips fade in and drop into place when a row is picked.
				p := fadeIn(gtx, u.selT, durMedium)
				o, t := pushFade(gtx, p, -int((1-p)*float32(gtx.Dp(6))))
				defer o.Pop()
				defer t.Pop()
				return layout.Inset{Left: 72, Bottom: 14, Right: 16}.Layout(gtx, func(gtx C) D {
					return wrap(gtx, 8, 8, ws...)
				})
			}),
		)
	})
}

// ---------- apps ----------

func (u *UI) appsPage(gtx C) D {
	m := &u.m
	a := u.a
	cfg := a.st.Get()
	if u.addRunCl.Clicked(gtx) {
		u.procs = winutil.RunningApps()
		u.procChecked = map[string]bool{}
		u.filterEd.SetText("")
		u.open(dlgPickApps, "")
	}
	if u.browseCl.Clicked(gtx) {
		go a.browseApps(u.hwnd)
	}
	if len(u.appSw) < len(cfg.Apps) {
		u.appSw = make([]widget.Clickable, len(cfg.Apps)+8)
		u.appDel = make([]widget.Clickable, len(cfg.Apps)+8)
		u.appMatch = make([]widget.Clickable, len(cfg.Apps)+8)
	}
	for i := range cfg.Apps {
		if u.appDel[i].Clicked(gtx) {
			a.removeApp(i)
			return D{}
		}
	}
	modeIdx := 0
	if cfg.Mode == store.ModeProxyOnly {
		modeIdx = 1
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return u.pageHeader(gtx, "Apps",
				layout.Rigid(func(gtx C) D { return m.button(gtx, &u.addRunCl, btnTonal, icAdd, "Add running app") }),
				hgap(8),
				layout.Rigid(func(gtx C) D { return m.button(gtx, &u.browseCl, btnOutlined, icFolder, "Browse .exe") }),
			)
		}),
		layout.Rigid(func(gtx C) D {
			d, clicked := m.segmented(gtx, u.modeCl[:], []string{"Bypass selected apps", "Only selected apps use proxy"}, modeIdx)
			if clicked == 0 {
				a.setMode(store.ModeBypass)
			} else if clicked == 1 {
				a.setMode(store.ModeProxyOnly)
			}
			return d
		}),
		vgap(8),
		layout.Rigid(func(gtx C) D {
			msg := "These apps connect directly; everything else goes through the proxy."
			if modeIdx == 1 {
				msg = "Only these apps go through the proxy; everything else connects directly."
			}
			return m.body(gtx, msg+" LAN addresses always go direct. Changes apply right away.", m.s.OnSurfaceVariant)
		}),
		vgap(16),
		layout.Flexed(1, func(gtx C) D {
			if len(cfg.Apps) == 0 {
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return icon(gtx, icApps, 48, m.s.OnSurfaceVariant) }),
						vgap(12),
						layout.Rigid(func(gtx C) D { return m.titleMedium(gtx, "No apps selected", m.s.OnSurface) }),
						vgap(4),
						layout.Rigid(func(gtx C) D { return m.body(gtx, "Add a running app or browse for an .exe.", m.s.OnSurfaceVariant) }),
					)
				})
			}
			return m.list(gtx, &u.appList, len(cfg.Apps), func(gtx C, i int) D {
				ap := cfg.Apps[i]
				return layout.Inset{Bottom: 6, Right: 10}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return card(gtx, m.s.SurfaceContainerLow, 16, 12, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							hgap(4),
							layout.Rigid(func(gtx C) D { return u.exeImage(gtx, ap.Path, 32) }),
							hgap(16),
							layout.Flexed(1, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return m.bodyLarge(gtx, ap.Exe, m.s.OnSurface) }),
									layout.Rigid(func(gtx C) D { return m.body1(gtx, dirOf(ap.Path), m.s.OnSurfaceVariant) }),
								)
							}),
							layout.Rigid(func(gtx C) D {
								if u.appMatch[i].Clicked(gtx) {
									a.toggleMatch(i)
								}
								return m.tooltip(gtx, &u.appMatch[i], matchTip(ap), func(gtx C) D {
									pointer.CursorPointer.Add(gtx.Ops)
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return m.body1(gtx, "Match full path", m.s.OnSurfaceVariant) }),
										hgap(4),
										layout.Rigid(func(gtx C) D { return icon(gtx, icInfo, 16, m.s.OnSurfaceVariant) }),
									)
								})
							}),
							hgap(12),
							layout.Rigid(func(gtx C) D {
								d, toggled := m.switchCtl(gtx, &u.appSw[i], ap.MatchPath)
								if toggled {
									a.toggleMatch(i)
								}
								return d
							}),
							hgap(8),
							layout.Rigid(func(gtx C) D { return m.iconButton(gtx, &u.appDel[i], icDelete, m.s.OnSurfaceVariant) }),
						)
					})
				})
			})
		}),
	)
}

// matchTip explains the "Match full path" switch for one app.
func matchTip(ap store.App) string {
	return "Off: matches every program named " + ap.Exe + ", in any folder.\n\n" +
		"On: matches only " + ap.Path + ". A program with the same name somewhere else is treated like any other app.\n\n" +
		"Turn it on when a common name (like python.exe) would catch programs you didn't mean."
}

func dirOf(p string) string {
	if i := strings.LastIndex(p, `\`); i > 0 {
		return p[:i]
	}
	return p
}

func (u *UI) exeImage(gtx C, path string, sz unit.Dp) D {
	u.imgMu.Lock()
	im, ok := u.imgCache[path]
	if !ok {
		if src := exeIcon(path); src != nil {
			op := paint.NewImageOp(src)
			im = &op
		}
		u.imgCache[path] = im
	}
	u.imgMu.Unlock()
	if im == nil {
		return icon(gtx, icApps, sz, u.m.s.OnSurfaceVariant)
	}
	return img(gtx, *im, sz)
}

// ---------- websites ----------

func (u *UI) sitesPage(gtx C) D {
	m := &u.m
	a := u.a
	sites := a.st.Get().BypassSites
	if u.addSiteCl.Clicked(gtx) {
		u.ed1.SetText("")
		u.open(dlgAddSite, "")
	}
	if len(u.siteDel) < len(sites) {
		u.siteDel = make([]widget.Clickable, len(sites)+8)
	}
	for i := range sites {
		if u.siteDel[i].Clicked(gtx) {
			a.removeSite(i)
			return D{}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return u.pageHeader(gtx, "Websites",
				layout.Rigid(func(gtx C) D { return m.button(gtx, &u.addSiteCl, btnTonal, icAdd, "Add website") }),
			)
		}),
		layout.Rigid(func(gtx C) D {
			return m.body(gtx, "These websites and their subdomains always connect directly, skipping the proxy, whatever the app. Changes apply right away.", m.s.OnSurfaceVariant)
		}),
		vgap(16),
		layout.Flexed(1, func(gtx C) D {
			if len(sites) == 0 {
				return layout.Center.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return icon(gtx, icSites, 48, m.s.OnSurfaceVariant) }),
						vgap(12),
						layout.Rigid(func(gtx C) D { return m.titleMedium(gtx, "No websites added", m.s.OnSurface) }),
						vgap(4),
						layout.Rigid(func(gtx C) D { return m.body(gtx, "Add a website like example.com to skip the proxy for it.", m.s.OnSurfaceVariant) }),
					)
				})
			}
			return m.list(gtx, &u.siteList, len(sites), func(gtx C, i int) D {
				site := sites[i]
				return layout.Inset{Bottom: 6, Right: 10}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return card(gtx, m.s.SurfaceContainerLow, 16, 12, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							hgap(4),
							layout.Rigid(func(gtx C) D { return u.siteImage(gtx, site, 32) }),
							hgap(16),
							layout.Flexed(1, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return m.bodyLarge(gtx, site, m.s.OnSurface) }),
									layout.Rigid(func(gtx C) D { return m.body1(gtx, "Subdomains included", m.s.OnSurfaceVariant) }),
								)
							}),
							hgap(8),
							layout.Rigid(func(gtx C) D { return m.iconButton(gtx, &u.siteDel[i], icDelete, m.s.OnSurfaceVariant) }),
						)
					})
				})
			})
		}),
	)
}

// siteImage draws a website's own icon, or a globe while it loads or if it has none.
func (u *UI) siteImage(gtx C, domain string, sz unit.Dp) D {
	key := "site:" + domain
	u.imgMu.Lock()
	im, ok := u.imgCache[key]
	u.imgMu.Unlock()
	if !ok {
		if src := u.a.siteIcon(domain, u.w.Invalidate); src != nil {
			op := paint.NewImageOp(src)
			im = &op
			u.imgMu.Lock()
			u.imgCache[key] = im
			u.imgMu.Unlock()
		}
	}
	if im == nil {
		return icon(gtx, icSites, sz, u.m.s.OnSurfaceVariant)
	}
	return img(gtx, *im, sz)
}

// ---------- settings ----------

func (u *UI) settingsPage(gtx C) D {
	m := &u.m
	a := u.a
	cfg := a.st.Get()

	for {
		e, ok := u.remoteEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			a.setDNS(u.remoteEd.Text(), u.directEd.Text())
		}
	}
	for {
		e, ok := u.directEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			a.setDNS(u.remoteEd.Text(), u.directEd.Text())
		}
	}
	if u.dnsSaveCl.Clicked(gtx) {
		a.setDNS(u.remoteEd.Text(), u.directEd.Text())
	}
	rel, checking, updState, updDone, updTotal := a.updateInfo()
	newTag := rel.Tag
	if u.updCl.Clicked(gtx) {
		switch {
		case updState == "ready":
			go a.restartUpdate()
		case updState == "downloading":
		case rel.URL != "":
			go a.downloadUpdate()
		case rel.Page != "": // release without an exe asset
			openURL(rel.Page)
		case !checking:
			go a.checkUpdate(true)
		}
	}

	section := func(title string) layout.Widget {
		return func(gtx C) D {
			return layout.Inset{Top: 8, Bottom: 8, Left: 4}.Layout(gtx, func(gtx C) D {
				return m.text(gtx, title, 14, font.SemiBold, m.s.Primary, 1)
			})
		}
	}
	row := func(title, sub string, trailing layout.Widget) layout.Widget {
		return func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: 10, Bottom: 10, Left: 16, Right: 16}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return m.bodyLarge(gtx, title, m.s.OnSurface) }),
							layout.Rigid(func(gtx C) D {
								if sub == "" {
									return D{}
								}
								return m.body(gtx, sub, m.s.OnSurfaceVariant)
							}),
						)
					}),
					hgap(16),
					layout.Rigid(trailing),
				)
			})
		}
	}
	group := func(rows ...layout.Widget) layout.Widget {
		return func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return card(gtx, m.s.SurfaceContainerLow, 16, 4, func(gtx C) D {
				var ch []layout.FlexChild
				for _, r := range rows {
					ch = append(ch, layout.Rigid(r))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
			})
		}
	}
	switchRow := func(cl *widget.Clickable, title, sub string, on bool, set func(bool)) layout.Widget {
		return row(title, sub, func(gtx C) D {
			d, t := m.switchCtl(gtx, cl, on)
			if t {
				set(!on)
			}
			return d
		})
	}

	themes := []string{"system", "light", "dark"}
	themeIdx := 0
	for i, t := range themes {
		if t == cfg.Theme {
			themeIdx = i
		}
	}
	stacks := []string{"mixed", "system", "gvisor"}
	stackIdx := 0
	for i, s := range stacks {
		if s == cfg.Stack {
			stackIdx = i
		}
	}

	items := []layout.Widget{
		func(gtx C) D { return u.pageHeader(gtx, "Settings") },
		section("Appearance"),
		group(
			row("Theme", "", func(gtx C) D {
				d, c := m.segmented(gtx, u.themeCl[:], []string{"System", "Light", "Dark"}, themeIdx)
				if c >= 0 {
					a.setOption(func(cf *store.Config) { cf.Theme = themes[c] }, false)
					u.m.s = u.scheme()
				}
				return d
			}),
			row("Color", "Material You palette from one seed color", func(gtx C) D { return u.swatches(gtx, cfg) }),
		),
		section("Connection"),
		group(
			row("TUN stack", "Try system or gvisor if something misbehaves", func(gtx C) D {
				d, c := m.segmented(gtx, u.stackCl[:], stacks, stackIdx)
				if c >= 0 && stacks[c] != cfg.Stack {
					a.setOption(func(cf *store.Config) { cf.Stack = stacks[c] }, true)
				}
				return d
			}),
			func(gtx C) D {
				return layout.Inset{Left: 16, Right: 16, Top: 8, Bottom: 12}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.End}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return m.textField(gtx, &u.remoteEd, "Remote DNS (through proxy)", "https://1.1.1.1/dns-query") }),
						hgap(12),
						layout.Flexed(0.6, func(gtx C) D { return m.textField(gtx, &u.directEd, "Direct DNS (IP)", "8.8.8.8") }),
						hgap(12),
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx C) D { return m.button(gtx, &u.dnsSaveCl, btnTonal, nil, "Save") })
						}),
					)
				})
			},
			switchRow(&u.egyptCl, "Egypt sites go direct", "geoip EG and .eg domains skip the proxy", cfg.EgyptDirect, func(on bool) {
				a.setOption(func(c *store.Config) { c.EgyptDirect = on }, true)
			}),
		),
		section("Startup"),
		group(
			switchRow(&u.autoCl, "Start with Windows", "Runs at sign-in without a UAC prompt", cfg.Autostart, func(on bool) { go a.setAutostart(on) }),
			switchRow(&u.connCl, "Auto-connect", "Connect to the last server when LiteRay starts", cfg.AutoConnect, func(on bool) {
				a.setOption(func(c *store.Config) { c.AutoConnect = on }, false)
			}),
			switchRow(&u.subCl, "Update subscriptions on start", "", cfg.UpdateSubsOnStart, func(on bool) {
				a.setOption(func(c *store.Config) { c.UpdateSubsOnStart = on }, false)
			}),
		),
		section("About"),
		group(
			row("LiteRay "+version, updateSub(newTag, checking, updState, updDone, updTotal), func(gtx C) D {
				label := "Check for updates"
				switch {
				case updState == "ready":
					label = "Restart to update"
				case updState == "downloading" && updTotal > 0:
					label = fmt.Sprintf("Downloading %d%%", updDone*100/updTotal)
				case updState == "downloading":
					label = "Downloading…"
				case newTag != "":
					label = "Download " + newTag
				}
				return m.button(gtx, &u.updCl, btnTonal, nil, label)
			}),
		),
		func(gtx C) D {
			return layout.Inset{Top: 16, Bottom: 8, Left: 4}.Layout(gtx, func(gtx C) D {
				return m.text(gtx, "LiteRay · sing-box 1.14.4", 12, font.Normal, m.s.OnSurfaceVariant, 1)
			})
		},
	}
	return m.list(gtx, &u.setList, len(items), func(gtx C, i int) D {
		return layout.Inset{Right: 10}.Layout(gtx, items[i])
	})
}

func (u *UI) swatches(gtx C, cfg store.Config) D {
	m := &u.m
	seeds := append([]color.NRGBA{{}}, seedPresets...) // index 0 = Windows accent
	if acc, ok := windowsAccent(); ok {
		seeds[0] = acc
	} else {
		seeds[0] = color.NRGBA{0x1f, 0xb3, 0x6b, 255}
	}
	for i := range seeds {
		if u.swatchCl[i].Clicked(gtx) {
			v := ""
			if i > 0 {
				v = hexOf(seeds[i])
			}
			u.a.setOption(func(c *store.Config) { c.Accent = v }, false)
			u.m.s = u.scheme()
		}
	}
	var ch []layout.FlexChild
	for i, c := range seeds {
		i, c := i, c
		selected := (i == 0 && cfg.Accent == "") || (i > 0 && strings.EqualFold(cfg.Accent, hexOf(c)))
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return u.swatchCl[i].Layout(gtx, func(gtx C) D {
				sz := gtx.Dp(36)
				// show what the palette will look like: primary-container ring
				sc := NewScheme(c, m.s.Dark)
				// Selected: outer ring, a gap, then the swatch shrunk to fit inside.
				out := 0
				if selected {
					strokeRRect(gtx, image.Pt(sz, sz), sz/2, sz/2, sz/2, sz/2, float32(gtx.Dp(2)), m.s.OnSurface)
					out = gtx.Dp(4)
				}
				disc := sz - 2*out
				st0 := op.Offset(image.Pt(out, out)).Push(gtx.Ops)
				rrect(gtx, image.Pt(disc, disc), disc/2, sc.PrimaryContainer)
				in := disc * 2 / 9
				st := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
				rrect(gtx, image.Pt(disc-2*in, disc-2*in), (disc-2*in)/2, sc.Primary)
				st.Pop()
				st0.Pop()
				if i == 0 {
					off := (sz - gtx.Dp(16)) / 2
					st := op.Offset(image.Pt(off, off)).Push(gtx.Ops)
					icon(gtx, icAuto, 16, sc.OnPrimary)
					st.Pop()
				}
				return D{Size: image.Pt(sz, sz)}
			})
		}), hgap(8))
	}
	return layout.Flex{}.Layout(gtx, ch...)
}

// ---------- log ----------

func (u *UI) logPage(gtx C) D {
	m := &u.m
	if u.clearCl.Clicked(gtx) {
		u.a.clearLog()
	}
	lines := u.a.logs()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return u.pageHeader(gtx, "Log", layout.Rigid(func(gtx C) D { return m.button(gtx, &u.clearCl, btnText, nil, "Clear") }))
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return card(gtx, m.s.SurfaceContainerLow, 16, 16, func(gtx C) D {
				if len(lines) == 0 {
					return m.body(gtx, "Warnings and errors from the core show up here.", m.s.OnSurfaceVariant)
				}
				return m.list(gtx, &u.logList, len(lines), func(gtx C, i int) D {
					c := m.s.OnSurface
					if strings.Contains(lines[i], "ERROR") {
						c = m.s.Error
					}
					mac := op.Record(gtx.Ops)
					paint.ColorOp{Color: c}.Add(gtx.Ops)
					mat := mac.Stop()
					return layout.Inset{Bottom: 2}.Layout(gtx, func(gtx C) D {
						return widget.Label{}.Layout(gtx, m.sh, font.Font{Typeface: "Consolas"}, 13, lines[i], mat)
					})
				})
			})
		}),
	)
}

func updateSub(newTag string, checking bool, state string, done, total int64) string {
	const mb = 1 << 20
	switch {
	case state == "ready":
		return newTag + " is installed. Restart LiteRay to run it"
	case state == "downloading" && total > 0:
		return fmt.Sprintf("Downloading %s… %.1f of %.1f MB, %.1f MB left", newTag, float64(done)/mb, float64(total)/mb, float64(total-done)/mb)
	case state == "downloading":
		return fmt.Sprintf("Downloading %s… %.1f MB", newTag, float64(done)/mb)
	case checking:
		return "Checking GitHub…"
	case newTag != "":
		return newTag + " is available on GitHub"
	}
	return "Checks GitHub for new releases at startup"
}

// ---------- dialogs ----------

func (u *UI) open(k dlgKind, id string) {
	if u.dlg == dlgNone || u.closing {
		u.dlgT = time.Now() // switching between dialogs keeps the scrim and skips the pop
	}
	u.dlg, u.dlgID, u.focused, u.closing = k, id, false, false
	u.dlgName, _ = u.a.serverDetails(id)
	u.dlgList = widget.List{List: layout.List{Axis: layout.Vertical}}
	if k == dlgAddSub {
		u.ed1.SetText("")
		u.ed2.SetText("")
	}
}

// close starts the dialog's exit animation; drawDialog removes it after.
func (u *UI) close() {
	if u.dlg != dlgNone && !u.closing {
		u.closing, u.dlgT = true, time.Now()
	}
}

// serverName is the dialog's server name, falling back to the one captured
// at open (the server may be gone while a delete dialog fades out).
func (u *UI) serverName() string {
	if n, _ := u.a.serverDetails(u.dlgID); n != "" {
		return n
	}
	return u.dlgName
}

// focusOnce focuses an editor the first frame a dialog is shown.
func (u *UI) focusOnce(gtx C, ed *widget.Editor) {
	if !u.focused && gtx.Source.Enabled() {
		u.focused = true
		gtx.Execute(key.FocusCmd{Tag: ed})
	}
}

func submitted(gtx C, ed *widget.Editor) bool {
	got := false
	for {
		e, ok := ed.Update(gtx)
		if !ok {
			return got
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			got = true
		}
	}
}

func (u *UI) dialog(gtx C) {
	m := &u.m
	a := u.a
	// Esc closes any dialog.
	for {
		e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok && ke.State == key.Press {
			u.close()
			return
		}
	}
	event.Op(gtx.Ops, u)
	cancel := func() layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return m.button(gtx, &u.cancelCl, btnText, nil, "Cancel") })
	}
	if u.cancelCl.Clicked(gtx) {
		u.close()
		return
	}

	switch u.dlg {
	case dlgRename:
		if u.okCl.Clicked(gtx) || submitted(gtx, &u.ed1) {
			a.renameServer(u.dlgID, u.ed1.Text())
			u.close()
			return
		}
		m.dialog(gtx, "Rename server", false, func(gtx C) D { return m.textField(gtx, &u.ed1, "Name", "") },
			cancel(), hgap(8), layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Save") }))
		u.focusOnce(gtx, &u.ed1)

	case dlgDelete:
		if u.okCl.Clicked(gtx) {
			a.deleteServer(u.dlgID)
			u.close()
			return
		}
		name := u.serverName()
		m.dialog(gtx, "Delete server?", false, func(gtx C) D {
			return m.body(gtx, "\""+name+"\" will be removed from the list.", m.s.OnSurfaceVariant)
		}, cancel(), hgap(8), layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Delete") }))

	case dlgDetails:
		name := u.serverName()
		if u.okCl.Clicked(gtx) {
			u.close()
			return
		}
		if u.extraCl.Clicked(gtx) {
			a.copyLink(u.dlgID)
		}
		m.dialog(gtx, name, true, func(gtx C) D {
			return card(gtx, m.s.SurfaceContainerLowest, 12, 12, func(gtx C) D {
				return material.List(m.th, &u.dlgList).Layout(gtx, 1, func(gtx C, _ int) D {
					e := material.Editor(m.th, &u.detailsEd, "")
					e.Font = font.Font{Typeface: "Consolas"}
					e.TextSize = 13
					e.Color = m.s.OnSurface
					e.SelectionColor = withAlpha(m.s.Primary, 0.35)
					return e.Layout(gtx)
				})
			})
		}, layout.Rigid(func(gtx C) D { return m.button(gtx, &u.extraCl, btnText, icCopy, "Copy link") }), hgap(8),
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Close") }))

	case dlgSubs:
		cfg := a.st.Get()
		st := a.state()
		if len(u.subDelCl) < len(cfg.Subs) {
			u.subDelCl = make([]widget.Clickable, len(cfg.Subs)+4)
		}
		for i := range cfg.Subs {
			if u.subDelCl[i].Clicked(gtx) {
				a.removeSub(cfg.Subs[i].ID)
				return
			}
		}
		if u.extraCl.Clicked(gtx) {
			u.open(dlgAddSub, "")
			return
		}
		if u.okCl.Clicked(gtx) {
			a.updateSubs()
		}
		counts := map[string]int{}
		month := map[string]uint64{}
		now := time.Now()
		for _, s := range cfg.Servers {
			counts[s.SubID]++
			if ue, ok := a.usage.Get(s.ID); ok {
				up, down := ue.Month(now)
				month[s.SubID] += up + down
			}
		}
		upd := "Update all"
		if st.subsBusy {
			upd = "Updating…"
		}
		m.dialog(gtx, "Subscriptions", true, func(gtx C) D {
			if len(cfg.Subs) == 0 {
				return m.body(gtx, "No subscriptions yet. A subscription is a URL that returns a list of share links (base64 or plain text).", m.s.OnSurfaceVariant)
			}
			return m.list(gtx, &u.dlgList, len(cfg.Subs), func(gtx C, i int) D {
				sb := cfg.Subs[i]
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return card(gtx, m.s.SurfaceContainer, 12, 8, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							hgap(8),
							layout.Flexed(1, func(gtx C) D {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx C) D {
										return m.bodyLarge(gtx, fmt.Sprintf("%s · %d servers · This month %s", sb.Name, counts[sb.ID], size(month[sb.ID])), m.s.OnSurface)
									}),
									layout.Rigid(func(gtx C) D { return m.body1(gtx, sb.URL, m.s.OnSurfaceVariant) }),
								)
							}),
							layout.Rigid(func(gtx C) D { return m.iconButton(gtx, &u.subDelCl[i], icDelete, m.s.OnSurfaceVariant) }),
						)
					})
				})
			})
		},
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.extraCl, btnText, icAdd, "Add") }), hgap(8),
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, icRefresh, upd) }), hgap(8),
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.cancelCl, btnText, nil, "Close") }))

	case dlgUsage:
		if u.okCl.Clicked(gtx) {
			u.close()
			return
		}
		if u.extraCl.Clicked(gtx) {
			u.open(dlgResetUsage, u.dlgID)
			return
		}
		name := u.serverName()
		ue, _ := a.usage.Get(u.dlgID)
		m.dialog(gtx, "Usage: "+name, true, func(gtx C) D { return u.usageBody(gtx, ue) },
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.extraCl, btnText, icRefresh, "Reset usage") }), hgap(8),
			layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Close") }))

	case dlgResetUsage:
		if u.okCl.Clicked(gtx) {
			a.resetUsage(u.dlgID)
			u.open(dlgUsage, u.dlgID)
			return
		}
		name := u.serverName()
		m.dialog(gtx, "Reset usage?", false, func(gtx C) D {
			return m.body(gtx, "All usage history for \""+name+"\" will be erased and counting restarts from now.", m.s.OnSurfaceVariant)
		}, cancel(), hgap(8), layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Reset") }))

	case dlgAddSub:
		if u.okCl.Clicked(gtx) || submitted(gtx, &u.ed2) || submitted(gtx, &u.ed1) {
			a.addSub(u.ed2.Text(), u.ed1.Text())
			u.open(dlgSubs, "")
			return
		}
		u.focusOnce(gtx, &u.ed1)
		m.dialog(gtx, "Add subscription", false, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return m.textField(gtx, &u.ed1, "Subscription URL", "https://…") }),
				vgap(12),
				layout.Rigid(func(gtx C) D { return m.textField(gtx, &u.ed2, "Name", "Subscription") }),
			)
		}, cancel(), hgap(8), layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Add") }))

	case dlgAddSite:
		if u.okCl.Clicked(gtx) || submitted(gtx, &u.ed1) {
			a.addSites(u.ed1.Text())
			u.close()
			return
		}
		u.focusOnce(gtx, &u.ed1)
		m.dialog(gtx, "Add website", false, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return m.textField(gtx, &u.ed1, "Website", "example.com") }),
				vgap(8),
				layout.Rigid(func(gtx C) D {
					return m.body(gtx, "Paste a link or a domain. Separate several with commas.", m.s.OnSurfaceVariant)
				}),
			)
		}, cancel(), hgap(8), layout.Rigid(func(gtx C) D { return m.button(gtx, &u.okCl, btnText, nil, "Add") }))

	case dlgPickApps:
		q := strings.ToLower(strings.TrimSpace(u.filterEd.Text()))
		var shown []winutil.Proc
		for _, p := range u.procs {
			if q == "" || strings.Contains(strings.ToLower(p.Path), q) {
				shown = append(shown, p)
			}
		}
		if len(u.procCl) < len(u.procs) {
			u.procCl = make([]widget.Clickable, len(u.procs))
		}
		for i, p := range shown {
			if u.procCl[i].Clicked(gtx) {
				u.procChecked[p.Path] = !u.procChecked[p.Path]
			}
		}
		n := 0
		for _, v := range u.procChecked {
			if v {
				n++
			}
		}
		if u.okCl.Clicked(gtx) {
			var add []winutil.Proc
			for _, p := range u.procs {
				if u.procChecked[p.Path] {
					add = append(add, p)
				}
			}
			a.addApps(add)
			u.close()
			return
		}
		m.dialog(gtx, "Add running apps", true, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return m.textField(gtx, &u.filterEd, "", "Search apps") }),
				vgap(12),
				layout.Flexed(1, func(gtx C) D {
					return m.list(gtx, &u.dlgList, len(shown), func(gtx C, i int) D {
						p := shown[i]
						return u.procCl[i].Layout(gtx, func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Background{}.Layout(gtx, func(gtx C) D {
								if u.procCl[i].Hovered() {
									rrect(gtx, gtx.Constraints.Min, gtx.Dp(12), withAlpha(m.s.OnSurface, 0.08))
								}
								return D{Size: gtx.Constraints.Min}
							}, func(gtx C) D {
								return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return m.checkbox(gtx, u.procChecked[p.Path]) }),
										hgap(16),
										layout.Rigid(func(gtx C) D { return u.exeImage(gtx, p.Path, 24) }),
										hgap(12),
										layout.Flexed(1, func(gtx C) D {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx C) D { return m.body1(gtx, p.Exe, m.s.OnSurface) }),
												layout.Rigid(func(gtx C) D {
													return m.text(gtx, dirOf(p.Path), 12, font.Normal, m.s.OnSurfaceVariant, 1)
												}),
											)
										}),
									)
								})
							})
						})
					})
				}),
			)
		}, cancel(), hgap(8), layout.Rigid(func(gtx C) D {
			label := "Add"
			if n > 0 {
				label = fmt.Sprintf("Add %d", n)
			}
			return m.button(gtx, &u.okCl, btnFilled, nil, label)
		}))
	}
}

// keep clip imported for future shapes
var _ = clip.Rect{}

// ---------- usage ----------

const chartDays = 30

// usageBody is the Usage dialog: lifetime header, 30-day bars, day list.
func (u *UI) usageBody(gtx C, e usage.Entry) D {
	m := &u.m
	now := time.Now()
	var days []usage.Day // newest first, only days with traffic
	for i := len(e.Days) - 1; i >= 0; i-- {
		if e.Days[i].Total() > 0 {
			days = append(days, e.Days[i])
		}
	}
	since := ""
	if !e.Added.IsZero() {
		since = "since " + e.Added.Format("2 Jan 2006")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return m.text(gtx, size(e.Total()), 32, font.Normal, m.s.OnSurface, 1) }),
				hgap(10),
				layout.Rigid(func(gtx C) D { return m.body1(gtx, since, m.s.OnSurfaceVariant) }),
			)
		}),
		vgap(4),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return u.speedLine(gtx, icDown, size(e.Down), m.s.OnSurfaceVariant) }),
				hgap(16),
				layout.Rigid(func(gtx C) D { return u.speedLine(gtx, icUp, size(e.Up), m.s.OnSurfaceVariant) }),
				hgap(16),
				layout.Rigid(func(gtx C) D {
					return m.body1(gtx, "Today "+size(e.Day(now).Total()), m.s.OnSurfaceVariant)
				}),
			)
		}),
		vgap(20),
		layout.Rigid(func(gtx C) D { return u.usageChart(gtx, e, now) }),
		vgap(16),
		layout.Flexed(1, func(gtx C) D {
			if len(days) == 0 {
				return m.body(gtx, "No traffic through this server yet.", m.s.OnSurfaceVariant)
			}
			today := now.Format("2006-01-02")
			return m.list(gtx, &u.dlgList, len(days), func(gtx C, i int) D {
				d := days[i]
				label := d.Date
				if t, err := time.ParseInLocation("2006-01-02", d.Date, time.Local); err == nil {
					label = t.Format("Mon 2 Jan")
				}
				if d.Date == today {
					label = "Today"
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Top: 6, Bottom: 6, Right: 12}.Layout(gtx, func(gtx C) D {
					col := func(w unit.Dp, s string, c color.NRGBA, wt font.Weight) layout.FlexChild {
						return layout.Rigid(func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Dp(w)
							gtx.Constraints.Max.X = gtx.Dp(w)
							return m.textAlign(gtx, s, 14, wt, c, 1, text.End)
						})
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D { return m.body1(gtx, label, m.s.OnSurface) }),
						col(96, "↓ "+size(d.Down), m.s.OnSurfaceVariant, font.Normal),
						col(96, "↑ "+size(d.Up), m.s.OnSurfaceVariant, font.Normal),
						col(96, size(d.Total()), m.s.OnSurface, font.SemiBold),
					)
				})
			})
		}),
	)
}

// usageChart draws the last chartDays daily totals as bars, today rightmost.
func (u *UI) usageChart(gtx C, e usage.Entry, now time.Time) D {
	m := &u.m
	vals := make([]uint64, chartDays)
	var peak uint64
	for i := range vals {
		vals[i] = e.Day(now.AddDate(0, 0, i-(chartDays-1))).Total()
		peak = max(peak, vals[i])
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			w, h := gtx.Constraints.Max.X, gtx.Dp(96)
			gap := gtx.Dp(3)
			bw := max(1, (w-gap*(chartDays-1))/chartDays)
			track := gtx.Dp(3)
			for i, v := range vals {
				bh, c := track, m.s.SurfaceContainerHighest
				if v > 0 && peak > 0 {
					bh = max(track, int(float64(h)*float64(v)/float64(peak)))
					c = withAlpha(m.s.Primary, 0.7)
					if i == chartDays-1 {
						c = m.s.Primary
					}
				}
				st := op.Offset(image.Pt(i*(bw+gap), h-bh)).Push(gtx.Ops)
				r := min(gtx.Dp(3), bw/2)
				rrectCorners(gtx, image.Pt(bw, bh), r, r, 0, 0, c)
				st.Pop()
			}
			return D{Size: image.Pt(w, h)}
		}),
		vgap(6),
		layout.Rigid(func(gtx C) D {
			first := now.AddDate(0, 0, -(chartDays - 1)).Format("2 Jan")
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return m.text(gtx, first, 12, font.Normal, m.s.OnSurfaceVariant, 1) }),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return m.textAlign(gtx, "Peak day "+size(peak), 12, font.Normal, m.s.OnSurfaceVariant, 1, text.Middle)
				}),
				layout.Rigid(func(gtx C) D { return m.text(gtx, "Today", 12, font.Normal, m.s.OnSurfaceVariant, 1) }),
			)
		}),
	)
}
