package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/internal/metadata"
	"mypack.dev/mypack/pkg/config"
)

// projectStatus maps a project to its library status.
func (a *App) projectStatus(pr *domain.Project) (string, kit.Tone, bool) {
	if j := a.latestJob(pr.ID); j != nil {
		switch j.Status {
		case domain.JobRunning, domain.JobQueued:
			return stageLabel(*j), kit.ToneAccent, true
		case domain.JobAwaitingApproval:
			return T("stage.awaitingApproval"), kit.ToneWarning, false
		case domain.JobFailed:
			if a.installFor(pr.ID) == nil {
				return T("status.failed"), kit.ToneDanger, false
			}
		}
	}
	if in := a.installFor(pr.ID); in != nil {
		switch {
		case in.State == domain.InstallMissing:
			return T("status.missing"), kit.ToneWarning, false
		case in.UpdateReason != "":
			return T("status.update"), kit.ToneAccent, false
		}
		return T("status.installed"), kit.ToneSuccess, false
	}
	if pr.LastBuild != nil {
		return T("status.built"), kit.ToneNeutral, false
	}
	return T("status.draft"), kit.ToneNeutral, false
}

func (a *App) projectView() {
	pr := a.project(a.projectID)
	if pr == nil {
		if a.loaded {
			page(func() {
				kit.EmptyState(icons.Inbox, T("project.missing.title"), T("project.missing.body"), func() {
					kit.Button(T("nav.library"), kit.ButtonOpts{}).OnClick(func() {
						a.nav(secLibrary)
					})
				})
			})
		}
		return
	}
	p := design.Of()
	if a.projTab == 1 {
		a.projectSettingsView(pr)
		return
	}
	page(func() {
		// Header (the build panel shows the icon itself while it is up).
		var watched *domain.BuildJob
		if id, ok := a.watch[pr.ID]; ok {
			watched = a.jobByID(id)
		}
		if lj := a.latestJob(pr.ID); lj != nil && (lj.Status == domain.JobRunning || lj.Status == domain.JobQueued) {
			watched = lj
		}
		hero := a.projTab == 0 && watched != nil && watched.Status != domain.JobAwaitingApproval
		// The page carries a faint wash of the site's own colour.
		tint := kit.IconTint(pr.IconPNG, pr.Config.App.Name)
		ui.Box().Style(s.Position(s.Absolute), s.Top(-120), s.Left(-200), s.Right(-200), s.Height(520), s.ZIndex(-1), ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.001}, Radius: 520,
			Stops: []ui.GradientStop{{Color: design.Fade(tint, 0.13), At: 0}, {Color: tint.Alpha(0), At: 1}}})).PassThrough(true).AccessHidden(true)

		if a.projTab == 0 && !hero {
			a.projectBento(pr)
			a.projectOverview(pr, p)
			return
		}
		ui.Row().Style(s.Gap(20), s.Align(s.Center)).Hidden(hero).Children(func() {
			a.projectIcon(pr, 80)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				kit.LargeTitle(pr.Config.App.Name).Style(s.SingleLine(true), s.MinWidth(0))
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.projectSource(pr, design.FontBody)
					if pr.LastBuild != nil {
						ui.Text("· "+T("project.lastBuilt", "when", ago(*pr.LastBuild))).Style(s.FontSize(design.FontBody), s.TextColor(p.TextTertiary), s.SingleLine(true))
					}
				})
				st, tone, busy := a.projectStatus(pr)
				if !busy {
					kit.StatusPill(st, tone).Style(s.Margin(4, 0, 0, 0))
				}
			})
		})
		a.projectOverview(pr, p)
	})
}

