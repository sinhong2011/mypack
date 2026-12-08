package app

import (
	"context"
	"fmt"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/i18n"
)

var (
	setWell     = style.LightDark(design.Light.Well, design.Dark.Well)
	setCanvasBg = style.LightDark(design.Light.CanvasTop.Mix(design.Light.CanvasBot, 0.5), design.Dark.CanvasTop.Mix(design.Dark.CanvasBot, 0.5))
)

type settingsState struct {
	agentTab int
	registry string
	regInit  bool
	login    loginState

	pane settingsPane // the category on show
	scrl *ui.ScrollState

	// recording is the shortcut taking the next keys pressed, "" none;
	// recFocused, that its field had the keyboard; recErr, why the last
	// keys were refused (shortcuts.go).
	recording  string
	recFocused bool
	recErr     string
	recErrID   string // the shortcut recErr is about
	recHover   string // the shortcut whose ✕ is under the pointer
}

// settingsPane is one category of Settings, listed in its sidebar.
type settingsPane string

const (
	paneGeneral   settingsPane = "general"
	paneUpdates   settingsPane = "updates"
	paneSync      settingsPane = "sync"
	paneBuilds    settingsPane = "builds"
	paneShortcuts settingsPane = "shortcuts"
	paneAgents    settingsPane = "agents"
	paneAdvanced  settingsPane = "advanced"
	paneAbout     settingsPane = "about"
)

type paneInfo struct {
	id    settingsPane
	glyph *ui.SVG
	title string // message ID
}

// settingsPanes lists the categories in sidebar order.
func settingsPanes() []paneInfo {
	return []paneInfo{
		{paneGeneral, icons.Sliders, "settings.general"},
		{paneUpdates, icons.Download, "update.group"},
		{paneSync, icons.Refresh, "settings.sync"},
		{paneBuilds, icons.Build, "settings.builds"},
		{paneShortcuts, icons.Keyboard, "settings.shortcuts"},
		{paneAgents, icons.Agent, "settings.agents"},
		{paneAdvanced, icons.Code, "settings.advanced"},
		{paneAbout, icons.About, "settings.about"},
	}
}

func paneIndex(id settingsPane) int {
	for i, p := range settingsPanes() {
		if p.id == id {
			return i
		}
	}
	return -1
}

// curPane is the category on show (General until one is picked).
func (a *App) curPane() settingsPane {
	if paneIndex(a.set.pane) < 0 {
		return paneGeneral
	}
	return a.set.pane
}

// openSettings opens the Settings window (or brings it forward), on pane
// when given.
func (a *App) openSettings(pane settingsPane) {
	if pane != "" {
		a.selectPane(pane)
	}
	if a.setWin == nil {
		setOpts := mygo.WindowOptions{
			Title:                T("nav.settings"),
			Width:                860,
			Height:               620,
			MinWidth:             680,
			MinHeight:            460,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			BackgroundColor:      "light-dark(#efefeb, #141415)",
			StateKey:             "settings",
			HideWindowButtons:    ownWindowButtons,
			Content:              ui.View(a.settingsWindowView),
		}
		if a.settings.GlassBackground {
			setOpts.Transparent = true
			setOpts.Vibrancy = mygo.VibrancyGlass
		}
		a.setWin = mygo.NewWindow(setOpts)
		setWindowIcon(a.setWin, brandWindowIcon())
		a.watchWindowChrome(a.setWin, a.refreshLogin)
		// Closing hides it, so it opens again where it was.
		a.setWin.OnClose(func(e *mygo.CloseEvent) {
			if !a.quitting {
				e.PreventDefault()
				a.setWin.Hide()
			}
		})
	}
	a.refreshLogin()
	a.setWin.SetTitle(T("nav.settings"))
	a.setWin.Show()
	a.setWin.Restore()
	a.setWin.Focus()
	a.bump()
}

// redrawSettings redraws the Settings window, when it is open.
func (a *App) redrawSettings() {
	if a.setWin != nil {
		a.bump()
	}
}

// dialogParent is the window a dialog opened from Settings belongs to.
func (a *App) dialogParent() *mygo.Window {
	if a.setWin != nil && a.setWin.IsVisible() {
		return a.setWin
	}
	return a.win
}

func (a *App) selectPane(id settingsPane) {
	if id == a.curPane() {
		a.set.pane = id
		return
	}
	a.set.scrl = ui.NewScrollState()
	a.set.pane = id
	a.ui.SettingsPane = string(id)
	a.ui.save()
	a.redrawSettings()
}

