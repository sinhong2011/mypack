//go:build !mypack_lite

package app

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"  // favicons
	_ "image/jpeg" // favicons
	_ "image/png"  // favicons
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"mypack.dev/mypack/internal/icons"
	"mypack.dev/mypack/runtime/navigation"
)

// Tabs (window.tabs, runtime 1.0.8): the main window shows a tab bar and a
// web view per tab, all in the app's session. A link that would open a new
// window (target=_blank) opens a tab next to the current one, or shows the
// tab that already has that page. Pinned tabs sit first, small, and stay
// loaded so they notify; the others load when first shown after a
// relaunch. Popups that ask for a size (sign-in windows) stay windows, as
// they need window.opener.

const (
	tabBarH       = 38
	tabMaxW       = 220
	tabMinW       = 96
	tabPinW       = 38
	tabTrafficPad = 78 // the traffic lights on macOS
	maxClosedTabs = 20
	maxTabs       = 40
)

type tab struct {
	id     int
	url    string // the page shown (or to load, before its view exists)
	title  string
	pinned bool
	view   *mygo.WebView
	page   *mygo.Page
	icon   ui.ImageSource
	iconOf string // the page URL whose favicon icon is

	titleSig  *ui.Signal[string]
	pinnedSig *ui.Signal[bool]
	iconSig   *ui.Signal[ui.ImageSource]
}

type tabSet struct {
	a *App

	mu     sync.Mutex
	win    *mygo.Window
	list   []*tab
	active int
	nextID int
	closed []SavedTab

	gl *glance // window.glance, or nil

	listSig    *ui.Signal[[]*tab]
	activeID   *ui.Signal[int]
	activeView *ui.Signal[*mygo.WebView]
	glSig      *ui.Signal[*glance]
	badgeGen   *ui.Signal[int]
}

func newTabSet(a *App) *tabSet {
	return &tabSet{
		a:          a,
		listSig:    ui.NewSignalFunc([]*tab(nil), nil),
		activeID:   ui.NewSignal(0),
		activeView: ui.NewSignal[*mygo.WebView](nil),
		glSig:      ui.NewSignal[*glance](nil),
		badgeGen:   ui.NewSignal(0),
	}
}

func (t *tabSet) newTabItem(rawURL, title string, pinned bool) *tab {
	return &tab{
		id:        t.newID(),
		url:       rawURL,
		title:     title,
		pinned:    pinned,
		titleSig:  ui.NewSignal(title),
		pinnedSig: ui.NewSignal(pinned),
		iconSig:   ui.NewSignalFunc[ui.ImageSource](nil, nil),
	}
}

func (t *tabSet) indexOf(tb *tab) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, x := range t.list {
		if x == tb {
			return i
		}
	}
	return -1
}

// sync pushes the tab list and active tab to the UI signals. Main thread.
func (t *tabSet) sync() {
	t.mu.Lock()
	list := append([]*tab(nil), t.list...)
	var activeID int
	var activeView *mygo.WebView
	if t.active >= 0 && t.active < len(t.list) {
		activeID = t.list[t.active].id
		activeView = t.list[t.active].view
	}
	t.mu.Unlock()
	if t.listSig != nil {
		t.listSig.Set(list)
	}
	if t.activeID != nil {
		t.activeID.Set(activeID)
	}
	if t.activeView != nil {
		t.activeView.Set(activeView)
	}
}

func (a *App) tabsOn() bool { return a.cfg.Window.Tabs && a.group == nil && !a.menuBarMode() }