// projectIcon is the project's icon with a menu to change it.
func (a *App) projectIcon(pr *domain.Project, size float32) {
	p := design.Of()
	hov := ui.NewSignal(false)
	b := ui.ButtonBase().Key("icon").Label(T("create.icon.change")).Style(s.Width(size), s.Height(size), s.Radius(design.AppIconRadius(size)), s.Cursor(s.CursorPointer), s.NoShrink(true))
	b.OnHover(func(in bool) { hov.Set(in) })
	b.Menu(func(m *ui.Menu) {
		m.Item(T("studio.open")).OnClick(func() {
			a.openIconStudio(pr.ID)
		})
		m.Separator()
		m.Item(T("create.icon.choose")).OnClick(func() {
			id := pr.ID
			a.chooseIconDoc(func(b []byte, doc string) {
				a.do(func(ctx context.Context) error {
					var err error
					if doc != "" {
						_, err = a.svc.SetProjectIconDocument(ctx, id, doc, "gui")
					} else {
						_, err = a.svc.SetProjectIcon(ctx, id, b, "gui")
					}
					return err
				}, a.toastErr)
			})
		})
		if pr.Config.App.Source.Type == config.SourceURL {
			m.Item(T("icon.refresh")).OnClick(func() {
				a.refreshIcon(pr)
			})
		}
		a.iconProviderItems(m, pr)
		m.Item(T("create.icon.reset")).Disabled(pr.Config.App.Icon.Source != "file").OnClick(func() {
			id := pr.ID
			a.do(func(ctx context.Context) error { _, err := a.svc.SetProjectIcon(ctx, id, nil, "gui"); return err }, a.toastErr)
		})
	})
	b.Children(func() {
		kit.AppIconOpts(pr.IconPNG, pr.Config.App.Name, size, kit.IconOpts{Shadow: true})
		editBadge(p, size, hov.Get)
	})
	b.Tooltip(T("create.icon.change"))
}

// projectToolbar holds the project's toolbar items: the Overview/Settings
// switch, Build and More.
func (a *App) projectToolbar() {
	pr := a.project(a.projectID)
	if pr == nil {
		return
	}
	kit.PillSegmented(&a.projTab, []kit.PillSegment{{Label: T("project.tab.overview")}, {Label: T("project.tab.settings")}},
		T("project.tabs"), true, func(int) { a.bump() })
	busy := false
	if j := a.latestJob(pr.ID); j != nil && (j.Status == domain.JobRunning || j.Status == domain.JobQueued || j.Status == domain.JobAwaitingApproval) {
		busy = true
	}
	// Build stays in the bar on both tabs: the bar never reflows when the
	// tab changes (the tab indicator used to slide in from where the tabs
	// had been), and the page's primary action is always in one place.
	label := T("action.build")
	if pr.LastBuild != nil {
		label = T("action.rebuild")
	}
	kit.Button(label, kit.ButtonOpts{Variant: kit.Primary, Size: design.ToolbarControl, Icon: icons.Build,
		Disabled: busy, Loading: busy, Hotkey: a.accel(scBuild)}).Key("build").OnClick(func() {
		a.startBuild(pr.ID, nil)
		a.projTab = 0 // the build's progress shows on Overview
		a.bump()
	})
	kit.ToolbarIcon(icons.More, T("common.more")).Key("more").Menu(func(m *ui.Menu) { a.projectMenu(m, pr) })
}

// projectMenu is shared by cards, rows and the project header.
func (a *App) projectMenu(m *ui.Menu, pr *domain.Project) {
	id := pr.ID
	if label, _, run := a.projectLaunch(pr); label == T("action.open") {
		m.Item(label).OnClick(run)
	}
	a.pinMenuItem(m, id)
	m.Item(T("action.build")).Shortcut(ui.Cmd, ui.KeyB).OnClick(func() {
		a.startBuild(id, nil)
	})
	m.Item(T("action.edit")).OnClick(func() {
		a.openProject(id, 1)
	})
	if pr.Config.App.Source.Type == config.SourceURL {
		m.Item(T("icon.refresh")).OnClick(func() {
			a.refreshIcon(pr)
		})
	}
	a.iconProviderItems(m, pr)
	m.Separator()
	m.Item(T("action.duplicate")).OnClick(func() {
		a.do(func(ctx context.Context) error { _, err := a.svc.DuplicateProject(ctx, id, "gui"); return err }, a.toastErr)
	})
	m.Item(T("action.export")).OnClick(func() {
		a.exportProject(id, pr.Config.App.Name)
	})
	if j := a.lastSuccess(id); j != nil && len(j.Artifacts) > 0 {
		path := j.Artifacts[0].Path
		m.Item(T("action.showInFinder")).OnClick(func() {
			a.reveal(path)
		})
	}
	m.Separator()
	m.Item(T("action.trash")).Danger().OnClick(func() {
		a.trashProject(id, pr.Config.App.Name)
	})
}

func (a *App) lastSuccess(projectID string) *domain.BuildJob {
	for i := range a.jobs {
		if a.jobs[i].ProjectID == projectID && a.jobs[i].Status == domain.JobSucceeded {
			return &a.jobs[i]
		}
	}
	return nil
}

