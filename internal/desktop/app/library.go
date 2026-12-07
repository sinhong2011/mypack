package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

type libState struct {
	iconSize    float32
	query       *ui.Signal[string]
	view        int // 0 grid, 1 list
	viewInit    bool
	focusSearch bool
	searchH     ui.Element
	sort        libSort
	filter      libFilter
	// filterSig and viewSig follow filter and view so a change remakes
	// only the shelves, not the page (a.bump would): what stays keeps its
	// parent from the frame before, so chips and the view switch animate.
	filterSig *ui.Signal[libFilter]
	viewSig   *ui.Signal[int]
	nav       libNav                 // the shelves as drawn, for the arrow keys
	handles   map[string]*ui.Element // tile and row focus, by app or project ID
	updating  bool                   // Update All is starting its jobs
}

func (l *libState) querySig() *ui.Signal[string] {
	if l.query == nil {
		l.query = ui.NewSignal("")
	}
	return l.query
}

const (
	tileMinW  float32 = 150
	tileGap   float32 = 8
	listIcon  float32 = 28
	listRowH  float32 = 44
	listPadX  float32 = 14
	listColSt float32 = 150
	listColV  float32 = 96
	listColM  float32 = 128
	listColA  float32 = 132
)

// draftCount is how many projects have no installed app.
func (a *App) draftCount() int {
	n := 0
	for i := range a.projects {
		if a.installFor(a.projects[i].ID) == nil {
			n++
		}
	}
	return n
}

// libraryToolbar holds the Library's toolbar items: the view switch and
// the search field.
func (a *App) libraryToolbar() {
	l := &a.lib
	if !a.loaded || len(a.projects)+len(a.installs) == 0 {
		return
	}
	a.sortMenu()
	kit.PillSegmented(&l.view, []kit.PillSegment{{Icon: icons.Grid, Label: T("library.view.grid")}, {Icon: icons.List, Label: T("library.view.list")}},
		T("library.view.label"), false, func(v int) {
			a.settings.LibraryView = []string{"grid", "list"}[v]
			st := a.settings
			go func() { _ = a.svc.SaveSettings(bgctx(), st) }()
			a.lib.libSigs()
			a.lib.viewSig.Set(v) // no bump: see libState
		})
	kit.ToolbarSearch(kit.ToolbarSearchOpts{
		Placeholder: T("library.search"),
		Hotkey:      a.accel(scPalette),
		Query:       l.querySig(),
		Ref:         &l.searchH,
		OnPalette:   a.togglePalette,
	}).Key("search")
	if l.focusSearch {
		l.focusSearch = false
		if l.searchH.Valid() {
			l.searchH.Focus()
		}
	}
	// Down from the search field moves to the first app.
	if l.searchH.Valid() {
		l.searchH.OnShortcut(0, ui.KeyDown, func() {
			l.focusFirst()
		})
	}
}

// libraryEntries is the installed apps and the drafts, filtered by the
// search and sorted, before the status filter.
func (a *App) libraryEntries() (apps, groups, drafts []libEntry) {
	for i := range a.installs {
		in := &a.installs[i]
		if !a.filter(in.Name, a.installDomain(in)) {
			continue
		}
		_, tone := a.installStatus(in)
		e := libEntry{id: in.ID, name: in.Name, tone: tone, modified: in.LastManagedAt,
			update: in.State != domain.InstallExternal && in.UpdateReason != ""}
		if a.installIsGroup(in) {
			e.group = true
			groups = append(groups, e)
		} else {
			apps = append(apps, e)
		}
	}
	for i := range a.projects {
		pr := &a.projects[i]
		if a.installFor(pr.ID) != nil || !a.filter(pr.Config.App.Name, domainOf(pr.Config.App.Source)) {
			continue
		}
		_, tone, _ := a.projectStatus(pr)
		mod := pr.UpdatedAt
		if pr.LastBuild != nil && pr.LastBuild.After(mod) {
			mod = *pr.LastBuild
		}
		e := libEntry{id: pr.ID, name: pr.Config.App.Name, tone: tone, modified: mod, draft: true, group: pr.Config.IsGroup()}
		if e.group {
			groups = append(groups, e)
		} else {
			drafts = append(drafts, e)
		}
	}
	sortEntries(apps, a.lib.sort)
	sortEntries(groups, a.lib.sort)
	sortEntries(drafts, a.lib.sort)
	return apps, groups, drafts
}

// installIsGroup reports whether an installed app is a group of websites.
func (a *App) installIsGroup(in *domain.Installation) bool {
	pr := a.project(in.ProjectID)
	return pr != nil && pr.Config.IsGroup()
}

