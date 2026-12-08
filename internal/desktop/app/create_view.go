package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

const heroIcon float32 = 128

// createView is the URL → app transformation: the address, the app's
// identity and Build action, and a stage previewing the app (the build
// plays there), beside the settings inspector.
func (a *App) createView() {
	s := &a.create
	if s.input != s.lastInput {
		s.lastEdit = time.Now()
		s.analyze()
	}
	a.maybeFetchMetadata()

	if !s.ready() {
		a.createStart()
		if s.buildRequested {
			s.buildRequested = false
		}
		return
	}

	// Building (or built): the scene plays right here in the preview.
	var bpr *domain.Project
	var bjob *domain.BuildJob
	if s.building != "" {
		bpr = a.project(s.building)
		if id, ok := a.watch[s.building]; ok {
			bjob = a.jobByID(id)
		}
	}
	a.previewInspector(func() {
		if s.building != "" {
			if bpr != nil && bjob != nil {
				a.createBuilding(bpr, bjob)
			} else {
				// The project and its job are still arriving: keep the
				// same view (identity, stage) and say it's starting.
				a.createStarting()
			}
			return
		}
		a.createURLField(46)
		a.createPreview()
	}, func() {
		a.settingHits, a.settingsQ = 0, ""
		if s.adv != nil {
			a.settingsQ = strings.TrimSpace(s.adv.query)
		}
		// While its build runs the settings are locked: controls dim, labels
		// stay readable.
		locked := s.building != ""
		col := ui.Column().Style(style.Gap(22))
		if locked {
			col.Style(style.Opacity(0.8)) // quieter, still readable
		}
		col.Children(func() {
			if locked {
				// Holds the pointer: the settings can't change mid-build.
				ui.Box().Key("lock").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(10), style.Cursor(style.CursorDefault)).AccessHidden(true)
			}
			searching := a.settingsQ != ""
			// Look & Behaviour: the common choices, with good defaults.
			ui.Column().Style(style.Gap(14)).Children(func() {
				if !searching {
					kit.SectionHeader(T("look.title"), "")
				}
				if a.settingHit(T("autoInstall.label")) {
					a.autoInstallSetting()
				}
				a.lookAndBehaviourOpts(a.ensureCfg(), a.rememberLook, &s.account, true)
			})
			// Advanced Settings (collapsed; searching opens it to its matches).
			ui.Column().Style(style.Gap(10)).Children(func() {
				if !searching {
					kit.Disclosure(&s.advOpen, T("create.advanced"), "").Key("adv").Style(style.Margin(0, -8)).OnClick(func() {
						s.advOpen = !s.advOpen
						a.bump()
					})
				}
				if s.advOpen || searching {
					a.ensureCfg()
					a.settingsEditor(s.adv, nil)
				}
			})
			a.searchEmpty()
			if !searching {
				a.createTargets()
			}
		})
	}, nil, a.createInspectorHead()...)
	if s.buildRequested {
		s.buildRequested = false
		a.createAndBuild()
	}
}

