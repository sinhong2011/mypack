//go:build !mypack_lite

package app

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/runtime/navigation"
)

// Glance (window.glance, runtime 1.0.13, full tier), after Zen Browser's: a
// modifier-click on a link (Alt/Option by default) opens it in a card floating
// over the page instead of navigating away. The card springs out of the
// link along a short arc to 80% of the page's width while the page behind
// shrinks a little and fades; closing (Escape, a click beside the card,
// the close button) sends it back into the link. Expanding it makes it the
// page: a tab of its own in a tabbed window, else the window's page.
//
// The motion is Zen's (src/zen/glance/ZenGlanceManager.mjs): the card is a
// web view laid out at its final size and drawn scaled and moved, so the
// page inside never reflows while it flies; its centre follows a parabola
// whose height is 40% of the distance, at most 30 points and never more
// than 60% of the room above or below; the opening follows a spring with a
// little bounce (0.2), the closing an ease-out (1 - (1 - t)^6), both about
// 350 ms; the page behind goes to 97% and 30% opacity on the same spring.
// With Reduce Motion everything jumps to its end.
//
// The glanced page is a hole until it paints: the web view punches through
// the card, and nothing has drawn there yet. Until it has, the card is
// frosted glass — a milky wash, a pane of glass, a light drifting across —
// and once the page has painted the glass clears, the light sweeping
// through as it goes.

const (
	glanceBackScale   = 0.97
	glanceBackOpacity = 0.3
	glanceArcMax      = 30
	glanceArcRatio    = 0.4
	glanceMargin      = 10 // between the card and the top and bottom of the page area
	glanceButtonsW    = 56 // the room the buttons beside the card need
	glanceRadius      = 10
	glanceButton      = 34
	glanceRecentClick = 2 * time.Second
	glanceFrostDelay  = 120 * time.Millisecond // let the page paint under the glass
	glanceFrostTime   = 720 * time.Millisecond // the glass clearing
	glanceFrostWait   = 8 * time.Second        // a page that never finishes still appears
	glanceSheenTime   = 2800 * time.Millisecond
)

// glanceFrostEase leaves the glass where it is, then lets it clear:
// almost still for the first stretch, then an ease-out.
func glanceFrostEase(t float32) float32 {
	const hold = 0.28
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	if t < hold {
		return t * (0.08 / hold)
	}
	u := (t - hold) / (1 - hold)
	u = 1 - (1-u)*(1-u)*(1-u)
	return 0.08 + u*0.92
}

// glanceRect is a box in the page area's DIPs.
type glanceRect struct{ X, Y, W, H float32 }

func (r glanceRect) center() (float32, float32) { return r.X + r.W/2, r.Y + r.H/2 }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func lerpRect(a, b glanceRect, t float32) glanceRect {
	return glanceRect{lerp(a.X, b.X, t), lerp(a.Y, b.Y, t), lerp(a.W, b.W, t), lerp(a.H, b.H, t)}
}

// glanceMotion is how the card moves (window.glance.animation): the
// length of its motion, the bounce of its opening spring, or none.
type glanceMotion struct {
	d      time.Duration
	bounce float64
	off    bool
}

func motionOf(animation string) glanceMotion {
	switch animation {
	case "quick":
		return glanceMotion{d: 220 * time.Millisecond, bounce: 0.1}
	case "relaxed":
		return glanceMotion{d: 500 * time.Millisecond, bounce: 0.25}
	case "off":
		return glanceMotion{d: 0, off: true}
	}
	return glanceMotion{d: 350 * time.Millisecond, bounce: 0.2} // Zen's
}

// glanceCard is where the card rests in a page area of w by h (top is
// covered by a strip laid over the page, glass), frac of its width wide.
func glanceCard(w, h, top, frac float32) glanceRect {
	// The card takes frac of the width, inside the margins; where that
	// leaves no room beside it, the buttons sit over its corner
	// (drawButtons).
	cw := min(w*frac, w-2*glanceMargin)
	ch := max(h-top-2*glanceMargin, 1)
	return glanceRect{(w - cw) / 2, top + glanceMargin, max(cw, 1), ch}
}

// glanceFrame is the card's box at progress p (0 the link, 1 the card;
// above 1 while the spring overshoots) on its way from from to to, in a
// page area areaH high: its size grows straight and its centre follows
// Zen's arc.
func glanceFrame(from, to glanceRect, p, areaH float32) glanceRect {
	sx, sy := from.center()
	ex, ey := to.center()
	w := lerp(from.W, to.W, p)
	h := lerp(from.H, to.H, p)
	dist := float32(math.Hypot(float64(ex-sx), float64(ey-sy)))
	above := min(sy, ey)
	below := areaH - max(sy, ey)
	down := below > above
	room := above
	if down {
		room = below
	}
	arc := max(min(dist*glanceArcRatio, glanceArcMax, room*0.6), 0)
	if !down {
		arc = -arc
	}
	k := 2*p - 1
	x := lerp(sx, ex, p)
	y := lerp(sy, ey, p) + arc*(1-k*k)
	return glanceRect{x - w/2, y - h/2, w, h}
}