// settingsWindowView is the Settings window: the categories in a sidebar on
// the window's chrome, the chosen one on the raised canvas beside it, as
// the main window lays out its sections.
func (a *App) settingsWindowView() {
	a.ensureSignals()
	c := ui.Current()
	design.Apply()
	vib := c.Vibrancy()
	c.Root().Style(style.Dynamic(func() style.Attr {
		if vib.Get() {
			return style.Background(style.Transparent)
		}
		return style.Background(ldChrome)
	}))
	bar := c.TitleBar()
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		a.settingsSidebar()
		in := design.CanvasInset
		canvas := ui.Box().Style(
			style.Grow(1), style.Basis(0), style.MinWidth(0),
			style.Margin(in, in, in, 0), style.Radius(design.RadiusCanvas),
			style.BorderWidth(1), style.BorderColor(ldGroupBorder),
			style.Background(setCanvasBg), style.Overflow(style.Clip),
		)
		design.Float(canvas)
		canvas.Children(func() {
			// Panes switch at once, as a settings window's categories do.
			ui.Dynamic(func() {
				a.rev.Get()
				ui.Column().Key("pane/"+string(a.curPane())).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					a.settingsView()
				})
			})
			// The pane's title, over the content that scrolls under it.
			ui.Row().Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
				style.Height(design.TitleBarH), style.Gap(8), style.Align(style.Center),
				style.Dynamic(func() style.Attr {
					p := design.Of()
					return style.Of(
						style.Padding(0, toolbarEnd(bar.Get()), 0, 20),
						ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
							{Color: p.CanvasTop, At: 0},
							{Color: p.CanvasTop, At: 0.7},
							{Color: design.Fade(p.CanvasTop, 0), At: 1},
						}}),
					)
				}),
			).DragWindow().Children(func() {
				ui.Text(func() string {
					a.rev.Get()
					return T(settingsPanes()[paneIndex(a.curPane())].title)
				}).Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.SingleLine(true), style.LetterSpacing(design.TrackTitle)).Role(ui.RoleHeading)
				ui.Spacer()
				windowButtons(a.setWin)
			})
		})
	})
	kit.Toasts()
	// Toasts raised from Settings show here while it is in front.
	ui.Effect(func() {
		a.rev.Get()
		if a.setWin != nil && a.setWin.IsFocused() {
			a.drainToasts()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.set.recording == "" && !kit.ModalOpen() && a.setWin != nil {
			a.setWin.Close()
		}
	})
}

// settingsGlide pairs the Settings sidebar's selection pill across rows.
type settingsGlide struct{}

// settingsSidebar lists the Settings window's categories.
func (a *App) settingsSidebar() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Key("settings-sidebar").Style(style.Width(design.SidebarWidth), style.NoShrink(true), style.Padding(0, 10, 12, 10)).Children(func() {
		ui.Row().Style(
			style.Height(design.TitleBarH), style.NoShrink(true), style.Align(style.Center), style.Gap(8),
			style.Dynamic(func() style.Attr {
				return style.Padding(0, 0, 0, max(6, bar.Get().Left))
			}),
		).DragWindow().Children(func() {
			ui.Show(func() bool { return bar.Get().Left == 0 }, func() {
				kit.BrandMark(22)
				ui.Text("MyPack").Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackTitle))
			})
		})
		kit.Eyebrow(T("nav.settings")).Style(style.Padding(4, 10, 8, 10))
		ui.Dynamic(func() {
			a.rev.Get()
			cur := a.curPane()
			ui.Column().Style(style.Gap(1)).Role(ui.RoleNavigation).Label(T("nav.settings")).Children(func() {
				for _, pi := range settingsPanes() {
					pi := pi
					badge := ""
					if pi.id == paneUpdates {
						badge = a.updateBadge()
					}
					a.sideRow("pane-"+string(pi.id), pi.glyph, T(pi.title), badge, badge != "", pi.id == cur, settingsGlide{}, func() {
						a.selectPane(pi.id)
					})
				}
			})
		})
	})
}

func (a *App) saveSettings() {
	st := a.settings
	go func() {
		if err := a.svc.SaveSettings(bgctx(), st); err != nil {
			a.win.Update(func() { a.toastErr(err); a.bump() })
		}
	}()
	a.redrawSettings()
}