// groupLine is a group's subtitle: how many websites it holds.
func groupLine(cfg *config.Config) string {
	return T("group.sites", "n", len(cfg.App.Group.Members))
}

func keep(es []libEntry, f libFilter) []libEntry {
	var out []libEntry
	for _, e := range es {
		if e.matches(f) {
			out = append(out, e)
		}
	}
	return out
}

func ids(es []libEntry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.id
	}
	return out
}

func (a *App) libraryView() {
	// Few apps get bigger icons, so the shelves never look empty.
	l := &a.lib

	l.iconSize = 76
	if len(a.installs)+a.draftCount() <= 8 {
		l.iconSize = 88
	}
	if !l.viewInit && a.loaded {
		l.viewInit = true
		if a.settings.LibraryView == "list" {
			l.view = 1
			if l.viewSig != nil {
				l.viewSig.Set(1)
			}
		}
	}
	l.libSigs()
	if l.sort == "" {
		l.sort = sortName
		if s := libSort(a.ui.LibrarySort); s.valid() {
			l.sort = s
		}
	}
	if !a.loaded {
		page(func() {
			ui.Row().Style(style.Gap(tileGap), style.Margin(36, 0, 0, 0)).Children(func() {
				for i := 0; i < 5; i++ {
					ui.Column().Key(i).Style(style.Grow(1), style.Basis(0), style.Align(style.Center), style.Gap(10), style.Padding(14, 8)).Children(func() {
						kit.Shimmer(88, 88, design.AppIconRadius(88))
						kit.Shimmer(80, 12, 6)
						kit.Shimmer(56, 10, 5)
					})
				}
			})
		})
		return
	}
	if len(a.projects) == 0 && len(a.installs) == 0 {
		a.emptyLibrary()
		return
	}
	page(func() {
		// The entries change with App state, which remakes the page; the
		// chips and the filter and view only remake the shelves below.
		allApps, allGroups, allDrafts := a.libraryEntries()
		counts := filterCounts(slices.Concat(allApps, allGroups, allDrafts))
		// A filter left with nothing (the last update installed) shows All.
		filter := func() libFilter {
			l.filterSig.Get() // follows the field; setLibFilter sets both
			if f := l.filter; f == filterAll || counts[f] > 0 {
				return f
			}
			return filterAll
		}
		kinds := 0
		for _, n := range []int{len(allApps), len(allGroups), len(allDrafts)} {
			if n > 0 {
				kinds++
			}
		}
		if counts[filterUpdates]+counts[filterAttention] > 0 || kinds > 1 {
			a.filterChips(counts, filter)
		}
		ui.Dynamic(func() {
			q := l.querySig().Get()
			l.viewSig.Get() // the field is the view; the signal says it changed
			l.filter = filter()
			shown := 0
			first := true
			// The first section's header carries Import Existing App…, at its
			// right, level with the title; New Group… sits on the Groups
			// header when there is one, else on the first.
			var showGroups bool
			header := func(title, count string, groupsHeader bool) {
				ui.Row().Style(style.Align(style.Center), style.Gap(8), style.MinHeight(32)).Children(func() {
					kit.SectionHeader(title, count).Style(style.Grow(1))
					if groupsHeader || first && !showGroups {
						if len(a.groupCandidates()) >= 2 {
							kit.Button(T("menu.newGroup"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Layers}).Key("grp2").OnClick(func() {
								a.newGroup()
							})
						}
					}
					if first {
						kit.Button(T("menu.importApp"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Import}).Key("imp2").OnClick(func() {
							a.importExistingApp()
						})
					}
				})
				first = false
			}
			apps, groups, drafts := keep(allApps, l.filter), keep(allGroups, l.filter), keep(allDrafts, l.filter)
			if ups := a.updatable(); len(ups) > 0 && q == "" && (l.filter == filterAll || l.filter == filterUpdates) {
				a.updatesBanner(ups)
			}
			// The ghost tile invites another website only on the whole Library.
			ghost := l.filter == filterAll
			// My Apps (single websites, installed), Groups (installed or not),
			// then single websites not installed yet.
			single := 0
			for _, in := range a.installs {
				if !a.installIsGroup(&in) {
					single++
				}
			}
			showApps := l.filter != filterDrafts && (single > 0 || len(drafts)+len(groups) == 0)
			showGroups = len(groups) > 0
			// The arrow keys are handled while the tiles are built, so the
			// shelves they move through are known before any is drawn.
			l.nav.secs = nil
			if showApps {
				l.nav.secs = append(l.nav.secs, ids(apps))
			}
			if showGroups {
				l.nav.secs = append(l.nav.secs, ids(groups))
			}
			if len(drafts) > 0 {
				l.nav.secs = append(l.nav.secs, ids(drafts))
			}
			// A shelf sits closer to its own heading than to the shelf above:
			// grid tiles carry their own top padding, so their heading needs
			// little gap, and every shelf after the first gets extra room.
			shelves := 0
			shelf := func() ui.Element {
				gap := float32(14)
				if l.view == 0 {
					gap = 2
				}
				attrs := []style.Attr{style.Gap(gap)}
				if shelves > 0 {
					attrs = append(attrs, style.Margin(12, 0, 0, 0))
				}
				shelves++
				return ui.Column().Style(attrs...)
			}
			item := func(e libEntry, grid bool, i int) {
				if e.draft {
					if pr := a.project(e.id); pr != nil {
						a.projectItem(pr, grid, i)
					}
				} else if in := a.install(e.id); in != nil {
					a.appItem(*in, grid, i)
				}
			}
			if showApps {
				shelf().Children(func() {
					header(T("library.tab.myApps"), countLabel(len(apps)), false)
					if len(apps) == 0 && q == "" && l.filter == filterAll && len(groups) == 0 {
						a.noApps()
						return
					}
					a.collection(len(apps), ghost, func(i int, grid bool) { item(apps[i], grid, i) })
				})
				shown += len(apps)
			}
			if showGroups {
				shelf().Children(func() {
					header(T("library.tab.groups"), countLabel(len(groups)), true)
					a.collection(len(groups), false, func(i int, grid bool) { item(groups[i], grid, i) })
				})
				shown += len(groups)
			}
			if len(drafts) > 0 {
				shelf().Children(func() {
					header(T("library.tab.projects"), countLabel(len(drafts)), false)
					a.collection(len(drafts), ghost && !showApps, func(i int, grid bool) { item(drafts[i], grid, i) })
				})
				shown += len(drafts)
			}
			if shown == 0 {
				if q != "" {
					kit.EmptyState(icons.Search, T("library.noMatches", "query", q), "", nil)
				} else {
					kit.EmptyState(icons.Check, T("library.filter.empty"), "", nil)
				}
			}
			if len(a.installs) > 0 {
				a.libraryFooter()
			}
		})
	})
}

