package kit

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

// The task list: a build's steps as a compact live list, the way agent
// apps show their work. One 28 pt row per step: a 16 pt glyph (hollow
// circle, spinner, a check that draws itself on, a red ✕, a dash), the
// label, and on the right the live detail or the time the step took. The
// running row opens under its label for what it is doing (a progress
// hairline, the latest output line); a failed row opens for the error.
// Leading finished steps can fold into one summary row.

// TaskStep is one row of a TaskList.
type TaskStep struct {
	Key       string
	Label     string
	State     StepState
	Right     string    // running: the live detail ("45%"); done: the time ("2.1s")
	DoneAt    time.Time // when it finished (its check draws on from here)
	StartedAt time.Time // running: when it started (its clock ticks from here when Right is empty)
	Progress  float64   // running: 0…1 for a hairline under the label, <0 none
	Line      string    // running: the latest output line, in monospace
	Error     string    // failed: what went wrong
	Log       bool      // offer "View log" in the opened row
	Body      func()    // failed: drawn in the opened row instead of Error
}

// TaskListOpts configures a TaskList.
type TaskListOpts struct {
	Compact   bool   // no opened rows (the flyout, the HUD)
	OnDark    bool   // white text on a black surface (the HUD)
	Fold      int    // leading steps hidden behind the summary row
	Summary   string // the summary row ("3 steps done · 4.2s"); a click folds or unfolds
	ViewLog   string // the "View log" label
	MaxWidth  float32
	OnSummary func()
	OnViewLog func()
}

// checkDraw is how long a finished step's check takes to draw on, and
// popDur how long its disc takes to pop in and settle.
const (
	checkDraw = 260 * time.Millisecond
	popDur    = 460 * time.Millisecond
)

// The timeline's geometry: every row is a node on one vertical rail, its
// glyph centred in a 20 pt slot that sits padX in from the row's edge.
const (
	padX     = float32(10)
	slotW    = float32(20)
	railW    = float32(2)
	railSkip = float32(10) // the rail stops this far either side of a glyph's centre
)

