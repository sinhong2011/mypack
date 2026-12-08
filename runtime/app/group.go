//go:build !mypack_lite

package app

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/publicsuffix"
	"mypack.dev/mypack/pkg/config"
)

// Group apps (app.group, runtime 1.0.6): one window with a rail of the
// member websites' icons and a web view per member, each in a session of
// its own (separate logins, as containers). Every member loads at start,
// so each notifies and badges while another shows; the rail shows each
// member's unread count and the Dock the total. A link to another
// member's site opens in that member. Split view shows two members side
// by side or stacked, with a divider to drag and controls to rotate,
// swap, or close (Chrome, Arc, Zen, Firefox). The group works in every
// window.mode: a window, compact, sidebar or the menu-bar panel.

const (
	railWidth      = 68
	railIcon       = 40
	railTopDarwin  = 40  // room for the traffic lights
	groupSessionID = "." // profileId + "." + member id
)

// lucideGlyph is one Lucide icon the rail and split chrome use
// (title-bar-hidden windows have no GTK/Win32 menu, so Settings lives
// here).
func lucideGlyph(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	settingsGlyph = lucideGlyph(`<path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/>`)
	columnsGlyph  = lucideGlyph(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M12 3v18"/>`)
	rowsGlyph     = lucideGlyph(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 12h18"/>`)
)

type groupMember struct {
	cfg   config.GroupMember
	home  string
	host  string // hostname of home
	reg   string // registrable domain of home
	icon  ui.ImageSource
	sess  *mygo.Session
	view  *mygo.WebView
	page  *mygo.Page
	index int
}

type group struct {
	a       *App
	members []*groupMember

	// localSchemes and localOrigins serve the local members (the
	// navigation policy keeps them in the app).
	localSchemes []string
	localOrigins []string

	mu        sync.Mutex
	win       *mygo.Window
	active    int
	split     int     // member shown beside the active one, or -1
	prev      int     // the member shown before the active one
	splitPct  float32 // first pane share, 0–100
	splitVert bool    // true: stacked (top/bottom), like Chrome/Arc/Zen

	activeSig    *ui.Signal[int]
	splitSig     *ui.Signal[int]
	splitPctSig  *ui.Signal[float32]
	splitVertSig *ui.Signal[bool]
	readySig     *ui.Signal[bool]
	badgeGen     *ui.Signal[int]
}

// newGroup prepares the members of cfg's group: a local member's site
// starts serving here (sessions are made later, on the main thread).
func (a *App) newGroup() (*group, error) {
	g := &group{
		a:            a,
		split:        -1,
		prev:         -1,
		splitPct:     50,
		activeSig:    ui.NewSignal(0),
		splitSig:     ui.NewSignal(-1),
		splitPctSig:  ui.NewSignal[float32](50),
		splitVertSig: ui.NewSignal(false),
		readySig:     ui.NewSignal(false),
		badgeGen:     ui.NewSignal(0),
	}
	for i, m := range a.cfg.App.Group.Members {
		gm := &groupMember{cfg: m, index: len(g.members)}
		if m.IsLocal() {
			site, err := g.startLocal(m)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.Name, err)
			}
			gm.home = site.StartURL
			if site.Scheme != "" && !slices.Contains(g.localSchemes, site.Scheme) {
				g.localSchemes = append(g.localSchemes, site.Scheme)
			}
			if site.Origin != "" {
				g.localOrigins = append(g.localOrigins, site.Origin)
			}
		} else {
			home, err := config.NormalizeURL(m.URL)
			if err != nil {
				continue // validated; never happens
			}
			gm.home = home
			if u, err := url.Parse(home); err == nil {
				gm.host = strings.ToLower(u.Hostname())
				gm.reg = siteOf(gm.host)
			}
		}
		_ = i
		if m.Icon != "" {
			p := m.Icon
			if !filepath.IsAbs(p) {
				p = filepath.Join(a.cfgDir, filepath.FromSlash(p))
			}
			if b, err := os.ReadFile(p); err == nil {
				if img, err := ui.DecodeImage(b); err == nil {
					gm.icon = img
				}
			}
		}
		g.members = append(g.members, gm)
	}
	if len(g.members) == 0 {
		return nil, fmt.Errorf("the group has no websites")
	}
	return g, nil
}

