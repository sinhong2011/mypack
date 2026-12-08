package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
)

// The build HUD: a small black pill at the top centre of the screen, just
// under the menu bar (where the notch is on notched MacBooks), that shows
// the active build while MyPack's own window is hidden or minimised (a
// window merely behind another app's does not count). It never
// takes the focus (shown inactive, always on top, no shadow, no Dock or
// taskbar entry). Hover opens it to the stage, % and Cancel; a success
// says "<App> is ready" with Open for a few seconds, then it retracts; a
// failure stays until dismissed. A click brings MyPack up on that
// project. macOS only (elsewhere it is off); Settings › Builds turns it
// off ("Show build progress near the notch").

const (
	hudW, hudH         = 380, 240 // the window: room for the open state
	hudPillW, hudPillH = 220, 32
	hudOpenW           = 360     // hovered while building (height follows the steps)
	hudDoneW, hudDoneH = 344, 56 // a result: one row
)

type hudState struct {
	win     *mygo.Window
	shown   bool
	job     string    // the build it follows
	endedAt time.Time // when that build finished
	failed  bool
	gone    bool // dismissed (a failure) or retracted (a success)
	ticking bool // a re-check is scheduled
	up      bool // MyPack's window is on screen (not hidden or minimised)
	mem     hudMem
}

// hudEnabled reports whether the HUD may show (macOS, and the setting).
func (a *App) hudEnabled() bool {
	return runtime.GOOS == "darwin" && (a.ui.ShowHUD == nil || *a.ui.ShowHUD)
}

// ---- visibility: a small state machine, tested on its own ----------------------------

// hudIn is what decides the HUD: the setting, whether MyPack's window is
// up (on screen, not hidden or minimised), the build it follows and how
// that ended.
type hudIn struct {
	enabled bool
	up      bool
	job     string // the most recent build ("" none)
	running bool   // it is running (or waiting)
	ended   string // "succeeded", "failed", "cancelled" once it ends
	now     time.Time
}

// hudMem is what the HUD remembers between decisions.
type hudMem struct {
	job     string
	endedAt time.Time // when the followed build ended, seen while away
	failed  bool
	gone    bool // the payload was seen (by returning or clicking) or expired
}

// hudShowFor is how long a result waits in the HUD for the user.
const hudShowFor = 6 * time.Second

// hudNext decides whether the HUD shows: only while a build runs or just
// ended, and only while MyPack's window is hidden or minimised. Bringing back
// the window hides it at once and counts as having seen a result; a
// result waits ~6 s otherwise. A new build starts afresh.
func hudNext(m hudMem, in hudIn) (hudMem, bool) {
	if in.job != m.job {
		m = hudMem{job: in.job}
	}
	if in.ended != "" && m.endedAt.IsZero() {
		m.endedAt, m.failed = in.now, in.ended == "failed"
		if in.ended == "cancelled" {
			m.gone = true
		}
	}
	if in.up && !m.endedAt.IsZero() {
		m.gone = true // the result is seen in the window
	}
	if !m.endedAt.IsZero() && in.now.Sub(m.endedAt) > hudShowFor {
		m.gone = true
	}
	show := in.enabled && !in.up && m.job != "" && !m.gone && (in.running || !m.endedAt.IsZero())
	return m, show
}

// watchWindow follows whether the main window is on screen, so the HUD
// hides the moment it comes back and shows once it is hidden or
// minimised. Focus does not count: a window behind another app's is
// still up.
func (a *App) watchWindow() {
	if a.win == nil {
		return
	}
	a.hud.up = true
	set := func(up bool) func() {
		return func() { a.win.Update(func() { a.hud.up = up; a.syncHUD() }) }
	}
	a.win.OnShow(set(true))
	a.win.OnRestore(set(true))
	a.win.OnHide(set(false))
	a.win.OnMinimize(set(false))
}