func (a *App) settingsView() {
	if a.set.scrl == nil {
		a.set.scrl = ui.NewScrollState()
	}
	ui.ScrollView().Style(style.Grow(1), style.Basis(0)).ScrollbarInsets(style.Pad(design.TitleBarH, 0, 0)).TrackScroll(a.set.scrl).Children(func() {
		// A readable measure, left-aligned, as System Settings' panes.
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(760), style.Gap(24), style.Padding(design.TitleBarH+8, design.PageGutter, 40, design.PageGutter)).Children(func() {
			switch a.curPane() {
			case paneGeneral:
				a.settingsGeneral()
			case paneUpdates:
				a.updatesGroup()
			case paneSync:
				a.syncGroup()
				a.transferGroup()
			case paneBuilds:
				a.settingsBuilds()
			case paneShortcuts:
				a.settingsShortcuts()
			case paneAgents:
				a.settingsAgents()
			case paneAdvanced:
				a.settingsAdvanced()
			case paneAbout:
				a.settingsAbout()
			}
		})
	})
}

func (a *App) settingsGeneral() {
	c := ui.Current()
	kit.Group("", func() {
		kit.SettingIconRow(icons.Globe, style.Color{}, T("settings.language"), T("settings.language.desc"), func() {
			opts := []kit.Option{{Value: "system", Label: T("settings.language.system")}}
			for _, l := range i18n.Supported {
				opts = append(opts, kit.Option{Value: l.ID, Label: l.Autonym})
			}
			v := a.settings.Language
			if v == "" {
				v = "system"
			}
			kit.PopUp(&v, opts, T("settings.language")).Key("lang").Style(style.Width(200)).OnChange(func() {
				c.Post(func() {
					if v != a.settings.Language {
						a.settings.Language = v
						i18n.SetLocale(v)
						a.installMenu()
						a.syncTray()
						a.saveSettings()
						a.bump()
					}
				})
			})
		})
		a.themeRow()
		a.glassBackgroundRow()
		kit.SettingIconRow(icons.Bell, style.Color{}, T("settings.menubar"), T("settings.menubar.desc"), func() {
			v := a.settings.ShowMenuBarIcon
			kit.Switch(&v, T("settings.menubar")).Key("mb").OnChange(func() {
				a.settings.ShowMenuBarIcon = v
				a.syncTray()
				a.saveSettings()
				a.bump()
			})
		})
		a.openAtLoginRow()
	})
}

// glassBackgroundRow turns on the frosted translucent window for MyPack.
func (a *App) glassBackgroundRow() {
	on := a.settings.GlassBackground
	kit.SettingIconRow(icons.Sparkles, style.Color{}, T("settings.glass"), T("settings.glass.desc"), func() {
		kit.Switch(&on, T("settings.glass")).Key("sw-set-glass").OnChange(func() {
			a.settings.GlassBackground = on
			a.saveSettings()
			applyWindowGlass(a.win, on)
			applyWindowGlass(a.setWin, on)
			a.bump()
		})
	})
}

// themeRow is MyPack's own light/dark choice. It lives in General: a pane
// with this one row was a whole page for a single control.
func (a *App) themeRow() {
	c := ui.Current()
	kit.SettingIconRow(icons.Appearance, style.Color{}, T("settings.theme"), "", func() {
		idx := map[string]int{"system": 0, "light": 1, "dark": 2}[a.settings.Appearance]
		kit.Segmented(&idx, []string{T("appearance.system"), T("appearance.light"), T("appearance.dark")}, true).Key("ap").Label(T("settings.theme")).OnChange(func() {
			c.Post(func() {
				modes := []string{"system", "light", "dark"}
				if idx >= 0 && idx < len(modes) {
					a.settings.Appearance = modes[idx]
					applyAppearance(a.settings.Appearance)
					a.saveSettings()
					a.bump()
				}
			})
		})
	})
}