func countLabel(n int) string {
	if n == 0 {
		return ""
	}
	return T("library.count", "count", n)
}

func (a *App) libraryFooter() {
	p := design.Of()
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 4, 0, 4)).Children(func() {
		kit.Glyph(icons.Shield, 13, p.TextTertiary)
		kit.Footnote(T("myapps.footer")).Style(style.MinWidth(0), style.Shrink(1))
	})
}

func (a *App) noApps() {
	p := design.Of()
	ui.Row().Style(style.Padding(18, 20), style.Gap(14), style.Radius(design.RadiusPanel), style.Background(p.Group), style.BorderWidth(0.5), style.BorderColor(p.GroupBorder), style.Align(style.Center)).Children(func() {
		kit.Glyph(icons.Inbox, 26, p.TextTertiary)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			kit.Headline(T("myapps.empty.title"))
			kit.Caption(T("myapps.empty.body"))
		})
		kit.Button(T("menu.importApp"), kit.ButtonOpts{Icon: icons.Import}).Key("imp").OnClick(func() {
			a.importExistingApp()
		})
	})
}

// collection lays n items out as rows of icons standing on shelves (or a
// Finder-style list). With ghost, empty places in the last row invite
// another website.
func (a *App) collection(n int, ghost bool, item func(i int, grid bool)) {
	c := ui.Current()
	if a.lib.view == 1 {
		a.lib.nav.cols = 1
		design.Well(ui.Column().Style(style.Radius(design.RadiusCard), style.Overflow(style.Clip))).Children(func() {
			kit.TableHeader([]kit.TableColumn{
				{Title: T("list.col.name")}, {Title: T("list.col.status"), Width: listColSt},
				{Title: T("list.col.version"), Width: listColV}, {Title: T("list.col.modified"), Width: listColM}, {Width: listColA},
			}, listPadX)
			ui.Column().Children(func() {
				for i := 0; i < n; i++ {
					item(i, false)
				}
			})
		})
		return
	}
	size := a.lib.iconSize
	winSize := c.Size()
	ui.Dynamic(func() {
		w := winSize.Get().Width
		avail := w - design.SidebarWidth - 64
		minW := size + 56
		cols := max(2, int((avail+tileGap)/(minW+tileGap)))
		a.lib.nav.cols = cols
		rows := (n + cols - 1) / cols
		if rows == 0 {
			rows = 1
		}
		ui.Column().Style(style.Gap(10), style.Margin(0, -6)).Children(func() {
			for r := 0; r < rows; r++ {
				ui.Box().Key(r).Children(func() {
					ui.Row().Style(style.Gap(tileGap), style.Align(style.Start)).Children(func() {
						for k := 0; k < cols; k++ {
							i := r*cols + k
							cell := ui.Column().Key(k).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
							cell.Children(func() {
								switch {
								case i < n:
									item(i, true)
								case ghost && i == n:
									a.ghostTile(size)
								}
							})
						}
					})
				})
			}
		})
	})
}

