package app

import (
	"fmt"
	goruntime "runtime"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/pkg/config"
)

// Look & Behaviour: the settings most people want, as visual pickers and a
// short inset group, outside Advanced (Create and project Settings).

// lookAndBehaviour draws the pickers for cfg; changed is called after
// each edit. account, when non-nil, shows the Account label field.
func (a *App) lookAndBehaviour(cfg *config.Config, changed func(), account *string) {
	a.lookAndBehaviourOpts(cfg, changed, account, false)
}

// lookAndBehaviourOpts is lookAndBehaviour; compact sizes the thumbnails
// for an inspector (three to a row).
func (a *App) lookAndBehaviourOpts(cfg *config.Config, changed func(), account *string, compact bool) {
	p := design.Of()
	w := &cfg.Window
	a.compactPickers(p, cfg, changed) // one family of single-row pickers everywhere
	signedInDesc := T("look.signedIn.on")
	if cfg.WebView.Incognito {
		signedInDesc = T("look.signedIn.off")
	}
	anyRow := a.settingMatch(T("look.signedIn"), signedInDesc) || a.settingMatch(T("look.links"), T("look.links.desc")) ||
		a.settingMatch(T("look.notifications"), T("look.notifications.desc")) || a.settingMatch(T("look.badge"), T("look.badge.desc")) ||
		a.settingMatch(T("look.tray"), T("look.tray.desc")) || a.settingMatch(T("look.blocking"), T("look.blocking.desc")) ||
		a.settingMatch(T("look.tabs"), T("look.tabs.desc")) || (account != nil && a.settingMatch(T("look.account"), T("look.account.desc")))
	if !anyRow {
		return
	}
	ui.Column().Style(s.Gap(18)).Children(func() {
		// Behaviour.
		kit.GroupBox().Children(func() {
			signedIn := !cfg.WebView.Incognito
			desc := T("look.signedIn.on")
			if !signedIn {
				desc = T("look.signedIn.off")
			}
			a.lookRow(icons.Person, s.Color{}, T("look.signedIn"), desc, func() {
				kit.Switch(&signedIn, T("look.signedIn")).Key("sw-si").OnChange(func() {
					cfg.WebView.Incognito = !signedIn
					changed()
					a.bump()
				})
			})
			ext := cfg.WebView.Navigation.ExternalByDefault == nil || *cfg.WebView.Navigation.ExternalByDefault
			a.lookRow(icons.Link, s.Color{}, T("look.links"), T("look.links.desc"), func() {
				v := "browser"
				if !ext {
					v = "app"
				}
				kit.PopUp(&v, []kit.Option{{Value: "browser", Label: T("look.links.browser")}, {Value: "app", Label: T("look.links.app")}}, T("look.links")).Key("pp-ln").Style(s.Width(116)).OnChange(func() {
					if v == "browser" {
						cfg.WebView.Navigation.ExternalByDefault = nil
					} else {
						f := false
						cfg.WebView.Navigation.ExternalByDefault = &f
					}
					changed()
					a.bump()
				})
			})
			tray := cfg.Native.Tray
			notif := cfg.Native.NotificationsMode()
			a.lookRow(icons.Bell, s.Color{}, T("look.notifications"), T("look.notifications.desc"), func() {
				v := notif
				kit.PopUp(&v, []kit.Option{{Value: "allow", Label: T("look.notifications.allow")},
					{Value: "ask", Label: T("look.notifications.ask")}, {Value: "deny", Label: T("look.notifications.off")}}, T("look.notifications")).Key("pp-nt").Style(s.Width(96)).OnChange(func() {
					cfg.Native.Notifications = v
					changed()
					a.bump()
				})
			})
			if !cfg.IsGroup() && w.EffectiveMode() != config.ModeMenuBar {
				a.lookRow(icons.Grid, s.Color{}, T("look.tabs"), T("look.tabs.desc"), func() {
					on := w.Tabs
					kit.Switch(&on, T("look.tabs")).Key("sw-tabs").OnChange(func() {
						w.Tabs = on
						changed()
						a.bump()
					})
				})
			}
			if !cfg.IsGroup() && w.EffectiveMode() != config.ModeMenuBar {
				a.glanceRows(cfg, changed)
			}
			a.glassRows(cfg, changed)
			a.blockingRow(cfg, changed)
			badge := cfg.Native.BadgeMode() != "off"
			a.lookRow(icons.Message, s.Color{}, T("look.badge"), T("look.badge.desc"), func() {
				on := badge
				kit.Switch(&on, T("look.badge")).Key("sw-bd").OnChange(func() {
					cfg.Native.Badge = map[bool]string{true: "auto", false: "off"}[on]
					changed()
					a.bump()
				})
			})
			if w.EffectiveMode() != config.ModeMenuBar {
				a.lookRow(icons.Layers, s.Color{}, T("look.tray"), T("look.tray.desc"), func() {
					kit.Switch(&tray, T("look.tray")).Key("sw-tr").OnChange(func() {
						cfg.Native.Tray, w.HideOnClose = tray, tray
						if !tray {
							cfg.Native.StartToTray = false
						}
						changed()
						a.bump()
					})
				})
			}
			if account != nil {
				a.lookRow(icons.Person, s.Color{}, T("look.account"), T("look.account.desc"), func() {
					kit.TextField(account, T("look.account"), kit.FieldOpts{Placeholder: T("look.account.placeholder")}).Key("tf-ac").Style(s.Width(150)).OnChange(func() {
						changed()
					})
				})
			}
		})
	})
}

