package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/catalog"
	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/runtime/userscript"
)

// The Extensions page: two tabs, Installed and Hub, like an app store's
// "Updates" and "Discover", with one search over the tab shown. Rows and
// cards open the Details sheet; the toolbar's Add Extension opens a sheet
// with the three ways to add one (address, file, write it).

// extToolbar is the page's primary action, where New App is elsewhere.
func (a *App) extToolbar() {
	if a.ext.edit.open {
		a.extEditorToolbar()
		return
	}
	kit.NewPill(T("ext.add.title"), "", a.toolbarW > 0 && a.toolbarW < 700).Key("tb-ext").OnClick(func() {
		a.ext.adding = true
		a.bump()
	})
}

func (a *App) extensionsView() {
	if a.ext.querySig == nil {
		a.ext.querySig = ui.NewSignal(a.ext.query)
	}
	if a.ext.tabSig == nil {
		a.ext.tabSig = ui.NewSignal(a.ext.tab)
	}
	// Installs, updates and removals elsewhere (the CLI, another window)
	// show here as soon as the store's index changes.
	if !a.ext.loaded || !a.extStore().Modified().Equal(a.ext.indexMod) {
		a.reloadInstalledExtensions()
	}
	if a.ext.edit.open {
		a.extEditorView()
		return
	}
	page(func() {
		a.extTabsRow()
		// A tab change remakes only the tab body, not the page (a.bump
		// would), so the body keeps a parent that was on screen and its
		// TabSwap Enter plays, and the pill's thumb glides.
		ui.DynamicOn(a.ext.tabSig.Get, func(tab int) {
			body := ui.Column().Key(fmt.Sprint("tab", tab)).Style(style.Gap(24))
			kit.TabSwap(body, a.ext.tabDir).Children(func() {
				if tab == 0 {
					a.extInstalledTab()
				} else {
					a.extHubTab()
				}
			})
		})
	})
	a.extAddSheet()
	a.extReviewSheet()
	a.extDetailSheet()
}

// extTabsRow: the tabs, and the search of the tab shown.
func (a *App) extTabsRow() {
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		segs := []kit.PillSegment{
			{Label: T("ext.tab.installed"), Count: fmt.Sprint(len(a.ext.installed))},
			{Label: T("ext.tab.hub"), Count: fmt.Sprint(len(a.ext.hub))},
		}
		kit.PillSegmented(&a.ext.tab, segs, T("nav.extensions"), true, func(next int) {
			a.ext.tabDir = 1
			if next < a.ext.tabSig.Peek() {
				a.ext.tabDir = -1
			}
			a.ext.tabSig.Set(next) // no bump: see extensionsView
		})
		ui.Spacer()
		ui.DynamicOn(a.ext.tabSig.Get, func(tab int) {
			ph := T("ext.search.installed")
			if tab == 1 {
				ph = T("ext.search.hub")
			}
			kit.SearchField(a.ext.querySig, ph, nil, 260).Key("q")
		})
	})
}

// ---- Installed -------------------------------------------------------------------

func (a *App) extInstalledTab() {
	p := design.Of()
	if len(a.ext.installed) == 0 {
		kit.EmptyState(icons.Puzzle, T("ext.empty.title"), T("ext.empty.body"), func() {
			kit.Button(T("ext.empty.browse"), kit.ButtonOpts{Variant: kit.Primary}).Key("browse").OnClick(func() {
				a.ext.tab, a.ext.tabDir = 1, 1
				a.ext.tabSig.Set(1)
				a.bump() // remakes the pill on the new tab
			})
			kit.Button(T("ext.add.title"), kit.ButtonOpts{Icon: icons.Plus}).Key("add").OnClick(func() {
				a.ext.adding = true
				a.bump()
			})
		})
		return
	}
	kit.Note(icons.Info, T("ext.runtimeNote"), kit.ToneNeutral)
	ui.Dynamic(func() {
		q := a.ext.querySig.Get()
		a.ext.query = q
		var shown []userscript.Entry
		on := 0
		for _, e := range a.ext.installed {
			if e.Enabled {
				on++
			}
			m := a.ext.metas[e.ID]
			if extMatches(q, e.Name, e.Description, strings.Join(m.Sites(), " ")) {
				shown = append(shown, e)
			}
		}
		ui.Column().Key("installed").Style(style.Gap(8)).Children(func() {
			kit.Eyebrow(T("ext.installed.count", "on", on, "n", len(a.ext.installed))).Style(style.Padding(0, 2))
			if len(shown) == 0 {
				ui.Text(T("ext.search.none")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary), style.Padding(8, 2))
				return
			}
			kit.GroupBox().Children(func() {
				for _, e := range shown {
					a.extInstalledRow(e)
				}
			})
		})
	})
}