// ghostTile is a dashed placeholder at the end of the grid that adds a website.
func (a *App) ghostTile(size float32) {
	p := design.Of()
	hov := ui.NewSignal(false)
	b := ui.ButtonBase().Key("ghost").Label(T("library.ghost")).Style(style.Direction(style.Vertical), style.Align(style.Center), style.Padding(14, 6, 12, 6), style.Cursor(style.CursorPointer))
	b.OnHover(func(in bool) { hov.Set(in) })
	b.Children(func() {
		r := design.AppIconRadius(size)
		box := ui.Box().Style(
			style.Width(size), style.Height(size),
			style.Align(style.Center), style.Justify(style.Center), style.Radius(r),
			style.Dynamic(func() style.Attr {
				if hov.Get() {
					return style.Background(p.AccentSoft)
				}
				return style.Attr{}
			}),
		)
		box.Draw(func(pt *ui.Painter, rr ui.Rect) {
			col := design.Fade(p.TextTertiary, 0.55)
			if hov.Peek() {
				col = p.AccentText
			}
			pt.StrokeDashed(rr, col, r, 1.5)
		})
		ui.Effect(func() {
			_ = hov.Get()
			box.Repaint()
		})
		box.Children(func() {
			ui.Dynamic(func() {
				col := design.Fade(p.TextTertiary, 0.55)
				if hov.Get() {
					col = p.AccentText
				}
				kit.Glyph(icons.Plus, size*0.26, col)
			})
		})
		kit.Press(box, 0)
		ui.Text(T("library.ghost")).Style(
			style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)),
			style.Dynamic(func() style.Attr {
				if hov.Get() {
					return style.TextColor(p.AccentText)
				}
				return style.TextColor(design.Fade(p.TextTertiary, 0.55))
			}),
			style.SingleLine(true), style.MaxWidth(style.Percent(100)), style.TextAlign(style.Center), style.Margin(12, 0, 0, 0),
		)
	})
	b.OnClick(func() {
		a.newApp()
	})
}

// tileData is what a library tile or row shows.
type tileData struct {
	icon     []byte
	members  []kit.GroupMember // a group's sites, drawn as a mosaic
	name     string
	domain   string
	status   string
	tone     kit.Tone
	badge    kit.BadgeKind
	busy     bool
	progress float64
	version  string
	modified string
	menu     func(m *ui.Menu)
	idx      int
	pid      string // the project, for the icon that flies to its page
	key      string // the app or project ID, for the arrow keys
	// The one-click action (Open the app, or Build a draft).
	action     string
	actionIcon *ui.SVG
	run        func()
}

// iconArt draws the tile's icon: a group's mosaic, or the app's own.
func (d tileData) iconArt(size float32, o kit.IconOpts) ui.Element {
	if len(d.members) > 0 {
		return kit.GroupIcon(d.members, size, o)
	}
	return kit.AppIconOpts(d.icon, d.name, size, o)
}

// groupMembers are a group's sites for its mosaic, in the group's order.
func (a *App) groupMembers(cfg *config.Config) []kit.GroupMember {
	if cfg == nil || !cfg.IsGroup() {
		return nil
	}
	var out []kit.GroupMember
	for _, m := range cfg.App.Group.Members {
		out = append(out, kit.GroupMember{PNG: a.memberIcon(m), Name: m.Name})
	}
	return out
}

// memberIcon finds a group member's icon: the project it was made from,
// the icon fetched when its address was pasted, or a Library app on the
// same site. Nil draws its initial.
func (a *App) memberIcon(m config.GroupMember) []byte {
	if pr := a.project(m.ProjectID); pr != nil && len(pr.IconPNG) > 0 {
		return pr.IconPNG
	}
	if m.IsLocal() {
		return a.letterIcon(m.Name)
	}
	if b := a.siteIcons[m.URL]; len(b) > 0 {
		return b
	}
	dom := strings.TrimPrefix(domainOf(config.Source{Type: config.SourceURL, Value: m.URL}), "www.")
	if dom == "" {
		return nil
	}
	for i := range a.projects {
		pr := &a.projects[i]
		if !pr.Config.IsGroup() && len(pr.IconPNG) > 0 && strings.TrimPrefix(domainOf(pr.Config.App.Source), "www.") == dom {
			return pr.IconPNG
		}
	}
	return nil
}