func (a *App) trashProject(id, name string) {
	a.do(func(ctx context.Context) error { return a.svc.TrashProject(ctx, id, "gui") }, func(err error) {
		if err != nil {
			a.toastErr(err)
			return
		}
		if a.section == secProject && a.projectID == id {
			a.nav(secLibrary)
		}
		a.toastAction(T("trash.done", "name", name), T("action.undo"), func() {
			a.do(func(ctx context.Context) error { return a.svc.RestoreProject(ctx, id, "gui") }, a.toastErr)
		})
	})
}

func (a *App) projectOverview(pr *domain.Project, p *design.Palette) {
	// Build panel for the watched (or running) job.
	var j *domain.BuildJob
	if id, ok := a.watch[pr.ID]; ok {
		j = a.jobByID(id)
	}
	busy := false
	if lj := a.latestJob(pr.ID); lj != nil && (lj.Status == domain.JobRunning || lj.Status == domain.JobQueued || lj.Status == domain.JobAwaitingApproval) {
		j, busy = lj, true
	}
	if j != nil {
		a.buildPanel(pr, j)
	}

	// Installation.
	if in := a.installFor(pr.ID); in != nil {
		kit.Group(T("project.installed"), func() {
			// Open and Show in Finder live on the hero above; the row only
			// says where the app is.
			kit.SettingIconRow(icons.Folder, s.Color{}, T("app.location"), in.Path, nil)
			// The scene above is the update while it builds.
			if in.UpdateReason != "" && !busy {
				kit.SettingIconRow(icons.ArrowUp, p.Accent, T("myapps.update.title"), in.UpdateReason, func() {
					kit.Button(T("action.reviewUpdate"), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlSM}).Key("upd").OnClick(func() {
						a.dlg.openUpdate(in)
						a.bump()
					})
				})
			}
		})
	}

	// History.
	var hist []domain.BuildJob
	for _, hj := range a.jobs {
		if hj.ProjectID == pr.ID && (j == nil || hj.ID != j.ID) {
			hist = append(hist, hj)
		}
	}
	if j == nil && len(hist) == 0 {
		kit.Card().Style(s.Padding(22), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					kit.Heading(T("project.firstBuild.title"))
					kit.Secondary(T("project.firstBuild.body"))
				})
				kit.Button(T("create.cta.thisDevice", "device", deviceWord(a.host)), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlLG}).Key("b").OnClick(func() {
					a.startBuild(pr.ID, nil)
				})
			})
		})
	}
	if len(hist) > 0 {
		// Same eyebrow-over-box as Installed, so the page has one heading style.
		kit.Group(T("project.history"), func() {
			for i, hj := range hist {
				if i >= 6 {
					break
				}
				a.jobRow(hj, false, i)
			}
		})
	}
}

// exportProject saves the app as a .mypack file (its icon included), to
// import on another computer.
func (a *App) exportProject(id, name string) { a.exportLibrary([]string{id}, name) }

// exportProjectConfig saves the app's mypack.json alone (for the CLI and
// version control).
func (a *App) exportProjectConfig(id, name string) {
	go func() {
		path, err := mygoSave(a, strings.ReplaceAll(name, "/", "-")+".mypack.json")
		if err != nil || path == "" {
			return
		}
		a.do(func(ctx context.Context) error { return a.svc.ExportProject(ctx, id, path) }, func(err error) {
			if err != nil {
				a.toastErr(err)
				return
			}
			a.toast(T("export.done"), path, 1)
		})
	}()
}

// projectLaunch is the one-click action for a project: Open its installed
// app, else launch its latest build in place, else Build it.
func (a *App) projectLaunch(pr *domain.Project) (label string, ic *ui.SVG, run func()) {
	id := pr.ID
	if in := a.installFor(id); in != nil && in.State != domain.InstallMissing {
		return T("action.open"), icons.Play, func() { a.openInstall(in.ID) }
	}
	if j := a.lastSuccess(id); j != nil {
		for _, art := range j.Artifacts {
			if art.Target.OS == a.host.OS {
				artID := art.ID
				return T("action.open"), icons.Play, func() { a.openArtifact(artID) }
			}
		}
	}
	return T("action.build"), icons.Build, func() { a.startBuild(id, nil) }
}

func (a *App) openArtifact(id string) {
	if isFake() {
		a.launchDemo(a.demoFromArtifact(id))
		return
	}
	a.do(func(ctx context.Context) error { return a.svc.OpenArtifact(ctx, id) }, a.toastErr)
}