// startLocal serves a local member (a folder, or an HTML file and its
// folder) at mypack://<member id>/.
func (g *group) startLocal(m config.GroupMember) (*Site, error) {
	src := config.Source{Type: config.SourceDir, Value: m.Local, Entry: m.Entry}
	p := m.Local
	if !filepath.IsAbs(p) {
		p = filepath.Join(g.a.cfgDir, filepath.FromSlash(p))
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		src.Type = config.SourceFile
	}
	root, entry, err := ResolveLocal(g.a.cfgDir, src)
	if err != nil {
		return nil, err
	}
	return StartSiteAt(m.ID, root, entry, runtime.GOOS, os.Getenv("MYPACK_SITE_MODE"))
}

// groupSafeDomains are the members' sites, all internal to the app.
func (g *group) safeDomains() []string {
	var out []string
	for _, m := range g.members {
		if m.reg != "" {
			out = append(out, m.reg)
		}
	}
	return out
}

// attach creates the members' web views in w, a window (or flyout) that
// shows the group's view. Main thread.
func (g *group) attach(w *mygo.Window) *mygo.Page {
	a := g.a
	g.mu.Lock()
	g.win = w
	g.mu.Unlock()
	start := g.startMember()
	for _, m := range g.members {
		if a.cfg.WebView.Incognito {
			m.sess = mygo.NewEphemeralSession()
		} else {
			m.sess = mygo.NewSession(a.cfg.App.ProfileID + groupSessionID + m.cfg.ID)
		}
		wo := mygo.WebViewOptions{URL: m.home, Page: a.pageOptionsIn(m.sess), BackgroundColor: a.cfg.Window.Background}
		if a.glassWebView() {
			wo.Transparent = true
			wo.BackgroundColor = ""
		}
		v, err := w.NewWebView(wo)
		if err != nil && wo.BackgroundColor != "" {
			wo.BackgroundColor = ""
			v, err = w.NewWebView(wo)
		}
		if err != nil {
			log.Printf("mypack-runtime: group member %s: %v", m.cfg.ID, err)
			continue
		}
		m.view, m.page = v, v.Page()
		m := m
		a.wirePage(w, m.page,
			func(e *mygo.NavigateEvent) { g.onNavigate(m, e) },
			func(req mygo.WindowOpenRequest) *mygo.WindowOptions { return g.onOpen(m, req) })
	}
	if a.badges != nil {
		a.badges.changed = func() {
			mygo.RunOnMain(func() {
				g.badgeGen.Set(g.badgeGen.Peek() + 1)
			})
		}
	}
	g.readySig.Set(true)
	g.show(start, false)
	p := g.activePage()
	a.trackClose(w, p)
	w.OnClosed(func() {
		for _, m := range g.members {
			if m.page != nil {
				a.badges.drop(m.page)
				a.dropMedia(m.page)
			}
		}
	})
	return p
}

func (g *group) window() *mygo.Window {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.win
}

// startMember is the member shown first: the last one shown, else the first.
func (g *group) startMember() int {
	id := g.a.state.Get().GroupActive
	for i, m := range g.members {
		if m.cfg.ID == id {
			return i
		}
	}
	return 0
}

func (g *group) activePage() *mygo.Page {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active < len(g.members) {
		return g.members[g.active].page
	}
	return nil
}

// memberOfPage returns the member showing p, or nil.
func (g *group) memberOfPage(p *mygo.Page) *groupMember {
	for _, m := range g.members {
		if m.page == p {
			return m
		}
	}
	return nil
}

