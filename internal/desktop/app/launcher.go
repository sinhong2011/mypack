package app

import (
	"log"
	"runtime"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

// The quick launcher: a global shortcut (⌥⇧Space; Ctrl+Alt+Space off
// macOS; Settings › Shortcuts changes it) brings up a small panel over
// whatever app is in front, as Spotlight does, to open one of your apps by typing a few letters.
// Pinned apps come first. Enter opens the app, ⌘Enter shows it in
// MyPack; Esc, or clicking elsewhere, puts it away. It is a panel window,
// so the app the user was in stays active and gets the keyboard back.
// Settings › Shortcuts turns it off.

const (
	launcherW    = 640
	launcherRows = 8
	// The launcher's parts, whose heights size its window.
	launcherFieldH  = 56
	launcherRowH    = 46
	launcherRowGap  = 1
	launcherListPad = 6
	launcherFootH   = 32
)

type launcherState struct {
	win        *mygo.Window
	shown      bool
	query      string
	sel        int
	input      ui.Element
	querySig   *ui.Signal[string]
	selSig     *ui.Signal[int]
	registered string // the accelerator held, "" none
	height     int    // the window's content height last given
}

// launcherHeight is the height of the launcher showing rows results:
// the field alone when there is nothing to list (rows < 0), or a line
// saying nothing matched (rows == 0). A window of native UI does not
// take its content's size by itself (mygo's FitContent is for pages), so
// the launcher gives its window this height as its results change.
func launcherHeight(rows int) int {
	if rows < 0 {
		return launcherFieldH
	}
	list := 2*launcherListPad + launcherRowH // the empty line
	if rows > 0 {
		list = 2*launcherListPad + rows*launcherRowH + (rows-1)*launcherRowGap
	}
	return launcherFieldH + 1 + list + launcherFootH // 1: the hairline, rounded up
}

func (a *App) launcherEnabled() bool { return !a.ui.LauncherOff }

// syncLauncherShortcut holds the global shortcut while the launcher is on
// and gives it back when it is turned off (main thread).
func (a *App) syncLauncherShortcut() {
	l := &a.launcher
	want := ""
	if a.launcherEnabled() && a.set.recording == "" {
		want = a.accel(scLauncher)
	}
	if l.registered == want {
		return
	}
	if l.registered != "" {
		mygo.GlobalShortcut.Unregister(l.registered)
		l.registered = ""
	}
	if want != "" {
		if err := mygo.GlobalShortcut.Register(want, a.toggleLauncher); err != nil {
			log.Printf("mypack: launcher shortcut %s: %v", want, err)
			return
		}
		l.registered = want
	}
	if l.registered == "" {
		a.hideLauncher()
	}
	a.syncTray() // its Quick Launch item
}

// toggleLauncher shows the launcher on the display under the pointer, or
// puts it away.
func (a *App) toggleLauncher() {
	l := &a.launcher
	if l.shown {
		a.hideLauncher()
		return
	}
	if l.win == nil {
		l.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "MyPack", Width: launcherW, Height: launcherFieldH,
			Frameless: true, Panel: true, CornerRadius: 14, Hidden: true, DisableResize: true,
			Content: ui.View(a.launcherView),
		})
		l.win.OnBlur(func() { a.hideLauncher() })
	}
	l.query, l.sel = "", 0
	if l.querySig != nil {
		l.querySig.Set("")
	}
	if l.selSig != nil {
		l.selSig.Set(0)
	}
	l.fit(len(a.launcherItems("")), "")
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	l.win.SetPosition(d.WorkArea.X+(d.WorkArea.Width-launcherW)/2, d.WorkArea.Y+d.WorkArea.Height/5)
	l.shown = true
	l.win.Show()
	l.win.Focus()
	if l.input.Valid() {
		l.input.Focus()
	}
	a.bump()
}

// fit sizes the launcher's window to n results for query q.
func (l *launcherState) fit(n int, q string) {
	rows := n
	if n == 0 && strings.TrimSpace(q) == "" {
		rows = -1
	}
	if h := launcherHeight(rows); l.win != nil && h != l.height {
		l.height = h
		l.win.SetContentSize(launcherW, h)
	}
}

func (a *App) hideLauncher() {
	l := &a.launcher
	if l.win != nil && l.shown {
		l.win.Hide()
	}
	l.shown = false
}