// createPreview is the live preview, on one centred axis: the app's icon,
// its name (rename in place) and host, the stage with a live mockup of its
// window that follows the inspector's settings (and the Dock), and the
// Build pill in a footer under it.
func (a *App) createPreview() {
	p := design.Of()
	s := &a.create
	loading := s.normalized != "" && s.meta == nil && s.metaFor != s.normalized
	kit.Follow(ui.Column().Key("identity").Style(style.Align(style.Center), style.Gap(2), style.Margin(18, 0, 0, 0))).Children(func() {
		ui.Box().Style(style.Width(identityIcon), style.Height(identityIcon), style.Margin(0, 0, 8, 0)).Children(func() {
			if loading && s.iconPNG == nil {
				kit.Shimmer(identityIcon, identityIcon, design.AppIconRadius(identityIcon))
				return
			}
			a.iconPicker(a.createIcon(), s.displayName(), identityIcon).Key("icon")
		})
		a.renameField(loading)
		ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ic := icons.Link
			src := config.RegistrableHost(s.normalized)
			if s.isGroup() {
				ic, src = icons.Layers, T("group.sites", "n", len(s.more)+1)
			}
			if s.local != "" {
				ic, src = icons.Folder, shortPath(s.local)
			}
			if ic == icons.Link && s.normalized != "" {
				a.siteLink(s.normalized, src, design.FontSmall)
			} else {
				kit.Glyph(ic, 12, p.TextTertiary)
				ui.Text(src).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
			}
			if loading {
				ui.Text("· "+T("create.fetching")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary), style.SingleLine(true))
			}
			if s.local != "" {
				if hint, ok := projectKind(s.local); ok {
					ui.Text("· "+hint).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary), style.SingleLine(true))
				}
			}
		})
		// Couldn't reach the site: a compact hint, never a banner.
		if s.siteUnreachable() {
			ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Justify(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
				kit.Glyph(icons.Info, 12, p.Warning)
				ui.Text(T("create.offline")).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
			})
		}
	})
	a.e2eCreateHook()
	a.syncCreateGroup()
	a.createSites()
	a.createMockupStage()
	// The footer: Build, centred.
	kit.Follow(ui.Row().Key("footer").Style(style.Justify(style.Center), style.Margin(16, 0, 0, 0))).Children(func() {
		kit.Button(a.buildCTA(), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlLG,
			Loading: s.busy, Disabled: len(s.targets) == 0, Hotkey: a.accel(scBuild), Icon: icons.Build}).Key("build").OnClick(func() {
			a.createAndBuild()
		})
	})
}

// createMockupStage is the stage with the live mockup of the app.
func (a *App) createMockupStage() {
	s := &a.create
	cfg := a.ensureCfg()
	a.stage(0, func(h float32) {
		stageView("mockup", h, func() {
			a.mockup("mockup", cfg, a.createIcon(), s.displayName(), h, false)
		})
	})
}

// mockup is the live window mockup for a config; launched springs it
// open (a finished build's result).
func (a *App) mockup(key string, cfg *config.Config, icon []byte, name string, h float32, launched bool) {
	p := design.Of()
	w := cfg.Window
	dark := w.DarkMode == "dark" || ((w.DarkMode == "" || w.DarkMode == "system") && p.Dark)
	tint := kit.IconTint(icon, name)
	rail := a.railOf(cfg)
	if len(rail) > 1 { // a group's page shows its first site
		tint = kit.IconTint(rail[0].Icon, rail[0].Name)
	}
	kit.AppMockup(kit.MockupOpts{Icon: icon, Name: name,
		Tint: tint, Seamless: titleBarKind(w.TitleBarStyle) != tbStandard, Glass: titleBarKind(w.TitleBarStyle) == tbGlass,
		Dark: dark, W: w.Width, H: w.Height, Fill: w.Maximized, Tray: cfg.Native.Tray, Height: h, Launched: launched,
		Mode: w.EffectiveMode(), Edge: w.EffectiveSidebarEdge(), Rail: rail}).Key(key)
}

// railOf is the rail of a group config: its sites with their Library
// icons (pasted sites draw their initial).
func (a *App) railOf(cfg *config.Config) []kit.MockupSite {
	if !cfg.IsGroup() {
		return nil
	}
	var out []kit.MockupSite
	for _, m := range cfg.App.Group.Members {
		site := kit.MockupSite{Name: m.Name}
		if pr := a.project(m.ProjectID); pr != nil {
			site.Icon = pr.IconPNG
		} else if png, ok := a.siteIcons[m.URL]; ok {
			site.Icon = png
		}
		out = append(out, site)
	}
	return out
}

// autoInstallSetting is the inspector's first row: Install & Open when
// done, with the one-time download as its quiet sub-line until cached.
func (a *App) autoInstallSetting() {
	s := &a.create
	if !s.autoSet {
		s.autoInstall, s.autoSet = a.ui.autoInstallDefault(), true
	}
	kit.GroupBox().Children(func() {
		kit.SettingIconRow(nil, style.Color{}, T("autoInstall.label"), a.createDownloadHint(), func() {
			kit.Switch(&s.autoInstall, T("autoInstall.label")).Key("sw").OnChange(func() {
				a.bump()
			})
		})
	})
}

// identityIcon is the preview's icon size.
const identityIcon float32 = 88

// stage is the preview's large panel, filling the column's remaining
// height: one surface step off the canvas, radius 16, no border. The
// footer under it keeps its room.
// footerRoom is the height kept under the stage for Create's footer.
const footerRoom = 16 + 56 + 8 + 16 + 12