// show makes member i the active one; with focus it also takes the
// keyboard. A member shown beside it (split) swaps sides when picked.
func (g *group) show(i int, focus bool) {
	if i < 0 || i >= len(g.members) {
		return
	}
	g.mu.Lock()
	if i == g.split {
		g.split = g.active
	} else if i != g.active {
		g.prev = g.active
	}
	g.active = i
	if g.split == g.active {
		g.split = -1
	}
	w := g.win
	m := g.members[i]
	g.mu.Unlock()
	a := g.a
	// Menu commands (reload, find, zoom...) act on the active member.
	if w != nil && m.page != nil {
		a.mu.Lock()
		if _, ok := a.windows[w]; ok || a.main == w {
			a.windows[w] = m.page
		}
		a.mu.Unlock()
	}
	a.state.Update(func(s *State) { s.GroupActive = m.cfg.ID })
	g.syncSignals()
	if w != nil && focus && m.view != nil {
		m.view.Focus()
	}
}

// step shows the next (+1) or previous (-1) member.
func (g *group) step(d int) {
	g.mu.Lock()
	n := len(g.members)
	i := ((g.active+d)%n + n) % n
	g.mu.Unlock()
	g.show(i, true)
}

// toggleSplit shows the member shown before (else the next one) beside the
// active one, or closes the split. A new split keeps the last orientation.
func (g *group) toggleSplit() {
	g.mu.Lock()
	if g.split >= 0 {
		g.split = -1
	} else {
		g.openSplitLocked()
	}
	g.invalidateLocked()
}

func (g *group) openSplitLocked() {
	if g.split >= 0 || len(g.members) < 2 {
		return
	}
	o := g.prev
	if o < 0 || o == g.active || o >= len(g.members) {
		o = (g.active + 1) % len(g.members)
	}
	g.split = o
}

func (g *group) syncSignals() {
	g.mu.Lock()
	active, split, vert := g.active, g.split, g.splitVert
	g.mu.Unlock()
	if g.activeSig != nil {
		g.activeSig.Set(active)
	}
	if g.splitSig != nil {
		g.splitSig.Set(split)
	}
	if g.splitVertSig != nil {
		g.splitVertSig.Set(vert)
	}
}

func (g *group) invalidateLocked() {
	active, split, vert := g.active, g.split, g.splitVert
	g.mu.Unlock()
	if g.activeSig != nil {
		g.activeSig.Set(active)
	}
	if g.splitSig != nil {
		g.splitSig.Set(split)
	}
	if g.splitVertSig != nil {
		g.splitVertSig.Set(vert)
	}
}

// setSplitVert sets side-by-side (false) or stacked (true), opening a
// split if needed — Chrome's "change to stacked or side-by-side".
func (g *group) setSplitVert(vert bool) {
	g.mu.Lock()
	g.openSplitLocked()
	if g.split >= 0 {
		g.splitVert = vert
	}
	g.invalidateLocked()
}

// rotateSplit flips side-by-side ↔ stacked. With no split it opens stacked
// (Zen/Arc: a dedicated vertical split, Cmd+Shift+\).
func (g *group) rotateSplit() {
	g.mu.Lock()
	if g.split < 0 {
		g.openSplitLocked()
		g.splitVert = true
	} else {
		g.splitVert = !g.splitVert
	}
	g.invalidateLocked()
}

// swapSplit exchanges the two panes (Chrome reverse, Firefox reverse).
func (g *group) swapSplit() {
	g.mu.Lock()
	if g.split < 0 {
		g.mu.Unlock()
		return
	}
	g.active, g.split = g.split, g.active
	w := g.win
	m := g.members[g.active]
	g.mu.Unlock()
	a := g.a
	if w != nil && m.page != nil {
		a.mu.Lock()
		if _, ok := a.windows[w]; ok || a.main == w {
			a.windows[w] = m.page
		}
		a.mu.Unlock()
		if m.view != nil {
			m.view.Focus()
		}
	}
	g.syncSignals()
	a.state.Update(func(s *State) { s.GroupActive = m.cfg.ID })
}