// openTabsWindow creates the main window with its tab bar. Main thread.
func (a *App) openTabsWindow(startURL, stateKey string, hidden bool) (*mygo.Window, *mygo.Page) {
	t := newTabSet(a)
	a.mu.Lock()
	a.tabs = t
	a.mu.Unlock()
	o := a.windowOptions(true, false)
	o.Page = mygo.PageOptions{}
	o.Hidden, o.StateKey = hidden, stateKey
	if !o.Frameless {
		o.TitleBarStyle = mygo.TitleBarHidden
		o.TrafficLightPosition = &mygo.Point{X: 14, Y: (tabBarH - 14) / 2}
		o.TitleBarHeight = tabBarH
	}
	o.Content = ui.View(t.viewFn)
	w := a.makeWindow(o)
	a.mu.Lock()
	a.windows[w] = nil // an app window before its pages exist
	a.mu.Unlock()
	t.mu.Lock()
	t.win = w
	t.mu.Unlock()
	if a.glanceOn() {
		t.gl = a.newGlance(w, t)
		t.glSig.Set(t.gl)
	}
	if a.badges != nil {
		a.badges.changed = func() {
			mygo.RunOnMain(func() {
				t.badgeGen.Set(t.badgeGen.Peek() + 1)
			})
		}
	}

	saved := a.state.Get().Tabs
	active := a.state.Get().TabActive
	if a.cfg.WebView.Incognito {
		saved = nil
	}
	for _, s := range saved {
		if s.URL == "" || a.policy.Navigate(s.URL, false) != navigation.Internal {
			continue
		}
		t.list = append(t.list, t.newTabItem(s.URL, s.Title, s.Pinned))
	}
	if active < 0 || active >= len(t.list) {
		active = 0
	}
	if len(t.list) == 0 {
		t.list = append(t.list, t.newTabItem(startURL, "", false))
	} else if startURL != a.home && startURL != "" {
		// Launched with a link: show it, in its own tab unless one has it.
		if i := t.find(startURL); i >= 0 {
			active = i
		} else {
			t.list = append(t.list, t.newTabItem(startURL, "", false))
			active = len(t.list) - 1
		}
	}
	// Pinned tabs load now (they notify and badge); the shown one too.
	for i, tb := range t.list {
		if tb.pinned || i == active {
			t.load(tb)
		}
	}
	t.show(active, false)
	p := t.activePage()
	w.OnClosed(func() {
		t.mu.Lock()
		list := append([]*tab(nil), t.list...)
		t.mu.Unlock()
		for _, tb := range list {
			if tb.page != nil {
				a.badges.drop(tb.page)
				a.dropMedia(tb.page)
			}
		}
		a.mu.Lock()
		delete(a.windows, w)
		if a.main == w {
			a.main = nil
			a.lay.cur = ""
		}
		if a.tabs == t {
			a.tabs = nil
		}
		f := a.finds[w]
		delete(a.finds, w)
		a.mu.Unlock()
		if f != nil {
			f.Destroy()
		}
	})
	a.mu.Lock()
	a.windows[w] = p
	a.mu.Unlock()
	return w, p
}

func (t *tabSet) newID() int { t.nextID++; return t.nextID }

func (t *tabSet) window() *mygo.Window {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.win
}

// load creates tb's web view. Main thread.
func (t *tabSet) load(tb *tab) {
	if tb.view != nil {
		return
	}
	a := t.a
	t.mu.Lock()
	w := t.win
	t.mu.Unlock()
	if w == nil {
		return
	}
	wo := mygo.WebViewOptions{URL: tb.url, Page: a.pageOptions(), BackgroundColor: a.cfg.Window.Background}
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
		log.Printf("mypack-runtime: tab: %v", err)
		return
	}
	tb.view, tb.page = v, v.Page()
	t.wire(w, tb)
}

// wire wires the page of tb, in window w.
func (t *tabSet) wire(w *mygo.Window, tb *tab) {
	a := t.a
	a.wirePage(w, tb.page, a.onWillNavigate, func(req mygo.WindowOpenRequest) *mygo.WindowOptions { return t.onOpen(tb, req) })
	title := a.title()
	tb.page.OnPageTitleUpdated(func(e *mygo.TitleEvent) {
		e.PreventDefault() // the window keeps the app's name
		w.SetTitle(title)
		t.mu.Lock()
		tb.title = e.Title
		t.mu.Unlock()
		if tb.titleSig != nil {
			tb.titleSig.Set(e.Title)
		}
		t.save()
	})
	tb.page.OnDidNavigate(func(u string) {
		t.mu.Lock()
		tb.url = u
		t.mu.Unlock()
		t.save()
		go t.fetchIcon(tb, u)
	})
}