func (a *App) stage(cap float32, body func(h float32)) {
	p := design.Of()
	st := ui.Column().Key("stage").Style(style.Width(style.Fill), style.Radius(16), style.Background(p.Group), style.Margin(16, 0, 0, 0), style.Overflow(style.Clip))
	kit.Follow(st) // it glides up as the address field folds away on Build
	// Fill the rest of the column's viewport, less the footer, but never
	// less than 300 pt. The footer's room is the same in every state (the
	// Build pill, the status block, the result bar and its caption), so
	// the stage never jumps as one gives way to the next.
	h := float32(300)
	if b, v := st.Bounds(), a.previewBox; b.H > 0 && v.H > 0 {
		h = max(h, v.Y+v.H-b.Y-28-footerRoom)
	}
	if cap > 0 {
		h = min(h, cap)
	}
	st.Style(style.Height(h))
	st.Children(func() { body(h) })
}

// stageView is one of the stage's views (the preview, an approval, the
// build scene, the launched app), keyed by what it shows: a change of
// view fades the new one in as the magic icon's does (kit.PageSwap),
// instead of cutting to it, and two views never overlap.
func stageView(key string, h float32, body func()) {
	kit.PageSwap(ui.Column().Key("view:"+key).Style(style.Width(style.Fill), style.Height(h))).Children(body)
}

// createStarting holds Create's view for the moment between pressing Build
// and the project and its job arriving: the same identity and stage, and
// "Starting…" in the footer.
func (a *App) createStarting() {
	p := design.Of()
	s := &a.create
	a.createIdentity(a.createIcon(), s.displayName(), "")
	a.createMockupStage()
	kit.Follow(ui.Row().Key("footer").Style(style.Gap(8), style.Align(style.Center), style.Justify(style.Center), style.Margin(16, 0, 0, 0))).Children(func() {
		kit.Spinner(14, p.TextTertiary)
		ui.Text(T("create.starting")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary))
	})
}

// createIdentity is the centred icon, name and host of an app that is
// building or built.
func (a *App) createIdentity(icon []byte, name, host string) {
	p := design.Of()
	kit.Follow(ui.Column().Key("identity").Style(style.Align(style.Center), style.Gap(2), style.Margin(18, 0, 0, 0))).Children(func() {
		kit.AppIconOpts(icon, name, identityIcon, kit.IconOpts{Shadow: true}).Style(style.Margin(0, 0, 8, 0))
		kit.PageTitle(name).Style(style.SingleLine(true))
		if host != "" {
			ui.Text(host).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.SingleLine(true))
		}
	})
}

// createBuilding is Create while its build runs and after: the same
// centred identity; the build plays in the stage; the footer holds Cancel,
// then the result and its links.
func (a *App) createBuilding(pr *domain.Project, j *domain.BuildJob) {
	si := a.successOf(pr, j)
	a.createIdentity(pr.IconPNG, pr.Config.App.Name, addressLabel(pr.Config.App.Source, pr.Config.App.Name))
	// A failure keeps the stage short, so the failed step and its fix
	// sit in view under it.
	var cap float32
	if j.Status == domain.JobFailed {
		cap = 220
	}
	a.stage(cap, func(h float32) {
		switch j.Status {
		case domain.JobAwaitingApproval:
			// The runtime download is asked as the build's first frame:
			// the app's icon, still empty, the question under it
			// (buildFooter). The project's own build keeps its card.
			if asksRuntime(j) {
				a.magicWaiting(pr, h)
			} else {
				stageView("approval", h, func() {
					ui.Column().Key("approval").Style(style.Width(style.Fill), style.Grow(1), style.Justify(style.Center), style.Padding(24)).
						Children(func() { a.approvalCard(j) })
				})
			}
		case domain.JobSucceeded:
			// The result is the app, launched: its window springs open
			// (after the icon's finale).
			if !a.magicStageIf(pr, j, h, false) {
				stageView("launched", h, func() {
					a.mockup("launched", pr.Config, pr.IconPNG, pr.Config.App.Name, h, true)
				})
			}
		case domain.JobFailed:
			// The app as it would be; the step list below says why not.
			stageView("mockup", h, func() { a.mockup("mockup", pr.Config, pr.IconPNG, pr.Config.App.Name, h, false) })
		default:
			if !a.magicStageIf(pr, j, h, false) {
				stageView("scene", h, func() { a.sceneFor(pr, j, h) })
			}
		}
	})
	kit.Follow(ui.Column().Key("footer").Style(style.Align(style.Center), style.Gap(8), style.Margin(16, 0, 0, 0))).Children(func() {
		a.buildFooter(pr, j)
	})
	switch j.Status {
	case domain.JobSucceeded:
		a.successExtras(j, si)
	}
}

