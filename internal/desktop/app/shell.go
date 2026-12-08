package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
)

// Window chrome: the sidebar sits on the window's textured chrome
// surface; the content lives on a raised canvas inset from the window
// edges, with the toolbar (title and actions) along its top. The same on
// every platform; only the window controls differ (traffic lights at the
// left on macOS, caption buttons on the right elsewhere).

var (
	ldChrome      = style.LightDark(design.Light.Chrome, design.Dark.Chrome)
	ldGroupBorder = style.LightDark(design.Light.GroupBorder, design.Dark.GroupBorder)
	ldText        = style.LightDark(design.Light.Text, design.Dark.Text)
	ldTextSec     = style.LightDark(design.Light.TextSecondary, design.Dark.TextSecondary)
	ldAccent      = style.LightDark(design.Light.Accent, design.Dark.Accent)
	ldAccentSoft  = style.LightDark(design.Light.AccentSoft, design.Dark.AccentSoft)
	ldDropScrim   = style.LightDark(design.Fade(design.Light.Window, 0.86), design.Fade(design.Dark.Window, 0.86))
)

func (a *App) view() {
	a.ensureSignals()
	c := ui.Current()
	design.Apply()
	kit.Strings.Close = T("common.close")
	vib := c.Vibrancy()
	c.Root().Style(style.Dynamic(func() style.Attr {
		if vib.Get() {
			return style.Background(style.Transparent)
		}
		return style.Background(ldChrome)
	}))

	dragging := ui.NewSignal(false)
	win := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	win.OnFileDragOver(func(over bool) { dragging.Set(over) })
	win.OnFileDrop(func(files []string) {
		dragging.Set(false)
		if len(files) > 0 {
			a.create.reset(a.host)
			a.create.setInput(files[0])
			a.nav(secCreate)
		}
	})

	win.Children(func() {
		// The chrome: one flat surface.
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Dynamic(func() style.Attr {
			if vib.Get() {
				return style.Background(style.Transparent)
			}
			return style.Background(ldChrome)
		})).PassThrough(true).AccessHidden(true)
		ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			a.sidebar()
			in := design.CanvasInset
			canvasBg := style.LightDark(design.Light.CanvasTop.Mix(design.Light.CanvasBot, 0.5), design.Dark.CanvasTop.Mix(design.Dark.CanvasBot, 0.5))
			blur := ui.Spring(func() float32 {
				if kit.ModalOpen() {
					return 6
				}
				return 0
			})
			canvas := ui.Box().Style(
				style.Grow(1), style.Basis(0), style.MinWidth(0),
				style.Margin(in, in, in, 0),
				style.Radius(design.RadiusCanvas),
				style.BorderWidth(1), style.BorderColor(ldGroupBorder),
				style.Background(canvasBg),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr {
					if b := blur.Get(); b > 0.05 {
						return style.Blur(b)
					}
					return style.Attr{}
				}),
			)
			design.Float(canvas)
			canvas.Children(func() {
				a.content()
				// Content scrolls under the toolbar, fading into the canvas.
				// Scrolled, it firms into a bar with a hairline under it.
				ui.Box().Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
					style.BorderWidth(0, 0, 0.5, 0),
					style.Dynamic(func() style.Attr {
						k := scrollCollapse()
						p := design.Of()
						return style.Of(
							style.Height(design.TitleBarH+14*(1-k)),
							ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
								{Color: p.CanvasTop, At: 0},
								{Color: p.CanvasTop, At: 0.62 + 0.38*k},
								{Color: design.Fade(p.CanvasTop, k*0.96), At: 1},
							}}),
							style.BorderColor(design.Fade(p.Divider, k)),
						)
					}),
				).PassThrough(true).AccessHidden(true)

				a.toolbar()
			})
		})
	})
	ui.Show(dragging.Get, func() {
		a.dropOverlay()
	})
	a.dialogs()
	a.paletteView()
	kit.Toasts()
	ui.Effect(func() {
		a.rev.Get()
		a.drainToasts()
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.escape()
	})
}

// drainToasts shows the queued toasts in the window drawing c.
func (a *App) drainToasts() {
	c := ui.Current()
	for _, t := range a.toasts {
		typ := ""
		switch t.kind {
		case 1:
			typ = "success"
		case 2:
			typ = "error"
		}
		if t.toast != nil {
			c.AddToast(*t.toast)
		} else if t.action != "" {
			c.ToastAction(t.title, t.action, t.fn)
		} else {
			c.AddToast(ui.Toast{Title: t.title, Description: t.desc, Type: typ})
		}
	}
	a.toasts = nil
}