// fetchIcon finds the page's favicon and shows it on the tab.
func (t *tabSet) fetchIcon(tb *tab, pageURL string) {
	time.Sleep(600 * time.Millisecond) // the page's <head> is in by then
	p := tb.page
	if p == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	v, err := p.EvalContext(ctx, `(function(){var l=document.querySelector('link[rel~="icon"][sizes="32x32"],link[rel~="icon"],link[rel="apple-touch-icon"]');return l?l.href:location.origin+'/favicon.ico'})()`)
	href, _ := v.(string)
	if err != nil || !strings.HasPrefix(href, "http") {
		return
	}
	t.mu.Lock()
	same := tb.iconOf != "" && sameHost(tb.iconOf, pageURL)
	t.mu.Unlock()
	if same {
		return
	}
	img := loadFavicon(ctx, href)
	if img == nil {
		return
	}
	t.mu.Lock()
	tb.icon, tb.iconOf = img, pageURL
	w := t.win
	t.mu.Unlock()
	if w != nil && tb.iconSig != nil {
		w.Update(func() { tb.iconSig.Set(img) })
	}
}

var faviconClient = &http.Client{Timeout: 4 * time.Second}

func loadFavicon(ctx context.Context, href string) ui.ImageSource {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, href, nil)
	if err != nil {
		return nil
	}
	resp, err := faviconClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil || len(b) == 0 {
		return nil
	}
	if img, err := ui.DecodeImage(b); err == nil {
		return img
	}
	// ICO and friends: decode, then hand over as PNG.
	if img, err := icons.Decode(b); err == nil {
		if png, err := icons.EncodePNG(img); err == nil {
			if bm, err := ui.DecodeBitmap(png); err == nil {
				return bm
			}
		}
	}
	_, _, _ = image.Decode(bytes.NewReader(b))
	return nil
}

func sameHost(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && strings.EqualFold(ua.Host, ub.Host)
}

func (t *tabSet) activePage() *mygo.Page {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.active < len(t.list) {
		return t.list[t.active].page
	}
	return nil
}

// find returns the tab showing raw (ignoring the fragment), or -1.
func (t *tabSet) find(raw string) int {
	key := func(s string) string {
		s, _, _ = strings.Cut(s, "#")
		return strings.TrimSuffix(s, "/")
	}
	k := key(raw)
	for i, tb := range t.list {
		u := tb.url
		if tb.page != nil {
			if cur := tb.page.URL(); cur != "" {
				u = cur
			}
		}
		if key(u) == k {
			return i
		}
	}
	return -1
}

// show makes tab i the shown one. Main thread.
func (t *tabSet) show(i int, focus bool) {
	t.mu.Lock()
	if i < 0 || i >= len(t.list) {
		t.mu.Unlock()
		return
	}
	t.active = i
	tb := t.list[i]
	w := t.win
	t.mu.Unlock()
	if t.gl != nil {
		t.gl.close() // a glance belongs to the tab it was opened over
	}
	t.load(tb)
	a := t.a
	if w != nil && tb.page != nil {
		a.mu.Lock()
		a.windows[w] = tb.page // menu commands act on the shown tab
		a.mu.Unlock()
	}
	t.sync()
	if w != nil && focus && tb.view != nil {
		tb.view.Focus()
	}
	t.save()
}