// syncHUD applies hudNext to the HUD window; job events, the window showing or hiding and
// a ticker while something is on call it (main thread).
func (a *App) syncHUD() {
	h := &a.hud
	in := hudIn{enabled: a.hudEnabled(), up: h.up, now: time.Now()}
	active := a.activeJobs()
	if len(active) > 0 {
		in.job, in.running = active[0].ID, true
	} else if j := a.jobByID(h.mem.job); j != nil {
		in.job = j.ID
		switch j.Status {
		case domain.JobSucceeded:
			in.ended = "succeeded"
		case domain.JobFailed:
			in.ended = "failed"
		case domain.JobCancelled:
			in.ended = "cancelled"
		}
	}
	var want bool
	h.mem, want = hudNext(h.mem, in)
	h.job, h.endedAt, h.failed = h.mem.job, h.mem.endedAt, h.mem.failed
	switch {
	case want && h.win == nil:
		a.openHUD()
	case want && !h.shown:
		h.win.ShowInactive()
		h.shown = true
	case !want && h.shown && h.win != nil:
		h.win.Hide()
		h.shown = false
	}
	if h.win != nil {
		a.bump()
	}
	// Re-check while something is on (a result expires).
	if (len(active) > 0 || h.shown) && !h.ticking {
		h.ticking = true
		time.AfterFunc(500*time.Millisecond, func() {
			if a.win != nil {
				a.win.Update(func() { h.ticking = false; a.syncHUD() })
			}
		})
	}
}

// openHUD makes the HUD window at the top centre of the main display,
// just under the menu bar.
func (a *App) openHUD() {
	h := &a.hud
	d := mygo.Screen.PrimaryDisplay()
	x := d.Bounds.X + (d.Bounds.Width-hudW)/2
	y := d.WorkArea.Y // under the menu bar (and the notch)
	h.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "MyPack", X: x, Y: y, Width: hudW, Height: hudH,
		Frameless: true, Transparent: true, AlwaysOnTop: true, SkipTaskbar: true, DisableShadow: true, Hidden: true,
		Content: ui.View(a.hudView),
	})
	h.win.ShowInactive()
	h.shown = true
}

// The HUD's own colours: it floats over whatever is on screen, so it is
// always the dark raised surface of the result bar, whatever the theme.
var (
	hudFill   = design.Dark.Raised
	hudStroke = s.RGBA(255, 255, 255, 0.09)
	hudText   = s.RGB(255, 255, 255)
	hudDim    = s.RGBA(255, 255, 255, 0.55)
)