// glanceOut is the closing curve: Zen's "easeOutCubic", 1 - (1 - t)^6.
func glanceOut(t float32) float32 {
	u := 1 - t
	u3 := u * u * u
	return 1 - u3*u3
}

// glance phases.
const (
	glanceIdle = iota
	glanceOpen
	glanceClosing
	glanceExpanding
)

// glance is the glance of one window. Its fields are the main thread's,
// apart from host, which the window's owner sets once.
type glance struct {
	a   *App
	win *mygo.Window

	// host is the window's page area: the page a click came from shows
	// in it, and expand makes the glance the page.
	host glanceHost

	phase   *ui.Signal[int]
	gen     *ui.Signal[int] // a new glance restarts the motion
	view    *ui.Signal[*mygo.WebView]
	url     *ui.Signal[string]
	from    *ui.Signal[glanceRect] // the link
	tint    *ui.Signal[shellTint]  // the glanced page's background, once sampled
	copied  *ui.Signal[bool]
	ready   *ui.Signal[bool] // the glanced page has painted; the frost may clear
	loadGen int              // the navigation the frost is waiting on (main thread)

	page  *mygo.Page
	owner *mygo.Page // the page the glance was opened from
	card  glanceRect // where the card rests (last frame)
	area  glanceRect // the page area (last frame)

	copyTimer *time.Timer

	mu         sync.Mutex
	glancePage *mygo.Page          // page, for other goroutines
	adopted    map[*mygo.Page]bool // glance pages that became pages of the host
}

// glanceHost is what a window's layout does for its glance.
type glanceHost interface {
	// expand makes the glance page the window's; it reports whether the
	// host took the web view (else the glance destroys it).
	expand(g *glance, v *mygo.WebView, url string) bool
	// shownPage is the page shown under the glance.
	shownPage() *mygo.Page
	// topInset is the height of a strip laid over the top of the page.
	topInset() float32
	// pageTint is the colour the host's page paints at its top, if known:
	// the card's colour until the glanced page's own is known.
	pageTint() (style.Color, bool)
}

func (a *App) glanceOn() bool {
	return a.cfg.Window.Glance.Enabled && !a.framelessBar() && a.group == nil
}

func (a *App) newGlance(w *mygo.Window, host glanceHost) *glance {
	g := &glance{
		a:       a,
		win:     w,
		host:    host,
		phase:   ui.NewSignal(glanceIdle),
		gen:     ui.NewSignal(0),
		view:    ui.NewSignal[*mygo.WebView](nil),
		url:     ui.NewSignal(""),
		from:    ui.NewSignal(glanceRect{}),
		tint:    ui.NewSignal(shellTint{}),
		copied:  ui.NewSignal(false),
		ready:   ui.NewSignal(false),
		adopted: map[*mygo.Page]bool{},
	}
	a.mu.Lock()
	a.glances = append(a.glances, g)
	a.mu.Unlock()
	w.OnClosed(func() {
		a.mu.Lock()
		for i, x := range a.glances {
			if x == g {
				a.glances = append(a.glances[:i], a.glances[i+1:]...)
				break
			}
		}
		a.mu.Unlock()
	})
	return g
}

// glanceOf finds the glance of the window showing page p, or of the glance
// showing p.
func (a *App) glanceOf(p *mygo.Page) *glance {
	if p == nil {
		return nil
	}
	a.mu.Lock()
	list := append([]*glance(nil), a.glances...)
	a.mu.Unlock()
	for _, g := range list {
		if g.owns(p) {
			return g
		}
	}
	return nil
}