// splitWith shows member i beside the active one. vert is stacked.
func (g *group) splitWith(i int, vert bool) {
	g.mu.Lock()
	if i == g.active || i < 0 || i >= len(g.members) {
		g.mu.Unlock()
		return
	}
	g.split = i
	g.splitVert = vert
	g.invalidateLocked()
}

// ownerOf returns the member whose site raw belongs to, other than from
// (nil when none, or when it is from's own site). An exact host wins;
// otherwise the one member on the registrable domain, when only one is.
func (g *group) ownerOf(raw string, from *groupMember) *groupMember {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	reg := siteOf(host)
	if from != nil && (host == from.host || (from.reg != "" && reg == from.reg && !g.exactOther(host, from))) {
		return nil
	}
	var exact []*groupMember
	for _, m := range g.members {
		if m != from && m.host == host {
			exact = append(exact, m)
		}
	}
	if len(exact) > 0 {
		// The same site in the group more than once is several accounts
		// of it: the one shown wins, else the first.
		return g.preferShown(exact)
	}
	var found *groupMember
	for _, m := range g.members {
		if m != from && m.reg == reg {
			if found != nil && found.home != m.home {
				return nil // ambiguous: stay where the link was clicked
			}
			if found == nil {
				found = m
			} else {
				found = g.preferShown([]*groupMember{found, m})
			}
		}
	}
	return found
}

// preferShown picks the shown member among ms (accounts of one site),
// else the first.
func (g *group) preferShown(ms []*groupMember) *groupMember {
	g.mu.Lock()
	active := g.active
	g.mu.Unlock()
	for _, m := range ms {
		if m.index == active {
			return m
		}
	}
	return ms[0]
}

func (g *group) exactOther(host string, from *groupMember) bool {
	for _, m := range g.members {
		if m != from && m.host == host {
			return true
		}
	}
	return false
}

// openIn loads raw in member m and shows it.
func (g *group) openIn(m *groupMember, raw string) {
	if m.page != nil {
		_ = m.page.LoadURL(raw)
	}
	mygo.RunOnMain(func() { g.show(m.index, true) })
}

func (g *group) onNavigate(from *groupMember, e *mygo.NavigateEvent) {
	if e.UserInitiated {
		if to := g.ownerOf(e.URL, from); to != nil {
			e.PreventDefault()
			g.openIn(to, e.URL)
			return
		}
	}
	g.a.onWillNavigate(e)
}

func (g *group) onOpen(from *groupMember, req mygo.WindowOpenRequest) *mygo.WindowOptions {
	if req.UserInitiated {
		if to := g.ownerOf(req.URL, from); to != nil {
			g.openIn(to, req.URL)
			return nil
		}
	}
	return g.a.onWindowOpen(req)
}

// focusMember shows the member of page p (a notification was clicked).
func (g *group) focusMember(p *mygo.Page) bool {
	m := g.memberOfPage(p)
	if m == nil {
		return false
	}
	g.a.showMain()
	mygo.RunOnMain(func() { g.show(m.index, true) })
	return true
}

// handleIncoming opens a link handed to the app in the member it belongs
// to; false when none claims it.
func (g *group) handleIncoming(raw string) bool {
	to := g.ownerOf(raw, nil)
	if to == nil {
		return false
	}
	g.a.showMain()
	g.openIn(to, raw)
	return true
}

// ---- view ----