// desktop paints the quiet workbench a thumbnail's window sits on.
func desktop(dark bool) ui.Element {
	from, to := design.Paper[3], design.Paper[5]
	if dark {
		from, to = design.Ink[5], design.Ink[3]
	}
	return ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(from.Mix(to, 0.5)))
}

func dots() {
	ui.Row().Style(s.Gap(3)).Children(func() {
		for _, col := range []s.Color{s.RGB(255, 95, 87), s.RGB(254, 188, 46), s.RGB(40, 200, 64)} {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(col))
		}
	})
}

// pageLines draws a few lines of a web page.
func pageLines(ink s.Color, n int) {
	ui.Column().Style(s.Gap(4), s.Padding(6, 8)).Children(func() {
		for i := 0; i < n; i++ {
			w := []float32{80, 60, 70, 45}[i%4]
			ui.Box().Key(i).Style(s.Height(4), s.Width(s.Percent(w)), s.Radius(2), s.Background(ink))
		}
	})
}

// windowThumb is a little window with a standard, seamless or glass title bar.
func windowThumb(p *design.Palette, kind string, w, h float32) {
	desktop(p.Dark)
	head := p.Accent.Mix(s.RGB(255, 255, 255), 0.15)
	ui.Column().Style(s.Position(s.Absolute), s.Left(10), s.Top(10), s.Right(10), s.Bottom(-6), s.Radius(7), s.Overflow(s.Clip), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: s.RGBA(0, 0, 0, 0.18)})).Children(func() {
		barAttrs := []s.Attr{s.Height(13), s.Padding(0, 5, 0, 5), s.Align(s.Center)}
		switch kind {
		case tbSeamless:
			barAttrs = append(barAttrs, s.Background(head))
		case tbGlass:
			// Frosted glass over the page's colour, lit along its rim.
			barAttrs = append(barAttrs, s.Background(head.Mix(s.RGB(255, 255, 255), 0.5)), s.BorderWidth(0, 0, 0.5, 0), s.BorderColor(s.RGBA(255, 255, 255, 0.9)))
		default:
			barAttrs = append(barAttrs, s.Background(s.RGB(236, 236, 238)), s.BorderWidth(0, 0, 0.5, 0), s.BorderColor(s.RGBA(0, 0, 0, 0.12)))
		}
		ui.Row().Style(barAttrs...).Children(func() { dots() })
		if kind != tbStandard {
			ui.Column().Style(s.Background(head), s.Padding(0, 8, 6, 8)).Children(func() {
				ui.Box().Style(s.Height(5), s.Width(s.Percent(55)), s.Radius(2.5), s.Background(s.RGBA(255, 255, 255, 0.85)))
			})
		}
		pageLines(s.RGBA(0, 0, 0, 0.1), 3)
	})
}

// The title bar kinds the picker offers.
const (
	tbStandard = "standard"
	tbSeamless = "seamless"
	tbGlass    = "glass"
)