// createStart is Create before an address: a centered, inviting field.
func (a *App) createStart() {
	p := design.Of()
	ui.ScrollView().Style(style.Grow(1), style.Basis(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinHeight(style.Percent(100)), style.Align(style.Center), style.Justify(style.Center), style.Padding(design.TitleBarH+24, 40, 48, 40)).Children(func() {
			ui.Column().Style(style.Width(600), style.MaxWidth(style.Percent(100)), style.Gap(0), style.Align(style.Stretch)).Children(func() {
				ui.Text(T("create.subtitle")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary), style.Margin(0, 2, 10, 2))
				a.createURLField(52)
				ui.Column().Style(style.Margin(40, 0, 0, 0)).Children(func() { a.createSuggestions() })
			})
		})
	})
}

func (a *App) createURLField(h float32) {
	c := ui.Current()
	p := design.Of()
	s := &a.create
	dragOver := ui.NewSignal(false)
	// It folds away as the build starts, so what is under it glides up
	// instead of jumping.
	kit.Arrive(ui.Column().Key("urlfield").Style(style.Gap(10), style.Width(style.Fill), style.MaxWidth(640))).Children(func() {
		kit.URLField(&s.input, kit.URLFieldOpts{
			Placeholder: T("create.url.placeholder"), Label: T("create.url.label"), Height: h,
			Loading: s.fetchingFor != "" && s.fetchingFor == s.normalized, Invalid: s.invalidMsg != "" && s.input != "",
			AutoFocus: true, Ref: &s.urlEl, Paste: T("create.paste"), Open: T("create.open"),
			OnPaste: func(text string) bool {
				t := strings.TrimSpace(text)
				if t == "" {
					return false
				}
				// Paste replaces the field and fetches at once (auto-detect).
				s.setInput(t)
				a.bump()
				return true
			},
			OnChange: func(_ string) {
				s.lastEdit = time.Now()
				s.analyze()
				a.bump()
			},
			OnPasteBtn: func() {
				if t := strings.TrimSpace(c.Clipboard().Text()); t != "" {
					s.setInput(t)
					a.bump()
				}
			},
			OnDrop: func(files []string) {
				if len(files) > 0 {
					s.setInput(files[0])
					a.bump()
				}
			},
			OnSubmit: func() {
				if s.ready() {
					a.createAndBuild()
				}
			},
			OnOpen: func() {
				a.openSource()
			},
			OnDragOver: func(over bool) {
				dragOver.Set(over)
			},
		}).Key("url")
		if s.focus {
			s.focus = false
			if s.urlEl.Valid() {
				s.urlEl.Focus()
			}
		}
		// One quiet line under the field, starting at its text edge.
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(0, 0, 0, 48)).Children(func() {
			ui.Dynamic(func() {
				switch {
				case s.invalidMsg != "" && s.input != "" && time.Since(s.lastEdit) > 700*time.Millisecond:
					ui.Text(s.invalidMsg).Style(style.FontSize(design.FontSmall), style.TextColor(p.Warning), style.SingleLine(true))
				case dragOver.Get():
					ui.Text(T("create.drop.release")).Style(style.FontSize(design.FontSmall), style.TextColor(p.AccentText), style.SingleLine(true))
				case s.ready():
				default:
					ui.Text(T("create.drop.hint")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
				}
			})
		})
	})
}