// projectBento is the project's overview at a glance: a large hero tile
// (icon in its own light, the name in display type, the one-click action)
// beside small tiles for status, size, runtime and last build.
func (a *App) projectBento(pr *domain.Project) {
	p := design.Of()
	tint := kit.IconTint(pr.IconPNG, pr.Config.App.Name)
	st, tone, _ := a.projectStatus(pr)
	var size, runtime, built string = "—", "—", "—"
	if j := a.lastSuccess(pr.ID); j != nil {
		if len(j.Artifacts) > 0 {
			size = bytesLabel(j.Artifacts[0].Size)
		}
		runtime = j.RuntimeVersion
		built = ago(j.CreatedAt)
	}
	tile := func(key string) ui.Element {
		t := ui.Column().Key(key).Style(s.Padding(16, 18), s.Gap(6), s.Radius(design.RadiusPanel), s.BorderWidth(0.5), s.BorderColor(p.GroupBorder), s.MinWidth(0))
		design.Tint(t, p.CanvasTop, p.CanvasBot)
		return design.Elevate(t, design.Lifted)
	}
	ui.Box().Style(s.Columns(s.Tracks(s.Fr(1), s.Fr(1), s.Fr(1), s.Fr(1))), s.Gap(12)).Children(func() {
		hero := tile("hero").Style(s.ColumnSpan(2), s.RowSpan(2), s.Padding(22), s.Gap(14), s.Overflow(s.Clip), s.Justify(s.SpaceBetween))
		hero.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(-1), ui.GradientFill(ui.LinearGradient{Angle: 160, From: design.Fade(tint, 0.16), To: tint.Alpha(0)})).PassThrough(true).AccessHidden(true)

			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(84), s.Height(84)).Children(func() {
					a.projectIcon(pr, 84)
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Align(s.Start)).Children(func() {
					kit.LargeTitle(pr.Config.App.Name).Style(s.SingleLine(true), s.MinWidth(0))
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						a.projectSource(pr, design.FontBody)
					})
				})
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				label, ic, run := a.projectLaunch(pr)
				kit.Button(label, kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlLG, Icon: ic}).Key("launch").OnClick(run)
				// Show in Finder: the installed app when there is one, else
				// the latest build.
				path := ""
				if in := a.installFor(pr.ID); in != nil && in.State != domain.InstallMissing {
					path = in.Path
				} else if j := a.lastSuccess(pr.ID); j != nil && len(j.Artifacts) > 0 {
					path = j.Artifacts[0].Path
				}
				if path != "" {
					kit.Button(T("action.showInFinder"), kit.ButtonOpts{Size: design.ControlLG, Icon: icons.Folder}).Key("reveal").OnClick(func() {
						a.reveal(path)
					})
				}
			})
		})
		stat := func(i int, key, label, value string, numeric bool, dot *s.Color) {
			t := tile(key)
			t.Children(func() {
				kit.Eyebrow(label)
				// A status dot sits beside its word, read as one.
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					if dot != nil {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(*dot), s.NoShrink(true))
					}
					attrs := []s.Attr{s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(p.Text), s.LetterSpacing(design.TrackTitle), s.MinWidth(0)}
					if dot != nil {
						// The status is words ("Update available",
						// "Actualización disponible"): a step smaller than
						// the figures, wrapping to a second line instead
						// of cutting off.
						attrs = append(attrs, s.FontSize(design.FontTitle2), s.MaxLines(2), s.LineHeight(1.2))
					} else {
						attrs = append(attrs, s.FontSize(design.FontTitle1), s.SingleLine(true))
					}
					if numeric {
						attrs = append(attrs, s.FontFeatures("tnum"))
					}
					ui.Text(value).Style(attrs...)
				})
			})
		}
		fg, _ := kit.ToneColors(p, tone)
		stat(1, "status", T("list.col.status"), st, false, &fg)
		stat(2, "size", T("builds.size"), size, true, nil)
		stat(3, "runtime", T("app.runtime"), runtime, true, nil)
		stat(4, "built", T("project.bento.built"), built, false, nil)
	})
}