// titleBarKind is the picker's kind of a window.titleBarStyle.
func titleBarKind(style string) string {
	switch style {
	case "overlay", "hidden":
		return tbSeamless
	case "glass":
		return tbGlass
	}
	return tbStandard
}

// appearanceThumb previews light, dark or both (System: a diagonal split).
// Each side is a real little window in that appearance: its desktop, a
// chrome bar with the traffic lights, page lines and an accent button.
func appearanceThumb(mode string, w, h float32) {
	ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
		switch mode {
		case "system":
			paintAppearance(pt, r, false)
			split := &ui.Path{}
			split.MoveTo(r.X+r.W*0.62, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X+r.W*0.38, r.Y+r.H).Close()
			pt.ClipPath(split, func() { paintAppearance(pt, r, true) })
		default:
			paintAppearance(pt, r, mode == "dark")
		}
	})
}

// paintAppearance paints one appearance's desktop and window into r.
func paintAppearance(pt *ui.Painter, r ui.Rect, dark bool) {
	pal := &design.Light
	desk, chrome, page, ink, rule := design.Paper[4], design.Paper[2], design.Paper[0], s.RGBA(27, 27, 25, 0.13), s.RGBA(27, 27, 25, 0.1)
	if dark {
		pal = &design.Dark
		desk, chrome, page, ink, rule = design.Ink[0], design.Ink[4], design.Ink[2], s.RGBA(255, 255, 255, 0.2), s.RGBA(0, 0, 0, 0.5)
	}
	pt.Fill(r, desk, 0)
	win := ui.Rect{X: r.X + 10, Y: r.Y + 12, W: r.W - 6, H: r.H - 6}
	pt.Shadow(win, 6, 0, 2, 6, 0, s.RGBA(0, 0, 0, 0.22))
	pt.Clip(win, 6, func() {
		pt.Fill(win, page, 0)
		bar := ui.Rect{X: win.X, Y: win.Y, W: win.W, H: 12}
		pt.Fill(bar, chrome, 0)
		pt.Fill(ui.Rect{X: win.X, Y: win.Y + 12, W: win.W, H: 0.5}, rule, 0)
		for i, col := range []s.Color{s.RGB(255, 95, 87), s.RGB(254, 188, 46), s.RGB(40, 200, 64)} {
			pt.Fill(ui.Rect{X: win.X + 5 + float32(i)*7, Y: win.Y + 3.5, W: 5, H: 5}, col, 2.5)
		}
		y := win.Y + 19
		for i, f := range []float32{0.62, 0.46, 0.54} {
			pt.Fill(ui.Rect{X: win.X + 8, Y: y + float32(i)*8, W: (win.W - 16) * f, H: 4}, ink, 2)
		}
		accent := pal.Accent
		pt.Fill(ui.Rect{X: win.X + 8, Y: y + 27, W: 20, H: 7}, accent, 3.5)
	})
}

// sizeThumb shows a window of fraction fw×fh of a screen.
func sizeThumb(p *design.Palette, fw, fh, w, h float32) {
	desktop(p.Dark)
	ww, wh := (w-8)*fw, (h-8)*fh
	ui.Column().Style(s.Position(s.Absolute), s.Left((w-ww)/2), s.Top((h-wh)/2), s.Width(ww), s.Height(wh), s.Radius(5), s.Overflow(s.Clip), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: s.RGBA(0, 0, 0, 0.2)})).
		Children(func() {
			ui.Row().Style(s.Height(10), s.Padding(0, 4, 0, 4), s.Align(s.Center), s.Background(s.RGB(236, 236, 238))).Children(func() { dots() })
		})
}

