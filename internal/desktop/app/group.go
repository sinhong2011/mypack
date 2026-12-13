package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/appservice"
	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

// New Group: one app made of several websites, shown side by side in a
// rail, each with its own logins (app.group). The sheet has two parts:
// the group itself (its sites in rail order, which can be renamed,
// reordered and removed) and the sites to add from (pasted addresses,
// local folders, Library apps). A site can be added more than once: each
// copy is a member with its own session, so several accounts of one site
// sit side by side.

// groupPick is one site of the group being made.
type groupPick struct {
	id   int    // keys the row
	src  string // "p:<project id>", "u:<address>" or "l:<path>"
	name string // the name the user gave it ("" = automatic)
}

type groupDialog struct {
	open   bool
	name   string
	picked []groupPick // in rail order
	urls   []string    // addresses pasted into the sheet (stay listed when removed)
	locals []string    // folders and HTML files chosen in the sheet
	titles map[string]string
	addr   string // the address field
	busy   bool
	err    string
	nextID int
}

// add puts src at the end of the group; false when the group is full.
func (d *groupDialog) add(src string) bool {
	if len(d.picked) >= config.MaxGroupMembers {
		d.err = T("group.full", "n", config.MaxGroupMembers)
		return false
	}
	d.nextID++
	d.picked = append(d.picked, groupPick{id: d.nextID, src: src})
	d.err = ""
	return true
}

// count is how many times src is in the group.
func (d *groupDialog) count(src string) int {
	n := 0
	for _, p := range d.picked {
		if p.src == src {
			n++
		}
	}
	return n
}

// nth is which copy of its site pick i is (1 for the first).
func (d *groupDialog) nth(i int) int {
	n := 0
	for j := 0; j <= i; j++ {
		if d.picked[j].src == d.picked[i].src {
			n++
		}
	}
	return n
}

func (d *groupDialog) remove(i int) {
	d.picked = append(d.picked[:i:i], d.picked[i+1:]...)
	d.err = ""
}

func (d *groupDialog) move(i, by int) {
	j := i + by
	if j < 0 || j >= len(d.picked) {
		return
	}
	d.picked[i], d.picked[j] = d.picked[j], d.picked[i]
}

// addURL lists a pasted address (normalized) and adds it to the group; it
// returns the address, "" when it isn't one.
func (d *groupDialog) addURL(raw string) string {
	u, err := config.NormalizeURL(strings.TrimSpace(raw))
	if err != nil {
		d.err = T("group.badURL")
		return ""
	}
	if !slices.Contains(d.urls, u) {
		d.urls = append(d.urls, u)
	}
	d.addr = ""
	d.add("u:" + u)
	return u
}

// addLocal lists a chosen folder or HTML file and adds it to the group.
func (d *groupDialog) addLocal(path string) {
	if !slices.Contains(d.locals, path) {
		d.locals = append(d.locals, path)
	}
	d.add("l:" + path)
}

// newGroup opens the New Group sheet.
func (a *App) newGroup() { a.newGroupWith("") }

// newGroupWith opens the New Group sheet with an address already in it
// (from New App).
func (a *App) newGroupWith(addr string) {
	a.showWindow()
	a.dlg.group = groupDialog{open: true, name: T("group.defaultName")}
	if strings.TrimSpace(addr) != "" {
		a.pasteGroupURL(addr)
	}
	a.bump()
}

// pasteGroupURL adds a pasted address to the sheet's group and fetches its
// name and icon, so the row reads as the site rather than a bare address.
func (a *App) pasteGroupURL(raw string) {
	d := &a.dlg.group
	u := d.addURL(raw)
	if u == "" || (d.titles[u] != "" && len(a.siteIcons[u]) > 0) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		md, err := a.svc.FetchMetadata(ctx, u)
		if err != nil {
			return
		}
		a.win.Update(func() {
			if d.titles == nil {
				d.titles = map[string]string{}
			}
			if t := strings.TrimSpace(md.Title); t != "" {
				d.titles[u] = t
			}
			if len(md.IconPNG) > 0 {
				if a.siteIcons == nil {
					a.siteIcons = map[string][]byte{}
				}
				a.siteIcons[u] = md.IconPNG
			}
			a.bump()
		})
	}()
}