// owns reports whether p is a page of g's window. Any goroutine.
func (g *glance) owns(p *mygo.Page) bool {
	if g.host != nil {
		if hp, ok := g.host.(interface{ hasPage(*mygo.Page) bool }); ok && hp.hasPage(p) {
			return true
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.glancePage == p
}

// openGlance glances at r.URL from page p. Any goroutine.
func (a *App) openGlance(p *mygo.Page, r GlanceRequest) bool {
	g := a.glanceOf(p)
	if g == nil || !isWebURL(r.URL) {
		return false
	}
	zoom := float32(1)
	if p != nil {
		if z := p.ZoomFactor(); z > 0 {
			zoom = float32(z)
		}
	}
	from := glanceRect{float32(r.X) * zoom, float32(r.Y) * zoom, float32(r.W) * zoom, float32(r.H) * zoom}
	url := r.URL
	g.win.Update(func() { g.open(p, url, from) })
	return true
}

// glanceExternal opens a link leaving the app in a glance
// (glance.externalLinks) from where the page's last click on a link was.
// It reports whether it took the link.
func (a *App) glanceExternal(p *mygo.Page, raw string) bool {
	gc := a.cfg.Window.Glance
	if !a.glanceOn() || !isWebURL(raw) {
		return false
	}
	if !gc.ExternalLinks && !a.pinnedTabPage(p) {
		// Zen glances at every link leaving the site from its Essentials
		// and pinned tabs; elsewhere only with externalLinks.
		return false
	}
	if _, routed := a.routeTarget(raw); routed {
		return false // another MyPack app owns the site
	}
	g := a.glanceOf(p)
	if g == nil {
		return false
	}
	go func() {
		r := GlanceRequest{URL: raw}
		if last, ok := lastGlanceClick(p); ok {
			r.X, r.Y, r.W, r.H = last.X, last.Y, last.W, last.H
		} else {
			// No link box: grow out of the middle of the page, as Zen does.
			r.X, r.Y = -1, -1
		}
		a.openGlance(p, r)
	}()
	return true
}

// lastGlanceClick reads the box of the link the page last saw clicked, if
// that was a moment ago.
func lastGlanceClick(p *mygo.Page) (GlanceRequest, bool) {
	if p == nil {
		return GlanceRequest{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	v, err := p.EvalContext(ctx, `(function(){var l=window.__mypackGlanceLast;return l&&Date.now()-l.t<`+itoa(int(glanceRecentClick/time.Millisecond))+`?JSON.stringify(l):''})()`)
	s, _ := v.(string)
	if err != nil || s == "" {
		return GlanceRequest{}, false
	}
	var r GlanceRequest
	if json.Unmarshal([]byte(s), &r) != nil {
		return GlanceRequest{}, false
	}
	return r, true
}

// open shows url in the glance, coming out of from (the link, in page
// DIPs). Main thread.
func (g *glance) open(owner *mygo.Page, url string, from glanceRect) {
	if g.phase.Peek() == glanceExpanding {
		return
	}
	if owner != nil && owner == g.page && g.phase.Peek() == glanceOpen {
		// A glance from the glance: it goes there. The page blanks while
		// the next one loads, so the frost comes back over it.
		g.holdFrost()
		if err := g.page.LoadURL(url); err != nil {
			log.Printf("mypack-runtime: glance: %v", err)
			g.ready.Set(true)
		}
		g.url.Set(url)
		return
	}
	if g.view.Peek() != nil {
		g.drop() // a glance closing, or another one: the new one takes its place
	}
	g.holdFrost()
	v, err := g.newView(url)
	if err != nil {
		log.Printf("mypack-runtime: glance: %v", err)
		g.ready.Set(true)
		g.a.openLink(url)
		return
	}
	top := g.host.topInset()
	if from.X < 0 || from.Y < 0 {
		cx, cy := g.area.center()
		from = glanceRect{cx, cy, 0, 0}
	} else {
		from.Y += top
	}
	from.W, from.H = max(from.W, 8), max(from.H, 8)
	g.page, g.owner = v.Page(), owner
	g.mu.Lock()
	g.glancePage = g.page
	g.mu.Unlock()
	tc, th := g.host.pageTint()
	g.view.Set(v)
	g.url.Set(url)
	g.from.Set(from)
	g.tint.Set(shellTint{color: tc, have: th})
	g.gen.Set(g.gen.Peek() + 1)
	g.phase.Set(glanceOpen)
	log.Printf("mypack-runtime: glance: open host=%s", hostOf(url))
	v.Focus()
}

// newView makes the glance's web view: the app's session and preload (a
// modifier-click inside it glances there), every http(s) link followed in
// place, other schemes handed to the system.
func (g *glance) newView(url string) (*mygo.WebView, error) {
	a := g.a
	wo := mygo.WebViewOptions{URL: url, Page: a.pageOptions(), BackgroundColor: a.cfg.Window.Background}
	if a.glassWebView() {
		wo.Transparent = true
		wo.BackgroundColor = ""
	}
	v, err := g.win.NewWebView(wo)
	if err != nil && wo.BackgroundColor != "" {
		wo.BackgroundColor = ""
		v, err = g.win.NewWebView(wo)
	}
	if err != nil {
		return nil, err
	}
	p := v.Page()
	g.mu.Lock()
	g.glancePage = p
	g.mu.Unlock()
	p.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if g.isAdopted(p) {
			return // the host's own handlers decide now
		}
		if strings.HasPrefix(e.URL, "http:") || strings.HasPrefix(e.URL, "https:") || strings.HasPrefix(e.URL, "about:") || strings.HasPrefix(e.URL, "blob:") || strings.HasPrefix(e.URL, "data:") {
			return
		}
		e.PreventDefault()
		if e.UserInitiated && a.policy.Navigate(e.URL, true) == navigation.OS {
			openExternal(e.URL)
		}
	})
	p.OnDidNavigate(func(u string) {
		if g.isAdopted(p) {
			return
		}
		g.win.Update(func() {
			if g.page != p && !g.isGlancePage(p) {
				return
			}
			g.url.Set(u)
			// A new document blanks the card again.
			g.holdFrost()
		})
	})
	p.OnDidFinishLoad(func() {
		if g.isAdopted(p) {
			return
		}
		g.releaseFrost(p)
	})
	sample := func() {
		go func() {
			v, err := p.Eval(sampleJS)
			str, _ := v.(string)
			col, ok := parseRGB(str)
			if err != nil || !ok {
				return
			}
			g.win.Update(func() {
				if g.page == p {
					g.tint.Set(shellTint{color: col, have: true})
				}
			})
		}()
	}
	p.OnDOMReady(sample)
	p.OnDidFinishLoad(sample)
	// A page that finished before the handlers were in place (a cached
	// document, during NewWebView) never fires them. Its readyState
	// still says so.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		v, err := p.EvalContext(ctx, `(function(){return document.readyState==="complete"?String(location.href):""})()`)
		s, _ := v.(string)
		// about:blank is the empty document a view starts on, not the page.
		if err != nil || s == "" || s == "about:blank" {
			return
		}
		g.releaseFrost(p)
	}()
	p.SetWindowOpenHandler(a.onWindowOpen)
	p.SetPermissionHandler(a.onPermission)
	p.SetAuthHandler(func(req mygo.AuthRequest) mygo.AuthResponse { return a.onAuth(g.win, req) })
	return v, nil
}

func (g *glance) isAdopted(p *mygo.Page) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.adopted[p]
}