// modeThumb previews how the app shows: a window, a small window floating
// in a corner, or a panel hanging from the menu bar.
func modeThumb(p *design.Palette, mode string, w, h float32) {
	switch mode {
	case config.ModeCompact:
		desktop(p.Dark)
		ww, wh := w*0.34, h*0.62
		ui.Column().Style(s.Position(s.Absolute), s.Left(w-ww-5), s.Top(h-wh-5), s.Width(ww), s.Height(wh), s.Radius(4), s.Overflow(s.Clip), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: s.RGBA(0, 0, 0, 0.25)})).
			Children(func() {
				ui.Box().Style(s.Height(6), s.Background(s.RGB(236, 236, 238)))
				pageLines(s.RGBA(0, 0, 0, 0.1), 2)
			})
	case config.ModeSidebar:
		desktop(p.Dark)
		ui.Column().Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(w*0.3), s.Overflow(s.Clip), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: -2, Y: 0, Blur: 6, Spread: 0, Color: s.RGBA(0, 0, 0, 0.25)})).Children(func() {
			ui.Box().Style(s.Height(6), s.Background(s.RGB(236, 236, 238)))
			pageLines(s.RGBA(0, 0, 0, 0.1), 4)
		})
	case config.ModeMenuBar:
		desktop(p.Dark)
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Height(7), s.Padding(0, 4, 0, 4), s.Gap(3), s.Align(s.Center), s.Justify(s.End), s.Background(s.RGBA(255, 255, 255, 0.7))).Children(func() {
			ui.Box().Style(s.Width(4), s.Height(4), s.Radius(1), s.Background(p.Accent))
			ui.Box().Style(s.Width(4), s.Height(4), s.Radius(1), s.Background(s.RGBA(0, 0, 0, 0.35)))
			ui.Box().Style(s.Width(4), s.Height(4), s.Radius(1), s.Background(s.RGBA(0, 0, 0, 0.35)))
		})
		pw, ph := w*0.4, h*0.66
		ui.Column().Style(s.Position(s.Absolute), s.Left(w-pw-4), s.Top(10), s.Width(pw), s.Height(ph), s.Radius(4), s.Overflow(s.Clip), s.Background(s.RGB(255, 255, 255)), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: s.RGBA(0, 0, 0, 0.25)})).
			Children(func() {
				pageLines(s.RGBA(0, 0, 0, 0.1), 3)
			})
	default:
		sizeThumb(p, 0.8, 0.8, w, h)
	}
}

// compactPickers are the inspector's pickers: three single rows of small
// tiles of one size (up to 80×56), a caption under each; the selected window
// size's dimensions in one line under its row.
func (a *App) compactPickers(p *design.Palette, cfg *config.Config, changed func()) {
	w := &cfg.Window
	// One grid for all three rows: four slots across the inspector's
	// inner width, 10 pt apart; tiles keep a 0.7 aspect and never clip.
	const gap, aspect = 10, 0.7
	inner := a.inspectorWidth() - 40 - 2 // its padding, and a hair for rounding
	slot := (inner - 3*gap) / 4
	ui.Column().Style(s.Gap(16)).Children(func() {
		a.pickerRowIf(T("look.mode"), func() {
			cur := w.EffectiveMode()
			tw, th := slot-6, (slot-6)*aspect
			for _, m := range []struct{ id, label string }{
				{config.ModeWindow, T("look.mode.window")}, {config.ModeCompact, T("look.mode.compact")},
				{config.ModeSidebar, T("look.mode.sidebar")}, {config.ModeMenuBar, T("look.mode.menubar")},
			} {
				m := m
				kit.ChoiceTileSmall(m.label, "", cur == m.id, slot, aspect, func() { modeThumb(p, m.id, tw, th) }).Key("md-" + m.id).OnClick(func() {
					w.Mode = m.id
					if m.id == config.ModeWindow {
						w.Mode = "" // the default is never written
					}
					changed()
					a.bump()
				})
			}
		})
		if w.EffectiveMode() != config.ModeWindow && a.settingHit(T("look.mode")) {
			ui.Text(map[string]string{config.ModeCompact: T("look.mode.compact.desc"), config.ModeSidebar: T("look.mode.sidebar.desc"), config.ModeMenuBar: T("look.mode.menubar.desc")}[w.EffectiveMode()]).Style(s.FontSize(design.FontCaption), s.TextColor(p.TextSecondary), s.Padding(0, 2))
		}
		if titleBarApplies(cfg) {
			a.pickerRowIf(T("look.titleBar"), func() {
				cur := titleBarKind(w.TitleBarStyle)
				tw, th := slot-6, (slot-6)*aspect
				for _, k := range []struct{ kind, style, label string }{
					{tbStandard, "default", T("look.titleBar.standard")},
					{tbSeamless, "overlay", T("look.titleBar.seamless")},
					{tbGlass, "glass", T("look.titleBar.glass")},
				} {
					k := k
					kit.ChoiceTileSmall(k.label, "", cur == k.kind, slot, aspect, func() { windowThumb(p, k.kind, tw, th) }).Key("tb-" + k.kind).OnClick(func() {
						w.TitleBarStyle = k.style
						changed()
						a.bump()
					})
				}
			})
		}
		a.pickerRowIf(T("set.appearance"), func() {
			cur := w.DarkMode
			if cur == "" {
				cur = "system"
			}
			tw, th := slot-6, (slot-6)*aspect
			for i, mode := range []string{"system", "light", "dark"} {
				mode := mode
				label := []string{T("appearance.system"), T("appearance.light"), T("appearance.dark")}[i]
				kit.ChoiceTileSmall(label, "", cur == mode, slot, aspect, func() { appearanceThumb(mode, tw, th) }).Key("ap-" + mode).OnClick(func() {
					w.DarkMode = mode
					changed()
					a.bump()
				})
			}
		})
		if m := w.EffectiveMode(); m == config.ModeMenuBar || m == config.ModeSidebar {
			return // the panel / sidebar has its own size; the window size does not apply
		}
		a.pickerRowIf(T("look.size"), func() {
			tw, th := slot-6, (slot-6)*aspect
			for _, sp := range sizePresets {
				sp := sp
				on := !w.Maximized && w.Width == sp.w && w.Height == sp.h
				label := map[string]string{"compact": T("set.size.compact"), "standard": T("set.size.standard"), "large": T("set.size.large")}[sp.id]
				kit.ChoiceTileSmall(label, fmt.Sprintf("%d × %d", sp.w, sp.h), on, slot, aspect, func() {
					sizeThumb(p, float32(sp.w)/1600, float32(sp.h)/1000, tw, th)
				}).Key("sz-" + sp.id).OnClick(func() {
					w.Width, w.Height, w.Maximized = sp.w, sp.h, false
					changed()
					a.bump()
				})
			}
			kit.ChoiceTileSmall(T("look.size.fillShort"), T("look.size.fullScreen"), w.Maximized, slot, aspect, func() { sizeThumb(p, 1, 1, tw, th) }).Key("sz-fill").OnClick(func() {
				w.Maximized = true
				changed()
				a.bump()
			})
		})
	})
}

