package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Surfaces. mypack is flat and modern: flat fills, 1 px hairlines, colour
// tints and motion. No grain, no bevels, no inner highlights, no pressed-in
// wells. The only shadows are one soft ambient level for things that float
// (menus, sheets, ⌘K, toasts; Elevate) and a very soft one under app icons.

// Tint fills e flat with the middle of top and bot (surfaces used to carry
// a vertical tint; they are flat now).
func Tint(e ui.Element, top, bot s.Color) ui.Element {
	return e.Style(s.Background(top.Mix(bot, 0.5)))
}

var wellStyle = s.Of(
	s.Background(s.LightDark(Light.Sunken, Dark.Sunken)),
	s.BorderWidth(1),
	s.BorderColor(s.LightDark(Light.Border, Dark.Border)),
)

// Well is a quiet inset surface (logs, code, path chips, tracks): a flat
// subtle fill and a hairline.
func Well(e ui.Element) ui.Element {
	return e.Style(wellStyle)
}

// RaisedControl is kept for callers; controls are flat, so it adds nothing.
func RaisedControl(e ui.Element) ui.Element { return e }

// Float sets the canvas apart from the chrome with a hairline only.
func Float(e ui.Element) ui.Element { return e }