// tile is an app floating on the canvas: its icon over a soft glow in its
// own colour, the name and one compact status line. Hover blooms the
// glow and shows its quick actions; keyboard focus
// rings it in the accent.
func (a *App) tile(d tileData, onOpen func()) {
	p := design.Of()
	size := a.lib.iconSize
	hov := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	b := ui.ButtonBase().Key(d.key).Label(d.name).Style(style.Direction(style.Vertical), style.Align(style.Center), style.Justify(style.Start), style.Padding(14, 6, 12, 6), style.Gap(0), style.Radius(design.RadiusPanel), style.Cursor(style.CursorPointer)).Description(d.status)
	kit.Arrive(b)
	b.FocusRing(false)
	if d.key != "" {
		b.Ref(a.lib.handle(d.key))
		a.lib.arrows(b, d.key, true)
	}
	b.OnHover(func(in bool) { hov.Set(in) })
	b.OnPress(func(down bool) { pressed.Set(down) })
	if d.menu != nil {
		b.ContextMenu(d.menu)
	}
	if d.run != nil {
		b.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
				d.run()
			}
		})
		b.OnShortcut(0, ui.KeyEnter, d.run)
	}
	b.Children(func() {
		holder := ui.Box().Style(
			style.Width(size), style.Height(size), style.NoShrink(true),
			ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true}),
			style.Dynamic(func() style.Attr {
				// Hover lifts the icon off the canvas; a press sinks it.
				switch {
				case pressed.Get():
					return style.Scale(0.97)
				case hov.Get():
					return style.Of(style.Y(-3), style.Scale(1.03))
				default:
					return style.Attr{}
				}
			}),
		)
		holder.Children(func() {
			if d.busy {
				kit.ProgressRing(size+12, 3, d.progress, p.Accent, p.Fill).Style(style.Position(style.Absolute), style.Top(-6), style.Left(-6), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					d.iconArt(size-12, kit.IconOpts{Shadow: true})
				})
				return
			}
			d.iconArt(size, kit.IconOpts{Shadow: true})
			ui.Show(b.FocusVisible, func() {
				// Keyboard focus: an underline under the icon, no ring.
				ui.Box().Key("focus").Style(style.Position(style.Absolute), style.Left(size*0.3), style.Right(size*0.3), style.Bottom(-6), style.Height(1.5), style.Radius(0.75), style.Background(p.Accent)).PassThrough(true).AccessHidden(true)
			})
			kit.IconBadge(d.badge, size)
			a.tileActions(d, size, func() bool { return hov.Get() || b.FocusVisible() })
		})
		ui.Text(d.name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.Text), style.SingleLine(true), style.MaxWidth(style.Percent(100)), style.TextAlign(style.Center), style.Margin(12, 0, 0, 0))
		// One compact line: a status dot and word when it matters, else
		// the site.
		ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Justify(style.Center), style.MaxWidth(style.Percent(100)), style.Margin(2, 0, 0, 0)).Children(func() {
			if d.status != "" {
				fg, _ := kit.ToneColors(p, d.tone)
				if d.tone == kit.ToneNeutral {
					fg = p.TextTertiary
				}
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(fg), style.NoShrink(true))
				ui.Text(d.status).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true), style.MinWidth(0))
				return
			}
			ui.Text(d.domain).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary), style.SingleLine(true), style.MinWidth(0))
		})
	})
	if onOpen != nil {
		b.OnClick(onOpen)
	}
}