func (a *App) escape() {
	switch a.section {
	case secCreate:
		if a.create.busy || a.create.building != "" {
			return // Esc cancels the build there (buildStatus)
		}
		a.nav(secLibrary)
	case secProject:
		a.nav(secLibrary)
	case secLibrary:
		// Esc clears the search, then the filter.
		if a.lib.query != nil && a.lib.query.Peek() != "" {
			a.lib.query.Set("")
		} else {
			a.setLibFilter(filterAll)
		}
	}
}

// ---- sidebar --------------------------------------------------------------------

// navGlide pairs the sidebar's selection pill across items, so it glides.
type navGlide struct{}

func (a *App) sidebar() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(style.Width(design.SidebarWidth), style.NoShrink(true), style.Padding(0, 10, 12, 10)).Children(func() {
		// The window controls' strip (traffic lights on macOS), with the
		// brand where there are none.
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
		ui.Dynamic(func() {
			a.rev.Get()
			ui.Column().Style(style.Gap(1)).Role(ui.RoleNavigation).Label(T("nav.label")).Children(func() {
				updates := 0
				for _, in := range a.installs {
					if in.UpdateReason != "" {
						updates++
					}
				}
				badge := ""
				if updates > 0 {
					badge = fmt.Sprint(updates)
				}
				a.navItem(secLibrary, icons.Library, T("nav.library"), badge)
				a.navItem(secDiscover, icons.Discover, T("nav.discover"), "")
				a.navItem(secExtensions, icons.Puzzle, T("nav.extensions"), "")
				// Builds running: a spinner, and their count when more than one.
				running := ""
				if n := len(a.activeJobs()); n == 1 {
					running = "•"
				} else if n > 1 {
					running = "•" + fmt.Sprint(n)
				}
				a.navItem(secBuilds, icons.Builds, T("nav.builds"), running)
			})
			// Pinned apps, then recent projects (those not pinned).
			pinned := a.pinnedItems()
			if len(pinned) > 0 {
				a.sidebarPinned(pinned)
			}
			// Recent gives room to the pins: 6 rows, down to 3.
			var recent []domain.Project
			limit := max(3, 6-len(pinned))
			for _, pr := range a.projects {
				if len(recent) < limit && !a.ui.isPinned(pr.ID) {
					recent = append(recent, pr)
				}
			}
			if len(recent) > 0 {
				kit.Eyebrow(T("nav.recent")).Style(style.Padding(20, 10, 8, 10))
				ui.Column().Style(style.Gap(1)).Children(func() {
					for _, pr := range recent {
						pr := pr
						active := a.section == secProject && a.projectID == pr.ID
						row := ui.ButtonBase().Key(pr.ID).Label(pr.Config.App.Name).Style(style.Direction(style.Horizontal), style.Justify(style.Start), style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(9), style.Align(style.Center), style.Cursor(style.CursorPointer))
						kit.NavRow(row, active)
						row.Children(func() {
							kit.FocusMark(row, 10)
							if active {
								a.navPill()
							}
							kit.AppIconOpts(pr.IconPNG, pr.Config.App.Name, 18, kit.IconOpts{})
							fg := ldTextSec
							if active {
								fg = ldText
							}
							ui.Text(pr.Config.App.Name).Style(style.FontSize(design.FontBody), style.TextColor(fg), style.SingleLine(true), style.MinWidth(0), style.Grow(1))
							if j := a.latestJob(pr.ID); j != nil && (j.Status == domain.JobRunning || j.Status == domain.JobQueued) {
								kit.BuildingSpinner(12, ldAccent)
							}
						})
						row.OnClick(func() {
							a.openProject(pr.ID, 0)
						})
					}
				})
			}
		})
		ui.Spacer()
		ui.Dynamic(func() {
			a.rev.Get()
			ui.Column().Style(style.Gap(1)).Children(func() {
				a.navItem(secRuntimes, icons.Runtimes, T("nav.runtimes"), "")
				a.sideRow("settings", icons.Settings, T("nav.settings"), a.updateBadge(), true, false, nil, func() {
					if a.updateBadge() != "" {
						a.openSettings(paneUpdates) // where the waiting update is
					} else {
						a.openSettings("")
					}
				})
			})
		})
	})
}

// navPill is the sidebar's selection (kit.NavPill), gliding between items.
func (a *App) navPill() { kit.NavPill(navGlide{}) }

func (a *App) navItem(s section, ic *ui.SVG, label, badge string) {
	a.sideRow(string(s), ic, label, badge, s == secLibrary, a.section == s, nil, func() {
		a.nav(s)
	})
}