// renameField edits the app name in place, as Finder renames: plain
// centered text that becomes a field on hover and focus.
func (a *App) renameField(loading bool) {
	p := design.Of()
	s := &a.create
	placeholder := s.displayName()
	if placeholder == "" {
		placeholder = T("create.name.placeholder")
	}
	shown := s.name
	if !s.nameEdited {
		shown = s.displayName()
	}
	if loading && shown == "" {
		kit.Shimmer(160, 20, 6).Style(style.Margin(4, 0, 4, 0))
		return
	}
	sig := ui.NewSignal(shown)
	focused := ui.NewSignal(false)
	ui.TextInputBase(sig).
		Placeholder(placeholder).
		Style(
			style.FontSize(design.FontTitle2),
			style.FontWeight(style.Weight(design.WeightSemibold)),
			style.PlaceholderColor(p.TextTertiary),
			style.TextColor(p.Text),
			style.TextAlign(style.Center),
			style.Width(320),
			style.MaxWidth(style.Percent(100)),
			style.Height(30),
			style.Padding(0, 8),
			style.Radius(8),
			style.Hover(style.Background(p.Hover)),
			style.Dynamic(func() style.Attr {
				if focused.Get() {
					return kit.FieldStyleAttr(true, false)
				}
				return style.Attr{}
			}),
			design.Transition(),
		).
		Key("name").
		FocusRing(false).
		Label(T("create.name.label")).
		Tooltip(T("create.name.tip")).
		OnFocus(func(f bool) { focused.Set(f) }).
		OnChange(func() {
			v := sig.Peek()
			s.name = v
			s.nameEdited = strings.TrimSpace(v) != ""
		})
}

// dockIcons are neutral stand-ins for the apps around ours in the Dock.
var dockIcons = []struct {
	ic   *ui.SVG
	tint style.Color
}{
	{icons.Folder, design.Paper[9]},
	{icons.Mail, design.Paper[9]},
	{icons.Note, design.Paper[9]},
	{icons.Photo, design.Paper[9]},
	{icons.Music, design.Paper[9]},
	{icons.Calendar, design.Paper[9]},
}

// dockPreview shows the new app sitting in a Dock, magnified, with the
// running dot under it.
func (a *App) dockPreview(loading bool) {
	s := &a.create
	a.dockWith(func(big float32) {
		if loading && s.iconPNG == nil {
			kit.Shimmer(big, big, design.AppIconRadius(big))
		} else {
			kit.AppIconOpts(a.createIcon(), s.displayName(), big, kit.IconOpts{Shadow: true})
		}
	})
}

// appDockPreview is the Dock with an app's icon in it.
func (a *App) appDockPreview(png []byte, name string) {
	a.dockWith(func(big float32) { kit.AppIconOpts(png, name, big, kit.IconOpts{Shadow: true}) })
}

// dockWith draws the little Dock with icon() in its middle slot.
func (a *App) dockWith(icon func(big float32)) {
	p := design.Of()
	const sz float32 = 40
	// Centred, caption included, under the centred preview above it.
	ui.Column().Style(style.Align(style.Center), style.Gap(8), style.Margin(24, 0, 0, 0)).AccessHidden(true).Children(func() {
		dock := ui.Row().Style(style.Height(64), style.Padding(0, 12), style.Gap(10), style.Align(style.End), style.Radius(18), style.Background(p.Overlay), style.BorderWidth(0.5), style.BorderColor(p.BorderStrong))
		design.Elevate(dock, design.Floating)
		dock.Children(func() {
			for i := 0; i < 6; i++ {
				if i == 3 {
					ui.Column().Style(style.Align(style.Center), style.Gap(3), style.Padding(0, 0, 3, 0)).Children(func() {
						big := sz * 1.3
						holder := ui.Box().Style(style.Width(big), style.Height(big))
						holder.Children(func() { icon(big) })
						ui.Box().Style(style.Width(4), style.Height(4), style.Radius(2), style.Background(p.Text.Alpha(0.6)))
					})
					continue
				}
				d := dockIcons[i%len(dockIcons)]
				ui.Box().Style(style.Margin(0, 0, 12, 0)).Children(func() {
					kit.IconShadow(kit.SymbolTile(d.ic, d.tint, sz).Style(style.Radius(design.AppIconRadius(sz))), sz*0.6)
				})
			}
		})
		ui.Text(T("create.dock.caption")).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary))
	})
}