// isGlancePage reports whether p is the page the frost belongs to. Main
// thread. glancePage is set as the view is made, before open stores page.
func (g *glance) isGlancePage(p *mygo.Page) bool {
	if p == nil {
		return false
	}
	if g.page == p {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.glancePage == p
}

// holdFrost covers the card until this navigation paints. A later one
// cancels the wait. Main thread.
func (g *glance) holdFrost() {
	g.loadGen++
	gen := g.loadGen
	g.ready.Set(false)
	time.AfterFunc(glanceFrostWait, func() {
		g.win.Update(func() {
			if g.loadGen == gen {
				g.ready.Set(true)
			}
		})
	})
}

// releaseFrost lets the glass clear once p has finished loading and had
// a beat to paint, unless a newer navigation is the one showing. Any
// goroutine.
func (g *glance) releaseFrost(p *mygo.Page) {
	g.win.Update(func() {
		if g.isAdopted(p) || !g.isGlancePage(p) {
			return
		}
		gen := g.loadGen
		time.AfterFunc(glanceFrostDelay, func() {
			g.win.Update(func() {
				if g.loadGen != gen || g.isAdopted(p) || !g.isGlancePage(p) {
					return
				}
				g.ready.Set(true)
			})
		})
	})
}

// close sends the glance back into its link. Main thread.
func (g *glance) close() {
	if g.phase.Peek() != glanceOpen {
		return
	}
	g.phase.Set(glanceClosing)
	g.backstop(glanceClosing, g.motion().d)
	log.Printf("mypack-runtime: glance: close")
	if p := g.host.shownPage(); p != nil {
		if v := p.WebView(); v != nil {
			v.Focus()
		}
	}
}

// expandNow makes the glance the page. Main thread.
func (g *glance) expandNow() {
	if g.phase.Peek() != glanceOpen {
		return
	}
	g.phase.Set(glanceExpanding)
	g.backstop(glanceExpanding, g.motion().d*5/7)
}

// backstop ends a motion of phase that should be over after d, in case
// the window stopped drawing frames on the way (hidden, minimized). Main
// thread.
func (g *glance) backstop(phase int, d time.Duration) {
	gen := g.gen.Peek()
	time.AfterFunc(d+400*time.Millisecond, func() {
		g.win.Update(func() {
			if g.gen.Peek() != gen || g.phase.Peek() != phase {
				return
			}
			if phase == glanceClosing {
				g.drop()
			} else {
				g.finishExpand()
			}
		})
	})
}

// finishExpand hands the web view to the host once the card fills the
// page area. Main thread.
func (g *glance) finishExpand() {
	v, url := g.view.Peek(), g.url.Peek()
	g.mu.Lock()
	g.adopted[g.page] = true
	g.mu.Unlock()
	if g.host.expand(g, v, url) {
		g.view.Set(nil) // the host's now
	}
	g.drop()
}

// drop removes the glance at once. Main thread.
func (g *glance) drop() {
	if v := g.view.Peek(); v != nil {
		v.Destroy()
	}
	g.mu.Lock()
	g.glancePage = nil
	g.mu.Unlock()
	g.page, g.owner = nil, nil
	g.view.Set(nil)
	g.phase.Set(glanceIdle)
}

func (g *glance) motion() glanceMotion { return motionOf(g.a.cfg.Window.Glance.EffectiveAnimation()) }

var glanceBtnStyle = style.Of(
	style.Width(glanceButton),
	style.Height(glanceButton),
	style.Radius(glanceButton/2),
	style.Align(style.Center),
	style.Justify(style.Center),
	style.Background(style.LightDark(style.RGB(28, 28, 28), style.RGB(226, 226, 226))),
	style.TextColor(style.LightDark(style.RGB(255, 255, 255), style.RGB(28, 28, 28))),
	style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 12, Spread: 1, Color: style.RGBA(0, 0, 0, 0.07)}),
	style.Hover(style.Background(style.LightDark(style.RGB(41, 41, 41), style.RGB(204, 204, 204))), style.Scale(1.02)),
	style.Pressed(style.Background(style.LightDark(style.RGB(41, 41, 41), style.RGB(204, 204, 204))), style.Scale(0.98)),
)

