package main

// App holds all state and logic. The window (UI) is optional: it is created
// when opened from the tray and fully destroyed when closed, so the tray-only
// footprint stays small.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"literay/internal/core"
	trayicon "literay/internal/icon"
	"literay/internal/link"
	"literay/internal/store"
	"literay/internal/update"
	"literay/internal/usage"
	"literay/internal/winutil"
)

type App struct {
	st      *store.Store
	usage   *usage.Book
	dataDir string
	tray    *Tray

	mu       sync.Mutex
	inst     *core.Instance
	activeID string
	busy     string // non-empty while connecting/disconnecting
	latency  map[string]string
	speed    map[string]string
	testing  bool
	subsBusy bool
	newRel   update.Release // newer GitHub release, zero if none found
	checking bool
	updState string // "", "downloading" or "ready" (new exe in place, restart to run it)
	updDone  int64  // bytes downloaded so far
	updTotal int64  // download size, -1 if unknown

	up, down, lastUp, lastDown uint64
	// sessUp/sessDown are proxy-only bytes this connection; proxyUp/proxyDown
	// are the instance counters last credited to the usage book.
	sessUp, sessDown, proxyUp, proxyDown uint64

	logMu    sync.Mutex
	logLines []string
	logFile  *os.File

	uiMu    sync.Mutex
	ui      *UI
	editors map[string]*EditWin // open server editor windows, by server ID
}

func newApp(st *store.Store, dataDir string) *App {
	a := &App{st: st, dataDir: dataDir, latency: map[string]string{}, speed: map[string]string{}}
	a.usage = usage.Open(filepath.Join(dataDir, "usage.json"))
	a.syncUsage()
	return a
}

// ---------- state for the UI ----------

type connState struct {
	connected bool
	activeID  string
	busy      string
	up, down  uint64
	sessUp    uint64
	sessDown  uint64
	testing   bool
	subsBusy  bool
}

func (a *App) state() connState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return connState{a.inst != nil, a.activeID, a.busy, a.up, a.down, a.sessUp, a.sessDown, a.testing, a.subsBusy}
}

func (a *App) latencyOf(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.latency[id]
}

// changed asks the window (if open) to redraw.
func (a *App) changed() {
	a.uiMu.Lock()
	ui := a.ui
	a.uiMu.Unlock()
	if ui != nil {
		ui.w.Invalidate()
	}
}

// toast shows a snackbar, or a tray balloon when the window is closed.
func (a *App) toast(msg string) {
	a.uiMu.Lock()
	ui := a.ui
	a.uiMu.Unlock()
	if ui != nil {
		ui.snack(msg)
		return
	}
	a.tray.Notify("LiteRay", msg)
}

// ---------- window ----------

func (a *App) openWindow() {
	a.uiMu.Lock()
	defer a.uiMu.Unlock()
	if a.ui != nil {
		a.ui.raise()
		return
	}
	a.ui = newUI(a)
	go func(ui *UI) {
		ui.run()
		a.uiMu.Lock()
		if a.ui == ui {
			a.ui = nil
		}
		a.uiMu.Unlock()
		// Window gone: give its memory (GPU buffers, glyph caches) back.
		runtime.GC()
		winutil.TrimMemory()
	}(a.ui)
}

// ---------- tray ----------

func (a *App) trayMenu() []MenuItem {
	s := a.state()
	cfg := a.st.Get()
	var servers []MenuItem
	for _, e := range cfg.Servers {
		id := e.ID
		servers = append(servers, MenuItem{Label: e.Name, Checked: id == s.activeID && s.connected, Do: func() { a.connect(id) }})
	}
	if len(servers) == 0 {
		servers = []MenuItem{{Label: "(no servers)", Disabled: true}}
	}
	toggle := MenuItem{Label: "Connect", Do: a.toggleConnect}
	if s.connected {
		toggle.Label = "Disconnect"
	}
	return []MenuItem{
		toggle,
		{Label: "Servers", Sub: servers},
		{Label: "Open LiteRay", Do: a.openWindow},
		{Sep: true},
		{Label: "Exit", Do: a.exit},
	}
}

