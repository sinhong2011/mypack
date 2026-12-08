package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

var (
	ldNavHover    = s.LightDark(design.Light.NavHover, design.Dark.NavHover)
	ldNavSelected = s.LightDark(design.Light.NavSelected, design.Dark.NavSelected)
	ldAccent      = s.LightDark(design.Light.Accent, design.Dark.Accent)
	ldTextOnAcc   = s.LightDark(design.Light.TextOnAccent, design.Dark.TextOnAccent)
	ldFill        = s.LightDark(design.Light.Fill, design.Dark.Fill)
)

// NavRow styles a sidebar row: a 4 % fill on hover, nothing at rest. The
// selected row gets NavPill instead.
func NavRow(row ui.Element, active bool) ui.Element {
	attrs := []s.Attr{s.Radius(design.RadiusControl), design.Transition()}
	if !active {
		attrs = append(attrs,
			s.Hover(s.Background(ldNavHover)),
			s.FocusVisible(s.Background(ldNavHover)),
		)
	}
	row.Style(attrs...).FocusRing(false)
	return row
}

// NavPill is the sidebar's selection: a soft pill of primary text at 7 %
// (9 % in dark), radius 8, no border or shadow, that glides on a spring
// between rows sharing the glide key.
func NavPill(glide any) ui.Element {
	pill := ui.Box().Style(
		s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill),
		s.Radius(design.RadiusControl), s.ZIndex(-1), s.Background(ldNavSelected),
	).PassThrough(true)
	return Glide(pill, glide)
}

// NavCount is a sidebar count: a small neutral pill, or accent when it
// counts something to act on (updates).
func NavCount(text string, accent bool) ui.Element {
	fg, bg := ldTextSecondary, ldFill
	if accent {
		fg, bg = ldTextOnAcc, ldAccent
	}
	t := ui.Text(text).Key("badge").Style(
		s.FontSize(design.FontCaption),
		s.FontWeight(s.Weight(design.WeightSemibold)),
		s.FontFeatures("tnum"),
		s.Padding(1, 6),
		s.Radius(8),
		s.TextColor(fg),
		s.Background(bg),
	)
	return Pop(t)
}