func (a *App) settingsBuilds() {
	kit.Group("", func() {
		dir := func(key, label, desc string, v *string, tint style.Color) {
			kit.SettingIconRow(icons.Folder, tint, label, desc, func() {
				kit.Mono(shortPath(*v)).Style(style.SingleLine(true), style.MaxWidth(220))
				kit.Button(T("common.choose"), kit.ButtonOpts{Size: design.ControlSM}).Key(key + "-ch").OnClick(func() {
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.dialogParent(), Directory: true, CreateDirectories: true, DefaultPath: *v})
						if err == nil && len(paths) > 0 {
							a.win.Update(func() { *v = paths[0]; a.saveSettings(); a.bump() })
						}
					}()
				})
			})
		}
		on := a.ui.autoInstallDefault()
		kit.SettingIconRow(icons.Play, style.Color{}, T("autoInstall.default"), T("autoInstall.default.desc"), func() {
			v := on
			kit.Switch(&v, T("autoInstall.default")).Key("sw").OnChange(func() {
				nv := v
				a.ui.AutoInstallDefault = &nv
				a.ui.save()
				a.bump()
			})
		})
		hudOn := a.ui.ShowHUD == nil || *a.ui.ShowHUD
		kit.SettingIconRow(icons.Monitor, style.Color{}, T("hud.setting"), T("hud.setting.desc"), func() {
			v := hudOn
			kit.Switch(&v, T("hud.setting")).Key("sw-hud").OnChange(func() {
				nv := v
				a.ui.ShowHUD = &nv
				a.ui.save()
				a.syncHUD()
				a.bump()
			})
		})
		dir("out", T("settings.outputDir"), T("settings.outputDir.desc"), &a.settings.OutputDir, style.Color{})
		dir("inst", T("settings.installDir"), T("settings.installDir.desc"), &a.settings.InstallDir, style.Color{})
		dir("dl", T("settings.downloadDir"), T("settings.downloadDir.desc"), &a.settings.DownloadDir, style.Color{})
	})
}

// settingsAgents (spec §12.2): honest, copyable setup; no fake status.
func (a *App) settingsAgents() {
	c := ui.Current()
	st := &a.set
	kit.Group("", func() {
		ui.Column().Style(style.Padding(14), style.Gap(12)).Children(func() {
			ui.Text(T("settings.agents.desc")).Style(style.FontSize(design.FontBody), style.TextColor(ldTextSec), style.LineHeight(1.45))
			kit.Segmented(&st.agentTab, []string{"Claude Code", "Codex", T("settings.agents.json")}, true).Key("agent").Label(T("settings.agents")).OnChange(func() {
				c.Post(func() { a.bump() })
			})
			snippet := agentSnippet(st.agentTab)
			ui.Row().Style(style.Gap(8), style.Padding(10, 12), style.Radius(design.RadiusCard), style.Background(setWell), style.BorderWidth(0.5), style.BorderColor(ldGroupBorder), style.Align(style.Start)).Children(func() {
				ui.Text(snippet).Style(style.Font(kit.MonoFont), style.FontSize(11.5), style.TextColor(ldText), style.Grow(1), style.MinWidth(0), style.LineHeight(1.5)).Selectable()
				kit.CopyButton(snippet, T("common.copy")).Key("cps").OnClick(func() {
					a.toast(T("common.copied"), "", 1)
					a.bump()
				})
			})
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				kit.Glyph(icons.Shield, 13, scTextTert)
				kit.Caption(T("settings.agents.note"))
			})
		})
	})
}

func (a *App) settingsAdvanced() {
	st := &a.set
	kit.Group("", func() {
		if !st.regInit {
			st.regInit, st.registry = true, a.settings.RegistryURL
		}
		kit.SettingBlock(T("settings.registry"), T("settings.registry.desc"), func() {
			dirty := ui.NewSignal(st.registry != a.settings.RegistryURL)
			ui.Row().Style(style.Gap(8)).Children(func() {
				kit.TextField(&st.registry, T("settings.registry"), kit.FieldOpts{Placeholder: "https://…/registry.json", Mono: true}).Key("reg").Style(style.Grow(1)).OnChange(func() {
					dirty.Set(st.registry != a.settings.RegistryURL)
				})
				ui.Dynamic(func() {
					kit.Button(T("common.save"), kit.ButtonOpts{Disabled: !dirty.Get()}).Key("regsave").OnClick(func() {
						a.settings.RegistryURL = st.registry
						a.saveSettings()
						a.toast(T("settings.registry.saved"), "", 1)
						dirty.Set(false)
						a.bump()
					})
				})
			})
		})
	})
}

// The author shown in About, and where About's links go.
const (
	aboutAuthor    = "sinhong2011"
	aboutAuthorURL = "https://github.com/sinhong2011"
	aboutRepoURL   = "https://github.com/sinhong2011/mypack"
)