// extInstalledRow: the whole row opens Details; the switch turns it on or
// off where it is.
func (a *App) extInstalledRow(e userscript.Entry) {
	p := design.Of()
	m := a.ext.metas[e.ID]
	row := ui.ButtonBase().Key(e.ID).Label(e.Name).Style(
		style.Direction(style.Horizontal), style.Justify(style.Start),
		style.Padding(12, 14), style.Gap(12), style.Align(style.Center),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(p.Fill)),
		design.Transition(),
	)
	row.Children(func() {
		kit.Placeholder(e.Name, 38)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
				nameColor := p.Text
				if !e.Enabled {
					nameColor = p.TextSecondary
				}
				ui.Text(e.Name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(nameColor), style.SingleLine(true))
				if e.Version != "" {
					ui.Text(e.Version).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary))
				}
			})
			if e.Description != "" {
				ui.Text(e.Description).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.SingleLine(true))
			}
			scope := T("ext.scope.all")
			if len(e.Apps) > 0 {
				scope = T("ext.scope.some", "n", len(e.Apps))
			}
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				kit.Glyph(icons.Globe, 12, p.TextTertiary)
				ui.Text(sitesLabel(m.Sites())+"  ·  "+scope).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary), style.SingleLine(true), style.MinWidth(0))
				// Where the file stands, in words: the Hub's exact file, a
				// changed copy, or behind the Hub. Nothing for the rest.
				where, tone := "", p.TextTertiary
				switch {
				case e.Edited:
					where, tone = T("ext.editor.editedPill"), p.AccentText
				case a.extVerified(e):
					where = T("ext.badge.hub")
				case a.hubFor(e) != nil:
					where, tone = T("ext.badge.update"), p.AccentText
				}
				if where != "" {
					ui.Text("·").Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary))
					if a.extVerified(e) {
						kit.Glyph(icons.Shield, 12, p.TextTertiary)
					}
					ui.Text(where).Style(style.FontSize(design.FontCaption), style.TextColor(tone), style.SingleLine(true))
				}
			})
		})
		if a.extBusy(e.ID) {
			kit.Spinner(14, p.TextSecondary)
		}
		on := e.Enabled
		kit.Switch(&on, T("ext.enabled", "name", e.Name)).Key("on").OnChange(func() {
			a.setExtEnabled(e.ID, on)
		})
		kit.Glyph(icons.ChevronRt, 14, p.TextTertiary)
	})
	row.OnClick(func() {
		a.openExtDetail(e.ID, "")
	})
}

// ---- Hub -------------------------------------------------------------------------

func (a *App) extHubTab() {
	p := design.Of()
	ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Wrap(true)).Children(func() {
		kit.Secondary(T("ext.hub.body")).Style(style.LineHeight(1.45))
		// How review works, in the repository the extensions come from.
		kit.Button(T("ext.hub.how"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.External}).Key("how").OnClick(func() {
			a.do(func(ctx context.Context) error {
				return a.svc.OpenURL(ctx, catalog.HubRepo+"#how-the-hub-stays-what-was-reviewed")
			}, a.toastErr)
		})
	})
	ui.Dynamic(func() {
		q := a.ext.querySig.Get()
		a.ext.query = q
		var shown []catalog.Script
		for _, s := range a.ext.hub {
			if extMatches(q, s.Name, s.Description, s.Author, strings.Join(s.Sites, " ")) {
				shown = append(shown, s)
			}
		}
		if len(shown) == 0 {
			ui.Text(T("ext.search.none")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary), style.Padding(8, 2))
			return
		}
		ui.Row().Key("cards").Style(style.Gap(14), style.Wrap(true), style.Align(style.Stretch)).Children(func() {
			for _, s := range shown {
				a.extHubCard(s)
			}
		})
	})
	// The way to everything else.
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 2)).Children(func() {
		kit.Glyph(icons.Info, 14, p.TextTertiary)
		ui.Text(T("ext.hub.more")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary))
		kit.Button(T("ext.add.title"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Plus}).Key("more").OnClick(func() {
			a.ext.adding = true
			a.bump()
		})
	})
}