// viewFn draws the rail and the shown members. Main thread.
func (g *group) viewFn() {
	c := ui.Current()
	titleBar := c.TitleBar()
	ui.Effect(func() {
		pct := g.splitPctSig.Get()
		g.mu.Lock()
		g.splitPct = pct
		g.mu.Unlock()
	})
	top := float32(8)
	// The rail: a row along the top of the narrow menu-bar panel; down
	// the inner edge elsewhere (the right one of a sidebar docked left).
	horizontal := g.a.menuBarMode()
	if runtime.GOOS == "darwin" && !horizontal {
		top = railTopDarwin
	}
	railRight := g.a.layout() == layoutSidebar && g.a.sidebarEdge() == config.EdgeLeft
	drawRail := func() {
		var rail ui.Element
		if horizontal {
			rail = ui.Row().Key("rail").Style(style.Height(railIcon+16), style.Width(style.Fill), style.NoShrink(true), style.Gap(4), style.Align(style.Center), style.Padding(0, 8), style.Background(style.Palette.Surface))
		} else {
			rail = ui.Column().Key("rail").Style(style.Width(railWidth), style.Height(style.Fill), style.NoShrink(true), style.Gap(8), style.Align(style.Center), style.Padding(top, 0, 12, 0), style.Background(style.Palette.Surface)).DragWindow()
		}
		rail.Children(func() {
			for _, m := range g.members {
				g.railItem(m, horizontal)
			}
			if !horizontal {
				ui.Spacer().Style(style.Grow(1))
			}
			g.railSplit(horizontal)
			g.railSettings(horizontal)
		})
		if horizontal {
			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
		} else {
			ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(style.Palette.Border))
		}
	}
	var outer ui.Element
	if horizontal {
		outer = ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0))
	} else {
		outer = ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0))
	}
	outer.Children(func() {
		if !railRight {
			drawRail()
		}
		defer func() {
			if railRight {
				drawRail()
			}
		}()
		// Where the system draws the window controls over the top-right
		// corner (Windows), the members start under a strip that holds
		// them, as a title bar would, rather than under the site's own
		// header.
		if !horizontal && runtime.GOOS != "darwin" {
			col := ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), style.Gap(0))
			col.Children(func() {
				ui.Show(func() bool { return titleBar.Get().Height > 0 }, func() {
					ui.Box().Key("captionstrip").Style(
						style.Width(style.Fill),
						style.Height(func() style.Length { return style.Px(titleBar.Get().Height) }),
						style.NoShrink(true),
						style.Background(style.Palette.Surface),
						style.BorderColor(style.Palette.Border),
						style.BorderWidth(0, 0, 1, 0),
					).DragWindow()
				})
				g.drawMembers()
			})
			return
		}
		g.drawMembers()
	})
	g.a.drawDownloadNotice()
}

type groupMembersState struct {
	active int
	split  int
	vert   bool
	ready  bool
}

// drawMembers draws the shown members: the active one, and the one beside
// it in a split (side-by-side or stacked).
func (g *group) drawMembers() {
	ui.Box().Key("members").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(0), style.Direction(style.Vertical), style.Gap(0)).Children(func() {
		ui.DynamicOn(func() groupMembersState {
			return groupMembersState{
				active: g.activeSig.Get(),
				split:  g.splitSig.Get(),
				vert:   g.splitVertSig.Get(),
				ready:  g.readySig.Get(),
			}
		}, func(st groupMembersState) {
			if st.active < 0 || st.active >= len(g.members) || g.members[st.active].view == nil {
				ui.Spacer()
				return
			}
			if st.split < 0 || st.split >= len(g.members) || g.members[st.split].view == nil {
				ui.WebView(g.members[st.active].view).Key(g.members[st.active].cfg.ID).Style(style.Grow(1))
				return
			}
			first := func() {
				g.memberPane(g.members[st.active])
			}
			second := func() {
				g.memberPane(g.members[st.split])
			}
			// Separate keys so rotating does not reuse a Split of the other axis.
			var panes *ui.SplitElement
			if st.vert {
				panes = ui.SplitVerticalPercent(g.splitPctSig, first, second)
				panes.Reset(50).Key("split-v")
			} else {
				panes = ui.SplitPercent(g.splitPctSig, first, second)
				panes.Reset(50).Key("split-h")
			}
			panes.Style(
				style.Grow(1),
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.MinWidth(0),
				style.MinHeight(0),
			)
		})
	})
}