// ---- Searching the inspector -------------------------------------------------

// settingMatch reports whether a setting's texts match the inspector's
// search (everything matches when it's empty).
func (a *App) settingMatch(texts ...string) bool {
	q := strings.ToLower(strings.TrimSpace(a.settingsQ))
	if q == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// settingHit is settingMatch that also counts the hit, for the search's
// empty state.
func (a *App) settingHit(texts ...string) bool {
	ok := a.settingMatch(texts...)
	if ok && a.settingsQ != "" {
		a.settingHits++
	}
	return ok
}

// lookRow is a Look & Behaviour row, shown while it matches the search.
func (a *App) lookRow(ic *ui.SVG, tint s.Color, label, desc string, control func()) {
	if a.settingHit(label, desc) {
		kit.SettingIconRow(ic, tint, label, desc, control)
	}
}

// glanceRows are window.glance: the switch, the key held while clicking,
// and whether links leaving the app open in a glance.
func (a *App) glanceRows(cfg *config.Config, changed func()) {
	g := &cfg.Window.Glance
	a.lookRow(icons.Eye, s.Color{}, T("look.glance"), T("look.glance.desc"), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if g.Enabled {
				v := g.EffectiveTrigger()
				kit.PopUp(&v, glanceKeys(), T("look.glance.key")).Key("pp-gl").Style(s.Width(104)).OnChange(func() {
					g.Trigger = v
					if v == config.GlanceAlt {
						g.Trigger = ""
					}
					changed()
					a.bump()
				})
			}
			on := g.Enabled
			kit.Switch(&on, T("look.glance")).Key("sw-gl").OnChange(func() {
				g.Enabled = on
				changed()
				a.bump()
			})
		})
	})
	if !g.Enabled {
		return
	}
	a.lookRow(icons.Globe, s.Color{}, T("look.glance.external"), T("look.glance.external.desc"), func() {
		on := g.ExternalLinks
		kit.Switch(&on, T("look.glance.external")).Key("sw-gl-ext").OnChange(func() {
			g.ExternalLinks = on
			changed()
			a.bump()
		})
	})
	a.lookRow(icons.Grid, s.Color{}, T("look.glance.width"), T("look.glance.width.desc"), func() {
		v := strconv.Itoa(g.EffectiveWidth())
		kit.PopUp(&v, []kit.Option{
			{Value: "60", Label: T("look.glance.width.narrow")}, {Value: "70", Label: T("look.glance.width.medium")},
			{Value: "80", Label: T("look.glance.width.standard")}, {Value: "90", Label: T("look.glance.width.wide")},
		}, T("look.glance.width")).Key("pp-gl-w").Style(s.Width(132)).OnChange(func() {
			n, _ := strconv.Atoi(v)
			if n == 80 {
				n = 0
			}
			g.Width = n
			changed()
			a.bump()
		})
	})
	a.lookRow(icons.Sparkles, s.Color{}, T("look.glance.animation"), T("look.glance.animation.desc"), func() {
		v := g.EffectiveAnimation()
		kit.PopUp(&v, []kit.Option{
			{Value: config.GlanceSmooth, Label: T("look.glance.animation.smooth")}, {Value: config.GlanceQuick, Label: T("look.glance.animation.quick")},
			{Value: config.GlanceRelaxed, Label: T("look.glance.animation.relaxed")}, {Value: config.GlanceOff, Label: T("look.glance.animation.off")},
		}, T("look.glance.animation")).Key("pp-gl-a").Style(s.Width(112)).OnChange(func() {
			g.Animation = v
			if v == config.GlanceSmooth {
				g.Animation = ""
			}
			changed()
			a.bump()
		})
	})
}