// launchItem is one result: an app to open, or an action in MyPack.
type launchItem struct {
	key    string
	name   string
	sub    string
	icon   []byte
	glyph  *ui.SVG
	pinned bool
	open   func() // Enter
	show   func() // ⌘Enter: in MyPack
}

// launcherItems is the results for q: with no query, the pinned apps,
// then the rest by name; with one, the best matches (pinned ahead of an
// equal match), the projects not installed after the apps, and an offer
// to make an app of a website address.
func (a *App) launcherItems(q string) []launchItem {
	q = strings.TrimSpace(q)
	type scored struct {
		it launchItem
		s  int
	}
	var all []scored
	pinRank := map[string]int{}
	for i, k := range a.ui.Pinned {
		pinRank[k] = i
	}
	for i := range a.installs {
		in := a.installs[i]
		key := installPinKey(&in)
		_, pinned := pinRank[key]
		site := a.installDomain(&in)
		if pr := a.project(in.ProjectID); pr != nil && pr.Config.IsGroup() {
			site = groupLine(pr.Config)
		}
		it := launchItem{key: "app:" + in.ID, name: in.Name, sub: site, icon: in.IconPNG, pinned: pinned,
			open: func() { a.openInstall(in.ID) },
			show: func() {
				a.showWindow()
				a.nav(secLibrary)
				a.dlg.details = detailsDialog{open: true, id: in.ID}
				a.bump()
			}}
		if in.State == domain.InstallMissing {
			it.sub = T("status.missing")
			it.open = it.show
		}
		s := fuzzy(q, in.Name+" "+site)
		if s == 0 {
			continue
		}
		switch {
		case q == "" && pinned:
			s = 1_000_000 - pinRank[key] // pin order
		case q == "":
			s = 0
		case pinned:
			s += 50
		}
		all = append(all, scored{it, s})
	}
	if q != "" {
		for i := range a.projects {
			pr := &a.projects[i]
			if a.installFor(pr.ID) != nil {
				continue
			}
			id := pr.ID
			if s := fuzzy(q, pr.Config.App.Name+" "+domainOf(pr.Config.App.Source)); s > 0 {
				show := func() { a.showWindow(); a.openProject(id, 0) }
				all = append(all, scored{launchItem{key: "prj:" + id, name: pr.Config.App.Name, sub: T("library.tab.projects"),
					icon: pr.IconPNG, open: show, show: show}, s - 400})
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].s != all[j].s {
			return all[i].s > all[j].s
		}
		return strings.ToLower(all[i].it.name) < strings.ToLower(all[j].it.name)
	})
	var out []launchItem
	for _, s := range all {
		if len(out) == launcherRows {
			break
		}
		out = append(out, s.it)
	}
	if q != "" && !strings.ContainsAny(q, " \t") && strings.Contains(q, ".") {
		if u, err := config.NormalizeURL(q); err == nil {
			makeApp := func() {
				a.showWindow()
				a.create.reset(a.host)
				a.create.setInput(u)
				a.nav(secCreate)
			}
			out = append(out, launchItem{key: "make", name: T("palette.make", "url", config.RegistrableHost(u)), sub: "MyPack",
				glyph: icons.Plus, open: makeApp, show: makeApp})
		}
	}
	return out
}