// iconPicker shows an app icon with a menu: choose image, reset.
func (a *App) iconPicker(png []byte, name string, size float32) ui.Element {
	p := design.Of()
	b := ui.ButtonBase().Label(T("create.icon.change")).Style(style.Width(size), style.Height(size), style.Radius(design.AppIconRadius(size)), style.Cursor(style.CursorPointer), style.NoShrink(true))
	s := &a.create
	b.Menu(func(m *ui.Menu) {
		m.Item(T("studio.open")).OnClick(func() {
			a.openIconStudio("")
		})
		m.Separator()
		m.Item(T("create.icon.choose")).OnClick(func() {
			a.chooseIconDoc(func(bb []byte, doc string) { s.iconPNG, s.iconCustom, s.iconDoc = bb, true, doc })
		})
		if s.normalized != "" && s.local == "" && !s.isGroup() {
			for _, pv := range iconProviders {
				pv := pv
				m.Item(T("icon.from", "provider", pv.Name())).OnClick(func() {
					a.createIconFrom(pv)
				})
			}
		}
		// When the site couldn't be reached there is no website icon yet:
		// the item then looks the site up again.
		retry := s.siteUnreachable() && s.local == "" && !s.isGroup()
		m.Item(T("create.icon.reset")).Disabled(!s.iconCustom && s.iconStyle == nil && !retry).OnClick(func() {
			s.iconPNG, s.iconCustom, s.iconDoc, s.iconStyle = nil, false, "", nil
			if retry {
				s.refetchMetadata()
			}
			a.bump()
		})
	})
	hov := ui.NewSignal(false)
	b.OnHover(func(in bool) { hov.Set(in) })
	b.Children(func() {
		kit.AppIconOpts(png, name, size, kit.IconOpts{Shadow: true})
		editBadge(p, size, hov.Get)
	})
	b.Tooltip(T("create.icon.change"))
	return b
}

// editBadge is the pencil that appears on an icon while hovered.
func editBadge(p *design.Palette, size float32, show func() bool) {
	s := max(22, size*0.22)
	op := ui.Spring(func() float32 {
		if show != nil && show() {
			return 1
		}
		return 0
	})
	e := ui.Row().Style(
		style.Position(style.Absolute), style.Right(-s*0.25), style.Bottom(-s*0.25),
		style.Width(s), style.Height(s), style.Radius(s/2),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(p.Raised), style.BorderWidth(1), style.BorderColor(p.BorderStrong),
		style.Dynamic(func() style.Attr { return style.Opacity(op.Get()) }),
	).PassThrough(true).AccessHidden(true)
	e.Children(func() { kit.Glyph(icons.Edit, s*0.45, p.Text) })
}

func (a *App) createSuggestions() {
	p := design.Of()
	ui.Column().Style(style.Gap(12)).Children(func() {
		// Left-aligned like the field's own label above it.
		ui.Text(T("create.try")).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.TextSecondary))
		ui.Box().Style(style.Columns(style.Tracks(style.Fr(1), style.Fr(1), style.Fr(1))), style.Gap(8)).Children(func() {
			shown := 0
			for _, t := range templates {
				// Suggest only sites not in the Library yet.
				if shown >= 6 || a.siteInLibrary(t.url) {
					continue
				}
				shown++
				t := t
				chip := ui.ButtonBase().Key(t.url).Label(t.name).Style(
					style.Direction(style.Horizontal), style.Justify(style.Start),
					style.Height(48), style.Padding(0, 12, 0, 8), style.Gap(10), style.Align(style.Center),
					style.Radius(design.RadiusCard+2), style.Background(p.Group),
					style.BorderWidth(0.5), style.BorderColor(p.GroupBorder), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(p.Hover)),
					design.Transition(),
				)
				kit.Lift(chip)
				chip.Children(func() {
					a.presetIconView(t, 32, false)
					ui.Column().Style(style.MinWidth(0)).Children(func() {
						ui.Text(t.name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true))
						ui.Text(hostOf(t.url)).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary), style.SingleLine(true))
					})
				})
				chip.OnClick(func() {
					a.create.setInput(t.url)
					if a.section != secCreate {
						a.nav(secCreate)
					} else {
						a.bump()
					}
				})
			}
		})
	})
}