// glassRows are window.glass: frosted translucent window background.
func (a *App) glassRows(cfg *config.Config, changed func()) {
	g := &cfg.Window.Glass
	a.lookRow(icons.Sparkles, s.Color{}, T("look.glass"), T("look.glass.desc"), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if g.Enabled {
				v := g.EffectiveStyle()
				kit.PopUp(&v, []kit.Option{
					{Value: config.GlassFrosted, Label: T("look.glass.frosted")},
					{Value: config.GlassClear, Label: T("look.glass.clear")},
				}, T("look.glass.style")).Key("pp-glass").Style(s.Width(112)).OnChange(func() {
					g.Style = v
					if v == config.GlassFrosted {
						g.Style = ""
					}
					changed()
					a.bump()
				})
			}
			on := g.Enabled
			kit.Switch(&on, T("look.glass")).Key("sw-glass").OnChange(func() {
				g.Enabled = on
				changed()
				a.bump()
			})
		})
	})
}

// glanceKeys are the modifiers a glance can open with, named as this
// computer's keyboard names them.
func glanceKeys() []kit.Option {
	if goruntime.GOOS == "darwin" {
		return []kit.Option{{Value: config.GlanceAlt, Label: "⌥ Option"}, {Value: config.GlanceShift, Label: "⇧ Shift"},
			{Value: config.GlanceCtrl, Label: "⌃ Control"}, {Value: config.GlanceMeta, Label: "⌘ Command"}}
	}
	return []kit.Option{{Value: config.GlanceAlt, Label: "Alt"}, {Value: config.GlanceShift, Label: "Shift"},
		{Value: config.GlanceCtrl, Label: "Ctrl"}, {Value: config.GlanceMeta, Label: "Super"}}
}

// pickerRowIf is a pickerRow shown while its title matches the search.
func (a *App) pickerRowIf(title string, body func()) {
	if a.settingHit(title) {
		pickerRow(title, body)
	}
}

// pickerRow is a captioned single row of small tiles.
func pickerRow(title string, body func()) {
	// An eyebrow, as over every settings group: one step below the
	// section heading (General), never level with it.
	ui.Column().Style(s.Gap(8)).Children(func() {
		kit.Eyebrow(title).Style(s.Padding(0, 2))
		ui.Row().Style(s.Gap(10)).Role(ui.RoleRadioGroup).Label(title).Children(body)
	})
}

// titleBarApplies reports whether the Title bar choice changes anything:
// a menu-bar panel has no title bar, and the tab bar or a group's rail
// takes the title bar's place.
func titleBarApplies(cfg *config.Config) bool {
	return cfg.Window.EffectiveMode() != config.ModeMenuBar && !cfg.IsGroup() && !cfg.Window.Tabs
}