// groupCandidates are the Library's apps that can join a group.
func (a *App) groupCandidates() []*domain.Project {
	var out []*domain.Project
	for i := range a.projects {
		pr := &a.projects[i]
		if pr.Config != nil && !pr.Config.IsGroup() && pr.TrashedAt == nil {
			out = append(out, pr)
		}
	}
	return out
}

// groupSrc is how the sheet shows a site: its name, the line under it and
// its icon.
type groupSrc struct {
	name, sub string
	icon      []byte
	globe     bool // no icon yet: a pasted address's globe
}

func (a *App) groupSource(src string) groupSrc {
	d := &a.dlg.group
	switch {
	case strings.HasPrefix(src, "p:"):
		if pr := a.project(src[2:]); pr != nil && pr.Config != nil {
			return groupSrc{name: pr.Config.App.Name, sub: addressLabel(pr.Config.App.Source, pr.Config.App.Name), icon: pr.IconPNG}
		}
		return groupSrc{name: "?", globe: true}
	case strings.HasPrefix(src, "u:"):
		u := src[2:]
		name := d.titles[u]
		if name == "" {
			name = titleForURL(u)
		}
		ic := a.siteIcons[u]
		return groupSrc{name: name, sub: hostLabel(u), icon: ic, globe: len(ic) == 0}
	default:
		l := strings.TrimPrefix(src, "l:")
		return groupSrc{name: localName(l), sub: shortPath(l), icon: a.letterIcon(localName(l))}
	}
}

// pickName is the name pick i gets: the one typed, else its site's name,
// numbered from the second copy of a site on ("ChatGPT 2").
func (a *App) pickName(i int) string {
	d := &a.dlg.group
	if n := strings.TrimSpace(d.picked[i].name); n != "" {
		return n
	}
	name := a.groupSource(d.picked[i].src).name
	if n := d.nth(i); n > 1 {
		name += " " + itoa(n)
	}
	return name
}

// groupSheet is the New Group sheet. It is mounted with the window, closed,
// and opens when New Group… is clicked: sheetFor watches that flag. The
// sites and the footer follow later changes (a site added, a name typed);
// the name field stays put so typing in it does not rebuild the sheet.
func (a *App) groupSheet() {
	a.sheetFor(func() bool { return a.dlg.group.open }, func(v bool) { a.dlg.group.open = v }, 540, func() {
		d := &a.dlg.group
		p := design.Of()
		nameEmpty := ui.NewSignal(strings.TrimSpace(d.name) == "")
		kit.SheetHeader(T("group.title"), nil)
		ui.Column().Style(style.Gap(14)).Children(func() {
			ui.Text(T("group.body")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary), style.LineHeight(1.45))
			kit.TextField(&d.name, T("group.name"), kit.FieldOpts{Placeholder: T("group.defaultName")}).Key("g-name").OnChange(func() {
				nameEmpty.Set(strings.TrimSpace(d.name) == "")
			})
			ui.Dynamic(func() {
				a.rev.Get()
				a.groupPicked(p)
				a.groupSources(p)
				if d.err != "" {
					ui.Text(d.err).Style(style.FontSize(design.FontCaption), style.TextColor(p.Danger))
				}
			})
			ui.Dynamic(func() {
				a.rev.Get()
				kit.SheetFooter(
					T("common.cancel"), T("group.create"), kit.Primary, d.busy,
					len(d.picked) < config.MinGroupMembers || nameEmpty.Get(),
					func() { d.open = false; a.bump() },
					func() { a.createGroup() },
				)
			})
		})
	})
}

// sectionTitle is a small heading in the sheet, with a note on the right.
func sectionTitle(p *design.Palette, title, note string) {
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 2)).Children(func() {
		ui.Text(title).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.Text), style.Grow(1)).Role(ui.RoleHeading)
		if note != "" {
			ui.Text(note).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.FontFeatures("tnum"))
		}
	})
}

