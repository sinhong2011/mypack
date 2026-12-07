package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
)

// demoPrefs is this built app's Settings overlay. It is not MyPack's
// Settings. DownloadDir starts from the project or MyPack default and
// can be changed here. Active and Split are a group window's rail
// (which site shows, and which sits beside it); Split is -1 when the
// window is not split. SplitPct is the first pane's share (0–100).
// SplitVert is stacked (top/bottom) rather than side by side.
type demoPrefs struct {
	Title          string
	AlwaysOnTop    bool
	HideOnClose    bool
	GlobalShortcut string
	DownloadDir    string
	Active         int
	Split          int
	SplitPct       float32
	SplitVert      bool
}

func (a *App) prefsFor(d demoLaunch) *demoPrefs {
	if a.demoPrefs == nil {
		a.demoPrefs = map[string]*demoPrefs{}
	}
	p := a.demoPrefs[d.key]
	if p == nil {
		p = &demoPrefs{Split: -1, SplitPct: 50}
		if d.cfg != nil {
			p.Title = d.cfg.App.Title
			p.AlwaysOnTop = d.cfg.Window.AlwaysOnTop
			p.HideOnClose = d.cfg.Window.HideOnClose
			p.GlobalShortcut = d.cfg.Native.GlobalShortcut
			p.DownloadDir = strings.TrimSpace(d.cfg.Network.DownloadDirectory)
		}
		if p.DownloadDir == "" {
			p.DownloadDir = strings.TrimSpace(a.settings.DownloadDir)
		}
		if d.key != "" {
			a.demoPrefs[d.key] = p
		}
	}
	return p
}

func (a *App) demoDownloadDir(d demoLaunch) string {
	if p := a.demoPrefs[d.key]; p != nil {
		return strings.TrimSpace(p.DownloadDir)
	}
	if d.cfg != nil && strings.TrimSpace(d.cfg.Network.DownloadDirectory) != "" {
		return d.cfg.Network.DownloadDirectory
	}
	return strings.TrimSpace(a.settings.DownloadDir)
}

func (a *App) demoAppMenu(d demoLaunch) *mygo.Menu {
	settings := func(*mygo.MenuItem, *mygo.Window) { a.openDemoSettings(d) }
	openBrowser := func(*mygo.MenuItem, *mygo.Window) { a.tryOpenInBrowser(a.demoBrowserURL(d)) }
	name := d.name
	if name == "" {
		name = "App"
	}
	appItems := []*mygo.MenuItem{
		{Label: T("menu.about"), Click: settings},
		mygo.Separator(),
		{Label: T("menu.settings"), Accelerator: "CmdOrCtrl+,", Click: settings},
		mygo.Separator(),
		{Label: T("common.close"), Accelerator: "CmdOrCtrl+W", Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			if w != nil {
				w.Close()
			}
		}},
	}
	file := []*mygo.MenuItem{
		{Label: T("menu.settings"), Click: settings},
		mygo.Separator(),
		{Label: T("demo.open.browser"), Click: openBrowser},
		mygo.Separator(),
		{Role: mygo.RoleClose},
	}
	if runtime.GOOS == "darwin" {
		file = file[2:] // Settings lives in the app menu
	}
	items := []*mygo.MenuItem{
		{Label: name, Submenu: appItems},
		{Label: T("menu.file"), Submenu: file},
		{Role: mygo.RoleEditMenu},
	}
	if d.isGroup() {
		items = append(items, a.demoGroupViewMenu(d))
	}
	items = append(items, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	return mygo.NewMenu(items)
}

func (a *App) openDemoSettings(d demoLaunch) {
	if a.demoSet == nil {
		a.demoSet = map[string]*mygo.Window{}
	}
	if w := a.demoSet[d.key]; w != nil && !w.IsDestroyed() {
		w.Show()
		w.Focus()
		return
	}
	state := d
	title := T("demo.settings.title", "name", d.name)
	h := 560
	if d.isGroup() {
		h = 680
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             title,
		Width:             640,
		Height:            h,
		MinWidth:          480,
		MinHeight:         400,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: ownWindowButtons,
		BackgroundColor:   "light-dark(#efefeb, #141415)",
		Content:           ui.View(func() { a.demoSettingsView(state) }),
	})
	setWindowIcon(win, d.icon)
	menu := a.demoAppMenu(d)
	win.SetMenu(menu)
	win.OnFocus(func() { mygo.App.SetMenu(menu) })
	if d.key != "" {
		key := d.key
		a.demoSet[key] = win
		win.OnClose(func(*mygo.CloseEvent) { delete(a.demoSet, key) })
	}
}