func (a *App) settingsAbout() {
	open := func(url string) {
		a.do(func(ctx context.Context) error { return a.svc.OpenURL(ctx, url) }, a.toastErr)
	}
	// Header: the app, centred, as a Mac app's About window.
	ui.Column().Style(style.Gap(4), style.Padding(26, 18, 22, 18), style.Radius(design.RadiusPanel), style.Background(dlgGroup), style.BorderWidth(0.5), style.BorderColor(ldGroupBorder), style.Align(style.Center)).Children(func() {
		kit.BrandMark(76).Style(style.Margin(0, 0, 10, 0))
		ui.Text("MyPack").Style(style.FontSize(design.FontTitle1), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackTitle))
		kit.Secondary(T("settings.about.tagline")).Style(style.TextAlign(style.Center))
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(8, 0, 0, 0)).Children(func() {
			ui.Row().Style(style.Padding(2, 8), style.Radius(999), style.Background(scFill)).Children(func() {
				ui.Text(T("settings.about.version", "v", Version)).Style(style.FontSize(design.FontCaption), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(ldTextSec)).Selectable()
			})
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				kit.Caption(T("settings.about.by")).Style(style.TextColor(scTextTert))
				by := ui.ButtonBase().Key("author").Label(aboutAuthor).Style(
					style.Cursor(style.CursorPointer),
					style.TextColor(palAccentText),
					style.Hover(style.TextColor(ldAccent)),
				).Tooltip(aboutAuthorURL)
				by.Children(func() {
					ui.Text(aboutAuthor).Style(style.FontSize(design.FontCaption), style.FontWeight(style.Weight(design.WeightMedium)))
				})
				by.OnClick(func() {
					open(aboutAuthorURL)
				})
			})
		})
	})
	// The ask: a star helps others find it.
	kit.Group("", func() {
		kit.SettingIconRow(icons.Star, style.Color{}, T("settings.about.star"), T("settings.about.star.desc"), func() {
			kit.Button(T("settings.about.star.action"), kit.ButtonOpts{Variant: kit.Primary, Icon: icons.Star, Tooltip: aboutRepoURL}).Key("star").OnClick(func() {
				a.starRepo()
			})
		})
	})
	kit.Group(T("settings.about.links"), func() {
		link := func(key string, ic *ui.SVG, label, desc, url string) {
			kit.SettingIconRow(ic, style.Color{}, label, desc, func() {
				kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Icon: icons.External, Tooltip: url}).Key(key).Label(label).OnClick(func() {
					open(url)
				})
			})
		}
		link("src", icons.Code, T("settings.about.source"), "github.com/sinhong2011/mypack", aboutRepoURL)
		link("issue", icons.Message, T("settings.about.issue"), T("settings.about.issue.desc"), aboutRepoURL+"/issues/new/choose")
		link("notes", icons.Update, T("settings.about.releases"), T("settings.about.releases.desc"), aboutRepoURL+"/releases")
	})
	kit.Group("", func() {
		kit.SettingBlock(T("settings.licenses"), T("settings.licenses.desc"), func() {
			ui.Text(licenseNotice).Style(style.Font(kit.MonoFont), style.FontSize(10.5), style.TextColor(ldTextSec), style.LineHeight(1.5), style.Padding(10, 12), style.Radius(design.RadiusControl), style.Background(setWell)).Selectable()
		})
	})
}

func agentSnippet(tab int) string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "/Applications/mypack.app/Contents/MacOS/mypack"
	}
	switch tab {
	case 0:
		return fmt.Sprintf("claude mcp add mypack -- %q mcp serve", exe)
	case 1:
		return fmt.Sprintf("# ~/.codex/config.toml\n[mcp_servers.mypack]\ncommand = %q\nargs = [\"mcp\", \"serve\"]", exe)
	}
	return fmt.Sprintf("{\n  \"mcpServers\": {\n    \"mypack\": {\n      \"command\": %q,\n      \"args\": [\"mcp\", \"serve\"]\n    }\n  }\n}", exe)
}

const licenseNotice = `MyPack — Apache License 2.0
MyGo — github.com/egoist/mygo — MIT License (shader: Apache-2.0)
Lucide icons — lucide.dev — ISC License (portions MIT, Feather)
modernc.org/sqlite — BSD-3-Clause
golang.org/x/* — BSD-3-Clause
Full license texts ship in mypack.app/Contents/Resources/licenses.`