// projectSettingsView is the project's Settings tab: the app previewed on
// the left (icon, name, site, Dock), its settings in the inspector on the
// right, saved as they change.
func (a *App) projectSettingsView(pr *domain.Project) {
	ed := a.editorFor(pr)
	a.previewInspector(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(0), s.Padding(32, 0, 24, 0)).Children(func() {
			a.projectIcon(pr, heroIcon)
			kit.PageTitle(ed.cfg.App.Name).Style(s.Margin(16, 0, 2, 0), s.SingleLine(true))
			ui.Row().Style(s.Height(20), s.Gap(5), s.Align(s.Center)).Children(func() {
				a.projectSource(pr, design.FontSmall)
			})
			a.saveIndicator(ed).Style(s.Margin(10, 0, 0, 0))
			// Build is in the bar above; under the preview, Open the
			// installed app to try a change.
			if in := a.installFor(pr.ID); in != nil && in.State != domain.InstallMissing {
				id := in.ID
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Margin(18, 0, 0, 0)).Children(func() {
					kit.Button(T("action.open"), kit.ButtonOpts{Size: design.ControlLG, Icon: icons.Play}).Key("links").OnClick(func() {
						a.openInstall(id)
					})
				})
			}
			a.appDockPreview(pr.IconPNG, ed.cfg.App.Name)
		})
	}, func() {
		ui.Dynamic(func() {
			a.settingHits, a.settingsQ = 0, strings.TrimSpace(ed.querySignal().Get())
			searching := a.settingsQ != ""
			a.conflictBanner(pr, ed)
			ui.Column().Style(s.Gap(14)).Children(func() {
				if !searching {
					kit.SectionHeader(T("settings.general"), "")
				}
				if a.settingHit(T("autoInstall.label"), T("autoInstall.desc")) {
					kit.GroupBox().Children(func() {
						on := a.ui.autoInstall(pr.ID)
						kit.SettingIconRow(icons.Play, s.Color{}, T("autoInstall.label"), T("autoInstall.desc"), func() {
							kit.Switch(&on, T("autoInstall.label")).Key("sw").OnChange(func() {
								a.ui.setAutoInstall(pr.ID, on)
								a.bump()
							})
						})
					})
				}
				if ed.cfg.IsGroup() {
					a.sitesCard(ed.cfg, ed.changed)
				}
				a.lookAndBehaviourOpts(ed.cfg, ed.changed, nil, true)
			})
			ui.Column().Style(s.Gap(14)).Children(func() {
				if !searching {
					kit.SectionHeader(T("create.advanced"), "")
				}
				a.settingsEditor(ed, pr)
			})
			a.searchEmpty()
		})
	}, nil, func() {
		a.settingsSearch(ed)
	})
}

// refreshIcon fetches a URL project's icon from its website again, through
// today's icon pipeline, and sets it (Refresh Icon from Website).
func (a *App) refreshIcon(pr *domain.Project) {
	id, src, name := pr.ID, pr.Config.App.Source.Value, pr.Config.App.Name
	a.do(func(ctx context.Context) error {
		m, err := a.svc.FetchMetadata(ctx, src)
		if err != nil {
			return err
		}
		if len(m.IconPNG) == 0 || m.Fallback {
			return &domain.Error{Code: "ICON_NOT_FOUND", Message: T("icon.refresh.none", "name", name)}
		}
		_, err = a.svc.SetProjectIcon(ctx, id, m.IconPNG, "gui")
		return err
	}, func(err error) {
		if err != nil {
			a.toastErr(err)
			return
		}
		a.toast(T("icon.refresh.done", "name", name), "", 1)
	})
}

// iconProviders are the favicon services offered, on request only, for
// sites whose own icon can't be fetched.
var iconProviders = []metadata.IconProvider{metadata.IconGoogle, metadata.IconDuckDuckGo}

// iconProviderItems adds "Get Icon from Google / DuckDuckGo" for a URL
// project.
func (a *App) iconProviderItems(m *ui.Menu, pr *domain.Project) {
	if pr.Config.App.Source.Type != config.SourceURL || pr.Config.IsGroup() {
		return
	}
	for _, p := range iconProviders {
		p := p
		m.Item(T("icon.from", "provider", p.Name())).OnClick(func() {
			a.iconFromProvider(pr, p)
		})
	}
}

// iconFromProvider sets a URL project's icon from a favicon service.
func (a *App) iconFromProvider(pr *domain.Project, p metadata.IconProvider) {
	id, src, name := pr.ID, pr.Config.App.Source.Value, pr.Config.App.Name
	a.do(func(ctx context.Context) error {
		b, err := a.svc.FetchIconFrom(ctx, src, p)
		if err != nil {
			return err
		}
		_, err = a.svc.SetProjectIcon(ctx, id, b, "gui")
		return err
	}, func(err error) {
		if err != nil {
			a.toastErr(err)
			return
		}
		a.toast(T("icon.from.done", "name", name, "provider", p.Name()), "", 1)
	})
}