// TaskList draws the steps as a live timeline: a rail runs through the
// glyphs and fills in success green behind the work as each step lands;
// the running step sits on a soft accent card, its glyph a turning arc
// with a breathing halo and its time ticking on the right; a finished
// step's disc pops in and its check draws on; rows arrive one after
// another, and labels brighten and dim as the work moves past them.
func TaskList(steps []TaskStep, o TaskListOpts) {
	c := ui.Current()
	p := design.Of()
	text, second, third := p.Text, p.TextSecondary, p.TextTertiary
	if o.OnDark {
		text, second, third = style.RGB(255, 255, 255), style.RGBA(255, 255, 255, 0.62), style.RGBA(255, 255, 255, 0.4)
	}
	w := o.MaxWidth
	if w == 0 {
		w = 520
	}
	rowH := float32(32)
	if o.Compact {
		rowH = 24
	}
	reduced := Reduced()
	track, fill := design.Fade(third, 0.35), design.Fade(p.Success, 0.75)
	// The visible rows: the summary (if any) is the first node, done.
	var visible []TaskStep
	for i, s := range steps {
		if i >= o.Fold {
			visible = append(visible, s)
		}
	}
	hasSummary := o.Summary != ""
	ui.Column().Key("tasks").Style(style.Width(style.Fill), style.MaxWidth(w), style.Gap(0)).Role(ui.RoleList).Children(func() {
		if hasSummary {
			var row ui.Element
			if o.Compact {
				row = ui.Row().Key("summary")
			} else {
				b := ui.ButtonBase().Key("summary").Label(o.Summary).Style(
					style.Direction(style.Horizontal),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(design.Fade(text, 0.06))),
					style.FocusVisible(style.Background(design.Fade(text, 0.06))),
				).FocusRing(false)
				if o.OnSummary != nil {
					b.OnClick(o.OnSummary)
				}
				row = b
			}
			row.Style(style.Width(style.Fill), style.Height(rowH), style.Gap(10), style.Align(style.Center), style.Radius(10), style.Padding(0, padX))
			next := len(visible) > 0
			row.Draw(func(pt *ui.Painter, r ui.Rect) {
				if next {
					rail(pt, r, rowH, false, true, 0, 1, track, fill)
				}
			})
			Reveal(row)
			row.Children(func() {
				taskGlyph(StepDone, time.Time{}, reduced, o.OnDark)
				size := float32(13)
				if o.Compact {
					size = 12
				}
				ui.Text(o.Summary).Style(style.FontSize(size), style.TextColor(second), style.FontFeatures("tnum"), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				if !o.Compact {
					// A chevron says the row folds and unfolds.
					turn := float32(0)
					if o.Fold == 0 {
						turn = 1
					}
					ch := ui.Box().Key("chev").Style(style.Width(10), style.Height(10), style.NoShrink(true)).AccessHidden(true)
					ch.Draw(func(pt *ui.Painter, r ui.Rect) {
						cx, cy := r.X+r.W/2, r.Y+r.H/2
						pt.Transform(ui.Rotation(turn*180).Around(cx, cy), func() {
							pt.StrokePath((&ui.Path{}).MoveTo(cx-3.5, cy-1.5).LineTo(cx, cy+2).LineTo(cx+3.5, cy-1.5), 1.4, third)
						})
					})
				}
			})
		}
		for i, s := range visible {
			prevDone := hasSummary && i == 0
			if i > 0 {
				prevDone = visible[i-1].State == StepDone || visible[i-1].State == StepSkipped
			}
			hasPrev, hasNext := i > 0 || hasSummary, i < len(visible)-1
			done := s.State == StepDone || s.State == StepSkipped
			active := s.State == StepActive

			cardTo := design.Fade(p.Accent, 0)
			if active && !o.Compact {
				cardTo = design.Fade(p.Accent, 0.09)
				if o.OnDark {
					cardTo = style.RGBA(255, 255, 255, 0.08)
				}
			}
			col := ui.Column().Key(s.Key).Style(style.Width(style.Fill), style.Gap(0), style.Radius(10), style.Background(cardTo)).Role(ui.RoleListItem).Label(s.Label)
			// Rows arrive one after another, dropping in as they open.
			enter := design.SpringSoft
			enter.Delay = time.Duration(i) * 45 * time.Millisecond
			if reduced {
				Reveal(col)
			} else {
				col.Style(
					style.Enter(style.Collapse(true), style.Opacity(0), style.Y(-6)),
					style.Exit(style.Collapse(true), style.Opacity(0)),
					ui.Animate(&ui.Transition{
						Animation:    enter,
						Size:         true,
						Opacity:      true,
						Pose:         true,
						Colors:       true,
						ExitDelay:    -1,
						ExitDuration: design.Scaled(120 * time.Millisecond),
					}),
				)
			}
			b0, b1 := float32(0), float32(0)
			if prevDone {
				b0 = 1
			}
			if done {
				b1 = 1
			}
			col.Draw(func(pt *ui.Painter, r ui.Rect) {
				rail(pt, r, rowH, hasPrev, hasNext, b0, b1, track, fill)
			})
			col.Children(func() {
				ui.Row().Style(style.Height(rowH), style.Gap(10), style.Align(style.Center), style.Padding(0, padX)).Children(func() {
					taskGlyph(s.State, s.DoneAt, reduced, o.OnDark)
					fg, wt := third, design.WeightRegular
					switch s.State {
					case StepActive:
						fg, wt = text, design.WeightSemibold
					case StepDone:
						fg = second
					case StepFailed:
						fg, wt = text, design.WeightSemibold // red is the ✕ alone
					}
					size := float32(13)
					if o.Compact {
						size = 12
					}
					ui.Text(s.Label).Key("label").Style(
						style.FontSize(size), style.FontWeight(style.Weight(wt)),
						style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.MinWidth(0),
					)
					rc := third
					if active {
						rc = second
					}
					if s.Right != "" {
						ui.Text(s.Right).Key("right").Style(style.FontSize(12), style.TextColor(rc), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					} else if active && !s.StartedAt.IsZero() {
						// The running step's own clock.
						startedAt := s.StartedAt
						elapsed := ui.NewSignal(fmt.Sprintf("%.1fs", time.Since(startedAt).Seconds()))
						var cancel func()
						var tick func()
						tick = func() {
							elapsed.Set(fmt.Sprintf("%.1fs", time.Since(startedAt).Seconds()))
							cancel = c.After(100*time.Millisecond, tick)
						}
						cancel = c.After(100*time.Millisecond, tick)
						ui.OnCleanup(func() {
							if cancel != nil {
								cancel()
							}
						})
						ui.Text(elapsed).Key("right").Style(style.FontSize(12), style.TextColor(rc), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					}
				})
				if o.Compact {
					return
				}
				// The opened part: under the label, for the running or failed step.
				open := (active && (s.Progress >= 0 || s.Line != "")) || (s.State == StepFailed && (s.Error != "" || s.Log || s.Body != nil))
				if !open {
					return
				}
				more := ui.Column().Key("more").Style(style.Gap(6), style.Padding(0, padX, 10, padX+slotW+10), style.Overflow(style.Clip))
				Reveal(more)
				more.Children(func() {
					if s.State == StepFailed && s.Body != nil {
						s.Body()
						return
					}
					if active && s.Progress >= 0 {
						taskBar(s.Progress, third, reduced)
					}
					line, lc := s.Line, second
					if s.State == StepFailed {
						line, lc = s.Error, p.Danger
					}
					if line != "" || s.Log {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							if line != "" {
								attrs := []style.Attr{style.FontSize(11), style.TextColor(lc), style.SingleLine(true), style.Grow(1), style.MinWidth(0)}
								if active {
									attrs = append(attrs, style.Font(MonoFont))
								}
								ui.Text(line).Style(attrs...)
							} else {
								ui.Spacer()
							}
							if s.Log && o.ViewLog != "" {
								vb := Button(o.ViewLog, ButtonOpts{Variant: Ghost, Size: 22}).Key("view-log").Style(style.FontWeight(style.Weight(design.WeightRegular)))
								if o.OnViewLog != nil {
									vb.OnClick(o.OnViewLog)
								}
							}
						})
					}
				})
			})
		}
	})
}