// sideRow is one sidebar row, the selection pill gliding between rows that
// share glide (navGlide when nil). A badge of "•" (and a count after it) is a
// spinner; accent marks a count to act on.
func (a *App) sideRow(key string, ic *ui.SVG, label, badge string, accent, active bool, glide any, onClick func()) {
	if glide == nil {
		glide = navGlide{}
	}
	cur := ui.CurrentNone
	if active {
		cur = ui.CurrentPage
	}
	row := ui.ButtonBase().Key(key).Label(label).Style(style.Direction(style.Horizontal), style.Justify(style.Start), style.Height(30), style.Padding(0, 9, 0, 9), style.Gap(10), style.Align(style.Center), style.Cursor(style.CursorPointer)).Current(cur)
	kit.NavRow(row, active)
	row.Children(func() {
		kit.FocusMark(row, 10)
		if active {
			kit.NavPill(glide)
		}
		col, tc := ldTextSec, ldTextSec
		if active {
			col, tc = ldAccent, ldText
		}
		kit.Glyph(ic, 16, col)
		w := design.WeightMedium
		if active {
			w = design.WeightSemibold
		}
		ui.Text(label).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(w)), style.TextColor(tc), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		switch {
		case badge == "":
		case strings.HasPrefix(badge, "•"):
			kit.BuildingSpinner(12, ldAccent)
			if n := strings.TrimPrefix(badge, "•"); n != "" {
				kit.NavCount(n, false)
			}
		default:
			kit.NavCount(badge, accent)
		}
	})
	if onClick != nil {
		row.OnClick(onClick)
	}
}

// ---- toolbar --------------------------------------------------------------------

func (a *App) toolbar() {
	c := ui.Current()
	tb := c.TitleBar()
	row := ui.Row().Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(design.TitleBarH), style.Gap(8), style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			return style.Padding(0, toolbarEnd(tb.Get()), 0, 20)
		}),
	).DragWindow().Role(ui.RoleToolbar).Label(T("toolbar.label"))
	rowSize := row.Size()
	row.Children(func() {
		ui.Dynamic(func() {
			a.rev.Get()
			a.toolbarTitle()
		})
		ui.Spacer().Style(style.MinWidth(8))
		ui.Dynamic(func() {
			a.rev.Get()
			switch a.section {
			case secLibrary:
				a.libraryToolbar()
			case secProject:
				a.projectToolbar()
			case secDiscover:
				a.discoverToolbar()
			case secRuntimes:
				a.runtimesToolbar()
			}
			switch a.section {
			case secLibrary, secProject, secCreate, secGallery, secExtensions:
			default:
				// Elsewhere the search pill opens the palette.
				kit.ToolbarSearch(kit.ToolbarSearchOpts{Placeholder: T("library.search"), Hotkey: a.accel(scPalette), OnPalette: a.togglePalette}).Key("search")
			}
			switch {
			case a.section == secCreate && a.create.building == "":
				// Over the inspector: its settings search and Build, so both
				// stay in reach however far the settings scroll.
				if a.create.ready() && !a.inspectorNarrow() {
					a.createToolbar()
				}
			case a.section == secExtensions:
				a.extToolbar()
			case a.section == secProject || a.section == secCreate:
				kit.Button(T("menu.newApp"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ToolbarControl, Icon: icons.Plus}).Key("tb-build").OnClick(func() {
					a.newApp()
				})
			default:
				w := rowSize.Get().Width
				kit.NewPill(T("menu.newApp"), a.accel(scNewApp), w > 0 && w < 700).Key("tb-build").OnClick(func() {
					a.newApp()
				})
			}
		})
		windowButtons(a.win)
	})
}

// toolbarEnd is a toolbar's right padding: clear of the system's window
// controls where they overlap the canvas, and a pill's breadth from the
// canvas edge where the view draws its own (as from the top).
func toolbarEnd(tb ui.TitleBar) float32 {
	if ownWindowButtons {
		return (design.TitleBarH - design.ToolbarControl) / 2
	}
	return max(tb.Right-design.CanvasInset, 0) + 14
}