// draw lays out the page area: the host's page (built by page, filling
// its box) and, over it, the glance. el is the page area's element, whose
// Children closure calls draw. Main thread.
func (g *glance) draw(el ui.Element, page func()) {
	c := ui.Current()
	elSize := el.Size()
	areaRect := func() glanceRect {
		sz := elSize.Get()
		if sz.Width > 0 && sz.Height > 0 {
			return glanceRect{0, 0, sz.Width, sz.Height}
		}
		return g.area
	}
	cardRect := func() glanceRect {
		ar := areaRect()
		top := g.host.topInset()
		gc := g.a.cfg.Window.Glance
		return glanceCard(ar.W, ar.H, top, float32(gc.EffectiveWidth())/100)
	}
	ui.Watch(areaRect, func(ar, _ glanceRect) {
		if ar.W > 0 && ar.H > 0 {
			g.area = ar
			top := g.host.topInset()
			gc := g.a.cfg.Window.Glance
			g.card = glanceCard(ar.W, ar.H, top, float32(gc.EffectiveWidth())/100)
		}
	})

	pAnim := ui.NewAnimated(0, ui.Animation{})
	backAnim := ui.NewAnimated(0, ui.Animation{})
	exAnim := ui.NewAnimated(0, ui.Animation{})
	btnAnim := ui.NewAnimated(0, ui.Animation{})
	fadeAnim := ui.NewAnimated(0, ui.Animation{})
	frost := ui.NewAnimated(1, ui.Animation{})
	sheen := ui.NewAnimated(0, ui.Animation{})
	g.watchFrost(c, frost, sheen)

	type glancePhaseState struct {
		phase int
		gen   int
	}
	ui.Watch(func() glancePhaseState {
		return glancePhaseState{phase: g.phase.Get(), gen: g.gen.Get()}
	}, func(cur, prev glancePhaseState) {
		m := g.motion()
		off := m.off
		reduce := c.Preferences().ReduceMotion || off
		d := max(m.d, time.Millisecond)
		if cur.gen != prev.gen && cur.phase == glanceOpen {
			pAnim.Jump(0)
			backAnim.Jump(0)
			exAnim.Jump(0)
			btnAnim.Jump(0)
			fadeAnim.Jump(0)
		}
		spring := ui.Animation{Spring: ui.SpringOptions{Duration: d, Bounce: m.bounce}}
		var pT, bT, eT, uT, fT float32
		pA := spring
		bA := spring
		uA := ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond}, Delay: max(d-200*time.Millisecond, 0), NonMotion: true}
		fA := ui.Animation{Duration: d / 4, Ease: ui.EaseInOut, NonMotion: true}
		eA := ui.Animation{Duration: d * 5 / 7, Ease: ui.EaseInOut}
		switch cur.phase {
		case glanceIdle:
			pAnim.Jump(0)
			backAnim.Jump(0)
			exAnim.Jump(0)
			btnAnim.Jump(0)
			fadeAnim.Jump(0)
			return
		case glanceOpen:
			pT, bT, uT, fT = 1, 1, 1, 1
		case glanceClosing:
			pT, bT, uT, fT = 0, 0, 0, 0
			pA = ui.Animation{Duration: d, Ease: glanceOut}
			bA = ui.Animation{Spring: ui.SpringOptions{Duration: d * 2 / 3}}
			uA = ui.Animation{Duration: 120 * time.Millisecond, NonMotion: true}
			fA = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseInOut, NonMotion: true}
		case glanceExpanding:
			pT, bT, eT, uT, fT = 1, 0, 1, 0, 1
			bA = ui.Animation{Duration: d * 5 / 7, Ease: ui.EaseInOut}
			uA = ui.Animation{Duration: 120 * time.Millisecond, NonMotion: true}
		}
		if off {
			pAnim.Jump(pT)
			backAnim.Jump(bT)
			exAnim.Jump(eT)
			btnAnim.Jump(uT)
			fadeAnim.Jump(fT)
			return
		}
		if reduce {
			pAnim.Jump(pT)
			exAnim.Jump(eT)
		} else {
			pAnim.Animate(pT, pA)
			exAnim.Animate(eT, eA)
		}
		backAnim.Animate(bT, bA)
		btnAnim.Animate(uT, uA)
		fadeAnim.Animate(fT, fA)
	})

	// The motion ends: a closed glance goes, an expanded one becomes the page.
	type settleState struct {
		phase int
		gen   int
		done  bool
	}
	ui.Watch(func() settleState {
		ph := g.phase.Get()
		gen := g.gen.Get()
		m := g.motion()
		reduce := c.Preferences().ReduceMotion || m.off
		switch ph {
		case glanceClosing:
			p := pAnim.Get()
			return settleState{phase: ph, gen: gen, done: reduce || (p <= 0.001 && pAnim.Settled())}
		case glanceExpanding:
			ex := exAnim.Get()
			return settleState{phase: ph, gen: gen, done: reduce || (ex >= 0.999 && exAnim.Settled())}
		default:
			return settleState{phase: ph, gen: gen, done: false}
		}
	}, func(cur, _ settleState) {
		if !cur.done || g.gen.Peek() != cur.gen || g.phase.Peek() != cur.phase {
			return
		}
		if cur.phase == glanceClosing {
			g.drop()
		} else if cur.phase == glanceExpanding {
			g.finishExpand()
		}
	})

	// The card is the glanced page's colour (Zen's is the page's own
	// background), so a white page never flies out of a dark card.
	cardBg := func() style.Color {
		if t := g.tint.Get(); t.have {
			return t.color
		}
		return style.Palette.Background
	}

	pg := ui.Box().Key("gl-page").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Dynamic(func() style.Attr {
			back := backAnim.Get()
			if back <= 0.001 {
				return style.Attr{}
			}
			return style.Scale(lerp(1, glanceBackScale, back))
		}),
	)
	pg.Children(func() {
		page()
		ui.Show(func() bool { return backAnim.Get() > 0.001 }, func() {
			// Zen fades the page to 30% over its toolbar. A native
			// web view does not take a fractional opacity well, so
			// the toolbar's colour is laid over the page instead,
			// at 70%: the same blend.
			ui.Box().Key("gl-dim").Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Background(func() style.Color {
					under := style.RGB(226, 226, 230)
					if c.Theme().Dark {
						under = style.RGB(30, 30, 33)
					}
					return withAlpha(under, (1-glanceBackOpacity)*backAnim.Get())
				}),
			)
		})
	})

	ui.Show(func() bool { return g.phase.Get() != glanceIdle && g.view.Get() != nil }, func() {
		ui.Show(func() bool { return g.phase.Get() == glanceOpen }, func() {
			// A click beside the card closes it; so does Escape, wherever
			// the focus is.
			ui.Box().Key("gl-backdrop").Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			).Label("Close Glance").OnClick(g.close)
			ui.Shortcut(0, ui.KeyEscape, g.close)
		})

		type frameGeom struct {
			f      glanceRect
			rest   glanceRect
			area   glanceRect
			radius float32
			sx, sy float32
			atRest bool
		}
		geom := ui.NewMemo(func() frameGeom {
			ar := areaRect()
			top := g.host.topInset()
			card := cardRect()
			ex := exAnim.Get()
			p := pAnim.Get()
			full := glanceRect{0, top, ar.W, max(ar.H-top, 1)}
			rest := lerpRect(card, full, ex)
			f := glanceFrame(g.from.Get(), rest, p, ar.H)
			radius := lerp(glanceRadius, 0, ex)
			sx, sy := f.W/max(rest.W, 1), f.H/max(rest.H, 1)
			atRest := (sx == 1 && sy == 1) || (math.Abs(float64(sx-1)) <= 0.0005 && math.Abs(float64(sy-1)) <= 0.0005)
			return frameGeom{f: f, rest: rest, area: ar, radius: radius, sx: sx, sy: sy, atRest: atRest}
		})

		// The card's background, its web view and the veil over it are
		// siblings, each placed where the card is and scaled about its
		// top-left corner. A web view inside a transformed box is clipped
		// in that box's own coordinates, which cut the page short of the
		// card's bottom; placed directly, it is clipped by the page area.
		placeAttr := style.Dynamic(func() style.Attr {
			gm := geom.Get()
			if !gm.atRest {
				// Only while it flies: at rest the card has no transform.
				return style.Of(
					style.Position(style.Absolute),
					style.Left(gm.f.X),
					style.Top(gm.f.Y),
					style.Width(gm.rest.W),
					style.Height(gm.rest.H),
					style.Radius(gm.radius),
					style.Origin(0, 0),
					style.ScaleX(max(gm.sx, 0.001)),
					style.ScaleY(max(gm.sy, 0.001)),
				)
			}
			return style.Of(
				style.Position(style.Absolute),
				style.Left(gm.f.X),
				style.Top(gm.f.Y),
				style.Width(gm.rest.W),
				style.Height(gm.rest.H),
				style.Radius(gm.radius),
			)
		})

		ui.Box().Key("gl-card").Style(
			placeAttr,
			style.Background(cardBg),
			style.Dynamic(func() style.Attr {
				ex := exAnim.Get()
				if ex >= 0.999 {
					return style.Shadow(style.BoxShadow{})
				}
				// Zen's big shadow: centred and soft. One dropped below the
				// card read as a dark band under it on the dimmed page.
				return style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 18, Spread: 0, Color: style.RGBA(0, 0, 0, 0.22*(1-ex))})
			}),
		)

		ui.DynamicOn(func() struct {
			v      *mygo.WebView
			atRest bool
		} {
			return struct {
				v      *mygo.WebView
				atRest bool
			}{v: g.view.Get(), atRest: geom.Get().atRest}
		}, func(st struct {
			v      *mygo.WebView
			atRest bool
		}) {
			if st.v == nil {
				return
			}
			if st.atRest {
				// At rest the web view is laid out, not placed: a layer over
				// the page area padded to the card, the web view filling it.
				// Placed absolutely at a size, a web view lost the bottom of
				// its page on macOS. The layer takes the clicks beside the
				// card (its padding) and closes the glance, as the backdrop
				// under it does while the card flies.
				layer := ui.Box().Key("gl-rest").Style(
					style.Position(style.Absolute),
					style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.Padding(func() style.Edges {
						gm := geom.Get()
						return style.Pad(gm.f.Y, max(gm.area.W-gm.f.X-gm.f.W, 0), max(gm.area.H-gm.f.Y-gm.f.H, 0), gm.f.X)
					}),
				).Label("Close Glance").OnClick(func() {
					if g.phase.Peek() == glanceOpen {
						g.close()
					}
				})
				layer.Children(func() {
					ui.WebView(st.v).Style(
						style.Width(style.Fill),
						style.Height(style.Fill),
						style.Radius(func() float32 { return geom.Get().radius }),
					)
				})
			} else {
				ui.WebView(st.v).Style(placeAttr)
			}
		})

		g.drawFrost(c, placeAttr, frost, sheen, cardBg, func() float32 { return geom.Get().radius }, func() float32 { return geom.Get().rest.H })

		ui.Show(func() bool {
			// Opening keeps the frost over the hole. Closing and expanding
			// lay the card's colour over the page as it leaves.
			return g.phase.Get() != glanceOpen && fadeAnim.Get() < 0.999
		}, func() {
			ui.Box().Key("gl-veil").Style(
				placeAttr,
				style.Background(func() style.Color {
					return withAlpha(c.Theme().Resolve(cardBg()), 1-fadeAnim.Get())
				}),
			)
		})

		ui.Show(func() bool { return btnAnim.Get() > 0.01 }, func() {
			g.drawButtons(btnAnim, func() glanceRect { return geom.Get().rest }, areaRect)
		})
	})
}

