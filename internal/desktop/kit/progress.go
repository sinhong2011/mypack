package kit

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/loading"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

// arc builds a circular arc path from turn a0 to a1 (0 = 12 o'clock,
// clockwise, 1 = a full turn).
func arc(cx, cy, r, a0, a1 float32) *ui.Path {
	var p ui.Path
	n := int(math.Max(8, math.Ceil(float64((a1-a0)*96))))
	for i := 0; i <= n; i++ {
		t := float64(a0 + (a1-a0)*float32(i)/float32(n))
		x := cx + r*float32(math.Sin(2*math.Pi*t))
		y := cy - r*float32(math.Cos(2*math.Pi*t))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return &p
}

// Spinner is the indeterminate indicator shown beside "busy" text:
// loading.dev's Loading, drawn by MyGO's loading plugin so it honours
// Reduce Motion and stops drawing when off screen. Callers always pair it with a label, so it stays hidden from
// assistive technologies rather than announcing a second, unnamed progress.
func Spinner(size float32, col s.Color) ui.Element {
	return loading.Loading(loading.Options{Size: size, Color: col}).
		Style(s.NoShrink(true)).AccessHidden(true)
}

// BuildingSpinner marks an app that is being built: loading.dev's Blocks,
// whose grid of blocks reads as something being assembled. Like Spinner it
// is decorative beside a label or a row that already says what is happening.
func BuildingSpinner(size float32, col s.Color) ui.Element {
	return loading.Blocks(loading.Options{Size: size, Color: col}).
		Style(s.NoShrink(true)).AccessHidden(true)
}

// ProgressRing draws a thin ring around a box of size: value 0..1, or
// negative for indeterminate. It is drawn over its children, so place the
// thing it surrounds inside it.
func ProgressRing(size, width float32, value float64, col, track s.Color) ui.Element {
	e := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Role(ui.RoleProgress)
	if value < 0 {
		t := ui.Loop(1100*time.Millisecond, ui.Linear)
		ui.Effect(func() {
			t.Get()
			e.Repaint()
		})
		e.DrawOver(func(p *ui.Painter, r ui.Rect) {
			cur := t.Peek()
			cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, r.W/2-width/2
			p.StrokePath((&ui.Path{}).Circle(cx, cy, rad), width, track)
			p.StrokePath(arc(cx, cy, rad, cur, cur+0.28), width, col)
		})
		return e
	}
	v := max(float32(0.004), float32(min(1, value)))
	e.Range(0, 1, value)
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, r.W/2-width/2
		p.StrokePath((&ui.Path{}).Circle(cx, cy, rad), width, track)
		p.StrokePath(arc(cx, cy, rad, 0, v), width, col)
	})
	return e
}

// ProgressBar is a thin capsule bar; value < 0 is indeterminate.
func ProgressBar(value float64) ui.Element {
	track := ui.Box().Style(s.Height(6), s.Width(s.Fill), s.Radius(3), s.Background(ldFill), s.Overflow(s.Clip))
	track.Children(func() {
		if value < 0 {
			t := ui.Loop(1400*time.Millisecond, ui.CubicBezier(0.45, 0, 0.55, 1))
			ui.Box().Style(
				s.Height(6), s.Width(s.Percent(30)), s.Radius(3), s.Background(ldAccent),
				s.Dynamic(func() s.Attr { return s.TranslatePercent(-100+t.Get()*430, 0) }),
			)
			return
		}
		v := float32(max(0, min(1, value)))
		ui.Box().Style(
			s.Height(6), s.Radius(3), s.Background(ldAccent), s.Width(s.Percent(v*100)),
			ui.Animate(&ui.Transition{Animation: design.SpringSoft, Width: true}),
		)
	})
	return track.Role(ui.RoleProgress).Range(0, 1, max(0, value))
}

// Shimmer is a skeleton placeholder with a light sweeping across it.
func Shimmer(w, h, radius float32) ui.Element {
	c := ui.Current()
	attrs := []s.Attr{s.Radius(radius), s.Background(ldFill), s.NoShrink(true)}
	if w > 0 {
		attrs = append(attrs, s.Width(w))
	}
	if h > 0 {
		attrs = append(attrs, s.Height(h))
	}
	e := ui.Box().Style(attrs...).AccessHidden(true)
	if c.Preferences().ReduceMotion {
		return e
	}
	t := ui.Loop(1500*time.Millisecond, ui.EaseInOut)
	ui.Effect(func() {
		t.Get()
		e.Repaint()
	})
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		hi := s.RGBA(255, 255, 255, 0.55)
		if design.Of().Dark {
			hi = s.RGBA(255, 255, 255, 0.09)
		}
		band := r.W * 0.6
		x := r.X - band + (r.W+band)*t.Peek()
		pt.Clip(r, radius, func() {
			pt.FillGradient(ui.Rect{X: x, Y: r.Y, W: band, H: r.H}, ui.LinearGradient{Angle: 90,
				Stops: []ui.GradientStop{{Color: hi.Alpha(0), At: 0}, {Color: hi, At: 0.5}, {Color: hi.Alpha(0), At: 1}}}, 0)
		})
	})
	return e
}