func (g *group) memberPane(m *groupMember) {
	ui.WebView(m.view).Key(m.cfg.ID).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0))
}

// railSplit is one Split View control on the rail, above Settings. Click
// opens the menu (side by side, top and bottom, swap, close), as Chrome
// and Firefox group split on a single button.
func (g *group) railSplit(horizontal bool) {
	slotW := float32(railWidth)
	if horizontal {
		slotW = railIcon + 8
	}
	isOn := func() bool { return g.splitSig.Get() >= 0 }
	isVert := func() bool { return g.splitVertSig.Get() }
	btn := ui.ButtonBase().Key("split").Style(
		style.Width(slotW),
		style.Height(railIcon),
		style.Radius(10),
		style.Cursor(style.CursorPointer),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.When(isOn, style.Background(style.Palette.Accent.Alpha(0.18))),
		style.When(func() bool { return !isOn() },
			style.Hover(style.Background(style.Palette.SurfaceHover)),
			style.FocusVisible(style.Background(style.Palette.SurfaceHover)),
		),
	).Label("Split View").Tooltip("Split View").FocusRing(false)

	btn.Children(func() {
		ui.Show(func() bool { return isOn() && isVert() }, func() {
			ui.Icon(rowsGlyph).Style(style.FontSize(18), style.TextColor(style.Palette.Accent))
		}, func() {
			ui.Icon(columnsGlyph).Style(style.FontSize(18), style.TextColor(func() style.Color {
				if isOn() {
					return style.Palette.Accent
				}
				return style.Palette.TextMuted
			}))
		})
	})
	btn.PopoverMenuButton(func(m *ui.Menu) {
		on := g.splitSig.Peek() >= 0
		vert := g.splitVertSig.Peek()
		m.Item("Split Side by Side").Radio(on && !vert).OnClick(func() {
			g.setSplitVert(false)
		})
		m.Item("Split Top and Bottom").Radio(on && vert).OnClick(func() {
			g.setSplitVert(true)
		})
		m.Separator()
		m.Item("Swap Sides").Disabled(!on).OnClick(func() {
			g.swapSplit()
		})
		m.Item("Close Split View").Disabled(!on).OnClick(func() {
			g.toggleSplit()
		})
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideRight, Align: style.Start}})
}

// railSettings is the Settings control at the end of the rail. Group
// windows hide the title bar, so Linux/Windows would otherwise have no
// menu-bar Settings.
func (g *group) railSettings(horizontal bool) {
	slotW := float32(railWidth)
	if horizontal {
		slotW = railIcon + 8
	}
	btn := ui.Box().Key("settings").Style(
		style.Width(slotW),
		style.Height(railIcon),
		style.Radius(10),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
	).Role(ui.RoleButton).Label("Settings").Tooltip("Settings…").Focusable()

	btn.Children(func() {
		ui.Icon(settingsGlyph).Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted))
	})
	btn.OnClick(func() {
		g.a.openSettings()
	})
}