func (a *App) refreshTray() {
	s := a.state()
	c, tip := trayicon.Off, "LiteRay – disconnected"
	if s.connected {
		c = trayicon.On
		for _, e := range a.st.Get().Servers {
			if e.ID == s.activeID {
				tip = "LiteRay – " + e.Name
			}
		}
	}
	a.tray.Set(trayicon.Draw(32, c), tip)
}

func (a *App) exit() {
	a.creditUsage()
	a.saveUsage()
	a.mu.Lock()
	inst := a.inst
	a.inst = nil
	a.mu.Unlock()
	done := make(chan struct{})
	go func() { inst.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	a.tray.Remove()
	if a.logFile != nil {
		a.logFile.Close()
	}
	// ExitProcess can deadlock in DLL detach after TUN teardown; see winutil.
	winutil.Terminate()
}

// ---------- connection ----------

func (a *App) toggleConnect() {
	s := a.state()
	if s.connected {
		a.disconnect()
		return
	}
	id := a.st.Get().Active
	if id == "" {
		if cfg := a.st.Get(); len(cfg.Servers) > 0 {
			id = cfg.Servers[0].ID
		}
	}
	if id == "" {
		a.toast("Add a server first: copy a link and press Paste.")
		return
	}
	a.connect(id)
}

func (a *App) selectServer(id string) {
	a.st.Update(func(c *store.Config) { c.Active = id })
	a.changed()
}

func (a *App) connect(id string) {
	a.mu.Lock()
	if a.busy != "" {
		a.mu.Unlock()
		return
	}
	a.busy = "Connecting…"
	a.mu.Unlock()
	a.changed()
	go func() {
		err := a.doConnect(id)
		a.mu.Lock()
		a.busy = ""
		a.mu.Unlock()
		if err != nil {
			a.appendLog("ERROR " + err.Error())
			a.toast("Connect failed: " + core.ShortError(err))
		}
		a.refreshTray()
		a.changed()
	}()
}

func (a *App) doConnect(id string) error {
	cfg := a.st.Get()
	var entry *store.ServerEntry
	for i := range cfg.Servers {
		if cfg.Servers[i].ID == id {
			entry = &cfg.Servers[i]
		}
	}
	if entry == nil {
		return fmt.Errorf("server not found")
	}
	srv, err := link.Parse(entry.Link)
	if err != nil {
		return err
	}
	if cfg.EgyptDirect {
		if _, err := os.Stat(core.EgyptRuleFile(a.dataDir)); err != nil {
			a.appendLog("downloading Egypt rule-set…")
			if err := core.DownloadEgyptRules(a.dataDir); err != nil {
				return fmt.Errorf("download Egypt rules: %w", err)
			}
		}
	}
	conf, err := core.Build(cfg, srv, a.dataDir)
	if err != nil {
		return err
	}
	a.creditUsage()
	a.mu.Lock()
	old := a.inst
	a.inst = nil
	a.mu.Unlock()
	old.Close() // two TUNs with one name can't coexist

	core.SetRing(cfg.RingKB)
	inst, err := core.Start(conf)
	if err != nil {
		a.mu.Lock()
		a.activeID = ""
		a.mu.Unlock()
		return err
	}
	a.mu.Lock()
	a.inst, a.activeID = inst, id
	a.up, a.down, a.lastUp, a.lastDown = 0, 0, 0, 0
	a.sessUp, a.sessDown, a.proxyUp, a.proxyDown = 0, 0, 0, 0
	a.mu.Unlock()
	a.st.Update(func(c *store.Config) { c.Active = id })
	a.appendLog("connected: " + entry.Name)
	return nil
}

func (a *App) disconnect() {
	a.creditUsage()
	a.mu.Lock()
	if a.busy != "" {
		a.mu.Unlock()
		return
	}
	a.busy = "Disconnecting…"
	inst := a.inst
	a.inst = nil
	a.mu.Unlock()
	a.changed()
	go func() {
		inst.Close()
		a.mu.Lock()
		a.busy, a.activeID = "", ""
		a.mu.Unlock()
		a.saveUsage()
		a.appendLog("disconnected")
		a.refreshTray()
		a.changed()
	}()
}

// reload re-applies settings by restarting the core if connected.
func (a *App) reload() {
	s := a.state()
	if s.connected && s.activeID != "" {
		a.connect(s.activeID)
	}
}

// ---------- usage ----------

// syncUsage adds history entries for new servers and drops deleted ones.
func (a *App) syncUsage() {
	cfg := a.st.Get()
	ids := make([]string, len(cfg.Servers))
	for i, e := range cfg.Servers {
		ids[i] = e.ID
	}
	a.usage.Sync(ids, time.Now())
}

// creditUsage moves proxy bytes counted since the last call to the active
// server's history.
func (a *App) creditUsage() {
	a.mu.Lock()
	up, down := a.inst.ProxyBytes()
	var du, dd uint64
	if up >= a.proxyUp {
		du = up - a.proxyUp
	}
	if down >= a.proxyDown {
		dd = down - a.proxyDown
	}
	a.proxyUp, a.proxyDown = up, down
	a.sessUp += du
	a.sessDown += dd
	id := a.activeID
	a.mu.Unlock()
	a.usage.Add(id, du, dd, time.Now())
}

func (a *App) saveUsage() {
	if err := a.usage.Save(); err != nil {
		a.appendLog("ERROR saving usage.json: " + err.Error())
	}
}

func (a *App) resetUsage(id string) {
	a.usage.Reset(id, time.Now())
	a.saveUsage()
	a.changed()
}

// ---------- speed ----------

func (a *App) speedLoop() {
	t := time.NewTicker(time.Second)
	tick := 0
	for range t.C {
		if tick++; a.logFile != nil && tick%15 == 0 {
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			a.appendLog(fmt.Sprintf("mem: heap-inuse %.1fMB go-total %.1fMB goroutines %d",
				float64(ms.HeapInuse)/(1<<20), float64(ms.Sys)/(1<<20), runtime.NumGoroutine()))
		}
		if !a.state().connected {
			continue
		}
		a.creditUsage()
		if tick%60 == 0 {
			a.saveUsage()
		}
		up, down, ok := core.Counters()
		if !ok {
			continue
		}
		a.mu.Lock()
		var du, dd uint64
		if a.lastUp != 0 || a.lastDown != 0 {
			if up >= a.lastUp {
				du = up - a.lastUp
			}
			if down >= a.lastDown {
				dd = down - a.lastDown
			}
		}
		a.lastUp, a.lastDown = up, down
		a.up, a.down = du, dd
		a.mu.Unlock()
		a.changed() // no-op while the window is closed
	}
}

func size(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

// ---------- log ----------

const maxLogLines = 200

func (a *App) appendLog(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	a.logMu.Lock()
	a.logLines = append(a.logLines, line)
	if len(a.logLines) > maxLogLines {
		a.logLines = a.logLines[len(a.logLines)-maxLogLines:]
	}
	if a.logFile != nil {
		a.logFile.WriteString(time.Now().Format("15:04:05 ") + line + "\r\n")
	}
	a.logMu.Unlock()
	a.changed()
}

func (a *App) logs() []string {
	a.logMu.Lock()
	defer a.logMu.Unlock()
	return append([]string(nil), a.logLines...)
}

func (a *App) clearLog() {
	a.logMu.Lock()
	a.logLines = nil
	a.logMu.Unlock()
	a.changed()
}

// ---------- servers ----------

func (a *App) pasteLinks() {
	text := clipboardText()
	links := link.ExtractLinks(text)
	if len(links) == 0 {
		a.toast("No vless / vmess / trojan / ss / hysteria2 / tuic links in the clipboard.")
		return
	}
	var added []store.ServerEntry
	var bad []string
	for _, l := range links {
		s, err := link.Parse(l)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		added = append(added, store.ServerEntry{ID: store.NewID(), Name: s.Name, Link: l})
	}
	if len(added) > 0 {
		a.st.Update(func(c *store.Config) {
			c.Servers = append(c.Servers, added...)
			if c.Active == "" {
				c.Active = added[0].ID
			}
		})
	}
	a.syncUsage()
	msg := fmt.Sprintf("Added %d server(s)", len(added))
	if len(bad) > 0 {
		msg += fmt.Sprintf(" · skipped %d: %s", len(bad), strings.Join(bad, "; "))
	}
	a.toast(msg)
	a.changed()
}

func (a *App) renameServer(id, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	a.st.Update(func(c *store.Config) {
		for i := range c.Servers {
			if c.Servers[i].ID == id {
				c.Servers[i].Name = name
			}
		}
	})
	a.refreshTray()
	a.changed()
}

func (a *App) deleteServer(id string) {
	s := a.state()
	if s.connected && s.activeID == id {
		a.toast("Disconnect before deleting the active server.")
		return
	}
	a.st.Update(func(c *store.Config) {
		out := c.Servers[:0]
		for _, e := range c.Servers {
			if e.ID != id {
				out = append(out, e)
			}
		}
		c.Servers = out
		if c.Active == id {
			c.Active = ""
		}
	})
	a.syncUsage()
	a.changed()
}

// editServer replaces a server's name and share link (from the editor
// window). It returns an error if the link doesn't parse; nothing is saved
// then. If that server is connected, LiteRay reconnects to apply the change.
func (a *App) editServer(id, name, raw string) error {
	raw = strings.TrimSpace(raw)
	srv, err := link.Parse(raw)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = srv.Name
	}
	found := false
	a.st.Update(func(c *store.Config) {
		for i := range c.Servers {
			if c.Servers[i].ID == id {
				c.Servers[i].Name, c.Servers[i].Link = name, raw
				found = true
			}
		}
	})
	if !found {
		return fmt.Errorf("this server was deleted")
	}
	a.mu.Lock()
	delete(a.latency, id)
	delete(a.speed, id)
	a.mu.Unlock()
	a.refreshTray()
	a.changed()
	if s := a.state(); s.connected && s.activeID == id {
		a.connect(id)
	}
	a.toast("Saved \"" + name + "\"")
	return nil
}

func (a *App) serverDetails(id string) (string, string) {
	for _, e := range a.st.Get().Servers {
		if e.ID != id {
			continue
		}
		srv, err := link.Parse(e.Link)
		if err != nil {
			return e.Name, e.Link + "\n\nInvalid link: " + err.Error()
		}
		b, _ := json.MarshalIndent(srv.Outbound, "", "  ")
		return e.Name, e.Link + "\n\nsing-box outbound:\n" + string(b)
	}
	return "", ""
}

func (a *App) copyLink(id string) {
	for _, e := range a.st.Get().Servers {
		if e.ID == id {
			setClipboardText(e.Link)
			a.toast("Link copied")
		}
	}
}

// testServers runs URL tests (ids nil = all).
func (a *App) testServers(ids []string) {
	cfg := a.st.Get()
	var srvs []link.Server
	var keep []string
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, e := range cfg.Servers {
		if ids != nil && !want[e.ID] {
			continue
		}
		s, err := link.Parse(e.Link)
		if err != nil {
			continue
		}
		srvs = append(srvs, s)
		keep = append(keep, e.ID)
	}
	if len(srvs) == 0 {
		return
	}
	a.mu.Lock()
	if a.testing {
		a.mu.Unlock()
		return
	}
	a.testing = true
	for _, id := range keep {
		a.latency[id] = "…"
	}
	inst := a.inst
	a.mu.Unlock()
	a.changed()
	go func() {
		err := core.URLTest(cfg, srvs, inst, func(k int, r core.Result) {
			a.mu.Lock()
			if r.Err != "" {
				a.latency[keep[k]] = r.Err
			} else {
				a.latency[keep[k]] = fmt.Sprintf("%d ms", r.Ms)
			}
			a.mu.Unlock()
			a.changed()
		})
		a.mu.Lock()
		a.testing = false
		if err != nil {
			for _, id := range keep {
				a.latency[id] = "error"
			}
		}
		a.mu.Unlock()
		if err != nil {
			a.appendLog("ERROR url test: " + err.Error())
		}
		a.changed()
	}()
}

// speedTest measures download speed through one server; result goes in its badge.
func (a *App) speedTest(id string) {
	cfg := a.st.Get()
	var srv link.Server
	found := false
	for _, e := range cfg.Servers {
		if e.ID == id {
			s, err := link.Parse(e.Link)
			srv, found = s, err == nil
		}
	}
	if !found {
		return
	}
	a.mu.Lock()
	if a.testing {
		a.mu.Unlock()
		return
	}
	a.testing = true
	a.speed[id] = "…"
	inst := a.inst
	a.mu.Unlock()
	a.changed()
	go func() {
		mbps, err := core.SpeedTest(cfg, srv, inst)
		a.mu.Lock()
		a.testing = false
		if err != nil {
			a.speed[id] = "speed failed"
		} else {
			a.speed[id] = fmt.Sprintf("%.1f Mbps", mbps)
		}
		a.mu.Unlock()
		if err != nil {
			a.appendLog("ERROR speed test: " + err.Error())
		}
		a.changed()
	}()
}

func (a *App) speedOf(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.speed[id]
}

// ---------- subscriptions ----------

func (a *App) addSub(name, url string) {
	url = strings.TrimSpace(url)
	if url == "" {
		return
	}
	if strings.TrimSpace(name) == "" {
		name = "Subscription"
	}
	sub := store.Sub{ID: store.NewID(), Name: strings.TrimSpace(name), URL: url}
	a.st.Update(func(c *store.Config) { c.Subs = append(c.Subs, sub) })
	a.updateSubs(sub.ID)
}

func (a *App) removeSub(id string) {
	active := a.state().activeID
	a.st.Update(func(c *store.Config) {
		subs := c.Subs[:0]
		for _, s := range c.Subs {
			if s.ID != id {
				subs = append(subs, s)
			}
		}
		c.Subs = subs
		srv := c.Servers[:0]
		for _, s := range c.Servers {
			if s.SubID != id || s.ID == active {
				srv = append(srv, s)
			}
		}
		c.Servers = srv
	})
	a.syncUsage()
	a.changed()
}

// updateSubs refreshes the given subscriptions (all if none).
func (a *App) updateSubs(only ...string) {
	a.mu.Lock()
	if a.subsBusy {
		a.mu.Unlock()
		return
	}
	a.subsBusy = true
	a.mu.Unlock()
	a.changed()
	cfg := a.st.Get()
	go func() {
		var errs []string
		total := 0
		for _, sub := range cfg.Subs {
			if len(only) > 0 && sub.ID != only[0] {
				continue
			}
			links, err := core.FetchSubscription(sub.URL)
			if err != nil {
				errs = append(errs, sub.Name+": "+err.Error())
				continue
			}
			if len(links) == 0 {
				errs = append(errs, sub.Name+": no links found")
				continue
			}
			total += len(links)
			a.st.Update(func(c *store.Config) {
				old := map[string]store.ServerEntry{}
				var keep []store.ServerEntry
				for _, s := range c.Servers {
					if s.SubID == sub.ID {
						old[s.Link] = s
					} else {
						keep = append(keep, s)
					}
				}
				used := map[string]bool{}
				var fresh []string
				for _, l := range links {
					if prev, ok := old[l]; ok {
						keep = append(keep, prev)
						used[prev.ID] = true
						continue
					}
					fresh = append(fresh, l)
				}
				// A changed link with the same name keeps its ID, so its
				// usage history (and selection) carries over.
				byName := map[string]store.ServerEntry{}
				for _, s := range old {
					if !used[s.ID] {
						if _, dup := byName[s.Name]; !dup {
							byName[s.Name] = s
						}
					}
				}
				for _, l := range fresh {
					p, err := link.Parse(l)
					if err != nil {
						continue
					}
					id := store.NewID()
					if prev, ok := byName[p.Name]; ok && !used[prev.ID] {
						id = prev.ID
						used[id] = true
					}
					keep = append(keep, store.ServerEntry{ID: id, Name: p.Name, Link: l, SubID: sub.ID})
				}
				c.Servers = keep
			})
			a.syncUsage()
			a.appendLog(fmt.Sprintf("subscription %s: %d links", sub.Name, len(links)))
		}
		a.mu.Lock()
		a.subsBusy = false
		a.mu.Unlock()
		if len(errs) > 0 {
			a.toast("Subscription update failed: " + strings.Join(errs, "; "))
		} else {
			a.toast(fmt.Sprintf("Subscriptions updated · %d servers", total))
		}
		a.changed()
	}()
}

// ---------- apps ----------

func (a *App) setMode(mode string) {
	if a.st.Get().Mode == mode {
		return
	}
	a.st.Update(func(c *store.Config) { c.Mode = mode })
	a.changed()
	a.reload()
}

func (a *App) saveApps(apps []store.App) {
	a.st.Update(func(c *store.Config) { c.Apps = apps })
	a.changed()
	a.reload()
}

func (a *App) addApps(add []winutil.Proc) {
	apps := a.st.Get().Apps
	have := map[string]bool{}
	for _, x := range apps {
		have[strings.ToLower(x.Exe)] = true
	}
	n := 0
	for _, p := range add {
		if have[strings.ToLower(p.Exe)] {
			continue
		}
		have[strings.ToLower(p.Exe)] = true
		apps = append(apps, store.App{Exe: p.Exe, Path: p.Path})
		n++
	}
	if n > 0 {
		a.saveApps(apps)
		a.toast(fmt.Sprintf("Added %d app(s)", n))
	}
}

func (a *App) browseApps(owner uintptr) {
	var add []winutil.Proc
	for _, p := range pickExes(owner) {
		add = append(add, winutil.Proc{Exe: filepath.Base(p), Path: p})
	}
	a.addApps(add)
}

func (a *App) toggleMatch(i int) {
	apps := a.st.Get().Apps
	if i < len(apps) && apps[i].Path != "" {
		apps[i].MatchPath = !apps[i].MatchPath
		a.saveApps(apps)
	}
}

func (a *App) removeApp(i int) {
	apps := a.st.Get().Apps
	if i < len(apps) {
		a.saveApps(append(apps[:i:i], apps[i+1:]...))
	}
}

// ---------- settings ----------

// setOption applies a toggle/choice setting and reloads if it affects the core.
func (a *App) setOption(fn func(c *store.Config), reload bool) {
	a.st.Update(fn)
	a.changed()
	if reload {
		a.reload()
	}
}

func (a *App) setAutostart(on bool) {
	if err := winutil.SetAutostart(on); err != nil {
		a.toast("Start with Windows: " + err.Error())
		return
	}
	a.setOption(func(c *store.Config) { c.Autostart = on }, false)
}

// addSites adds the websites typed in the Add website dialog.
func (a *App) addSites(text string) {
	sites := a.st.Get().BypassSites
	n := 0
	for _, s := range core.ParseSites(text) {
		if !slices.Contains(sites, s) {
			sites = append(sites, s)
			n++
		}
	}
	if n > 0 {
		a.setOption(func(c *store.Config) { c.BypassSites = sites }, true)
		a.toast(fmt.Sprintf("Added %d website(s)", n))
	}
}

func (a *App) removeSite(i int) {
	sites := a.st.Get().BypassSites
	if i < len(sites) {
		a.setOption(func(c *store.Config) { c.BypassSites = append(sites[:i:i], sites[i+1:]...) }, true)
	}
}

// checkUpdate asks GitHub for a newer release; manual checks also report "up to date".
func (a *App) checkUpdate(manual bool) {
	a.mu.Lock()
	if a.checking {
		a.mu.Unlock()
		return
	}
	a.checking = true
	a.mu.Unlock()
	a.changed()
	rel, err := update.Check(version)
	tag := rel.Tag
	a.mu.Lock()
	a.checking = false
	if err == nil && a.updState == "" {
		a.newRel = rel
	}
	a.mu.Unlock()
	a.changed()
	switch {
	case err != nil:
		a.appendLog("update check: " + err.Error())
		if manual {
			a.toast("Update check failed: " + err.Error())
		}
	case tag != "":
		a.toast("LiteRay " + tag + " is available. Get it from Settings.")
	case manual:
		a.toast("LiteRay is up to date")
	}
}

// updateInfo is the newer release found (if any), whether a check is running,
// the download state ("", "downloading", "ready") and its progress.
func (a *App) updateInfo() (rel update.Release, checking bool, state string, done, total int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.newRel, a.checking, a.updState, a.updDone, a.updTotal
}

// downloadUpdate fetches the new exe and swaps it in next to the running one.
func (a *App) downloadUpdate() {
	a.mu.Lock()
	rel := a.newRel
	if a.updState != "" || rel.URL == "" {
		a.mu.Unlock()
		return
	}
	a.updState, a.updDone, a.updTotal = "downloading", 0, -1
	a.mu.Unlock()
	a.changed()
	exe, err := os.Executable()
	if err == nil {
		var shown int64
		err = update.Download(rel, exe, func(done, total int64) {
			a.mu.Lock()
			a.updDone, a.updTotal = done, total
			a.mu.Unlock()
			if done-shown >= 256<<10 || done == total { // redraw every 256 KB, not every chunk
				shown = done
				a.changed()
			}
		})
	}
	if err == nil {
		err = update.Apply(exe)
	}
	a.mu.Lock()
	a.updState = "ready"
	if err != nil {
		a.updState = ""
	}
	a.mu.Unlock()
	a.changed()
	if err != nil {
		a.appendLog("update: " + err.Error())
		a.toast("Update failed: " + err.Error())
		return
	}
	a.toast("LiteRay " + rel.Tag + " is ready. Restart to use it.")
}

// restartUpdate starts the new exe and quits this one.
func (a *App) restartUpdate() {
	exe, err := os.Executable()
	if err == nil {
		err = exec.Command(exe, "--updated").Start() // child inherits elevation, no UAC prompt
	}
	if err != nil {
		a.toast("Restart failed: " + err.Error())
		return
	}
	a.exit()
}

// setDNS validates and saves DNS servers.
func (a *App) setDNS(remote, direct string) bool {
	next := a.st.Get()
	next.RemoteDNS, next.DirectDNS = strings.TrimSpace(remote), strings.TrimSpace(direct)
	if _, err := core.Build(next, link.Server{Outbound: map[string]any{"type": "direct"}}, a.dataDir); err != nil {
		a.toast(err.Error())
		return false
	}
	cur := a.st.Get()
	if cur.RemoteDNS == next.RemoteDNS && cur.DirectDNS == next.DirectDNS {
		return true
	}
	a.setOption(func(c *store.Config) { c.RemoteDNS, c.DirectDNS = next.RemoteDNS, next.DirectDNS }, true)
	a.toast("DNS saved")
	return true
}