// groupPicked is the group as it will be: its sites in rail order, each
// numbered; hovering a row shows the buttons to move or remove it. A site
// that is in more than once gets a name field, to tell its accounts apart.
func (a *App) groupPicked(p *design.Palette) {
	d := &a.dlg.group
	ui.Column().Key("g-picked").Style(style.Gap(6)).Children(func() {
		sectionTitle(p, T("group.inGroup"), T("group.count", "n", len(d.picked), "max", config.MaxGroupMembers))
		if len(d.picked) == 0 {
			ui.Row().Style(style.Padding(14, 12), style.Radius(design.RadiusControl), style.BorderWidth(1), style.BorderColor(p.Divider), style.Justify(style.Center)).Children(func() {
				ui.Text(T("group.empty")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.TextAlign(style.Center))
			})
			return
		}
		kit.GroupBox().Children(func() {
			ui.ScrollView().Style(style.MaxHeight(232)).Children(func() {
				ui.Column().Dividers(style.Rule{Width: 0.5, Color: p.Divider}).Children(func() {
					for i := range d.picked {
						a.pickedRow(p, i)
					}
				})
			})
		})
	})
}

func (a *App) pickedRow(p *design.Palette, i int) {
	d := &a.dlg.group
	pk := &d.picked[i]
	src := a.groupSource(pk.src)
	repeated := d.count(pk.src) > 1
	hov := ui.NewSignal(false)
	row := ui.Row().Key(pk.id).Style(style.MinHeight(design.Row+4), style.Padding(6, 10, 6, 10), style.Gap(10), style.Align(style.Center))
	row.OnHover(func(in bool) { hov.Set(in) })
	row.Children(func() {
		kit.Pop(ui.Row().Key("n").Style(style.Width(20), style.Height(20), style.Radius(10), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(p.Accent)).Children(func() {
			ui.Text(itoa(i+1)).Style(style.FontSize(11), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.TextOnAccent), style.FontFeatures("tnum"))
		}))
		groupIcon(p, src, 28)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			if repeated {
				// Several accounts of one site: name each ("Work", "Home").
				auto := src.name
				if n := d.nth(i); n > 1 {
					auto += " " + itoa(n)
				}
				kit.TextField(&pk.name, T("group.accountName"), kit.FieldOpts{Placeholder: auto}).Key("name").Style(style.Height(26))
			} else {
				ui.Text(a.pickName(i)).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true))
			}
			sub := src.sub
			if repeated {
				sub += " · " + T("group.ownLogin")
			}
			ui.Text(sub).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true))
		})
		// A fixed slot, so the name fields line up whichever buttons show.
		ui.Row().Style(
			style.Width(84), style.Justify(style.End), style.Gap(0), style.NoShrink(true),
			style.Dynamic(func() style.Attr {
				if hov.Get() || row.FocusWithin() {
					return style.Opacity(1)
				}
				return style.Opacity(0.35)
			}),
		).Children(func() {
			if i > 0 {
				kit.IconButton(icons.ArrowUp, T("sites.up")).Key("up").OnClick(func() {
					if !d.busy {
						d.move(i, -1)
						a.bump()
					}
				})
			}
			if i < len(d.picked)-1 {
				kit.IconButton(icons.ChevronDown, T("sites.down")).Key("down").OnClick(func() {
					if !d.busy {
						d.move(i, +1)
						a.bump()
					}
				})
			}
			kit.IconButton(icons.Close, T("sites.remove")).Key("rm").OnClick(func() {
				if !d.busy {
					d.remove(i)
					a.bump()
				}
			})
		})
	})
}