// open shows raw: in the tab that has it, else in a new tab after the
// shown one (or at the end).
func (t *tabSet) open(raw string, focus bool) {
	if i := t.find(raw); i >= 0 {
		t.show(i, focus)
		return
	}
	t.mu.Lock()
	if len(t.list) >= maxTabs {
		t.mu.Unlock()
		if p := t.activePage(); p != nil {
			_ = p.LoadURL(raw)
		}
		return
	}
	tb := t.newTabItem(raw, "", false)
	at := t.active + 1
	for at < len(t.list) && t.list[at].pinned {
		at++
	}
	t.list = append(t.list[:at], append([]*tab{tb}, t.list[at:]...)...)
	t.mu.Unlock()
	t.show(at, focus)
}

// expand makes an expanded glance a tab after the shown one, keeping its
// web view, so the page stays as it is. Main thread (glanceHost).
func (t *tabSet) expand(g *glance, v *mygo.WebView, url string) bool {
	t.mu.Lock()
	w := t.win
	if w == nil || len(t.list) >= maxTabs {
		t.mu.Unlock()
		if p := t.activePage(); p != nil {
			_ = p.LoadURL(url)
		}
		return false
	}
	tb := t.newTabItem(url, "", false)
	tb.view, tb.page = v, v.Page()
	at := t.active + 1
	for at < len(t.list) && t.list[at].pinned {
		at++
	}
	t.list = append(t.list[:at], append([]*tab{tb}, t.list[at:]...)...)
	t.mu.Unlock()
	t.wire(w, tb)
	go t.fetchIcon(tb, url)
	go func() {
		if v, err := tb.page.Eval("document.title"); err == nil {
			if title, _ := v.(string); title != "" {
				t.mu.Lock()
				tb.title = title
				t.mu.Unlock()
				if tb.titleSig != nil {
					w.Update(func() { tb.titleSig.Set(title) })
				}
				t.save()
			}
		}
	}()
	t.show(at, true)
	return true
}

// shownPage is the shown tab's page (glanceHost).
func (t *tabSet) shownPage() *mygo.Page { return t.activePage() }

// pageTint: tabs do not sample their pages' colour (glanceHost).
func (t *tabSet) pageTint() (style.Color, bool) { return style.Color{}, false }

// pinnedPage reports whether p is the page of a pinned tab.
func (t *tabSet) pinnedPage(p *mygo.Page) bool {
	if p == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, tb := range t.list {
		if tb.page == p {
			return tb.pinned
		}
	}
	return false
}

// topInset: nothing lies over a tab's page (glanceHost).
func (t *tabSet) topInset() float32 { return 0 }

// hasPage reports whether p is the page of a tab.
func (t *tabSet) hasPage(p *mygo.Page) bool {
	if p == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, tb := range t.list {
		if tb.page == p {
			return true
		}
	}
	return false
}

// newTab opens the app's home page in a new tab.
func (t *tabSet) newTab() {
	t.mu.Lock()
	tb := t.newTabItem(t.a.home, "", false)
	t.list = append(t.list, tb)
	i := len(t.list) - 1
	t.mu.Unlock()
	t.show(i, true)
}

// close closes tab i; the last tab closes the window. A pinned tab is not
// closed by the keyboard (pin=false): the next tab shows instead.
func (t *tabSet) close(i int, fromKeyboard bool) {
	t.mu.Lock()
	if i < 0 || i >= len(t.list) {
		t.mu.Unlock()
		return
	}
	tb := t.list[i]
	if fromKeyboard && tb.pinned {
		n := len(t.list)
		next := -1
		for j := 1; j < n; j++ {
			if !t.list[(i+j)%n].pinned {
				next = (i + j) % n
				break
			}
		}
		t.mu.Unlock()
		if next >= 0 {
			t.show(next, true)
		}
		return
	}
	w := t.win
	if len(t.list) == 1 {
		t.mu.Unlock()
		if w != nil {
			w.Close()
		}
		return
	}
	t.closed = append(t.closed, SavedTab{URL: tb.url, Title: tb.title, Pinned: tb.pinned})
	if len(t.closed) > maxClosedTabs {
		t.closed = t.closed[1:]
	}
	t.list = append(t.list[:i:i], t.list[i+1:]...)
	next := t.active
	switch {
	case i < t.active:
		next = t.active - 1
	case i == t.active:
		next = min(i, len(t.list)-1)
	}
	t.active = -1
	t.mu.Unlock()
	if tb.page != nil {
		t.a.badges.drop(tb.page)
		t.a.dropMedia(tb.page)
	}
	if tb.view != nil {
		tb.view.Destroy()
	}
	t.show(next, true)
}