func (a *App) demoSettingsView(d demoLaunch) {
	a.ensureSignals()
	design.Apply()
	pref := a.prefsFor(d)
	dlText := ui.NewSignal(pref.DownloadDir)
	dlRev := ui.NewSignal(0)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(demoCanvasBot)).Children(func() {
		ui.Row().Style(s.Padding(16, 20), s.Gap(12), s.Align(s.Center)).Children(func() {
			kit.AppIconOpts(d.icon, d.name, 36, kit.IconOpts{Shadow: true})
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				kit.Headline(T("demo.settings.title", "name", d.name))
				kit.Caption(T("demo.open.body"))
			})
			windowButtons(a.demoSet[d.key])
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Padding(8, 20, 28, 20), s.Gap(16)).Children(func() {
				kit.Group(T("settings.general"), func() {
					kit.SettingRow(T("set.title"), T("set.title.desc"), func() {
						kit.TextField(&pref.Title, T("set.title"), kit.FieldOpts{Placeholder: d.name}).Key("title").Style(s.Width(220)).OnChange(func() {
							a.applyDemoWindow(d)
						})
					})
					kit.SettingRow(T("set.alwaysOnTop"), "", func() {
						kit.Switch(&pref.AlwaysOnTop, T("set.alwaysOnTop")).Key("aot").OnChange(func() {
							a.applyDemoWindow(d)
						})
					})
					kit.SettingRow(T("set.hideOnClose"), T("set.hideOnClose.desc"), func() {
						kit.Switch(&pref.HideOnClose, T("set.hideOnClose")).Key("hoc")
					})
					kit.SettingRow(T("set.shortcut"), T("set.shortcut.desc"), func() {
						kit.TextField(&pref.GlobalShortcut, T("set.shortcut"), kit.FieldOpts{Placeholder: "CmdOrCtrl+Shift+Space"}).Key("gs").Style(s.Width(220))
					})
				})
				if d.isGroup() {
					kit.GroupWith(T("sites.title"), T("demo.sites.rebuild"), func() {
						for _, m := range d.members() {
							kit.SettingRow(m.Name, memberHome(m), nil)
						}
					})
				}
				kit.Group(T("set.downloads"), func() {
					kit.SettingRow(T("set.downloads"), T("demo.downloads.baked"), func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Dynamic(func() {
								dlRev.Get()
								kit.TextField(&pref.DownloadDir, T("set.downloads"), kit.FieldOpts{Placeholder: "~/Downloads"}).Key("dl").Style(s.Width(200)).OnChange(func() {
									dlText.Set(pref.DownloadDir)
								})
							})
							kit.Button(T("common.choose"), kit.ButtonOpts{}).Key("dlc").OnClick(func() {
								go func() {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
										Parent: a.demoSet[d.key], Directory: true, CreateDirectories: true,
										DefaultPath: pref.DownloadDir,
									})
									if err == nil && len(paths) > 0 {
										if w := a.demoSet[d.key]; w != nil && !w.IsDestroyed() {
											w.Update(func() {
												pref.DownloadDir = paths[0]
												dlText.Set(paths[0])
												dlRev.Set(dlRev.Peek() + 1)
											})
										}
									}
								}()
							})
						})
					})
					ui.Dynamic(func() {
						if path := strings.TrimSpace(dlText.Get()); path == "" {
							kit.Caption(T("demo.downloads.empty"))
						} else {
							kit.Caption(T("set.downloads.using", "path", shortPath(path)))
						}
					})
				})
			})
		})
	})
}

func (a *App) applyDemoWindow(d demoLaunch) {
	w := a.demoApps[d.key]
	if w == nil || w.IsDestroyed() {
		return
	}
	p := a.prefsFor(d)
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = d.name
	}
	w.SetTitle(title)
	w.SetAlwaysOnTop(p.AlwaysOnTop)
}