// groupSources lists what can be added: an address field, a folder or
// HTML file, and the Library's apps. A row adds its site each time it is
// clicked, so the same site can be in the group for several accounts.
func (a *App) groupSources(p *design.Palette) {
	d := &a.dlg.group
	full := len(d.picked) >= config.MaxGroupMembers
	addrEmpty := ui.NewSignal(strings.TrimSpace(d.addr) == "")
	submitAddr := func() {
		if strings.TrimSpace(d.addr) != "" && !d.busy && !full {
			a.pasteGroupURL(d.addr)
			a.bump()
		}
	}
	ui.Column().Key("g-sources").Style(style.Gap(8)).Children(func() {
		sectionTitle(p, T("group.addSites"), "")
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			kit.TextField(&d.addr, T("group.addr"), kit.FieldOpts{Placeholder: T("group.addr"), OnSubmit: submitAddr}).Key("g-addr").Style(style.Grow(1)).OnChange(func() {
				addrEmpty.Set(strings.TrimSpace(d.addr) == "")
			})
			ui.Dynamic(func() {
				kit.Button(T("group.addr.add"), kit.ButtonOpts{Disabled: addrEmpty.Get() || full}).Key("g-addr-add").OnClick(submitAddr)
			})
			folder := kit.Button("", kit.ButtonOpts{Icon: icons.Folder, Tooltip: T("create.addSite.local"), Disabled: full}).Key("g-local").
				Label(T("create.addSite.local"))
			folder.Menu(func(m *ui.Menu) {
				addLoc := func(path string) {
					d.addLocal(path)
					a.bump()
				}
				m.Item(T("create.addSite.folder")).OnClick(func() {
					a.pickLocalSite(true, addLoc)
				})
				m.Item(T("create.addSite.file")).OnClick(func() {
					a.pickLocalSite(false, addLoc)
				})
			})
		})
		var srcs []string
		for _, l := range d.locals {
			srcs = append(srcs, "l:"+l)
		}
		for _, u := range d.urls {
			srcs = append(srcs, "u:"+u)
		}
		for _, pr := range a.groupCandidates() {
			srcs = append(srcs, "p:"+pr.ID)
		}
		if len(srcs) == 0 {
			return
		}
		ui.ScrollView().Style(style.MaxHeight(220)).Children(func() {
			ui.Column().Style(style.Gap(2), style.Padding(0, 10, 0, 0)).Children(func() { // room for the scroll bar
				for _, src := range srcs {
					src := src
					a.sourceRow(p, src, full, func() {
						if !d.busy {
							d.add(src)
							a.bump()
						}
					})
				}
			})
		})
		ui.Text(T("group.accountsHint")).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.LineHeight(1.4))
	})
}

// sourceRow is a site that can be added: its icon and name, and on the
// right "Add", or once it is in the group how many times and "Add another
// account".
func (a *App) sourceRow(p *design.Palette, src string, full bool, onAdd func()) {
	d := &a.dlg.group
	s := a.groupSource(src)
	n := d.count(src)
	action := T("group.addSite")
	if n > 0 {
		action = T("group.addAccount")
	}
	hov := ui.NewSignal(false)
	attrs := []style.Attr{
		style.Direction(style.Horizontal), style.Justify(style.Start), style.Gap(10),
		style.Align(style.Center), style.Padding(6, 8, 6, 8), style.Radius(design.RadiusControl),
		style.Cursor(style.CursorPointer), design.Transition(),
	}
	if !full {
		attrs = append(attrs,
			style.Hover(style.Background(p.Hover)),
			style.FocusVisible(style.Background(p.Hover)),
		)
	}
	row := ui.ButtonBase().Key(src).Style(attrs...).Label(s.name + ", " + action).Disabled(full)
	row.OnHover(func(in bool) { hov.Set(in) })
	row.Children(func() {
		groupIcon(p, s, 28)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(s.name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.Text), style.SingleLine(true))
			ui.Text(s.sub).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true))
		})
		if n > 0 {
			ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Padding(2, 8), style.Radius(999), style.Background(p.Accent.Mix(p.Overlay, 0.82)), style.NoShrink(true)).Children(func() {
				kit.Glyph(icons.Check, 10, p.Accent)
				ui.Text(T("group.added", "n", n)).Style(style.FontSize(design.FontCaption), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Accent), style.FontFeatures("tnum"))
			})
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true), style.Opacity(map[bool]float32{true: 0.4, false: 1}[full])).Children(func() {
			ui.Dynamic(func() {
				fg := p.TextSecondary
				if !full && (hov.Get() || row.FocusVisible()) {
					fg = p.Accent
				}
				kit.Glyph(icons.Plus, 12, fg)
				ui.Text(action).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(fg))
			})
		})
	})
	if !full && onAdd != nil {
		row.OnClick(onAdd)
	}
}

// groupIcon is a site's icon in the sheet; a pasted address shows a globe
// until its icon comes.
func groupIcon(p *design.Palette, s groupSrc, size float32) {
	if s.globe {
		ui.Row().Style(style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Radius(size/4), style.Background(p.Hover)).Children(func() {
			kit.Glyph(icons.Globe, size*0.54, p.TextSecondary)
		})
		return
	}
	kit.AppIcon(s.icon, s.name, size)
}