// closeOthers closes every unpinned tab but i.
func (t *tabSet) closeOthers(i int) {
	t.mu.Lock()
	if i < 0 || i >= len(t.list) {
		t.mu.Unlock()
		return
	}
	keep := t.list[i]
	var drop []*tab
	var kept []*tab
	for _, tb := range t.list {
		if tb == keep || tb.pinned {
			kept = append(kept, tb)
		} else {
			drop = append(drop, tb)
		}
	}
	t.list = kept
	idx := 0
	for j, tb := range kept {
		if tb == keep {
			idx = j
		}
	}
	t.mu.Unlock()
	for _, tb := range drop {
		if tb.page != nil {
			t.a.badges.drop(tb.page)
			t.a.dropMedia(tb.page)
		}
		if tb.view != nil {
			tb.view.Destroy()
		}
	}
	t.show(idx, true)
}

// reopen brings back the tab closed last.
func (t *tabSet) reopen() {
	t.mu.Lock()
	if len(t.closed) == 0 {
		t.mu.Unlock()
		return
	}
	s := t.closed[len(t.closed)-1]
	t.closed = t.closed[:len(t.closed)-1]
	t.mu.Unlock()
	t.open(s.URL, true)
	if s.Pinned {
		t.mu.Lock()
		i := t.active
		t.mu.Unlock()
		t.togglePin(i)
	}
}

// togglePin pins tab i (moving it after the other pinned tabs) or unpins it.
func (t *tabSet) togglePin(i int) {
	t.mu.Lock()
	if i < 0 || i >= len(t.list) {
		t.mu.Unlock()
		return
	}
	tb := t.list[i]
	activeTab := t.list[max(0, min(t.active, len(t.list)-1))]
	tb.pinned = !tb.pinned
	t.list = append(t.list[:i:i], t.list[i+1:]...)
	at := 0
	for at < len(t.list) && t.list[at].pinned {
		at++
	}
	t.list = append(t.list[:at], append([]*tab{tb}, t.list[at:]...)...)
	for j, x := range t.list {
		if x == activeTab {
			t.active = j
		}
	}
	pinned := tb.pinned
	t.mu.Unlock()
	if tb.pinnedSig != nil {
		tb.pinnedSig.Set(pinned)
	}
	t.sync()
	t.save()
}

// step shows the next (+1) or previous (-1) tab.
func (t *tabSet) step(d int) {
	t.mu.Lock()
	n := len(t.list)
	i := ((t.active+d)%n + n) % n
	t.mu.Unlock()
	t.show(i, true)
}

// save keeps the tabs for the next launch (never in incognito apps).
func (t *tabSet) save() {
	if t.a.cfg.WebView.Incognito {
		return
	}
	t.mu.Lock()
	out := make([]SavedTab, 0, len(t.list))
	for _, tb := range t.list {
		if strings.HasPrefix(tb.url, "http") || strings.HasPrefix(tb.url, siteScheme+":") {
			out = append(out, SavedTab{URL: tb.url, Title: tb.title, Pinned: tb.pinned})
		}
	}
	active := t.active
	t.mu.Unlock()
	t.a.state.Update(func(s *State) { s.Tabs, s.TabActive = out, active })
}

// onOpen turns a link that opens a new window into a tab. Popups that ask
// for a size keep their window (sign-in flows need window.opener).
func (t *tabSet) onOpen(from *tab, req mygo.WindowOpenRequest) *mygo.WindowOptions {
	if req.UserInitiated && req.Width == 0 && req.Height == 0 &&
		t.a.policy.Popup(req.URL, true) == navigation.Internal && strings.HasPrefix(req.URL, "http") {
		u := req.URL
		mygo.RunOnMain(func() { t.open(u, true) })
		return nil
	}
	return t.a.onWindowOpen(req)
}