func (a *App) row(d tileData, i int, onOpen func()) {
	p := design.Of()
	b := ui.ButtonBase().Key(d.key).Label(d.name).Style(style.Direction(style.Horizontal), style.Justify(style.Start), style.Height(listRowH), style.Padding(0, listPadX, 0, listPadX), style.Gap(12), style.Align(style.Center), style.Cursor(style.CursorPointer)).Description(d.status)
	kit.TableRowBG(b, i, false)
	kit.Arrive(b)
	if d.key != "" {
		b.Ref(a.lib.handle(d.key))
		a.lib.arrows(b, d.key, false)
	}
	if d.menu != nil {
		b.ContextMenu(d.menu)
	}
	b.Children(func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(listIcon), style.Height(listIcon), style.NoShrink(true)).Children(func() {
				d.iconArt(listIcon, kit.IconOpts{})
			})
			ui.Column().Style(style.MinWidth(0), style.Gap(0)).Children(func() {
				ui.Text(d.name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true))
				ui.Text(d.domain).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true))
			})
		})
		ui.Row().Style(style.Width(listColSt), style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
			if d.busy {
				kit.ProgressRing(14, 2, d.progress, p.Accent, p.Fill)
				ui.Text(d.status).Style(style.FontSize(design.FontSmall), style.TextColor(p.AccentText), style.SingleLine(true))
				return
			}
			kit.StatusDot(d.status, d.tone)
		})
		ui.Text(d.version).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.Width(listColV), style.NoShrink(true), style.SingleLine(true), style.FontFeatures("tnum"))
		ui.Text(d.modified).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.Width(listColM), style.NoShrink(true), style.SingleLine(true))
		ui.Row().Style(style.Width(listColA), style.NoShrink(true), style.Justify(style.End), style.Gap(4), style.Align(style.Center)).Children(func() {
			if d.run != nil {
				kit.Button(d.action, kit.ButtonOpts{Size: design.ControlSM, Icon: d.actionIcon}).Key("open").OnClick(d.run)
			}
			if d.menu != nil {
				kit.IconButton(icons.More, T("common.more")).Key("more").Style(style.Width(26), style.Height(26)).Menu(d.menu)
			}
		})
	})
	if onOpen != nil {
		b.OnClick(onOpen)
	}
}

func (a *App) emptyLibrary() {
	p := design.Of()
	ui.ScrollView().Style(style.Grow(1), style.Basis(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinHeight(style.Percent(100)), style.Align(style.Center), style.Justify(style.Center), style.Padding(design.TitleBarH+24, 40, 48, 40)).Children(func() {
			ui.Column().Style(style.Width(600), style.MaxWidth(style.Percent(100)), style.Gap(0), style.Align(style.Stretch)).Children(func() {
				// No hero: one plain line, then the field.
				ui.Column().Style(style.Gap(4)).Children(func() {
					kit.PageTitle(T("library.empty.title"))
					ui.Text(T("library.empty.body")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary))
				})
				s := &a.create
				ui.Box().Style(style.Height(16))
				submit := func() {
					if strings.TrimSpace(s.input) != "" {
						s.setInput(s.input)
						a.nav(secCreate)
					}
				}
				kit.URLField(&s.input, kit.URLFieldOpts{
					Placeholder: T("create.url.placeholder"), Label: T("create.url.label"), AutoFocus: true,
					Action: T("library.empty.cta"), ActionOff: strings.TrimSpace(s.input) == "", Paste: T("create.paste"),
					OnPaste: func(text string) bool {
						if t := strings.TrimSpace(text); t != "" {
							s.setInput(t)
							a.nav(secCreate)
							return true
						}
						return false
					},
					OnPasteBtn: a.pasteIntoCreate,
					OnDrop: func(files []string) {
						if len(files) > 0 {
							s.setInput(files[0])
							a.nav(secCreate)
						}
					},
					OnSubmit: submit,
					OnAction: submit,
				}).Key("hero")
				ui.Row().Style(style.Justify(style.Start), style.Gap(6), style.Margin(12, 0, 0, 0)).Children(func() {
					kit.Footnote(T("create.drop.hint"))
					kit.Button(T("create.chooseFile"), kit.ButtonOpts{Variant: kit.Plain, Size: 18}).Key("choose").Style(style.FontSize(design.FontSmall)).OnClick(func() {
						a.nav(secCreate)
						a.chooseLocalSource()
					})
				})
				ui.Column().Style(style.Margin(36, 0, 0, 0)).Children(func() { a.createSuggestions() })
			})
		})
	})
}

// pasteIntoCreate reads an http(s) URL from the clipboard into Create.
func (a *App) pasteIntoCreate() {
	c := ui.Current()
	s := strings.TrimSpace(c.Clipboard().Text())
	if s == "" {
		return
	}
	a.create.setInput(s)
	a.nav(secCreate)
}

func (a *App) filter(name, domain string) bool {
	q := strings.ToLower(strings.TrimSpace(a.lib.querySig().Peek()))
	return q == "" || strings.Contains(strings.ToLower(name), q) || strings.Contains(strings.ToLower(domain), q)
}

func (a *App) installDomain(in *domain.Installation) string {
	dom := in.SourceURL
	if pr := a.project(in.ProjectID); pr != nil {
		return domainOf(pr.Config.App.Source)
	}
	if dom != "" {
		dom = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(dom, "https://"), "http://"), "/")
		dom = strings.TrimPrefix(dom, "www.")
	}
	return dom
}