// createGroup makes the group project and opens its settings.
func (a *App) createGroup() {
	d := &a.dlg.group
	d.busy, d.err = true, ""
	a.bump()
	req := appservice.GroupRequest{Name: d.name, Actor: "gui"}
	for i, pk := range d.picked {
		site := appservice.GroupSite{Name: strings.TrimSpace(pk.name)}
		if d.count(pk.src) > 1 {
			site.Name = a.pickName(i) // as the sheet shows it ("ChatGPT 3")
		}
		if id, ok := strings.CutPrefix(pk.src, "p:"); ok {
			site.ProjectID = id
		} else if u, ok := strings.CutPrefix(pk.src, "u:"); ok {
			site.URL = u
		} else if l, ok := strings.CutPrefix(pk.src, "l:"); ok {
			site.Path = l
		}
		req.Sites = append(req.Sites, site)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pr, err := a.svc.CreateGroup(ctx, req)
		a.win.Update(func() {
			d.busy = false
			if err != nil {
				var de *domain.Error
				if errors.As(err, &de) {
					d.err = de.Message
				} else {
					d.err = err.Error()
				}
				a.bump()
				return
			}
			d.open = false
			a.reload("projects")
			a.openProject(pr.ID, 1)
			a.toast(T("group.created"), pr.Config.App.Name, 1)
			a.bump()
		})
	}()
}

// sitesCard is the Sites card at the top of a group's settings: its
// websites in rail order, each with its icon; hovering a row shows the
// buttons to move or remove it; the last row adds one from the Library.
func (a *App) sitesCard(cfg *config.Config, changed func()) {
	g := cfg.App.Group
	if g == nil || !a.settingHit(T("sites.title"), T("sites.add")) {
		return
	}
	p := design.Of()
	ui.Column().Key("sites").Style(style.Gap(8)).Children(func() {
		ui.Text(T("sites.title")).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.Text), style.Padding(0, 2)).Role(ui.RoleHeading)
		kit.GroupBox().Children(func() {
			ui.Column().Dividers(style.Rule{Width: 0.5, Color: p.Divider}).Children(func() {
				for i := range g.Members {
					a.siteRow(cfg, i, changed)
				}
				if len(g.Members) < config.MaxGroupMembers {
					a.addSiteRow(cfg, changed)
				}
			})
		})
	})
}

func (a *App) siteRow(cfg *config.Config, i int, changed func()) {
	p := design.Of()
	g := cfg.App.Group
	m := g.Members[i]
	var icon []byte
	if pr := a.project(m.ProjectID); pr != nil {
		icon = pr.IconPNG
	} else if b := a.memberIconFile(m.Icon); len(b) > 0 {
		icon = b // an address member: the icon fetched when it joined
	} else if m.IsLocal() {
		icon = a.letterIcon(m.Name)
	}
	hov := ui.NewSignal(false)
	row := ui.Row().Key(m.ID).Style(style.MinHeight(design.Row+4), style.Padding(8, 14), style.Gap(12), style.Align(style.Center))
	row.OnHover(func(in bool) { hov.Set(in) })
	row.Children(func() {
		kit.AppIcon(icon, m.Name, 28)
		repeated := false
		for j, o := range g.Members {
			if j != i && o.URL == m.URL && o.Local == m.Local {
				repeated = true
			}
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(1)).Children(func() {
			if repeated {
				// Accounts of one site: a name tells them apart in the rail.
				kit.TextField(&g.Members[i].Name, T("group.accountName"), kit.FieldOpts{Placeholder: T("group.accountName")}).Key("name").Style(style.Height(26)).OnChange(func() {
					if strings.TrimSpace(g.Members[i].Name) != "" {
						changed()
					}
				})
			} else {
				ui.Text(m.Name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true))
			}
			sub := memberLabel(m)
			if repeated {
				sub += " · " + T("group.ownLogin")
			}
			ui.Text(sub).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.SingleLine(true))
		})
		ui.Row().Style(
			style.Gap(0), style.NoShrink(true),
			style.Dynamic(func() style.Attr {
				if hov.Get() || row.FocusWithin() {
					return style.Opacity(1)
				}
				return style.Opacity(0)
			}),
		).Children(func() {
			if i > 0 {
				kit.IconButton(icons.ArrowUp, T("sites.up")).Key("up").OnClick(func() {
					g.Members[i-1], g.Members[i] = g.Members[i], g.Members[i-1]
					syncGroupSource(cfg)
					changed()
				})
			}
			if i < len(g.Members)-1 {
				kit.IconButton(icons.ChevronDown, T("sites.down")).Key("down").OnClick(func() {
					g.Members[i+1], g.Members[i] = g.Members[i], g.Members[i+1]
					syncGroupSource(cfg)
					changed()
				})
			}
			if len(g.Members) > config.MinGroupMembers {
				kit.IconButton(icons.Close, T("sites.remove")).Key("rm").OnClick(func() {
					g.Members = append(g.Members[:i:i], g.Members[i+1:]...)
					syncGroupSource(cfg)
					changed()
				})
			}
		})
	})
}

