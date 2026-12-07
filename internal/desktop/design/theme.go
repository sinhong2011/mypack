package design

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	lightTheme = Light.theme()
	darkTheme  = Dark.theme()
	current    = &Light
)

func (p *Palette) theme() *ui.Theme {
	return &ui.Theme{
		Dark:            p.Dark,
		Background:      p.Window,
		Surface:         p.Raised,
		SurfaceHover:    p.Hover.Over(p.Raised),
		SurfacePressed:  p.Pressed.Over(p.Raised),
		Border:          p.BorderStrong,
		Text:            p.Text,
		TextMuted:       p.TextSecondary,
		Accent:          p.Accent,
		AccentHover:     p.AccentHover,
		AccentPressed:   p.AccentPressed,
		AccentText:      p.TextOnAccent,
		InactiveAccent:  p.Selected.Over(p.Window),
		Danger:          p.Danger,
		Warning:         p.Warning,
		Success:         p.Success,
		Selection:       p.Accent.Alpha(0.24),
		Focus:           s.Transparent, // no rings: kit.FocusMark shows keyboard focus
		FocusRingWidth:  2,
		FocusRingOffset: 2,
		Inverse:         p.Text,
		InverseText:     p.Window,
		// A slim, quiet thumb (as macOS overlay scrollers): the text colour
		// at low alpha reads on any surface without a grey slab.
		Scrollbar:      p.Text.Alpha(0.22),
		ScrollbarWidth: 5,
		Radius:         RadiusControl,
		Spacing:        4,
		FontSize:       FontBody,
		TooltipDelay:   550 * time.Millisecond,
	}
}

// Apply installs mypack's light and dark themes so the window follows the
// system appearance automatically. Call it once when the view mounts.
func Apply() {
	c := ui.Current()
	c.SetThemes(lightTheme, darkTheme)
	if c.Theme().Dark {
		current = &Dark
	} else {
		current = &Light
	}
}

// Of returns the semantic palette for the current appearance.
func Of() *Palette {
	c := ui.Current()
	if c.Theme().Dark {
		current = &Dark
		return &Dark
	}
	current = &Light
	return &Light
}

// Fade returns col with its alpha multiplied by k.
func Fade(col s.Color, k float32) s.Color { return col.Alpha(float32(col.A) / 255 * k) }

// ---- Motion tokens ----------------------------------------------------------------

// speed scales every motion token (1 = as designed); the kit gallery's
// slider sets it to watch motion slowly.
var speed float32 = 1

// SetSpeed sets the motion speed factor (0.1–1); 1 is the design.
func SetSpeed(f float32) {
	speed = max(0.05, min(1, f))
	buildSprings()
}

// Speed returns the motion speed factor.
func Speed() float32 { return speed }

// Scaled returns d at the current motion speed.
func Scaled(d time.Duration) time.Duration { return time.Duration(float32(d) / speed) }

func spring(d time.Duration, bounce float64) ui.Animation {
	return ui.Animation{Spring: ui.SpringOptions{Duration: Scaled(d), Bounce: bounce}}
}

// Spring presets.
var (
	// Spring is the standard: quick with a hint of give (hover, press,
	// selection pills, indicators).
	Spring ui.Animation
	// SpringSoft settles without overshoot (sizes, sheets, progress).
	SpringSoft ui.Animation
	// SpringPop overshoots playfully (icons arriving, success).
	SpringPop ui.Animation
	// SpringGlide is a long, calm travel (things flying to a slot).
	SpringGlide ui.Animation
	// SpringPage carries pages and their blocks (≈280 ms, no bounce).
	SpringPage ui.Animation
	// SpringHero flies a shared element (an app icon) between screens.
	SpringHero ui.Animation
)

func buildSprings() {
	Spring = spring(260*time.Millisecond, 0.16)
	SpringSoft = spring(320*time.Millisecond, 0)
	SpringPop = spring(540*time.Millisecond, 0.42)
	SpringGlide = spring(620*time.Millisecond, 0.06)
	SpringPage = spring(280*time.Millisecond, 0)
	SpringHero = spring(460*time.Millisecond, 0.12)
}

func init() { buildSprings() }

// Tween is a curve animation of d (scaled) on ease.
func Tween(d time.Duration, ease ui.Easing) ui.Animation {
	return ui.Animation{Duration: Scaled(d), Ease: ease}
}

// Dur returns d at the current speed, or 0 when the user asked for
// reduced motion.
func Dur(d time.Duration) time.Duration {
	c := ui.Current()
	if c.Preferences().ReduceMotion {
		return 0
	}
	return Scaled(d)
}

// Transition is the standard color/shadow transition attribute for interactive
// surfaces.
func Transition() s.Attr {
	return ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: Dur(MotionFast), Ease: EaseStd},
		Colors:    true,
		Shadow:    true,
	})
}

// ---- Elevation ------------------------------------------------------------------

// Elevation is how far a surface floats.
type Elevation int

const (
	Flat     Elevation = iota
	Lifted             // cards, buttons: a contact shadow
	Floating           // popovers, toasts, the canvas over the chrome
	Modal              // sheets
)

var floatingShadow = s.Shadow(s.BoxShadow{
	X: 0, Y: 12, Blur: 32, Spread: -6,
	Color: s.LightDark(Fade(Light.ShadowDeep, 0.6), Fade(Dark.ShadowDeep, 0.6)),
})

// Elevate gives e layered shadows (a tight contact shadow plus a soft
// ambient one) and, on raised surfaces, the 1 px inner top highlight that
// makes them read as physical.
func Elevate(e ui.Element, level Elevation) ui.Element {
	switch level {
	case Floating, Modal:
		// The one ambient level, for what floats over the window.
		e.Style(floatingShadow)
	}
	return e
}

// BrandFill fills e with the logo's gradient around base (the accent, or a
// hover/pressed shade of it): a subtle top-light → deep sweep, as the icon.
func BrandFill(e ui.Element, base s.Color) ui.Element {
	return e.Style(s.Background(base)) // flat: the logo's gradient stays in the logo
}
