package app

import (
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
)

// resultBar is a finished build, as one floating pill under the stage:
// the app (icon, name, state), a hairline, then its actions: Open (or a
// quiet "Opened" chip that offers Open again), Show in Finder, Rebuild,
// View log and a menu for the rest; under it one caption of size and time.
// A failure uses the same bar: a red state, Retry, View log, Copy
// diagnostic. Return opens (or retries), ⌘R rebuilds, ⌘L shows the log.
func (a *App) resultBar(pr *domain.Project, j *domain.BuildJob) {
	c := ui.Current()
	ldRaised := s.LightDark(design.Light.Raised, design.Dark.Raised)
	ldBorder := s.LightDark(design.Light.Border, design.Dark.Border)
	ldDanger := s.LightDark(design.Light.Danger, design.Dark.Danger)
	ldDivider := s.LightDark(design.Light.Divider, design.Dark.Divider)
	ldTextTert := s.LightDark(design.Light.TextTertiary, design.Dark.TextTertiary)
	si := a.successOf(pr, j)
	failed := j.Status == domain.JobFailed
	name := pr.Config.App.Name
	ui.Column().Key("result").Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		bar := ui.Row().Key("bar").Style(
			s.Height(56), s.Radius(28), s.Background(ldRaised), s.BorderWidth(1), s.BorderColor(ldBorder),
			s.Padding(0, 12, 0, 22), s.Gap(12), s.Align(s.Center), s.MinWidth(420), s.MaxWidth(620),
			s.Enter(s.Scale(0.9), s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: design.SpringSoft, Pose: true, Opacity: true}),
		)
		design.Elevate(bar, design.Floating)
		bar.Children(func() {
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(ldText), s.SingleLine(true))
				if failed {
					// Red is the word "failed" alone.
					ui.Row().Style(s.Gap(3)).Children(func() {
						ui.Text(T("result.failedPre")).Style(s.FontSize(12), s.TextColor(ldTextSec), s.SingleLine(true))
						ui.Text(T("result.failedWord")).Style(s.FontSize(12), s.TextColor(ldDanger), s.SingleLine(true))
						ui.Text(T("result.failedPost", "step", a.failedStep(pr, j))).Style(s.FontSize(12), s.TextColor(ldTextSec), s.SingleLine(true), s.MinWidth(0))
					})
				} else {
					state, tone := a.resultState(si, j)
					ui.Text(state).Style(s.FontSize(12), s.TextColor(tone), s.SingleLine(true))
				}
			})
			ui.Box().Style(s.Width(1), s.Height(24), s.Background(ldDivider), s.NoShrink(true))
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				if failed {
					retry := func() { a.startBuild(pr.ID, j.Targets) }
					kit.Button(T("action.retry"), kit.ButtonOpts{Variant: kit.Primary, Size: 36}).Key("retry").OnClick(retry)
					ui.Shortcut(0, ui.KeyEnter, func() {
						if !kit.Typing() {
							retry()
						}
					})
					a.resultIcon("log", icons.Log, T("build.viewLog"), func() { a.logOpen[j.ID] = !a.logOpen[j.ID]; a.bump() })
					a.resultIcon("diag", icons.Copy, T("error.copyDiagnostic"), func() {
						c.WriteClipboard(a.diagnostic(j))
						a.toast(T("error.copied"), "", 1)
					})
				} else {
					a.resultOpen(si)
					if si.art != nil {
						path := si.art.Path
						a.resultIcon("finder", icons.Folder, T("action.showInFinder"), func() { a.reveal(path) })
					}
					a.resultIcon("rebuild", icons.Retry, T("action.rebuild"), func() { a.startBuild(pr.ID, j.Targets) })
					a.resultIcon("log", icons.Log, T("build.viewLog"), func() { a.logOpen[j.ID] = !a.logOpen[j.ID]; a.bump() })
				}
				more := kit.ToolbarIcon(icons.More, T("common.more")).Key("more")
				more.Menu(func(m *ui.Menu) { a.resultMenu(m, pr, si) })
			})
		})
		ui.Shortcut(ui.Cmd, ui.KeyR, func() {
			a.startBuild(pr.ID, j.Targets)
		})
		ui.Shortcut(ui.Cmd, ui.KeyL, func() {
			a.logOpen[j.ID] = !a.logOpen[j.ID]
			a.bump()
		})
		// One caption under the pill.
		caption := ""
		switch {
		case failed:
			// The failed step says what went wrong, just above.
		case si.art != nil && j.StartedAt != nil && j.FinishedAt != nil:
			caption = T("result.caption", "size", bytesLabel(si.art.Size), "time", duration(j.FinishedAt.Sub(*j.StartedAt)))
		}
		if caption != "" {
			ui.Text(caption).Style(s.FontSize(design.FontCaption), s.TextColor(ldTextTert), s.FontFeatures("tnum"), s.TextAlign(s.Center), s.MaxWidth(560))
		}
	})
}

