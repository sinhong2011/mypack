package app

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/appservice"
	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	mpicons "mypack.dev/mypack/internal/icons"
	"mypack.dev/mypack/pkg/config"
)

// Groups in Create: an app is one site or several. "Add another site"
// (from the Library, or a pasted address) turns it into a group; the
// preview draws the rail and the inspector's choices (Show as …) apply to
// the whole group. Removing the last added site makes it a single app
// again.

// createSites is the row of the app's sites under its name: a chip per
// site and the Add button.
func (a *App) createSites() {
	s := &a.create
	if s.normalized == "" && s.local == "" {
		return
	}
	p := design.Of()
	// It folds away as the build starts, so the stage under it glides up.
	kit.Arrive(ui.Column().Key("sites").Style(style.Align(style.Center), style.Gap(8), style.Margin(10, 0, 0, 0))).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Justify(style.Center), style.Wrap(true)).Children(func() {
			if s.isGroup() {
				a.siteChip(a.createMainIcon(), s.mainName(), nil).Key("main")
				for i := range s.more {
					i := i
					site := s.more[i]
					a.siteChip(a.siteIcon(site), a.createSiteName(i), func() {
						s.more = append(s.more[:i:i], s.more[i+1:]...)
						a.syncCreateGroup()
						a.bump()
					}).Key(site.key())
				}
			}
			if len(s.more)+1 < config.MaxGroupMembers {
				a.addSiteButton(p)
			}
		})
		if s.addingAddr {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				hasAddr := ui.NewSignal(strings.TrimSpace(s.moreAddr) != "")
				submit := func() {
					if strings.TrimSpace(s.moreAddr) != "" {
						a.addCreateURL(s.moreAddr)
						a.bump()
					}
				}
				kit.TextField(&s.moreAddr, T("group.addr"), kit.FieldOpts{Placeholder: T("group.addr"), OnSubmit: submit}).
					Key("more-addr").Style(style.Width(260)).AutoFocus().OnChange(func() {
					hasAddr.Set(strings.TrimSpace(s.moreAddr) != "")
				})
				ui.Dynamic(func() {
					kit.Button(T("group.addr.add"), kit.ButtonOpts{Variant: kit.Primary,
						Disabled: !hasAddr.Get()}).Key("more-add").OnClick(submit)
				})
				kit.IconButton(icons.Close, T("common.cancel")).Key("more-x").OnClick(func() {
					s.addingAddr, s.moreAddr = false, ""
					a.bump()
				})
			})
		}
	})
}

// siteChip is a site of the group: its icon and name, × to remove it.
func (a *App) siteChip(icon []byte, name string, remove func()) ui.Element {
	p := design.Of()
	chip := ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(4, 10, 4, 4), style.Radius(999), style.Background(p.Hover), style.MaxWidth(180))
	chip.Children(func() {
		kit.AppIcon(icon, name, 20)
		ui.Text(name).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
		if remove != nil {
			x := ui.ButtonBase().Key("x").Label(T("sites.remove")).Style(
				style.Width(16), style.Height(16),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(8), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(p.Pressed)),
			)
			x.Children(func() { kit.Glyph(icons.Close, 10, p.TextSecondary) })
			x.OnClick(func() {
				remove()
			})
		}
	})
	return chip
}

// addSiteButton opens the menu of sites to add: Library apps, or an
// address.
func (a *App) addSiteButton(p *design.Palette) {
	s := &a.create
	label := T("create.addSite")
	if s.isGroup() {
		label = T("sites.add")
	}
	btn := ui.ButtonBase().Key("add-site").Label(label).Style(
		style.Direction(style.Horizontal), style.Gap(5), style.Align(style.Center),
		style.Padding(5, 10), style.Radius(999), style.Cursor(style.CursorPointer),
		style.BorderWidth(1), style.BorderColor(p.Divider),
		style.Hover(style.Background(p.Hover)),
		style.FocusVisible(style.Background(p.Hover)),
	)
	btn.Children(func() {
		kit.Glyph(icons.Plus, 12, p.Accent)
		ui.Text(label).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Accent))
	})
	btn.Menu(func(m *ui.Menu) {
		m.Item(T("create.addSite.paste")).OnClick(func() {
			s.addingAddr = true
			a.bump()
		})
		m.Item(T("create.addSite.folder")).OnClick(func() {
			a.pickLocalSite(true, a.addCreateLocal)
		})
		m.Item(T("create.addSite.file")).OnClick(func() {
			a.pickLocalSite(false, a.addCreateLocal)
		})
		// A site already in the app can come again: another account of it.
		cands := a.groupCandidates()
		if len(cands) > 0 {
			m.Separator()
			for _, pr := range cands {
				pr := pr
				m.Item(pr.Config.App.Name).OnClick(func() {
					x := newCreateSite(createSite{projectID: pr.ID, name: pr.Config.App.Name})
					if pr.Config.App.Source.Type == config.SourceURL {
						x.url = pr.Config.App.Source.Value
					} else {
						x.local = pr.Config.App.Source.Value
					}
					s.more = append(s.more, x)
					a.syncCreateGroup()
					a.bump()
				})
			}
		}
	})
}