// rail draws a row's piece of the timeline's rail in r: the segment from
// the row's top into its glyph (top, 0…1 filled) when there is a step
// before it, and from its glyph to the row's bottom (bot) when there is
// one after it. Each fills downward, from track to fill.
func rail(pt *ui.Painter, r ui.Rect, rowH float32, hasPrev, hasNext bool, top, bot float32, track, fill style.Color) {
	x := r.X + padX + slotW/2
	cy := r.Y + rowH/2
	seg := func(y0, y1, k float32) {
		if y1 <= y0 {
			return
		}
		pt.Line(x, y0, x, y1, railW, track)
		if k > 0.001 {
			pt.Line(x, y0, x, y0+(y1-y0)*min(1, k), railW, fill)
		}
	}
	if hasPrev {
		seg(r.Y, cy-railSkip, top)
	}
	if hasNext {
		seg(cy+railSkip, r.Y+r.H, bot)
	}
}

// taskBar is the running row's 3 pt progress bar: it springs forward,
// never back, with a sheen gliding along what is done.
func taskBar(f float64, track style.Color, reduced bool) {
	bar := ui.Box().Key("bar").Style(style.Width(style.Fill), style.Height(3), style.Radius(1.5), style.Background(design.Fade(track, 0.3)), style.Overflow(style.Clip))
	v := float32(min(1, max(0, f)))
	bar.Children(func() {
		done := ui.Box().Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
			style.Width(style.Percent(v*100)), style.Radius(1.5), style.Background(ldAccent),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: design.Scaled(420 * time.Millisecond)}}, Width: true}),
		)
		if !reduced {
			sheen := ui.Loop(1400*time.Millisecond, ui.Linear)
			ui.Effect(func() {
				sheen.Get()
				done.Repaint()
			})
			done.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				x := r.X - 40 + (r.W+80)*sheen.Peek()
				pt.Clip(r, 1.5, func() {
					pt.FillGradient(ui.Rect{X: x - 30, Y: r.Y, W: 60, H: r.H}, ui.LinearGradient{Angle: 90,
						Stops: []ui.GradientStop{{At: 0, Color: style.RGBA(255, 255, 255, 0)}, {At: 0.5, Color: style.RGBA(255, 255, 255, 0.45)}, {At: 1, Color: style.RGBA(255, 255, 255, 0)}},
					}, 0)
				})
			})
		}
	})
}