// resultState is the bar's second line and its colour.
func (a *App) resultState(si successInfo, j *domain.BuildJob) (string, s.Color) {
	switch {
	case si.installing:
		return T("autoInstall.installing"), ldTextSec
	case si.installed && si.auto && !si.opened.IsZero():
		return T("result.installedOpened", "when", agoShort(si.opened)), ldTextSec
	case si.installed:
		return T("result.installed"), ldTextSec
	}
	return T("result.builtNotInstalled"), ldTextSec
}

// resultOpen is Open (installing first when needed), or, once it was
// opened for you, a quiet "✓ Opened" chip that offers Open again.
func (a *App) resultOpen(si successInfo) {
	ldHover := s.LightDark(design.Light.Hover, design.Dark.Hover)
	ldSuccess := s.LightDark(design.Light.Success, design.Dark.Success)
	open := func() {
		switch {
		case si.installed:
			a.openInstall(si.inst.ID)
		case si.art != nil:
			a.installArtifact(si.art.ID, false)
		}
	}
	if si.installed && si.auto && !si.opened.IsZero() {
		hovered := ui.NewSignal(false)
		chip := ui.ButtonBase().Key("opened").Label(T("success.openAgain")).Style(
			s.Direction(s.Horizontal), s.Height(36), s.Padding(0, 12, 0, 12), s.Gap(6),
			s.Align(s.Center), s.Radius(kit.PillRadius(36)), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(ldHover)),
			s.FocusVisible(s.Background(ldHover)),
			design.Transition(),
		).FocusRing(false).OnHover(func(in bool) { hovered.Set(in) }).OnClick(open)
		chip.Children(func() {
			ui.Show(func() bool { return hovered.Get() || chip.FocusVisible() }, func() {
				ui.Text(T("success.openAgain")).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightMedium)), s.TextColor(ldText), s.SingleLine(true))
			}, func() {
				kit.Glyph(icons.Check, 14, ldSuccess)
				ui.Text(T("result.opened")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.SingleLine(true))
			})
		})
		ui.Shortcut(0, ui.KeyEnter, func() {
			if !kit.Typing() {
				open()
			}
		})
		return
	}
	if si.art == nil || si.art.Target.OS != a.host.OS {
		return
	}
	kit.Button(T("action.open"), kit.ButtonOpts{Variant: kit.Primary, Size: 36, Loading: si.installing}).Key("open").OnClick(open)
	ui.Shortcut(0, ui.KeyEnter, func() {
		if !kit.Typing() {
			open()
		}
	})
}

// resultIcon is one of the bar's 32 pt circular icon buttons.
func (a *App) resultIcon(key string, ic *ui.SVG, label string, run func()) {
	kit.ToolbarIcon(ic, label).Key(key).OnClick(run)
}

// resultMenu is the bar's "⋯": the rest of what a result offers.
func (a *App) resultMenu(m *ui.Menu, pr *domain.Project, si successInfo) {
	id := pr.ID
	m.Item(T("create.viewProject")).OnClick(func() {
		a.create.reset(a.host)
		a.openProject(id, 0)
	})
	m.Item(T("success.addAccount")).OnClick(func() {
		src := pr.Config.App.Source.Value
		a.create.reset(a.host)
		a.create.setInput(src)
		a.nav(secCreate)
	})
	if si.art != nil {
		path := si.art.Path
		m.Item(T("action.copyPath")).OnClick(func() {
			go mygo.Clipboard.WriteText(path)
			a.toast(T("common.copied"), "", 1)
		})
		m.Item(T("result.revealFolder")).OnClick(func() {
			a.reveal(filepath.Dir(path))
		})
	}
}