// railItem is a member's icon: its picture (else its initial), a marker
// when it shows, and its unread count.
func (g *group) railItem(m *groupMember, horizontal bool) {
	c := ui.Current()
	isActive := func() bool { return g.activeSig.Get() == m.index }
	isBeside := func() bool { return g.splitSig.Get() == m.index }
	badgeLabel := ui.NewMemo(func() string {
		_ = g.badgeGen.Get()
		if m.page == nil || g.a.badges == nil {
			return ""
		}
		return g.a.badges.pageLabel(m.page)
	})
	slotW := float32(railWidth)
	if horizontal {
		slotW = railIcon + 8
	}
	ui.Box().Key(m.cfg.ID).Style(style.Width(slotW), style.Height(railIcon)).Children(func() {
		ui.Show(func() bool { return isActive() || isBeside() }, func() {
			pos := style.Of(style.Left(0), style.Top(8), style.Width(3), style.Height(railIcon-16))
			if horizontal {
				pos = style.Of(style.Left(12), style.Top(railIcon+3), style.Width(railIcon-16), style.Height(3))
			}
			ui.Box().Style(
				style.Position(style.Absolute),
				pos,
				style.Radius(1.5),
				style.Background(func() style.Color {
					if isActive() {
						return style.Palette.Accent
					}
					return style.Palette.TextMuted
				}),
			)
		})
		btnAttrs := []style.Attr{
			style.Position(style.Absolute),
			style.Left((slotW - railIcon) / 2),
			style.Top(0),
			style.Width(railIcon),
			style.Height(railIcon),
			style.Radius(10),
			style.Overflow(style.Clip),
			ui.LiveOpacity(func() float32 {
				if isActive() {
					return 1
				}
				return 0.82
			}),
		}
		if m.icon == nil {
			btnAttrs = append(btnAttrs,
				style.Background(func() style.Color {
					t := c.Theme()
					return t.Accent.Mix(t.Surface, 0.75)
				}),
				style.Align(style.Center),
				style.Justify(style.Center),
			)
		}
		btn := ui.Box().Key("btn").Style(btnAttrs...).
			Role(ui.RoleButton).Label(m.cfg.Name).Tooltip(m.cfg.Name).Focusable()
		if m.icon != nil {
			btn.Children(func() {
				switch img := m.icon.(type) {
				case *ui.Bitmap:
					ui.Image(img).Fit(ui.Cover).Style(style.Width(railIcon), style.Height(railIcon))
				case *ui.SVG:
					ui.Image(img).Fit(ui.Cover).Style(style.Width(railIcon), style.Height(railIcon))
				}
			})
		} else {
			btn.Children(func() {
				ui.Text(initial(m.cfg.Name)).Style(style.FontSize(17), style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent))
			})
		}
		btn.OnClick(func() {
			g.show(m.index, true)
		})
		btn.ContextMenu(func(menu *ui.Menu) {
			active := g.activeSig.Peek() == m.index
			beside := g.splitSig.Peek() == m.index
			menu.Item("Split to the Right").Disabled(active).OnClick(func() {
				g.splitWith(m.index, false)
			})
			menu.Item("Split Below").Disabled(active).OnClick(func() {
				g.splitWith(m.index, true)
			})
			if beside {
				menu.Item("Close Split View").OnClick(func() {
					g.toggleSplit()
				})
			}
			menu.Separator()
			menu.Item("Open in Browser").OnClick(func() {
				u := m.home
				if m.page != nil {
					if cur := m.page.URL(); isWebURL(cur) {
						u = cur
					}
				}
				if isWebURL(u) {
					openExternal(u)
				}
			})
			menu.Item("Reload").OnClick(func() {
				if m.page != nil {
					m.page.Reload()
				}
			})
			menu.Item("Go to Home Page").OnClick(func() {
				if m.page != nil {
					_ = m.page.LoadURL(m.home)
				}
			})
		})
		ui.Show(func() bool { return badgeLabel.Get() != "" }, func() {
			ui.Box().Style(style.Position(style.Absolute), style.Right(max(0, (slotW-railIcon)/2-6)), style.Top(-4)).Children(func() {
				ui.Text(badgeLabel).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(style.RGB(255, 255, 255)), style.Background(style.RGB(235, 64, 52)), style.Radius(8), style.Padding(1, 5), style.SingleLine(true))
			})
		})
	})
}

func initial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// ---- menu ----