// siteInLibrary reports whether a single-site app for u's site is already
// in the Library (installed or not).
func (a *App) siteInLibrary(u string) bool {
	dom := strings.TrimPrefix(domainOf(config.Source{Type: config.SourceURL, Value: u}), "www.")
	if dom == "" {
		return false
	}
	for i := range a.projects {
		pr := &a.projects[i]
		if !pr.Config.IsGroup() && strings.TrimPrefix(domainOf(pr.Config.App.Source), "www.") == dom {
			return true
		}
	}
	for i := range a.installs {
		if strings.TrimPrefix(a.installDomain(&a.installs[i]), "www.") == dom {
			return true
		}
	}
	return false
}

func (a *App) createTargets() {
	p := design.Of()
	s := &a.create
	// The same card and rows as every other setting: one switch per
	// platform, this Mac first; the others fold under a quiet last row.
	ui.Column().Style(style.Gap(14)).Children(func() {
		kit.SectionHeader(T("create.target.label"), "")
		kit.GroupBox().Children(func() {
			row := func(t config.Target, ic *ui.SVG, label, sub string, disabled bool) {
				_, on := s.targets[t.Key()]
				r := ui.Column().Key(t.Key())
				if disabled {
					r.Style(style.Opacity(0.5))
				}
				r.Children(func() {
					kit.SettingIconRow(ic, style.Color{}, label, sub, func() {
						v := on
						kit.Switch(&v, label).Key("sw").Disabled(disabled).OnChange(func() {
							if !disabled {
								s.toggleTarget(t)
								a.bump()
							}
						})
					})
				})
			}
			host := config.DefaultTarget(a.host)
			row(host, icons.Laptop, thisDevice(a.host), "", false)
			if s.otherOpen {
				for _, t := range otherTargets(a.host) {
					unsupported := t.OS == "darwin" && a.host.OS != "darwin"
					sub := archLabel(t.OS, t.Arch)
					if unsupported {
						sub = T("target.needsMac")
					}
					ic := icons.Monitor
					if t.OS == "darwin" {
						ic = icons.Laptop
					}
					row(t, ic, osLabel(t.OS), sub, unsupported)
				}
			}
			more := ui.ButtonBase().Key("other").Label(T("create.otherPlatforms")).Style(
				style.Direction(style.Horizontal), style.MinHeight(40), style.Padding(8, 14),
				style.Gap(12), style.Align(style.Center), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(p.Hover)),
				style.FocusVisible(style.Background(p.Hover)),
				design.Transition(),
			).Role(ui.RoleDisclosure).Expanded(s.otherOpen).FocusRing(false)
			more.Children(func() {
				kit.FocusMark(more, 0)
				ui.Box().Style(style.Width(20), style.Height(20), style.NoShrink(true))
				ui.Text(T("create.otherPlatforms")).Style(style.FontSize(design.FontBody), style.TextColor(p.TextSecondary), style.Grow(1))
				turn := float32(0)
				if s.otherOpen {
					turn = 90
				}
				kit.Glyph(icons.ChevronRt, 14, p.TextTertiary).Style(
					style.Rotate(turn),
					ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true}),
				)
			})
			more.OnClick(func() {
				s.otherOpen = !s.otherOpen
				a.bump()
			})
		})
		if s.otherOpen {
			ui.Text(T("create.otherPlatforms.note")).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextSecondary), style.LineHeight(1.4), style.Padding(0, 2))
		}
	})
}

// createInspectorHead is the inspector's pinned search, only when the
// window is too narrow for the toolbar to hold it (createToolbar).
func (a *App) createInspectorHead() []func() {
	if !a.inspectorNarrow() {
		return nil
	}
	return []func(){func() {
		a.ensureCfg()
		a.settingsSearch(a.create.adv)
	}}
}

// createToolbar is the toolbar's part over the inspector in Create: the
// settings search, the width of the inspector's content, and Build.
func (a *App) createToolbar() {
	s := &a.create
	a.ensureCfg()
	ui.Row().Key("create-tools").Style(style.Width(a.inspectorWidth()-26), style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { a.settingsSearch(s.adv) })
		kit.Button(a.buildCTA(), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlSM,
			Loading: s.busy, Disabled: len(s.targets) == 0, Icon: icons.Build}).Key("tb-create-build").OnClick(func() {
			a.createAndBuild()
		})
	})
}