// focusPage shows the tab of page p (a notification was clicked).
func (t *tabSet) focusPage(p *mygo.Page) bool {
	t.mu.Lock()
	idx := -1
	for i, tb := range t.list {
		if tb.page == p {
			idx = i
		}
	}
	t.mu.Unlock()
	if idx < 0 {
		return false
	}
	t.a.showMain()
	mygo.RunOnMain(func() { t.show(idx, true) })
	return true
}

// ---- view ----

var (
	tabPinnedStyle   = style.Of(style.Width(tabPinW), style.NoShrink(true), style.Justify(style.Center))
	tabNormalStyle   = style.Of(style.Grow(1), style.MinWidth(tabMinW), style.MaxWidth(tabMaxW), style.Padding(0, 6, 0, 10))
	tabActiveStyle   = style.Of(style.Background(style.Palette.Background), style.BorderWidth(0.5), style.BorderColor(style.Palette.Border))
	tabInactiveStyle = style.Of(style.Hover(style.Background(style.Palette.SurfaceHover)))
)

func (t *tabSet) viewFn() {
	c := ui.Current()
	titleBar := c.TitleBar()
	left := float32(8)
	if runtime.GOOS == "darwin" && !t.a.cfg.Window.Fullscreen {
		left = tabTrafficPad
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
		bar := ui.Row().Key("tabbar").Style(
			style.Width(style.Fill),
			style.Height(tabBarH),
			style.NoShrink(true),
			style.Gap(4),
			style.Align(style.Center),
			style.Padding(func() style.Edges { return style.Pad(0, 8+titleBar.Get().Right, 0, left) }),
			style.Background(style.Palette.Surface),
		).DragWindow().Role(ui.RoleTabList).Label("Tabs")
		bar.Children(func() {
			ui.For(t.listSig, func(tb *tab) int { return tb.id }, func(tb *tab) {
				t.tabItem(tb)
			})
			plus := ui.Box().Key("new").Style(
				style.Width(26),
				style.Height(26),
				style.Radius(7),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			).Role(ui.RoleButton).Label("New Tab").Tooltip("New Tab").Focusable()
			plus.Children(func() { ui.Text("+").Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted)) })
			plus.OnClick(func() {
				t.newTab()
			})
			ui.Spacer()
			// Settings: a gear the size of New Tab, centred in the bar,
			// as the group rail's.
			set := ui.Box().Key("settings").Style(
				style.Width(26),
				style.Height(26),
				style.Radius(7),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
				style.TextColor(style.Palette.TextMuted),
				style.Hover(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.Text)),
			).Role(ui.RoleButton).Label("Settings").Tooltip("Settings…").Focusable()
			set.Children(func() { ui.Icon(settingsGlyph).Style(style.FontSize(15)) })
			set.OnClick(func() {
				t.a.openSettings()
			})
		})
		// OnWindowDoubleClick, not double-click: the latter makes the bar a
		// button, and a button never moves the window.
		bar.OnWindowDoubleClick(func() {
			t.newTab()
		})
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
		pageBox := ui.Box().Key("page").Style(style.Grow(1), style.Width(style.Fill))
		pageBox.Children(func() {
			ui.DynamicOn(t.glSig.Get, func(gl *glance) {
				if gl != nil {
					gl.draw(pageBox, func() {
						ui.DynamicOn(t.activeView.Get, func(v *mygo.WebView) {
							if v != nil {
								ui.WebView(v).Style(style.Width(style.Fill), style.Height(style.Fill))
							}
						})
					})
					return
				}
				ui.DynamicOn(t.activeView.Get, func(v *mygo.WebView) {
					if v != nil {
						ui.WebView(v).Style(style.Width(style.Fill), style.Height(style.Fill))
					} else {
						ui.Spacer()
					}
				})
			})
		})
		t.a.drawDownloadNotice()
	})
}