// groupMenuItems are the View menu's members (⌘1…⌘9), next/previous and
// split view.
func (a *App) groupMenuItems() []*mygo.MenuItem {
	if a.group == nil {
		return nil
	}
	g := a.group
	items := []*mygo.MenuItem{mygo.Separator()}
	for i, m := range g.members {
		i := i
		it := &mygo.MenuItem{Label: m.cfg.Name, Click: func(*mygo.MenuItem, *mygo.Window) { g.show(i, true) }}
		if i < 9 {
			it.Accelerator = a.acc("CmdOrCtrl+" + string(rune('1'+i)))
		}
		items = append(items, it)
	}
	g.mu.Lock()
	splitOn, splitVert := g.split >= 0, g.splitVert
	g.mu.Unlock()
	items = append(items,
		&mygo.MenuItem{Label: "Next Site", Accelerator: a.acc("Ctrl+Tab"), Click: func(*mygo.MenuItem, *mygo.Window) { g.step(+1) }},
		&mygo.MenuItem{Label: "Previous Site", Accelerator: a.acc("Ctrl+Shift+Tab"), Click: func(*mygo.MenuItem, *mygo.Window) { g.step(-1) }},
		mygo.Separator(),
		&mygo.MenuItem{Label: "Toggle Split View", Accelerator: a.acc("CmdOrCtrl+\\"), Click: func(*mygo.MenuItem, *mygo.Window) { g.toggleSplit() }},
		&mygo.MenuItem{Label: "Split Side by Side", Type: mygo.MenuItemRadio, Checked: splitOn && !splitVert, Click: func(*mygo.MenuItem, *mygo.Window) { g.setSplitVert(false) }},
		&mygo.MenuItem{Label: "Split Top and Bottom", Type: mygo.MenuItemRadio, Checked: splitOn && splitVert, Click: func(*mygo.MenuItem, *mygo.Window) { g.setSplitVert(true) }},
		&mygo.MenuItem{Label: "Rotate Split", Accelerator: a.acc("CmdOrCtrl+Shift+\\"), Click: func(*mygo.MenuItem, *mygo.Window) { g.rotateSplit() }},
		&mygo.MenuItem{Label: "Swap Sides", Click: func(*mygo.MenuItem, *mygo.Window) { g.swapSplit() }},
		&mygo.MenuItem{Label: "Close Split View", Click: func(*mygo.MenuItem, *mygo.Window) {
			g.mu.Lock()
			on := g.split >= 0
			g.mu.Unlock()
			if on {
				g.toggleSplit()
			}
		}},
	)
	return items
}

// openGroupWindow creates the group's window: native UI with the rail, the
// traffic lights over it on macOS. Main thread.
func (a *App) openGroupWindow(stateKey string, hidden bool) (*mygo.Window, *mygo.Page) {
	o := a.windowOptions(true, false)
	o.Page = mygo.PageOptions{}
	o.Hidden, o.StateKey = hidden, stateKey
	if !o.Frameless {
		o.TitleBarStyle = mygo.TitleBarHidden
		o.TrafficLightPosition = &mygo.Point{X: 14, Y: 14}
		o.TitleBarHeight = 32
	}
	o.Content = a.group.content()
	w := a.makeWindow(o)
	a.mu.Lock()
	a.windows[w] = nil // marks it an app window before its pages exist
	a.mu.Unlock()
	p := a.group.attach(w)
	a.mu.Lock()
	a.windows[w] = p
	a.mu.Unlock()
	return w, p
}

// content is the group's native UI: the rail and its members' web views.
func (g *group) content() mygo.Content { return ui.View(g.viewFn) }

// homeOf is the home page of page p: its member's in a group.
func (a *App) homeOf(p *mygo.Page) string {
	if a.group != nil {
		if m := a.group.memberOfPage(p); m != nil {
			return m.home
		}
	}
	return a.home
}

// siteOf is the registrable domain of host ("mail.google.com" ->
// "google.com"), else host itself (localhost, IP addresses).
func siteOf(host string) string {
	host = strings.TrimPrefix(host, "www.")
	if s, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return s
	}
	return host
}