func (a *App) launcherView() {
	a.ensureSignals()
	design.Apply()
	c := ui.Current()
	l := &a.launcher
	c.Root().Style(style.Background(palOverlay))

	querySig := ui.NewSignal(l.query)
	selSig := ui.NewSignal(l.sel)
	l.querySig = querySig
	l.selSig = selSig

	run := func(i int, inMyPack bool) {
		items := a.launcherItems(querySig.Peek())
		if i < 0 || i >= len(items) {
			return
		}
		a.hideLauncher()
		if inMyPack {
			items[i].show()
		} else {
			items[i].open()
		}
		a.bump()
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.hideLauncher()
	})

	ui.Column().Style(style.Width(launcherW), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.Height(launcherFieldH), style.NoShrink(true), style.Padding(0, 18), style.Gap(12), style.Align(style.Center)).DragWindow().Children(func() {
			kit.Glyph(icons.Search, 19, scTextTert)
			inp := ui.TextInputBase(querySig).Placeholder(T("launcher.placeholder"))
			inp.OnTextKey(func(k ui.TextKey) bool {
				items := a.launcherItems(querySig.Peek())
				switch k.Key {
				case ui.KeyDown:
					if len(items) > 0 {
						l.sel = min(l.sel+1, len(items)-1)
						selSig.Set(l.sel)
					}
					return true
				case ui.KeyUp:
					l.sel = max(l.sel-1, 0)
					selSig.Set(l.sel)
					return true
				case ui.KeyEnter:
					run(l.sel, k.Mods&ui.Cmd != 0)
					return true
				case ui.KeyEscape:
					a.hideLauncher()
					return true
				}
				return false
			})
			inp.Key("q").Ref(&l.input).Style(
				style.Grow(1), style.MinWidth(0),
				style.FontSize(design.FontTitle2),
				style.PlaceholderColor(scTextTert), style.TextColor(ldText),
			).FocusRing(false).Label(T("launcher.placeholder")).OnChange(func() {
				l.query = querySig.Peek()
				l.sel = 0
				selSig.Set(0)
			})
			kit.BrandMark(20)
		})
		ui.Dynamic(func() {
			a.rev.Get()
			q := querySig.Get()
			l.query = q
			sel := selSig.Get()
			items := a.launcherItems(q)
			if sel >= len(items) {
				sel = max(0, len(items)-1)
				l.sel = sel
			}
			l.fit(len(items), q)
			if len(items) == 0 && strings.TrimSpace(q) == "" {
				return // no apps yet: just the field
			}
			kit.Hairline()
			ui.Column().Style(style.Padding(launcherListPad), style.Gap(launcherRowGap), style.NoShrink(true)).Role(ui.RoleListBox).Label(T("launcher.results")).Children(func() {
				if len(items) == 0 {
					ui.Row().Style(style.Height(launcherRowH), style.Padding(0, 14, 0, 14), style.Align(style.Center)).Children(func() {
						ui.Text(T("palette.empty")).Style(style.FontSize(design.FontBody), style.TextColor(scTextTert))
					})
					return
				}
				for i, it := range items {
					i, it := i, it
					on := i == sel
					attrs := []style.Attr{
						style.Direction(style.Horizontal), style.Justify(style.Start),
						style.Height(launcherRowH), style.NoShrink(true),
						style.Padding(0, 12, 0, 12), style.Gap(12),
						style.Align(style.Center), style.Radius(design.RadiusCard - 2),
						style.Cursor(style.CursorPointer),
					}
					if on {
						attrs = append(attrs, style.Background(palSelected))
					}
					row := ui.ButtonBase().Key(it.key).Label(it.name).Style(attrs...).Role(ui.RoleOption).Selected(on).
						FocusRing(false).Description(it.sub)
					row.OnHover(func(in bool) {
						if in && l.sel != i {
							l.sel = i
							selSig.Set(i)
						}
					})
					row.Children(func() {
						if it.glyph != nil {
							ui.Row().Style(style.Width(28), style.Height(28), style.Align(style.Center), style.Justify(style.Center), style.Radius(7), style.Background(scFill)).Children(func() {
								kit.Glyph(it.glyph, 15, ldTextSec)
							})
						} else {
							kit.AppIconOpts(it.icon, it.name, 28, kit.IconOpts{})
						}
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(0)).Children(func() {
							ui.Text(it.name).Style(style.FontSize(design.FontBodyLG), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(ldText), style.SingleLine(true))
							if it.sub != "" {
								ui.Text(it.sub).Style(style.FontSize(design.FontCaption), style.TextColor(scTextTert), style.SingleLine(true))
							}
						})
						if it.pinned {
							kit.Glyph(icons.Pin, 13, scTextTert).AccessHidden(true)
						}
						if on {
							selHint(T("action.open"))
						}
					})
					row.OnClick(func() {
						run(i, false)
					})
				}
			})
			ui.Row().Style(style.MinHeight(launcherFootH), style.Grow(1), style.NoShrink(true), style.Padding(0, 16), style.Gap(14), style.Align(style.Center), style.Background(palSunken)).Children(func() {
				for _, h := range [][2]string{{"↩", T("action.open")}, {cmdEnter(), T("launcher.showInMyPack")}, {"esc", T("launcher.close")}} {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Text(h[0]).Style(style.FontSize(design.FontCaption), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldTextSec), style.Padding(1, 6), style.Radius(5), style.Background(scFill))
						kit.Footnote(h[1])
					})
				}
			})
		})
	})
}

// cmdEnter is ⌘Enter as the hint bar shows it.
func cmdEnter() string {
	if runtime.GOOS == "darwin" {
		return "⌘↩"
	}
	return "Ctrl+↩"
}