// watchFrost keeps the glass over the card until the page has painted,
// then lets it clear. The light across it loops while it waits and
// sweeps once as the glass goes.
func (g *glance) watchFrost(c *ui.Context, frost, sheen *ui.Animated) {
	reveal := ui.Animation{Duration: glanceFrostTime, Ease: glanceFrostEase, NonMotion: true}
	sweep := ui.Animation{Duration: glanceFrostTime, Ease: ui.EaseInOut, NonMotion: true}
	drift := ui.Animation{Duration: glanceSheenTime, Ease: ui.EaseInOut, NonMotion: true}
	back := ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	quiet := func() bool {
		return c.Preferences().ReduceMotion || g.motion().off
	}
	startSheen := func(a ui.Animation) {
		if quiet() {
			sheen.Jump(0)
			return
		}
		sheen.Jump(0)
		sheen.Animate(1, a)
	}
	type frostState struct {
		phase int
		gen   int
		ready bool
	}
	ui.Watch(func() frostState {
		return frostState{g.phase.Get(), g.gen.Get(), g.ready.Get()}
	}, func(cur, prev frostState) {
		if cur.phase != glanceOpen {
			if cur.phase == glanceIdle {
				frost.Jump(1)
				sheen.Jump(0)
			}
			return
		}
		fresh := cur.gen != prev.gen || prev.phase != glanceOpen
		if fresh {
			frost.Jump(1)
		}
		if !cur.ready {
			if !fresh && frost.Peek() < 0.999 {
				frost.Animate(1, back)
			}
			if fresh || prev.ready {
				startSheen(drift)
			}
			return
		}
		if g.motion().off {
			frost.Jump(0)
			sheen.Jump(0)
			return
		}
		if fresh || !prev.ready {
			if !c.Preferences().ReduceMotion {
				startSheen(sweep)
			}
			frost.Animate(0, reveal)
		}
	})
	// The drift ends at the bottom of the card; run it again while the
	// page is still loading.
	ui.Watch(func() bool {
		if g.phase.Get() != glanceOpen || g.ready.Get() || !sheen.Settled() || sheen.Get() < 1 {
			return false
		}
		return !quiet()
	}, func(loop, _ bool) {
		if !loop {
			return
		}
		sheen.Jump(0)
		sheen.Animate(1, drift)
	})
}

