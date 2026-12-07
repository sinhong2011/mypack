package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

// Window controls drawn by the view, for Windows and Linux, where the
// system's caption buttons (46×32, flush with the window's corner) would
// sit across the canvas's rounded edge. Ours live in the toolbar, centred
// on its line with the other pills: quiet glyphs whose hover is the same
// rounded wash as a toolbar icon's, close turning red as Windows' does.

// WindowControls are the window's state and actions.
type WindowControls struct {
	// Order is the buttons, left to right: "minimize", "maximize",
	// "close" (the desktop's order, mygo.Theme.WindowButtons).
	Order     []string
	Maximized bool
	Active    bool // the window is focused; inactive glyphs dim
	Minimize  func()
	Maximize  func() // toggles maximize and restore
	Close     func()
	// Labels for assistive tech and tooltips.
	MinimizeLabel, MaximizeLabel, RestoreLabel, CloseLabel string
}

// Caption glyphs after Windows 11's (10 pt, hairline), on a 10×10 grid.
func captionGlyph(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	glyphMinimize = captionGlyph(`<path d="M0.5 5h9"/>`)
	glyphMaximize = captionGlyph(`<rect x="0.5" y="0.5" width="9" height="9" rx="1.5"/>`)
	glyphRestore  = captionGlyph(`<rect x="0.5" y="2.5" width="7" height="7" rx="1.25"/><path d="M2.5 0.5h5.5a1.5 1.5 0 0 1 1.5 1.5v5.5"/>`)
	glyphClose    = captionGlyph(`<path d="M0.5 0.5l9 9M9.5 0.5l-9 9"/>`)
)

const (
	winButtonW = 40
	winButtonH = tb
)

// WindowButtons draws the window controls as one cluster; it reports
// nothing, as the buttons act through w's functions.
func WindowButtons(w WindowControls) {
	if len(w.Order) == 0 {
		return
	}
	ui.Row().Key("winbtns").Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		for _, name := range w.Order {
			windowButton(name, w)
		}
	})
}

func windowButton(name string, w WindowControls) {
	glyph, label, act := glyphClose, w.CloseLabel, w.Close
	switch name {
	case "minimize":
		glyph, label, act = glyphMinimize, w.MinimizeLabel, w.Minimize
	case "maximize":
		glyph, label, act = glyphMaximize, w.MaximizeLabel, w.Maximize
		if w.Maximized {
			glyph, label = glyphRestore, w.RestoreLabel
		}
	case "close":
	default:
		return
	}
	fg := ldTextSecondary
	if !w.Active {
		fg = ldTextTertiary
	}
	hoverBg := s.LightDark(design.Light.Hover, design.Dark.Hover)
	pressBg := s.LightDark(design.Light.Pressed, design.Dark.Pressed)
	hoverFg := ldText
	if name == "close" {
		hoverBg = s.LightDark(design.Light.Danger, design.Dark.Danger)
		pressBg = s.LightDark(design.Light.DangerHover, design.Dark.DangerHover)
		hoverFg = s.Hex("#ffffff")
	}
	b := ui.ButtonBase().Key("win-"+name).Label(label).Style(
		s.Width(winButtonW), s.Height(winButtonH),
		s.Radius(PillRadius(winButtonH)),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.TextColor(fg),
		s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
		s.FocusVisible(s.Background(hoverBg), s.TextColor(hoverFg)),
		s.Pressed(s.Background(pressBg), s.TextColor(hoverFg)),
		design.Transition(),
	).FocusRing(false)
	if name == "maximize" {
		b.MaximizeButton() // snap layouts on hover, on Windows 11
	}
	b.Children(func() {
		ui.Icon(glyph).Style(s.Width(10), s.Height(10))
		FocusMark(b, 9)
	})
	if act != nil {
		b.OnClick(act)
	}
}