func (a *App) addSiteRow(cfg *config.Config, changed func()) {
	p := design.Of()
	g := cfg.App.Group
	taken := map[string]bool{}
	for _, m := range g.Members {
		taken[m.ID] = true
	}
	// A site already in the group can come again: another account of it.
	cands := a.groupCandidates()
	btn := ui.ButtonBase().Key("add-site").Label(T("sites.add")).Style(
		style.Direction(style.Horizontal), style.MinHeight(design.Row+4), style.Padding(8, 14),
		style.Gap(12), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.Hover)), style.FocusVisible(style.Background(p.Hover)),
	).FocusRing(false)
	btn.Children(func() {
		ui.Row().Style(style.Width(28), style.Height(28), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.Divider)).Children(func() { kit.Glyph(icons.Plus, 14, p.Accent) })
		ui.Text(T("sites.add")).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Accent))
	})
	addLocal := func(path string) {
		name := config.RepeatName(localName(path), g.Members)
		g.Members = append(g.Members, config.GroupMember{ID: config.MemberID(name, taken), Name: name, Local: path})
		changed()
	}
	btn.Menu(func(m *ui.Menu) {
		m.Item(T("create.addSite.folder")).OnClick(func() {
			a.pickLocalSite(true, addLocal)
		})
		m.Item(T("create.addSite.file")).OnClick(func() {
			a.pickLocalSite(false, addLocal)
		})
		if len(cands) > 0 {
			m.Separator()
		}
		for _, pr := range cands {
			pr := pr
			m.Item(pr.Config.App.Name).OnClick(func() {
				m := memberOfProject(pr, nil)
				m.Name = config.RepeatName(m.Name, g.Members)
				m.ID = config.MemberID(m.Name, taken)
				g.Members = append(g.Members, m)
				changed()
			})
		}
	})
}

// syncGroupSource keeps the group's source on its first website.
func syncGroupSource(cfg *config.Config) {
	if g := cfg.App.Group; g != nil && len(g.Members) > 0 {
		cfg.App.Source.Value = g.Members[0].URL
	}
}

// memberLabel is a member's address, or its folder.
func memberLabel(m config.GroupMember) string {
	if m.IsLocal() {
		return shortPath(m.Local)
	}
	return hostLabel(m.URL)
}

func hostLabel(raw string) string {
	return addressLabel(config.Source{Type: config.SourceURL, Value: raw}, "")
}

// memberOfProject is the group member a Library app becomes: its address,
// or its folder.
func memberOfProject(pr *domain.Project, taken map[string]bool) config.GroupMember {
	c := pr.Config
	m := config.GroupMember{ID: config.MemberID(c.App.Name, taken), Name: c.App.Name, ProjectID: pr.ID}
	if c.App.Source.Type == config.SourceURL {
		m.URL = c.App.Source.Value
	} else {
		m.Local, m.Entry = c.App.Source.Value, c.App.Source.Entry
	}
	return m
}

// memberIconFile is the icon a member keeps beside the database (cached).
func (a *App) memberIconFile(path string) []byte {
	if path == "" || !filepath.IsAbs(path) {
		return nil
	}
	if a.siteIcons == nil {
		a.siteIcons = map[string][]byte{}
	}
	k := "file:" + path
	if b, ok := a.siteIcons[k]; ok {
		return b
	}
	b, _ := os.ReadFile(path)
	a.siteIcons[k] = b
	return b
}