// drawFrost paints the frosted glass over the card: an opaque wash, so
// the unloaded page is not a hole, a light from above, the glass, and a
// soft band that travels across it. The whole pane fades once the page
// has painted. It takes no pointer, so the page and the click beside
// the card do.
func (g *glance) drawFrost(c *ui.Context, place style.Attr, frost, sheen *ui.Animated, wash func() style.Color, radius, span func() float32) {
	ui.Show(func() bool { return frost.Get() > 0.01 }, func() {
		pane := ui.Box().Key("gl-frost").Style(
			place,
			style.Overflow(style.Clip),
			ui.LiveOpacity(frost),
		).IgnoreInput(true).AccessHidden(true)
		pane.Children(func() {
			ui.Box().Key("gl-frost-wash").Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Background(func() style.Color {
					// A little off the page's own colour, so the light
					// travelling across the glass has something to catch.
					base := c.Theme().Resolve(wash())
					if c.Theme().Dark {
						return withAlpha(base.Mix(style.RGB(34, 34, 38), 0.7), 1)
					}
					return withAlpha(base.Mix(style.RGB(222, 222, 226), 0.62), 1)
				}),
			)
			ui.Box().Key("gl-frost-glow").Style(
				style.Position(style.Absolute),
				style.Left(0), style.Right(0), style.Top(0),
				style.Height(style.Percent(48)),
				style.Blur(36),
				style.Background(func() style.Color {
					if c.Theme().Dark {
						return style.RGBA(255, 255, 255, 0.08)
					}
					return style.RGBA(255, 255, 255, 0.42)
				}),
			)
			ui.Box().Key("gl-frost-glass").Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Radius(radius),
			).Material(glass.Glass{
				Tint:    style.RGBA(255, 255, 255, 0.18),
				Clarity: 0.22,
			})
			ui.Show(func() bool {
				if c.Preferences().ReduceMotion || g.motion().off {
					return false
				}
				s := sheen.Get()
				return s > 0.02 && s < 0.98
			}, func() {
				ui.Box().Key("gl-frost-sheen").Style(
					style.Position(style.Absolute),
					style.Left(0), style.Right(0), style.Top(0),
					style.Height(style.Percent(40)),
					style.Blur(28),
					style.Y(func() float32 {
						h := span()
						if h < 1 {
							h = 1
						}
						// From just above the card to just below it.
						return -0.9*h + sheen.Get()*2.05*h
					}),
					style.Background(func() style.Color {
						if c.Theme().Dark {
							return style.RGBA(255, 255, 255, 0.16)
						}
						return style.RGBA(255, 255, 255, 0.7)
					}),
				)
			})
		})
	})
}