func (a *App) projectItem(pr *domain.Project, grid bool, i int) {
	st, tone, busy := a.projectStatus(pr)
	meta := ago(pr.UpdatedAt)
	if pr.LastBuild != nil {
		meta = ago(*pr.LastBuild)
	}
	prc := *pr
	site := domainOf(pr.Config.App.Source)
	var members []kit.GroupMember
	if pr.Config.IsGroup() {
		site = groupLine(pr.Config)
		members = a.groupMembers(pr.Config)
	}
	d := tileData{icon: pr.IconPNG, members: members, name: pr.Config.App.Name, domain: site, status: st, tone: tone, busy: busy,
		version: pr.Config.App.Version, modified: meta, menu: func(m *ui.Menu) { a.projectMenu(m, &prc) }, idx: i, pid: pr.ID, key: pr.ID}
	if busy {
		d.progress = -1
		if j := a.latestJob(pr.ID); j != nil {
			d.progress = j.Progress
		}
	}
	if tone == kit.ToneDanger {
		d.badge = kit.BadgeFailed
	}
	if !busy {
		d.action, d.actionIcon, d.run = a.projectLaunch(pr)
	}
	id := pr.ID
	onOpen := func() { a.openProject(id, 0) }
	if grid {
		a.tile(d, onOpen)
	} else {
		a.row(d, i, onOpen)
	}
}

func (a *App) installStatus(in *domain.Installation) (string, kit.Tone) {
	switch {
	case in.State == domain.InstallExternal:
		return T("status.readOnly"), kit.ToneNeutral
	case in.State == domain.InstallMissing:
		return T("status.missing"), kit.ToneWarning
	case in.State == domain.InstallAttention:
		return T("status.attention"), kit.ToneDanger
	case in.UpdateReason != "":
		return T("status.update"), kit.ToneAccent
	}
	return T("status.installed"), kit.ToneSuccess
}

func (a *App) appItem(in domain.Installation, grid bool, i int) {
	st, tone := a.installStatus(&in)
	site := a.installDomain(&in)
	var members []kit.GroupMember
	if pr := a.project(in.ProjectID); pr != nil && pr.Config.IsGroup() {
		site = groupLine(pr.Config)
		members = a.groupMembers(pr.Config)
	}
	d := tileData{icon: in.IconPNG, members: members, name: in.Name, domain: site, status: st, tone: tone,
		version: in.Version, modified: ago(in.LastManagedAt), menu: func(m *ui.Menu) { a.appMenu(m, in) }, idx: i, pid: in.ProjectID, key: in.ID}
	switch {
	case in.State == domain.InstallExternal:
		d.badge = kit.BadgeLocked
	case in.State == domain.InstallMissing:
		d.badge = kit.BadgeWarning
	case in.State == domain.InstallAttention:
		d.badge = kit.BadgeFailed
	case in.UpdateReason != "":
		d.badge = kit.BadgeUpdate
	}
	if in.ProjectID != "" {
		if j := a.latestJob(in.ProjectID); j != nil && (j.Status == domain.JobRunning || j.Status == domain.JobQueued) {
			d.busy, d.progress, d.status, d.tone = true, j.Progress, stageLabel(*j), kit.ToneAccent
		}
	}
	if !d.busy {
		if in.State == domain.InstallMissing {
			id := in.ID
			d.action, d.actionIcon, d.run = T("action.locate"), icons.Folder, func() { a.dlg.details = detailsDialog{open: true, id: id}; a.bump() }
		} else {
			id := in.ID
			d.action, d.actionIcon, d.run = T("action.open"), icons.Play, func() { a.openInstall(id) }
		}
	}
	if grid && tone == kit.ToneSuccess && !d.busy {
		d.status = "" // installed and healthy: the tile stays quiet
	}
	id := in.ID
	onOpen := func() { a.dlg.details = detailsDialog{open: true, id: id}; a.bump() }
	if grid {
		a.tile(d, onOpen)
	} else {
		a.row(d, i, onOpen)
	}
}