// addCreateURL adds a pasted address and fetches its name and icon.
func (a *App) addCreateURL(raw string) {
	s := &a.create
	u, err := config.NormalizeURL(strings.TrimSpace(raw))
	if err != nil {
		a.toast(T("group.badURL"), "", 2)
		return
	}
	// The same address again is another account of the site.
	name := titleForURL(u)
	if u == s.normalized {
		name = s.mainName()
	}
	for _, x := range s.more {
		if x.url == u {
			name = x.name
		}
	}
	s.more = append(s.more, newCreateSite(createSite{url: u, name: name}))
	s.addingAddr, s.moreAddr = false, ""
	a.syncCreateGroup()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		md, err := a.svc.FetchMetadata(ctx, u)
		if err != nil {
			return
		}
		a.win.Update(func() {
			if a.siteIcons == nil {
				a.siteIcons = map[string][]byte{}
			}
			if len(md.IconPNG) > 0 {
				a.siteIcons[u] = md.IconPNG
			}
			for i := range s.more {
				if s.more[i].url == u && strings.TrimSpace(md.Title) != "" {
					s.more[i].name = strings.TrimSpace(md.Title)
				}
			}
			a.syncCreateGroup()
			a.bump()
		})
	}()
}

// addCreateLocal adds a local folder or HTML file to the app being made.
func (a *App) addCreateLocal(path string) {
	s := &a.create
	s.more = append(s.more, newCreateSite(createSite{local: path, name: localName(path)}))
	a.syncCreateGroup()
}

// pickLocalSite asks for a folder (dir) or an HTML file, then calls add on
// the main thread.
func (a *App) pickLocalSite(dir bool, add func(path string)) {
	go func() {
		o := mygo.OpenDialogOptions{Parent: a.win, Title: T("create.addSite.choose"), ButtonLabel: T("group.addr.add"), Directory: dir}
		if !dir {
			o.Filters = []mygo.FileFilter{{Name: "HTML", Extensions: []string{"html", "htm"}}}
		}
		paths, err := mygo.Dialog.Open(o)
		if err != nil || len(paths) == 0 {
			return
		}
		a.win.Update(func() { add(paths[0]); a.bump() })
	}()
}

func localName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func titleForURL(u string) string {
	h := strings.TrimPrefix(config.RegistrableHost(u), "www.")
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	if h == "" {
		return u
	}
	return strings.ToUpper(h[:1]) + h[1:]
}

func (a *App) siteIcon(site createSite) []byte {
	if pr := a.project(site.projectID); pr != nil {
		return pr.IconPNG
	}
	if site.local != "" {
		return a.letterIcon(site.name)
	}
	return a.siteIcons[site.url]
}

// createMainIcon is the first site's own icon (not the group's grid).
func (a *App) createMainIcon() []byte {
	s := &a.create
	if s.local != "" {
		return a.letterIcon(s.mainName())
	}
	if s.meta != nil && s.metaFor == s.normalized {
		return s.meta.IconPNG
	}
	return nil
}

// letterIcon is a site's letter tile (cached by name).
func (a *App) letterIcon(name string) []byte {
	if a.siteIcons == nil {
		a.siteIcons = map[string][]byte{}
	}
	k := "letter:" + name
	if b, ok := a.siteIcons[k]; ok {
		return b
	}
	b := mpicons.Default(name)
	a.siteIcons[k] = b
	return b
}

// mainName is the first site's name.
func (s *createState) mainName() string {
	if s.local != "" {
		return localName(s.local)
	}
	if s.meta != nil && s.meta.Title != "" {
		return s.meta.Title
	}
	return titleForURL(s.normalized)
}

// createGroupIcon is the grid of the group's site icons (cached).
func (a *App) createGroupIcon() []byte {
	s := &a.create
	pngs := [][]byte{a.createMainIcon()}
	key := s.normalized + s.local
	for _, x := range s.more {
		ic := a.siteIcon(x)
		pngs = append(pngs, ic)
		key += "|" + x.key() + ":" + itoa(len(ic))
	}
	key += ":" + itoa(len(pngs[0]))
	if key != s.groupKey {
		s.groupKey, s.groupIcon = key, mpicons.Group(pngs)
	}
	return s.groupIcon
}

// syncCreateGroup mirrors the sites into the pending config, so the
// preview and the inspector see the group.
func (a *App) syncCreateGroup() {
	s := &a.create
	cfg := a.ensureCfg()
	if !s.isGroup() {
		cfg.App.Group = nil
		return
	}
	taken := map[string]bool{}
	main := config.GroupMember{Name: s.mainName(), URL: s.normalized}
	if s.local != "" {
		main = config.GroupMember{Name: s.mainName(), Local: s.local}
	}
	main.ID = config.MemberID(main.Name, taken)
	taken[main.ID] = true
	g := &config.GroupConfig{Members: []config.GroupMember{main}}
	for _, x := range s.more {
		// A site in twice gets "Name 2", as the app it builds will.
		m := config.GroupMember{Name: config.RepeatName(x.name, g.Members), URL: x.url, Local: x.local, ProjectID: x.projectID}
		m.ID = config.MemberID(m.Name, taken)
		taken[m.ID] = true
		g.Members = append(g.Members, m)
	}
	cfg.App.Group = g
}

// createSiteName is the name of added site i as the group has it
// (numbered when the site is in more than once).
func (a *App) createSiteName(i int) string {
	s := &a.create
	if g := a.ensureCfg().App.Group; g != nil && i+1 < len(g.Members) {
		return g.Members[i+1].Name
	}
	return s.more[i].name
}

// groupSites is the request's site list: the first site, then the added.
func (s *createState) groupSites() []appservice.GroupSite {
	out := []appservice.GroupSite{{URL: s.normalized}}
	if s.local != "" {
		out[0] = appservice.GroupSite{Path: s.local}
	}
	for _, x := range s.more {
		out = append(out, appservice.GroupSite{ProjectID: x.projectID, URL: x.url, Path: x.local})
	}
	return out
}