func tabKey(id int) string { return "t" + itoa(id) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// tabItem draws one tab: favicon, title and (hovered or shown) a close
// button; a pinned tab is its icon alone.
func (t *tabSet) tabItem(tb *tab) {
	c := ui.Current()
	hovered := ui.NewSignal(false)
	isActive := func() bool { return t.activeID.Get() == tb.id }
	titleText := func() string {
		title := tb.titleSig.Get()
		if title == "" {
			title = hostOf(tb.url)
		}
		if title == "" {
			title = "New Tab"
		}
		return title
	}
	item := ui.Row().Key(tabKey(tb.id)).Style(
		style.Height(28),
		style.Radius(7),
		style.Gap(7),
		style.Align(style.Center),
		style.Cursor(style.CursorDefault),
		style.Dynamic(func() style.Attr {
			if tb.pinnedSig.Get() {
				return tabPinnedStyle
			}
			return tabNormalStyle
		}),
		style.Dynamic(func() style.Attr {
			if isActive() {
				return tabActiveStyle
			}
			return tabInactiveStyle
		}),
	).Role(ui.RoleTab).AccessSelected(isActive).
		Label(titleText).Tooltip(titleText).Focusable().
		OnHover(func(in bool) { hovered.Set(in) })
	item.Children(func() {
		ui.Show(func() bool { return tb.iconSig.Get() != nil }, func() {
			ui.Image(tb.iconSig).Style(style.Width(16), style.Height(16), style.Radius(3))
		}, func() {
			ui.Box().Style(
				style.Width(16),
				style.Height(16),
				style.Radius(4),
				style.Background(func() style.Color {
					th := c.Theme()
					return th.Accent.Mix(th.Surface, 0.7)
				}),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Children(func() {
				ui.Text(func() string { return initial(titleText()) }).Style(
					style.FontSize(10),
					style.FontWeight(style.Bold),
					style.TextColor(style.Palette.Accent),
				)
			})
		})
		ui.Show(tb.pinnedSig.Get, func() {
			ui.Show(func() bool {
				_ = t.badgeGen.Get()
				return tb.page != nil && t.a.badges != nil && t.a.badges.pageLabel(tb.page) != ""
			}, func() {
				ui.Box().Style(
					style.Position(style.Absolute),
					style.Right(2),
					style.Top(2),
					style.Width(7),
					style.Height(7),
					style.Radius(3.5),
					style.Background(style.RGB(235, 64, 52)),
				)
			})
		}, func() {
			ui.Text(titleText).Style(
				style.FontSize(12),
				style.TextColor(func() style.Color {
					if isActive() {
						return style.Palette.Text
					}
					return style.Palette.TextMuted
				}),
				style.SingleLine(true),
				style.Grow(1),
				style.MinWidth(0),
			)
			ui.Show(func() bool { return hovered.Get() || isActive() }, func() {
				x := ui.Box().Key("x").Style(
					style.Width(18),
					style.Height(18),
					style.Radius(5),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.NoShrink(true),
					style.Hover(style.Background(style.Palette.SurfacePressed)),
				).Role(ui.RoleButton).Label("Close Tab")
				x.Children(func() { ui.Text("×").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted)) })
				x.OnClick(func() {
					if idx := t.indexOf(tb); idx >= 0 {
						t.close(idx, false)
					}
				})
			})
		})
	})
	item.OnClick(func() {
		if idx := t.indexOf(tb); idx >= 0 {
			t.show(idx, true)
		}
	})
	item.ContextMenu(func(menu *ui.Menu) {
		pinned := tb.pinnedSig.Peek()
		label := "Pin Tab"
		if pinned {
			label = "Unpin Tab"
		}
		menu.Item(label).OnClick(func() {
			if idx := t.indexOf(tb); idx >= 0 {
				t.togglePin(idx)
			}
		})
		menu.Item("Duplicate Tab").OnClick(func() {
			idx := t.indexOf(tb)
			if idx < 0 {
				return
			}
			u := tb.url
			if tb.page != nil {
				u = tb.page.URL()
			}
			t.mu.Lock()
			d := t.newTabItem(u, "", false)
			t.list = append(t.list[:idx+1], append([]*tab{d}, t.list[idx+1:]...)...)
			t.mu.Unlock()
			t.show(idx+1, true)
		})
		menu.Item("Reload").OnClick(func() {
			if tb.page != nil {
				tb.page.Reload()
			}
		})
		menu.Separator()
		menu.Item("Close Tab").OnClick(func() {
			if idx := t.indexOf(tb); idx >= 0 {
				t.close(idx, false)
			}
		})
		t.mu.Lock()
		n := len(t.list)
		t.mu.Unlock()
		menu.Item("Close Other Tabs").Disabled(n < 2).OnClick(func() {
			if idx := t.indexOf(tb); idx >= 0 {
				t.closeOthers(idx)
			}
		})
	})
}

