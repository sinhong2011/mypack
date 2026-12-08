package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/catalog"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/desktop/sampleicons"
)

// template is a declarative quick-start preset from the Discover catalog
// (catalog/discover.json): a name, an address and a category, nothing that
// runs. Choosing one only prefills Create.
type template struct {
	name, url, category string
}

// templates is the Discover list. It starts as the catalog built into this
// binary and is replaced on the UI thread by a newer one (loadCatalog).
var templates = fromCatalog(catalog.Bundled())

func fromCatalog(c catalog.Catalog) []template {
	out := make([]template, 0, len(c.Apps))
	for _, a := range c.Apps {
		out = append(out, template{a.Name, a.URL, a.Category})
	}
	return out
}

// loadCatalog fetches a newer catalog in the background (cached for a day;
// offline, the bundled list stays).
func (a *App) loadCatalog() {
	go func() {
		c := catalog.Latest(context.Background())
		if a.win == nil {
			return
		}
		a.win.Update(func() { templates = fromCatalog(c); a.bump() })
	}()
}

// refreshCatalog fetches the catalog now, skipping the day-long cache (the
// Discover toolbar's refresh button). A failed fetch keeps the list shown.
func (a *App) refreshCatalog() {
	if a.catalogBusy {
		return
	}
	a.catalogBusy = true
	a.bump()
	go func() {
		c, err := catalog.Fetch(context.Background())
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.catalogBusy = false
			if err != nil {
				a.toast(T("discover.refresh.failed"), "", 2)
				a.bump()
				return
			}
			templates = fromCatalog(c)
			a.toast(T("discover.refreshed"), "", 1)
			a.bump()
		})
	}()
}

// discoverToolbar holds the refresh button, a spinner while it fetches.
func (a *App) discoverToolbar() {
	if a.catalogBusy {
		ui.Box().Key("refresh").Style(s.Width(design.ToolbarControl), s.Height(design.ToolbarControl), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
			Role(ui.RoleProgress).Label(T("discover.refreshing")).Children(func() {
			kit.Spinner(16, design.Of().TextSecondary)
		})
		return
	}
	kit.ToolbarIcon(icons.Refresh, T("discover.refresh")).Key("refresh").OnClick(func() {
		a.refreshCatalog()
	})
}

// templateIcon is the neutral generated icon a preset shows.
func templateIcon(name string) []byte { return sampleicons.Icon(name) }

func (a *App) discoverView() {
	page(func() {
		// The bar names the page and counts it, as on every page; the body
		// opens with one plain line, as Runtimes does.
		kit.Secondary(T("discover.body")).Style(s.LineHeight(1.45))
		// One shelf per category, in the catalog's order.
		n := 0
		for si, cat := range catalog.Categories {
			var items []template
			for _, t := range templates {
				if t.category == cat {
					items = append(items, t)
				}
			}
			if len(items) == 0 {
				continue
			}
			ui.Column().Key(si).Style(s.Gap(10)).Children(func() {
				kit.Eyebrow(catLabel(cat)).Style(s.Padding(0, 2))
				// Top-aligned: a name on two lines must not lift its icon
				// out of line with its neighbours.
				ui.Row().Style(s.Gap(4), s.Wrap(true), s.Align(s.Start), s.Margin(0, -6)).Children(func() {
					for _, t := range items {
						a.presetTile(t, min(n, 12))
						n++
					}
				})
			})
		}
	})
}

// presetTile is a floating preset: hover raises its caption plate and turns it
// into "Make App".
func (a *App) presetTile(t template, i int) {
	p := design.Of()
	const size = 76
	hov := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	b := ui.ButtonBase().Key(t.name).Label(T("discover.get.label", "name", t.name)).Style(s.Direction(s.Vertical), s.Width(132), s.Align(s.Center), s.Padding(12, 6, 10, 6), s.Cursor(s.CursorPointer))
	b.OnHover(func(in bool) { hov.Set(in) })
	b.OnPress(func(down bool) { pressed.Set(down) })
	b.Children(func() {
		holder := ui.Box().Style(
			s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center),
			ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true}),
			s.Dynamic(func() s.Attr {
				if pressed.Get() {
					return s.Scale(0.97)
				}
				return s.Attr{}
			}),
		)
		holder.Children(func() {
			a.presetIconView(t, size, true)
		})
		plate := ui.Column().Style(
			s.Align(s.Center), s.Gap(1), s.Margin(20, 0, 0, 0), s.Padding(4, 10), s.Radius(design.RadiusControl),
			design.Transition(),
			s.Dynamic(func() s.Attr {
				if hov.Get() {
					return s.Background(p.Raised)
				}
				return s.Attr{}
			}),
		)
		plate.Children(func() {
			// A long name wraps to a second line rather than losing its end.
			ui.Text(t.name).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(p.Text), s.MaxLines(2), s.TextAlign(s.Center), s.LineHeight(1.2))
			ui.Text(func() string {
				if hov.Get() {
					return T("discover.get")
				}
				return hostOf(t.url)
			}).Style(
				s.FontSize(design.FontCaption), s.SingleLine(true),
				s.Dynamic(func() s.Attr {
					if hov.Get() {
						return s.TextColor(p.AccentText)
					}
					return s.TextColor(p.TextTertiary)
				}),
			)
		})
	})
	// The full name and address, for when the caption is cut short.
	b.Tooltip(t.name + " · " + hostOf(t.url))
	b.OnClick(func() {
		a.create.reset(a.host)
		a.create.setInput(t.url)
		a.nav(secCreate)
	})
}

func hostOf(u string) string {
	for _, pre := range []string{"https://", "http://"} {
		if len(u) > len(pre) && u[:len(pre)] == pre {
			u = u[len(pre):]
		}
	}
	for i, r := range u {
		if r == '/' {
			return u[:i]
		}
	}
	return u
}

func catLabel(cat string) string {
	switch cat {
	case "dev":
		return T("discover.cat.dev")
	case "work":
		return T("discover.cat.work")
	case "ai":
		return T("discover.cat.ai")
	case "design":
		return T("discover.cat.design")
	case "media":
		return T("discover.cat.media")
	case "social":
		return T("discover.cat.social")
	case "video":
		return T("discover.cat.video")
	}
	return T("discover.cat.chat")
}

func presetNamed(name string) template {
	for _, t := range templates {
		if t.name == name {
			return t
		}
	}
	return templates[0]
}