// appMenu is the My Apps context menu.
func (a *App) appMenu(m *ui.Menu, in domain.Installation) {
	managed := in.State != domain.InstallExternal
	if in.State == domain.InstallMissing {
		m.Item(T("action.locate")).OnClick(func() {
			a.dlg.details = detailsDialog{open: true, id: in.ID}
			a.bump()
		})
	} else {
		m.Item(T("action.open")).OnClick(func() {
			a.openInstall(in.ID)
		})
	}
	a.pinMenuItem(m, installPinKey(&in))
	if managed && in.UpdateReason != "" {
		m.Item(T("action.reviewUpdate")).OnClick(func() {
			a.dlg.openUpdate(&in)
			a.bump()
		})
	}
	if managed && in.ProjectID != "" {
		m.Item(T("action.edit")).OnClick(func() {
			a.openProject(in.ProjectID, 1)
		})
		m.Item(T("action.repair")).OnClick(func() {
			a.dlg.repair = installDialog{open: true, id: in.ID}
			a.bump()
		})
	}
	if !managed {
		m.Item(T("action.createCopy")).OnClick(func() {
			a.create.reset(a.host)
			a.create.setInput(in.SourceURL)
			a.create.name, a.create.nameEdited = in.Name, true
			a.nav(secCreate)
		})
	}
	if in.State == domain.InstallMissing {
		m.Item(T("locate.remove")).OnClick(func() {
			a.forgetApp(in.ID, in.Name)
		})
	}
	m.Item(T("action.reveal")).Disabled(in.State == domain.InstallMissing).OnClick(func() {
		a.reveal(in.Path)
	})
	m.Item(T("action.details")).OnClick(func() {
		a.dlg.details = detailsDialog{open: true, id: in.ID}
		a.bump()
	})
	if managed {
		m.Separator()
		m.Item(T("action.uninstall")).Danger().OnClick(func() {
			a.dlg.uninstall = uninstallDialog{open: true, id: in.ID}
			a.bump()
		})
	}
}

// tileActions is a tile's quick actions: one floating capsule that rises
// out of the icon's bottom edge while the tile is hovered or focused,
// the one-click action (Open, Build, Locate) and, after a hairline, More.
// One place for both keeps the icon's corners clear for its status badge.
func (a *App) tileActions(d tileData, size float32, show func() bool) {
	if d.run == nil && d.menu == nil {
		return
	}
	p := design.Of()
	const h = 26
	capHov := ui.NewSignal(false)
	moreFocused := ui.NewSignal(false)
	visible := func() bool { return show() || capHov.Get() || moreFocused.Get() }
	// Wider than the icon so a long label never squeezes More out.
	bar := ui.Row().Key("actions").Style(style.Position(style.Absolute), style.Left(-40), style.Right(-40), style.Bottom(-h/3), style.Justify(style.Center)).PassThrough(true)
	bar.Children(func() {
		capsule := ui.Row().Key("capsule").Style(
			style.Height(h), style.Radius(h/2), style.Padding(2), style.Gap(1), style.NoShrink(true),
			style.Align(style.Center), style.Background(p.Overlay), style.BorderWidth(0.5), style.BorderColor(p.BorderStrong),
			ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true, Opacity: true}),
			style.Dynamic(func() style.Attr {
				if !visible() {
					return style.Of(style.Y(6), style.Scale(0.9), style.Opacity(0))
				}
				return style.Opacity(1)
			}),
		).PassThrough(func() bool { return !visible() })
		capsule.OnHover(func(in bool) { capHov.Set(in) })
		design.Elevate(capsule, design.Floating)
		capsule.Children(func() {
			if d.run != nil {
				act := ui.ButtonBase().Key("launch").Label(d.action+" "+d.name).Style(
					style.Direction(style.Horizontal), style.Height(h-4), style.Padding(0, 8, 0, 8),
					style.Gap(4), style.Align(style.Center), style.Radius((h-4)/2), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(p.Hover)),
				)
				kit.Press(act, 0)
				act.Children(func() {
					kit.Glyph(d.actionIcon, 12, p.TextSecondary)
					ui.Text(d.action).Style(style.FontSize(design.FontCaption), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true), style.MaxWidth(size))
				})
				act.OnClick(func() {
					d.run()
				})
			}
			if d.run != nil && d.menu != nil {
				ui.Box().Key("sep").Style(style.Width(0.5), style.Height(h-12), style.Background(p.Divider), style.Margin(0, 1, 0, 1), style.NoShrink(true)).AccessHidden(true)
			}
			if d.menu != nil {
				more := ui.ButtonBase().Key("more").Label(T("common.more")).Style(
					style.Width(h-4), style.Height(h-4), style.Radius((h-4)/2),
					style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(p.Hover)),
				).Tooltip(T("common.more")).Menu(d.menu)
				more.OnFocus(func(f bool) { moreFocused.Set(f) })
				kit.Press(more, 0)
				more.Children(func() { kit.Glyph(icons.More, 13, p.TextSecondary) })
			}
		})
	})
}