// drawButtons draws the column of round buttons beside the card: close,
// expand, copy link. They slide in from the card once it has opened.
func (g *glance) drawButtons(shown *ui.Animated, card func() glanceRect, area func() glanceRect) {
	col := ui.Column().Key("gl-buttons").Style(
		style.Position(style.Absolute),
		style.Gap(10),
		style.Left(func() style.Length {
			cd := card()
			ar := area()
			x := cd.X + cd.W + 12
			if x+glanceButton > ar.W {
				x = cd.X + cd.W - glanceButton - 10 // no room beside: over the card's corner
			}
			return style.Px(x)
		}),
		style.Top(func() style.Length { return style.Px(card().Y + 12) }),
		ui.LiveOpacity(shown),
		style.X(func() float32 { return -20 * (1 - shown.Get()) }),
	)
	col.Children(func() {
		// Close
		ui.Box().Key("gl-b-close").Style(glanceBtnStyle).
			Role(ui.RoleButton).Label("Close").Tooltip("Close").
			OnClick(g.close).
			Children(func() { ui.Icon(glanceIconClose).Style(style.FontSize(16)) })

		// Expand / Open in Browser
		expandLabel := func() string {
			if g.a.policy != nil && g.a.policy.Navigate(g.url.Get(), true) != navigation.Internal {
				return "Open in Browser"
			}
			return "Open"
		}
		ui.Box().Key("gl-b-expand").Style(glanceBtnStyle).
			Role(ui.RoleButton).Label(expandLabel).Tooltip(expandLabel).
			OnClick(g.expandOrOpen).
			Children(func() { ui.Icon(glanceIconExpand).Style(style.FontSize(16)) })

		// Copy Link
		copyLabel := func() string {
			if g.copied.Get() {
				return "Copied"
			}
			return "Copy Link"
		}
		ui.Box().Key("gl-b-copy").Style(glanceBtnStyle).
			Role(ui.RoleButton).Label(copyLabel).Tooltip(copyLabel).
			OnClick(g.copyLink).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if g.copied.Get() {
						return glanceIconCheck
					}
					return glanceIconLink
				}).Style(style.FontSize(16))
			})
	})
}

// expandOrOpen expands an app page into the window and sends a page that
// leaves the app to the browser. Main thread.
func (g *glance) expandOrOpen() {
	u := g.url.Peek()
	if g.a.policy != nil && g.a.policy.Navigate(u, true) != navigation.Internal {
		g.a.openLink(u)
		g.close()
		return
	}
	g.expandNow()
}

func (g *glance) copyLink() {
	mygo.Clipboard.WriteText(g.url.Peek())
	g.copied.Set(true)
	if g.copyTimer != nil {
		g.copyTimer.Stop()
	}
	g.copyTimer = time.AfterFunc(1600*time.Millisecond, func() {
		if g.win != nil {
			g.win.Update(func() { g.copied.Set(false) })
		}
	})
}

// Lucide icons (ISC licence).
var (
	glanceIconClose  = glanceSVG(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	glanceIconExpand = glanceSVG(`<path d="M15 3h6v6"/><path d="m21 3-7 7"/><path d="m3 21 7-7"/><path d="M9 21H3v-6"/>`)
	glanceIconLink   = glanceSVG(`<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>`)
	glanceIconCheck  = glanceSVG(`<path d="M20 6 9 17l-5-5"/>`)
)

func glanceSVG(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

// withAlpha is col at opacity a (0..1).
func withAlpha(col style.Color, a float32) style.Color {
	return style.RGBA(col.R, col.G, col.B, max(0, min(1, a)))
}

// pinnedTabPage reports whether p is the page of a pinned tab.
func (a *App) pinnedTabPage(p *mygo.Page) bool {
	a.mu.Lock()
	t := a.tabs
	a.mu.Unlock()
	return t != nil && t.pinnedPage(p)
}