// extHubCard: the card opens Details; its button installs, or says it is.
func (a *App) extHubCard(s catalog.Script) {
	p := design.Of()
	inst := a.hubInstalled(s)
	card := ui.ButtonBase().Key(s.URL).Label(s.Name).Style(
		style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start),
		style.Width(320), style.Padding(18), style.Gap(12), style.Radius(design.RadiusPanel),
		style.Background(p.Raised), style.BorderWidth(0.5), style.BorderColor(p.GroupBorder),
		style.Cursor(style.CursorPointer),
		design.Transition(),
	)
	design.Elevate(card, design.Lifted)
	kit.Lift(card)
	card.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			kit.Placeholder(s.Name, 46)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(s.Name).Style(style.FontSize(design.FontBodyLG), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.Text), style.SingleLine(true))
				by := s.Author
				if by == "" {
					by = "MyPack"
				}
				ui.Text(T("ext.badge.by", "author", by)).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true))
			})
		})
		ui.Text(s.Description).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.LineHeight(1.45), style.MaxLines(3), style.Grow(1))
		ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
			for _, h := range s.Sites {
				ui.Row().Key(h).Style(style.Height(20), style.Padding(0, 8, 0, 8), style.Radius(10), style.Background(p.Fill), style.Align(style.Center)).Children(func() {
					ui.Text(h).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true))
				})
			}
		})
		kit.Hairline()
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			if inst != nil {
				kit.Glyph(icons.Check, 14, p.Success)
				state := T("ext.installed.pill")
				if !inst.Enabled {
					state = T("ext.installed.off")
				}
				ui.Text(state).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.Grow(1))
				kit.Button(T("ext.manage"), kit.ButtonOpts{Size: design.ControlSM}).Key("manage").OnClick(func() {
					a.openExtDetail(inst.ID, s.URL)
				})
				return
			}
			ui.Text(T("ext.hub.free")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary), style.Grow(1))
			kit.Button(T("ext.install"), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlSM,
				Loading: a.extBusy(s.URL)}).Key("get").OnClick(func() {
				a.fetchForReview(s.URL, s.URL, s.SHA256, true)
			})
		})
	})
	card.OnClick(func() {
		id := ""
		if inst != nil {
			id = inst.ID
		}
		a.openExtDetail(id, s.URL)
	})
}

// ---- Add Extension ---------------------------------------------------------------

// extAddSheet: from an address, from a file, or write a new one.
func (a *App) extAddSheet() {
	if !a.ext.adding {
		return
	}
	p := design.Of()
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(v, _ bool) {
		if !v && a.ext.adding {
			a.ext.adding = false
			a.bump()
		}
	})
	kit.Sheet(open, 520, func() {
		kit.SheetHeader(T("ext.add.title"), func() {
			ui.Box().Style(style.Width(36), style.Height(36), style.Radius(10), style.Align(style.Center), style.Justify(style.Center), style.Background(p.AccentSoft)).Children(func() {
				kit.Glyph(icons.Puzzle, 18, p.Accent)
			})
		})
		kit.SheetBody(T("ext.add.body"))
		// From an address.
		kit.Group(T("ext.add.fromAddress"), func() {
			ui.Column().Style(style.Padding(12, 14), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					checkValid := func(raw string) bool {
						u, err := url.Parse(strings.TrimSpace(raw))
						return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
					}
					addrValid := ui.NewSignal(checkValid(a.ext.addr))
					fetch := func() {
						if checkValid(a.ext.addr) && !a.ext.addrBusy {
							a.ext.addrBusy = true
							a.fetchForReview("addr", strings.TrimSpace(a.ext.addr), "", false)
						}
					}
					kit.TextField(&a.ext.addr, T("ext.add.url"), kit.FieldOpts{Placeholder: "https://greasyfork.org/…/script.user.js", OnSubmit: fetch}).
						Key("addr").Style(style.Grow(1)).OnChange(func() {
						addrValid.Set(checkValid(a.ext.addr))
					})
					ui.Dynamic(func() {
						valid := addrValid.Get()
						kit.Button(T("ext.add.fetch"), kit.ButtonOpts{Variant: kit.Primary, Disabled: !valid, Loading: a.ext.addrBusy}).Key("go").OnClick(fetch)
					})
				})
				kit.Caption(T("ext.add.fromAddress.desc"))
			})
		})
		// From a file, or written here.
		kit.Group(T("ext.add.other"), func() {
			kit.SettingIconRow(icons.File, p.Accent, T("ext.add.file.title"), T("ext.add.file.desc"), func() {
				kit.Button(T("ext.add.file"), kit.ButtonOpts{Size: design.ControlSM}).Key("file").OnClick(func() {
					a.ext.adding = false
					open.Set(false)
					a.bump()
					a.chooseScriptFile()
				})
			})
			kit.SettingIconRow(icons.Puzzle, p.Accent, T("ext.add.folder.title"), T("ext.add.folder.desc"), func() {
				kit.Button(T("ext.add.folder"), kit.ButtonOpts{Size: design.ControlSM}).Key("folder").OnClick(func() {
					a.ext.adding = false
					open.Set(false)
					a.bump()
					a.chooseExtensionFolder()
				})
			})
			kit.SettingIconRow(icons.Code, p.Accent, T("ext.add.new.title"), T("ext.add.new.desc"), func() {
				kit.Button(T("ext.add.new"), kit.ButtonOpts{Size: design.ControlSM}).Key("new").OnClick(func() {
					a.ext.adding = false
					open.Set(false)
					a.newExtension()
				})
			})
		})
		kit.Note(icons.Warning, T("ext.add.trust"), kit.ToneWarning)
		ui.Row().Style(style.Justify(style.End)).Children(func() {
			kit.Button(T("common.close"), kit.ButtonOpts{}).Key("close").Style(style.MinWidth(84)).OnClick(func() {
				a.ext.adding = false
				open.Set(false)
				a.bump()
			})
		})
	})
}