// hudView draws the pill: collapsed (icon, name, a hairline of progress
// along its foot) or, on hover, open (stage, %, Cancel); then the result.
// The pill springs between its sizes while its content cross-fades, so a
// finished build reads as the same object settling, not a new one.
func (a *App) hudView() {
	a.ensureSignals()
	design.Apply()
	c := ui.Current()
	h := &a.hud
	c.Root().Style(s.Background(s.Transparent))

	hovered := ui.NewSignal(false)
	nowSig := ui.NewSignal(time.Now())
	var stopTimer func()
	ui.Effect(func() {
		a.rev.Get()
		if stopTimer != nil {
			stopTimer()
			stopTimer = nil
		}
		if !h.endedAt.IsZero() && !h.failed {
			var schedule func()
			schedule = func() {
				stopTimer = c.After(33*time.Millisecond, func() {
					if hovered.Peek() && !h.endedAt.IsZero() && !h.failed {
						h.mem.endedAt = time.Now()
					}
					nowSig.Set(time.Now())
					if !h.endedAt.IsZero() && !h.failed && h.shown {
						schedule()
					}
				})
			}
			schedule()
		}
	})
	ui.OnCleanup(func() {
		if stopTimer != nil {
			stopTimer()
		}
	})

	ui.Show(func() bool { a.rev.Get(); return a.jobByID(h.job) != nil }, func() {
		reduce := c.Preferences().ReduceMotion
		anim := design.SpringHero
		if reduce {
			anim = design.Tween(design.MotionBase, design.EaseStd)
		}
		pillSize := func() (float32, float32) {
			a.rev.Get()
			hov := hovered.Get()
			ended := !h.endedAt.IsZero()
			open := hov || ended
			if ended {
				return hudDoneW, hudDoneH
			}
			if open {
				if j := a.jobByID(h.job); j != nil {
					pr := a.project(j.ProjectID)
					_, states := a.jobSteps(pr, j)
					rows := len(states) - foldAt(states, false)
					if foldAt(states, false) > 0 {
						rows++
					}
					return hudOpenW, 32 + float32(rows)*22 + 36
				}
			}
			return hudPillW, hudPillH
		}
		wAnim := ui.AnimateTo(func() float32 { w, _ := pillSize(); return w }, anim)
		hAnim := ui.AnimateTo(func() float32 { _, hh := pillSize(); return hh }, anim)

		ui.Row().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Start), s.Padding(6, 0, 0, 0)).Children(func() {
			pill := ui.ButtonBase().Key("pill").Style(
				s.Direction(s.Vertical), s.Gap(6), s.Cursor(s.CursorPointer),
				s.Background(hudFill), s.BorderWidth(1), s.BorderColor(hudStroke), s.Overflow(s.Clip),
				s.Justify(s.Center),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -4, Color: s.RGBA(0, 0, 0, 0.45)}),
				s.Dynamic(func() s.Attr {
					a.rev.Get()
					pad := float32(14)
					if !h.endedAt.IsZero() {
						pad = 12 // the icon sits as far from the edge as from the top
					}
					cw, ch := wAnim.Get(), hAnim.Get()
					return s.Of(s.Width(cw), s.Height(ch), s.Radius(min(ch/2, 28)), s.Padding(0, 10, 0, pad))
				}),
				s.Enter(s.Y(-14), s.Scale(0.9), s.Opacity(0)),
				s.Exit(s.Y(-8), s.Scale(0.96), s.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: design.SpringPop, Pose: true, Opacity: true}),
			).FocusRing(false)

			pill.OnHover(func(in bool) {
				hovered.Set(in)
				// A result waits while the pointer is on it; its countdown starts
				// again once the pointer leaves.
				if in && !h.endedAt.IsZero() && !h.failed {
					h.mem.endedAt = time.Now()
				}
			})
			pill.OnClick(func() {
				if j := a.jobByID(h.job); j != nil {
					a.hudFocus(j.ProjectID)
				}
			})

			pill.Children(func() {
				ui.Show(func() bool { a.rev.Get(); return !h.endedAt.IsZero() }, func() {
					ui.Dynamic(func() {
						a.rev.Get()
						j := a.jobByID(h.job)
						if j == nil {
							return
						}
						pr := a.project(j.ProjectID)
						name := j.Snapshot.App.Name
						var icon []byte
						if pr != nil {
							icon, name = pr.IconPNG, pr.Config.App.Name
						}
						a.hudResult(j.ProjectID, icon, name, reduce)
					})
					ui.Show(func() bool { a.rev.Get(); return !h.failed }, func() {
						ui.Box().Key("countdown").Style(
							s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(2),
							s.Background(s.RGBA(255, 255, 255, 0.18)),
							s.Dynamic(func() s.Attr {
								left := 1 - float32(nowSig.Get().Sub(h.mem.endedAt))/float32(hudShowFor)
								return s.Width(s.Percent(max(0, left) * 100))
							}),
						).PassThrough(true)
					})
				}, func() {
					// The progress hairline along its foot.
					progAnim := ui.AnimateTo(func() float32 {
						a.rev.Get()
						if j := a.jobByID(h.job); j != nil && j.Progress >= 0 {
							return float32(j.Progress) * 100
						}
						return 0
					}, design.SpringSoft)
					ui.Show(func() bool {
						a.rev.Get()
						j := a.jobByID(h.job)
						return j != nil && j.Progress >= 0
					}, func() {
						ui.Box().Key("bar").Style(
							s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(2),
							s.Background(design.LogoMid),
							s.Dynamic(func() s.Attr { return s.Width(s.Percent(progAnim.Get())) }),
						).PassThrough(true)
					})
					ui.Dynamic(func() {
						a.rev.Get()
						open := hovered.Get()
						j := a.jobByID(h.job)
						if j == nil {
							return
						}
						pr := a.project(j.ProjectID)
						name := j.Snapshot.App.Name
						var icon []byte
						if pr != nil {
							icon, name = pr.IconPNG, pr.Config.App.Name
						}
						ui.Row().Key("building").Style(s.Gap(8), s.Align(s.Center), hudSwap(0, reduce)).Children(func() {
							kit.AppIconOpts(icon, name, 16, kit.IconOpts{})
							ui.Text(name).Style(s.FontSize(design.FontSmall), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(hudText), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
							if n := len(a.activeJobs()); n > 1 {
								ui.Text("+"+itoa(n-1)).Style(s.FontSize(design.FontCaption), s.TextColor(hudDim))
							}
							if !open && j.Progress >= 0 {
								ui.Text(itoa(int(j.Progress*100))+"%").Style(s.FontSize(design.FontCaption), s.TextColor(hudDim), s.FontFeatures("tnum"))
							}
						})
						if open {
							ui.Column().Key("steps").Style(s.Gap(6), hudSwap(60*time.Millisecond, reduce)).Children(func() {
								a.buildSteps(pr, j, true, true)
								ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.Spacer()
									id := j.ID
									hudChip("cancel", T("common.cancel"), false, func() {
										a.cancelJob(id)
									})
								})
							})
						}
					})
				})
			})
		})
	})
}