// easeOutBack overshoots a little and settles: the pop of a landing disc.
func easeOutBack(t float32) float32 {
	const c1 = 1.9
	t--
	return 1 + (c1+1)*t*t*t + c1*t*t
}

// taskGlyph is a step's status glyph in its 20 pt slot: a hollow ring
// waiting, a turning arc with a breathing halo running, a green disc that
// pops in (a ring bursting off it) as its check draws on, a red ✕, a dash.
func taskGlyph(st StepState, doneAt time.Time, reduced, onDark bool) {
	p := design.Of()
	third := p.TextTertiary
	if onDark {
		third = style.RGBA(255, 255, 255, 0.4)
	}
	box := ui.Box().Key("glyph").Style(style.Width(slotW), style.Height(slotW), style.NoShrink(true)).AccessHidden(true)
	var spin, halo *ui.Animated
	if st == StepActive && !reduced {
		spin = ui.Loop(900*time.Millisecond, ui.Linear)
		halo = ui.Loop(1600*time.Millisecond, ui.Linear)
		ui.Effect(func() {
			spin.Get()
			halo.Get()
			box.Repaint()
		})
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		white := style.RGB(255, 255, 255)
		switch st {
		case StepPending:
			pt.StrokePath((&ui.Path{}).Circle(cx, cy, 5.5), 1.5, design.Fade(third, 0.9))
		case StepSkipped:
			pt.Line(cx-4, cy, cx+4, cy, 1.5, third)
		case StepActive:
			var sv, hv float32
			if spin != nil {
				sv = spin.Peek()
				hv = halo.Peek()
			}
			if !reduced {
				// The halo breathes out from the ring and fades.
				k := hv
				pt.FillPath((&ui.Path{}).Circle(cx, cy, 6+4*k), design.Fade(p.Accent, 0.28*(1-k)))
			}
			pt.StrokePath((&ui.Path{}).Circle(cx, cy, 6.5), 2, design.Fade(p.Accent, 0.22))
			pt.StrokePath(arc(cx, cy, 6.5, sv, sv+0.3), 2, p.Accent)
			pt.FillPath((&ui.Path{}).Circle(cx, cy, 2.2), p.Accent)
		case StepFailed:
			pt.FillPath((&ui.Path{}).Circle(cx, cy, 8), p.Danger)
			pt.StrokePath((&ui.Path{}).MoveTo(cx-2.6, cy-2.6).LineTo(cx+2.6, cy+2.6), 1.7, white)
			pt.StrokePath((&ui.Path{}).MoveTo(cx+2.6, cy-2.6).LineTo(cx-2.6, cy+2.6), 1.7, white)
		case StepDone:
			age := float32(1)
			if !doneAt.IsZero() && !reduced {
				age = min(1, float32(pt.Now().Sub(doneAt))/float32(design.Scaled(popDur)))
				if age < 1 {
					pt.RepaintNext()
				}
			}
			// A ring bursts off the disc as it lands.
			if age < 1 {
				k := age
				pt.StrokePath((&ui.Path{}).Circle(cx, cy, 8+2.5*k), 1.5*(1-k)+0.1, design.Fade(p.Success, 0.6*(1-k)))
			}
			sc := float32(1)
			if age < 1 {
				sc = 0.55 + 0.45*easeOutBack(age)
			}
			pt.FillPath((&ui.Path{}).Circle(cx, cy, 8*sc), p.Success)
			drawn := float32(1)
			if age < 1 {
				// The check draws on once the disc is mostly there.
				d := min(1, max(0, (age*float32(popDur)-float32(popDur-checkDraw)*0.4)/float32(checkDraw)))
				drawn = 1 - (1-d)*(1-d)
			}
			if drawn > 0.01 {
				path := (&ui.Path{}).MoveTo(cx-3.6, cy+0.3).LineTo(cx-1, cy+2.9).LineTo(cx+3.8, cy-2.4)
				pt.StrokePath(path.Trim(0, drawn), 1.7, white)
			}
		}
	})
}
