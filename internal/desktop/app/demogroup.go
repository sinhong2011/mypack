package app

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/pkg/config"
)

var demoAccent18 = s.LightDark(design.Light.Accent.Alpha(0.18), design.Dark.Accent.Alpha(0.18))

// Demo group windows match the built app: a hidden title bar, a rail of
// member icons, Settings on the rail (Linux/Windows hide the GTK/Win32
// menu when the title bar is gone), and no auto-open of the first site
// in Chrome.

const (
	demoRailWidth = 68
	demoRailIcon  = 40
)

func (d demoLaunch) isGroup() bool {
	return d.cfg != nil && d.cfg.IsGroup()
}

func (d demoLaunch) members() []config.GroupMember {
	if !d.isGroup() {
		return nil
	}
	return d.cfg.App.Group.Members
}

func memberHome(m config.GroupMember) string {
	if m.IsLocal() {
		return m.Local
	}
	return m.URL
}

func (a *App) invalidateDemo(d demoLaunch) {
	a.bump()
}

func (p *demoPrefs) clamp(n int) {
	if n <= 0 {
		p.Active, p.Split = 0, -1
		return
	}
	if p.Active < 0 || p.Active >= n {
		p.Active = 0
	}
	if p.Split == p.Active || p.Split < 0 || p.Split >= n {
		p.Split = -1
	}
	if p.SplitPct <= 0 || p.SplitPct > 100 {
		p.SplitPct = 50
	}
}

func (p *demoPrefs) show(i, n int) {
	p.clamp(n)
	if i < 0 || i >= n {
		return
	}
	if i == p.Split {
		p.Split = p.Active
	}
	p.Active = i
	if p.Split == p.Active {
		p.Split = -1
	}
}

func (p *demoPrefs) step(d, n int) {
	if n <= 0 {
		return
	}
	p.clamp(n)
	p.show(((p.Active+d)%n+n)%n, n)
}

func (p *demoPrefs) openSplit(n int) {
	if p.Split >= 0 || n < 2 {
		return
	}
	o := p.Active + 1
	if o >= n {
		o = 0
	}
	p.Split = o
}

func (p *demoPrefs) toggleSplit(n int) {
	p.clamp(n)
	if p.Split >= 0 {
		p.Split = -1
		return
	}
	p.openSplit(n)
}

func (p *demoPrefs) setSplitVert(vert bool, n int) {
	p.clamp(n)
	p.openSplit(n)
	if p.Split >= 0 {
		p.SplitVert = vert
	}
}

func (p *demoPrefs) rotateSplit(n int) {
	p.clamp(n)
	if p.Split < 0 {
		p.openSplit(n)
		p.SplitVert = true
		return
	}
	p.SplitVert = !p.SplitVert
}

func (p *demoPrefs) swapSplit() {
	if p.Split < 0 {
		return
	}
	p.Active, p.Split = p.Split, p.Active
}

func (p *demoPrefs) splitWith(i, n int, vert bool) {
	p.clamp(n)
	if i < 0 || i >= n || i == p.Active {
		return
	}
	p.Split = i
	p.SplitVert = vert
}

func (a *App) demoGroupViewMenu(d demoLaunch) *mygo.MenuItem {
	members := d.members()
	n := len(members)
	pref := a.prefsFor(d)
	items := make([]*mygo.MenuItem, 0, n+10)
	for i, m := range members {
		i := i
		it := &mygo.MenuItem{Label: m.Name, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).show(i, n)
			a.invalidateDemo(d)
		}}
		if i < 9 {
			it.Accelerator = fmt.Sprintf("CmdOrCtrl+%d", i+1)
		}
		items = append(items, it)
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: T("group.next"), Accelerator: "Ctrl+Tab", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).step(+1, n)
			a.invalidateDemo(d)
		}},
		&mygo.MenuItem{Label: T("group.prev"), Accelerator: "Ctrl+Shift+Tab", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).step(-1, n)
			a.invalidateDemo(d)
		}},
		mygo.Separator(),
		&mygo.MenuItem{Label: T("group.split"), Accelerator: "CmdOrCtrl+\\", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).toggleSplit(n)
			a.invalidateDemo(d)
		}},
		&mygo.MenuItem{Label: T("group.split.side"), Type: mygo.MenuItemRadio, Checked: pref.Split >= 0 && !pref.SplitVert, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).setSplitVert(false, n)
			a.invalidateDemo(d)
		}},
		&mygo.MenuItem{Label: T("group.split.stack"), Type: mygo.MenuItemRadio, Checked: pref.Split >= 0 && pref.SplitVert, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).setSplitVert(true, n)
			a.invalidateDemo(d)
		}},
		&mygo.MenuItem{Label: T("group.split.rotate"), Accelerator: "CmdOrCtrl+Shift+\\", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).rotateSplit(n)
			a.invalidateDemo(d)
		}},
		&mygo.MenuItem{Label: T("group.split.swap"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.prefsFor(d).swapSplit()
			a.invalidateDemo(d)
		}},
		&mygo.MenuItem{Label: T("group.split.close"), Click: func(*mygo.MenuItem, *mygo.Window) {
			p := a.prefsFor(d)
			if p.Split >= 0 {
				p.toggleSplit(n)
				a.invalidateDemo(d)
			}
		}},
	)
	return &mygo.MenuItem{Label: T("menu.view"), Submenu: items}
}