// hudSwap is how the pill's content comes in and goes: a short rise out
// of a blur, after delay, so it lands as the pill finishes resizing.
func hudSwap(delay time.Duration, reduce bool) s.Attr {
	if reduce {
		return s.Attr{}
	}
	in := design.SpringSoft
	in.Delay = delay
	return s.Of(
		s.Enter(s.Opacity(0), s.Y(6), s.Blur(4)),
		s.Exit(s.Opacity(0), s.Blur(4)),
		ui.Animate(&ui.Transition{Animation: in, Pose: true, Opacity: true, ExitDuration: 120 * time.Millisecond}),
	)
}

// hudResult draws a finished build as one row, in the result bar's
// language: the app's icon with a check (or a cross) springing onto its
// corner, the outcome over a quiet second line, a hairline, then the
// action as a soft chip and a close button.
func (a *App) hudResult(projectID string, icon []byte, name string, reduce bool) {
	h := &a.hud
	title, sub := T("hud.ready", "name", name), T("hud.ready.sub")
	badge, glyph := design.Dark.Success, icons.Check
	if h.failed {
		title, sub = T("hud.failed", "name", name), T("hud.failed.sub")
		badge, glyph = design.Dark.Danger, icons.Close
	}
	ui.Row().Key("result").Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), hudSwap(90*time.Millisecond, reduce)).Children(func() {
		const is, bs = 32, 16
		ui.Box().Style(s.Width(is), s.Height(is), s.NoShrink(true)).Children(func() {
			kit.AppIconOpts(icon, name, is, kit.IconOpts{})
			badgeAttrs := []s.Attr{
				s.Position(s.Absolute), s.Right(-5), s.Bottom(-5),
				s.Width(bs), s.Height(bs), s.Radius(bs / 2),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(badge), s.BorderWidth(2), s.BorderColor(hudFill),
			}
			if !reduce {
				pop := design.SpringPop
				pop.Delay = 260 * time.Millisecond
				badgeAttrs = append(badgeAttrs,
					s.Enter(s.Scale(0.2), s.Opacity(0)),
					ui.Animate(&ui.Transition{Animation: pop, Pose: true, Opacity: true}),
				)
			}
			ui.Row().Key("badge").Style(badgeAttrs...).AccessHidden(true).Children(func() {
				kit.Glyph(glyph, 9, hudText)
			})
		})
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(design.FontSmall), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(hudText), s.SingleLine(true))
			ui.Text(sub).Style(s.FontSize(design.FontCaption), s.TextColor(hudDim), s.SingleLine(true))
		})
		ui.Box().Style(s.Width(1), s.Height(22), s.Background(s.RGBA(255, 255, 255, 0.1)), s.NoShrink(true))
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if h.failed {
				hudChip("view", T("hud.view"), true, func() {
					a.hudFocus(projectID)
				})
			} else {
				hudChip("open", T("action.open"), true, func() {
					if in := a.installFor(projectID); in != nil {
						a.openInstall(in.ID)
					} else {
						a.hudFocus(projectID)
					}
				})
			}
			x := ui.ButtonBase().Key("x").Label(T("common.close")).Style(
				s.Width(30), s.Height(30), s.Radius(15),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.TextColor(hudDim),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08)), s.TextColor(hudText)),
				design.Transition(),
			).FocusRing(false)
			x.Children(func() { ui.Icon(icons.Close).Style(s.FontSize(13), s.NoShrink(true)).AccessHidden(true) })
			x.OnClick(func() {
				h.mem.gone = true
				a.syncHUD()
			})
		})
	})
}

// hudChip is the HUD's button: a soft white-on-dark pill, as the result
// bar's "Open again" chip, filled when it is the main action.
func hudChip(key, label string, main bool, onClick func()) {
	base := float32(0)
	if main {
		base = 0.1
	}
	attrs := []s.Attr{
		s.Direction(s.Horizontal), s.Height(32), s.Padding(0, 14, 0, 14),
		s.Radius(16), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.RGBA(255, 255, 255, base+0.06))),
		s.Pressed(s.Background(s.RGBA(255, 255, 255, base+0.1))),
		design.Transition(),
	}
	if base > 0 {
		attrs = append(attrs, s.Background(s.RGBA(255, 255, 255, base)))
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(attrs...).FocusRing(false)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(design.FontSmall), s.FontWeight(s.Weight(design.WeightMedium)), s.TextColor(hudText), s.SingleLine(true))
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
}

// hudFocus brings MyPack to the front on the build's project.
func (a *App) hudFocus(projectID string) {
	a.showWindow()
	if a.section != secCreate || a.create.building != projectID {
		a.openProject(projectID, 0)
	}
	a.syncHUD()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
