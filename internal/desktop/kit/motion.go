package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

// The motion engine: one place for how things arrive, leave, react and
// travel, so every component and screen moves alike. Springs and
// durations come from design's motion tokens; MyGo's animations already
// jump to their targets under Reduce Motion, and Reduced lets painted
// scenes do the same.

// Reduced reports whether the user asked for reduced motion.
func Reduced() bool { c := ui.Current(); return c.Preferences().ReduceMotion }

// Arrive lets e leave by folding its own space away (a removed row,
// tile or card), so its neighbours close the gap instead of jumping. It
// comes in at once: content showing up needs no announcement.
func Arrive(e ui.Element) ui.Element {
	return e.Style(
		s.Exit(s.Scale(0.96), s.Opacity(0), s.Collapse(true)),
		ui.Animate(&ui.Transition{Animation: design.SpringSoft, Pose: true, Opacity: true, Size: true}),
	)
}

// Roll makes a changing label roll: the new text comes up from below as
// the old one leaves upward (put it in a clipped slot, keyed by its text).
func Roll(e ui.Element) ui.Element {
	return e.Style(
		s.Enter(s.TranslatePercent(0, 100), s.Opacity(0)),
		s.Exit(s.TranslatePercent(0, -100), s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: design.SpringSoft, Pose: true, Opacity: true}),
	)
}

// Pop makes e grow in from slightly smaller, as surfaces that open from
// a point do (menus, popovers, badges).
func Pop(e ui.Element) ui.Element {
	return e.Style(
		s.Enter(s.Scale(0.92), s.Opacity(0)),
		s.Exit(s.Scale(0.96), s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true, Opacity: true}),
	)
}

// Reveal makes e open and close its own height, its content fading, as
// disclosures and inserted rows do.
func Reveal(e ui.Element) ui.Element {
	return e.Style(
		s.Enter(s.Collapse(true), s.Opacity(0)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: design.SpringSoft, Size: true, Opacity: true}),
	)
}

// Follow moves and resizes e in step with a Reveal opening or closing
// beside or inside it: give it to the siblings after a disclosure and to
// the containers around it, or they jump to their new place while the
// disclosure is still on its way.
func Follow(e ui.Element) ui.Element {
	return e.Style(ui.Animate(&ui.Transition{
		Animation: design.SpringSoft,
		Position:  true,
		Size:      true,
	}))
}

// PageSwap is the change between pages (key the element by the page): the
// new page fades in quickly and the old one is gone at once, so nothing
// slides and two pages never overlap.
func PageSwap(e ui.Element) ui.Element {
	fade := design.Tween(design.MotionFast, design.EaseStd)
	return e.Style(
		s.Enter(s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: fade, Opacity: true}),
	)
}

// TabSwap is the change between tabs of a page (key the element by the
// tab): the new tab's content fades in from the side of the tab chosen,
// dir -1 from the left and 1 from the right, with a touch of blur, and the
// old content is gone at once, so the two never overlap.
func TabSwap(e ui.Element, dir int) ui.Element {
	return e.Style(
		s.Enter(s.X(18*float32(dir)), s.Blur(2), s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: design.SpringSoft, Pose: true, Opacity: true}),
	)
}

// modalCount tracks mounted modal surfaces (sheets, palette, popovers).
var modalCount = ui.NewSignal(0)

// MarkModal notes that a modal surface is open while the current component
// is mounted; the canvas behind it blurs in (ModalOpen).
func MarkModal() {
	modalCount.Set(modalCount.Peek() + 1)
	ui.OnCleanup(func() {
		modalCount.Update(func(n int) int { return max(0, n-1) })
	})
}

var typingCount = ui.NewSignal(0)

// TrackTyping marks a text input so Typing reports true while it has focus:
// Return then belongs to the field, and window-wide Return shortcuts (Open,
// Retry) leave it alone.
func TrackTyping(in ui.Element) {
	focused := false
	in.OnFocus(func(f bool) {
		if f == focused {
			return
		}
		focused = f
		if f {
			typingCount.Update(func(n int) int { return n + 1 })
		} else {
			typingCount.Update(func(n int) int { return max(0, n-1) })
		}
	})
	ui.OnCleanup(func() {
		if focused {
			focused = false
			typingCount.Update(func(n int) int { return max(0, n-1) })
		}
	})
}