func (a *App) demoGroupView(d demoLaunch) {
	a.ensureSignals()
	design.Apply()
	top := float32(8)
	if runtime.GOOS == "darwin" {
		top = 40
	}
	ui.Dynamic(func() {
		a.rev.Get()
		members := d.members()
		pref := a.prefsFor(d)
		pref.clamp(len(members))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Background(demoCanvasBot)).Children(func() {
			rail := ui.Column().Key("rail").Style(s.Width(demoRailWidth), s.Height(s.Fill), s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Padding(top, 0, 12, 0), s.Background(palRaised)).DragWindow()
			rail.Children(func() {
				for i, m := range members {
					a.demoRailItem(d, m, i, i == pref.Active, i == pref.Split)
				}
				ui.Spacer().Style(s.Grow(1))
				a.demoRailSplit(d, pref)
				a.demoRailSettings(d)
			})
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(menuDivider))
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Gap(0)).Children(func() {
				if ownWindowButtons {
					ui.Row().Key("caption").Style(s.Width(s.Fill), s.Height(32), s.NoShrink(true), s.Padding(0, 8), s.Align(s.Center), s.Background(palRaised)).DragWindow().Children(func() {
						ui.Spacer()
						windowButtons(a.demoApps[d.key])
					})
					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(menuDivider))
				}
				a.demoGroupMembers(d, members, pref)
			})
		})
	})
}

func (a *App) demoRailSettings(d demoLaunch) {
	btn := ui.Box().Key("settings").Style(
		s.Width(demoRailWidth), s.Height(demoRailIcon),
		s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(menuHover)),
		s.FocusVisible(s.Background(menuHover)),
	).Role(ui.RoleButton).Label(T("demo.settings")).Tooltip(T("demo.settings")).Focusable()
	btn.Children(func() {
		kit.Glyph(icons.Settings, 18, ldTextSec)
	})
	btn.OnClick(func() {
		a.openDemoSettings(d)
	})
}

func (a *App) demoRailItem(d demoLaunch, m config.GroupMember, i int, active, beside bool) {
	n := len(d.members())
	pref := a.prefsFor(d)
	ui.Box().Key(m.ID).Style(s.Width(demoRailWidth), s.Height(demoRailIcon)).Children(func() {
		if active || beside {
			barBg := ldTextSec
			if active {
				barBg = ldAccent
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(8), s.Width(3), s.Height(demoRailIcon-16), s.Radius(1.5), s.Background(barBg))
		}
		attrs := []s.Attr{
			s.Position(s.Absolute), s.Left((demoRailWidth - demoRailIcon) / 2), s.Top(0),
			s.Width(demoRailIcon), s.Height(demoRailIcon),
			s.Radius(10), s.Overflow(s.Clip),
		}
		if !active {
			attrs = append(attrs, s.Opacity(0.82))
		}
		btn := ui.Box().Key("btn").Style(attrs...).Role(ui.RoleButton).Label(m.Name).Tooltip(m.Name).Focusable()
		btn.Children(func() {
			kit.AppIconOpts(a.memberIcon(m), m.Name, demoRailIcon, kit.IconOpts{})
		})
		btn.OnClick(func() {
			pref.show(i, n)
			a.invalidateDemo(d)
		})
		btn.ContextMenu(func(menu *ui.Menu) {
			menu.Item(T("demo.split.side")).Disabled(active).OnClick(func() {
				pref.splitWith(i, n, false)
				a.invalidateDemo(d)
			})
			menu.Item(T("demo.split.stack")).Disabled(active).OnClick(func() {
				pref.splitWith(i, n, true)
				a.invalidateDemo(d)
			})
			if beside {
				menu.Item(T("demo.split.close")).OnClick(func() {
					pref.toggleSplit(n)
					a.invalidateDemo(d)
				})
			}
			menu.Separator()
			if home := memberHome(m); home != "" {
				menu.Item(T("demo.open.browser")).OnClick(func() {
					a.tryOpenInBrowser(home)
				})
			}
		})
	})
}