func (a *App) toolbarTitle() {
	title, sub := "", ""
	switch a.section {
	case secLibrary:
		title = T("nav.library")
		if n := len(a.installs) + a.draftCount(); a.loaded && n > 0 {
			sub = T("library.subtitle", "count", n)
		}
	case secDiscover:
		title = T("nav.discover")
		sub = T("group.sites", "n", len(templates))
	case secExtensions:
		title = T("nav.extensions")
		if n := len(a.ext.installed); n > 0 {
			sub = T("ext.subtitle", "count", n)
		}
		if a.ext.edit.open {
			title, sub = a.extEditorTitle()
		}
	case secBuilds:
		title = T("nav.builds")
		sub = T("builds.count", "count", len(a.jobs))
	case secRuntimes:
		title = T("nav.runtimes")
	case secCreate:
		title = T("create.toolbar")
	case secProject:
		// The page shows the app's name and site large; the bar keeps only Back.
	}
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.MinWidth(0), style.Shrink(1)).Children(func() {
		if a.section == secProject || a.section == secCreate {
			kit.ToolbarIcon(icons.ChevronLeft, T("nav.back")).Key("back").OnClick(func() {
				a.nav(secLibrary)
			})
		}
		if a.section == secExtensions && a.ext.edit.open {
			kit.ToolbarIcon(icons.ChevronLeft, T("nav.back")).Key("back").OnClick(func() {
				a.closeExtEditor(false)
			})
		}
		if title == "" {
			return
		}
		ui.Column().Style(style.Gap(0), style.MinWidth(0), style.Padding(0, 4)).Children(func() {
			ui.Text(title).Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.SingleLine(true), style.LetterSpacing(design.TrackTitle)).Role(ui.RoleHeading)

			if sub != "" {
				// The subtitle folds away as the page scrolls under the bar.
				ui.Box().Style(
					style.Overflow(style.Clip),
					style.Dynamic(func() style.Attr {
						k := scrollCollapse()
						return style.Of(style.Height(15*(1-k)), style.Opacity(1-k))
					}),
				).Children(func() {
					ui.Text(sub).Style(style.FontSize(design.FontCaption), style.TextColor(ldTextSec), style.SingleLine(true))
				})
			}
		})
	})
}

// ---- content --------------------------------------------------------------------

func (a *App) content() {
	ui.Box().Key("pages").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// The page fades in when it changes, not on every bump: App state
		// changes (a build's progress, many a second) remake only what is
		// inside the page's column, which stays, so it does not flash.
		ui.DynamicOn(func() string {
			a.rev.Get()
			return string(a.section) + "/" + a.projectID
		}, func(key string) {
			kit.PageSwap(ui.Column().Key(key).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))).Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					a.pageView()
				})
			})
		})
	})
}

func (a *App) pageView() {
	switch a.section {
	case secLibrary:
		a.libraryView()
	case secDiscover:
		a.discoverView()
	case secExtensions:
		a.extensionsView()
	case secBuilds:
		a.buildsView()
	case secRuntimes:
		a.runtimesView()
	case secCreate:
		a.createView()
	case secProject:
		a.projectView()
	case secGallery:
		a.galleryView()
	}
}

// page is the standard scrolling content column; it starts under the
// toolbar and scrolls beneath it. Every page uses the canvas's full width,
// inset by the same gutter as the toolbar's title, so no page leaves empty
// bands at its sides.
func page(body func()) {
	ui.ScrollView().Style(style.Grow(1), style.Basis(0)).ScrollbarInsets(style.Edges{Top: design.TitleBarH}).TrackScroll(pageScroll).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(24), style.Padding(design.TitleBarH+16, design.PageGutter, 48, design.PageGutter)).Children(body)
	})
}

// stageLabel describes a job's current state in a few words.
func stageLabel(j domain.BuildJob) string {
	switch j.Status {
	case domain.JobAwaitingApproval:
		return T("stage.awaitingApproval")
	case domain.JobQueued:
		return T("stage.queued")
	case domain.JobSucceeded:
		return T("status.built")
	}
	if j.Stage == domain.StagePreparing && j.Status == domain.JobRunning {
		return T("step.prepare.active")
	}
	switch j.Status {
	case domain.JobFailed:
		return T("status.failed")
	case domain.JobCancelled:
		return T("status.cancelled")
	}
	s := T(visibleStepLabel(j.Stage))
	if j.Progress >= 0 && j.Stage == domain.StageDownloading {
		s += fmt.Sprintf(" %d%%", int(j.Progress*100))
	}
	return s
}

// dropOverlay is the whole-window drop state while a file is dragged over
// mypack: drop it anywhere to make an app of it.
func (a *App) dropOverlay() {
	fade := design.Tween(design.MotionFast, design.EaseStd)
	ui.Column().Key("drop").Style(
		style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
		style.Align(style.Center), style.Justify(style.Center), style.Gap(10),
		style.Background(ldDropScrim),
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: fade, Opacity: true}),
	).PassThrough(true).Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Top(14), style.Left(14), style.Right(14), style.Bottom(14)).PassThrough(true).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.StrokeDashed(r, design.Of().Accent, design.RadiusCanvas+4, 2)
		})
		ui.Row().Key("dropicon").Style(style.Width(64), style.Height(64), style.Radius(18), style.Align(style.Center), style.Justify(style.Center), style.Background(ldAccentSoft)).Children(func() {
			kit.Glyph(icons.Import, 30, ldAccent)
		})
		ui.Text(T("drop.title")).Style(style.FontSize(design.FontDisplay), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackDisplay))
		kit.Secondary(T("drop.body"))
	})
}