// Typing reports whether a text field currently has keyboard focus.
func Typing() bool { return typingCount.Peek() > 0 }

// ModalOpen reports whether any modal surface is currently open (tracks in bindings).
func ModalOpen() bool { return modalCount.Get() > 0 }

// PressStyle returns the shared hover/press motion attributes: a lift of lift
// DIPs while hovered and a slight sink while pressed.
func PressStyle(lift float32) s.Attr {
	if lift != 0 {
		return s.Of(
			s.Hover(s.Y(-lift)),
			s.Pressed(s.Scale(0.98)),
			ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true}),
		)
	}
	return s.Of(
		s.Pressed(s.Scale(0.98)),
		ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true}),
	)
}

// Press gives an element the shared hover/press feedback: a lift of lift
// DIPs while hovered and a slight sink while pressed.
func Press(e ui.Element, lift float32) ui.Element {
	return e.Style(PressStyle(lift))
}

// Lift raises a card while hovered and sinks it while pressed.
func Lift(e ui.Element) ui.Element { return Press(e, 2) }

// Glide is a shared-element match: an indicator built inside whichever
// item is current, with the same Glide, slides from the old item to the
// new one instead of jumping.
func Glide(e ui.Element, group any) ui.Element {
	return e.Style(ui.Animate(&ui.Transition{
		Animation: design.Spring,
		Match:     group,
		Colors:    true,
		Position:  true,
		Size:      true,
	}))
}

// ---- Pure motion math (scenes, tests) ----------------------------------------

// Clamp01 limits t to 0..1.
func Clamp01(t float64) float64 { return math.Max(0, math.Min(1, t)) }

// Seg returns how far t is through the segment a..b, as 0..1.
func Seg(t, a, b float64) float64 {
	if b <= a {
		if t >= b {
			return 1
		}
		return 0
	}
	return Clamp01((t - a) / (b - a))
}

// Lerp mixes a and b by t.
func Lerp(a, b, t float64) float64 { return a + (b-a)*t }

// EaseOutCubic decelerates.
func EaseOutCubic(t float64) float64 { t = Clamp01(t); return 1 - math.Pow(1-t, 3) }

// EaseInOutCubic accelerates then decelerates.
func EaseInOutCubic(t float64) float64 {
	t = Clamp01(t)
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

// EaseOutBack overshoots a little before settling (bounce 0..1).
func EaseOutBack(t, bounce float64) float64 {
	t = Clamp01(t)
	c1 := 1.70158 * bounce
	c3 := c1 + 1
	return 1 + c3*math.Pow(t-1, 3) + c1*math.Pow(t-1, 2)
}

// SpringAt is the position of an underdamped spring released from 0
// toward 1 after t seconds, settling in about dur seconds with the given
// bounce (0 = critically damped), as SwiftUI's perceptual springs.
func SpringAt(t, dur, bounce float64) float64 {
	if t <= 0 {
		return 0
	}
	if dur <= 0 {
		return 1
	}
	omega := 2 * math.Pi / dur
	if bounce <= 0 {
		// Critically damped.
		return 1 - (1+omega*t)*math.Exp(-omega*t)
	}
	zeta := 1 - bounce
	wd := omega * math.Sqrt(1-zeta*zeta)
	e := math.Exp(-zeta * omega * t)
	return 1 - e*(math.Cos(wd*t)+zeta*omega/wd*math.Sin(wd*t))
}

// Shake is a decaying horizontal shake for invalid input, t in seconds
// since it started, in DIPs.
func Shake(t float64) float64 {
	if t < 0 || t > 0.45 {
		return 0
	}
	return 7 * math.Sin(t*2*math.Pi*7) * (1 - t/0.45)
}