func (a *App) demoGroupMembers(d demoLaunch, members []config.GroupMember, pref *demoPrefs) {
	active, split, vert := pref.Active, pref.Split, pref.SplitVert
	ui.Box().Key("members").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), s.Direction(s.Vertical), s.Gap(0)).Children(func() {
		if active < 0 || active >= len(members) {
			ui.Spacer()
			return
		}
		if split < 0 || split >= len(members) {
			a.demoMemberPane(d, members[active])
			return
		}
		first := func() {
			a.demoMemberPane(d, members[active])
		}
		second := func() {
			a.demoMemberPane(d, members[split])
		}
		pctSig := ui.NewSignal(pref.SplitPct)
		ui.Watch(pctSig.Get, func(v, _ float32) {
			pref.SplitPct = v
		})
		var sp *ui.SplitElement
		key := "split-h"
		if vert {
			sp = ui.SplitVerticalPercent(pctSig, first, second)
			key = "split-v"
		} else {
			sp = ui.SplitPercent(pctSig, first, second)
		}
		sp.Reset(50).Key(key).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
	})
}

func (a *App) demoRailSplit(d demoLaunch, pref *demoPrefs) {
	n := len(d.members())
	on := pref.Split >= 0
	ic := icons.Columns2
	if on && pref.SplitVert {
		ic = icons.Rows2
	}
	attrs := []s.Attr{
		s.Width(demoRailWidth), s.Height(demoRailIcon),
		s.Radius(10), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center),
	}
	if on {
		attrs = append(attrs, s.Background(demoAccent18))
	} else {
		attrs = append(attrs, s.Hover(s.Background(menuHover)), s.FocusVisible(s.Background(menuHover)))
	}
	btn := ui.ButtonBase().Key("split").Style(attrs...).Label(T("group.split")).Tooltip(T("group.split")).FocusRing(false)
	btn.Children(func() {
		fg := ldTextSec
		if on {
			fg = ldAccent
		}
		kit.Glyph(ic, 18, fg)
	})
	btn.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(T("group.split.side")).Radio(on && !pref.SplitVert).OnClick(func() {
			pref.setSplitVert(false, n)
			a.invalidateDemo(d)
		})
		m.Item(T("group.split.stack")).Radio(on && pref.SplitVert).OnClick(func() {
			pref.setSplitVert(true, n)
			a.invalidateDemo(d)
		})
		m.Separator()
		m.Item(T("group.split.swap")).Disabled(!on).OnClick(func() {
			pref.swapSplit()
			a.invalidateDemo(d)
		})
		m.Item(T("group.split.close")).Disabled(!on).OnClick(func() {
			pref.toggleSplit(n)
			a.invalidateDemo(d)
		})
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideRight, Align: s.Start}})
}

func (a *App) demoMemberPane(d demoLaunch, m config.GroupMember) {
	home := memberHome(m)
	ui.Column().Key(m.ID).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(demoCanvasBot), s.Align(s.Center), s.Justify(s.Center), s.Gap(14), s.Padding(28)).Children(func() {
		kit.AppIconOpts(a.memberIcon(m), m.Name, 72, kit.IconOpts{Shadow: true})
		kit.LargeTitle(m.Name)
		a.demoSiteLink(home)
		kit.Caption(T("demo.group.body"))
		ui.Row().Style(s.Gap(10)).Children(func() {
			kit.Button(T("demo.settings"), kit.ButtonOpts{Size: design.ControlLG, Icon: icons.Settings}).Key("set").OnClick(func() {
				a.openDemoSettings(d)
			})
			if home != "" {
				kit.Button(T("demo.open.browser"), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlLG, Icon: icons.Globe}).Key("open").OnClick(func() {
					a.tryOpenInBrowser(home)
				})
			}
		})
	})
}