// ---- menu ----

// tabMenuItems are the File menu's tab commands.
func (a *App) tabMenuItems() []*mygo.MenuItem {
	on := func(fn func(t *tabSet)) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			a.mu.Lock()
			t := a.tabs
			a.mu.Unlock()
			if t == nil {
				a.showMain()
				return
			}
			fn(t)
		}
	}
	active := func(t *tabSet) int { t.mu.Lock(); defer t.mu.Unlock(); return t.active }
	return []*mygo.MenuItem{
		{Label: "New Tab", Accelerator: a.acc("CmdOrCtrl+T"), Click: on(func(t *tabSet) { t.newTab() })},
		{Label: "Reopen Closed Tab", Accelerator: a.acc("CmdOrCtrl+Shift+T"), Click: on(func(t *tabSet) { t.reopen() })},
		{Label: "Pin Tab", Click: on(func(t *tabSet) { t.togglePin(active(t)) })},
		mygo.Separator(),
		{Label: "Close Tab", Accelerator: a.acc("CmdOrCtrl+W"), Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			a.mu.Lock()
			t := a.tabs
			a.mu.Unlock()
			if t == nil || (w != nil && w != t.window()) {
				if w != nil {
					w.Close() // a popup or another window: ⌘W closes it
				}
				return
			}
			t.close(active(t), true)
		}},
		{Label: "Close Window", Accelerator: a.acc("CmdOrCtrl+Shift+W"), Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			if w != nil {
				w.Close()
			}
		}},
	}
}

// tabSwitchItems are the View menu's tab switching (⌘1…⌘9, ⌃Tab).
func (a *App) tabSwitchItems() []*mygo.MenuItem {
	on := func(fn func(t *tabSet)) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			a.mu.Lock()
			t := a.tabs
			a.mu.Unlock()
			if t != nil {
				fn(t)
			}
		}
	}
	items := []*mygo.MenuItem{mygo.Separator(),
		{Label: "Show Next Tab", Accelerator: a.acc("Ctrl+Tab"), Click: on(func(t *tabSet) { t.step(+1) })},
		{Label: "Show Previous Tab", Accelerator: a.acc("Ctrl+Shift+Tab"), Click: on(func(t *tabSet) { t.step(-1) })},
	}
	for i := 0; i < 9; i++ {
		i := i
		items = append(items, &mygo.MenuItem{Label: "Tab " + itoa(i+1), Accelerator: a.acc("CmdOrCtrl+" + itoa(i+1)), Hidden: true,
			Click: on(func(t *tabSet) {
				t.mu.Lock()
				n := len(t.list)
				t.mu.Unlock()
				if i == 8 {
					t.show(n-1, true) // ⌘9 is the last tab, as in browsers
				} else if i < n {
					t.show(i, true)
				}
			})})
	}
	return items
}
