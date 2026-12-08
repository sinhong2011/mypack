package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

var (
	ldRaised      = s.LightDark(design.Light.Raised, design.Dark.Raised)
	ldFieldStroke = s.LightDark(design.Light.FieldStroke, design.Dark.FieldStroke)
	ldWindow      = s.LightDark(design.Light.Window, design.Dark.Window)
)

// ChoiceStyle is the one look of a selectable choice (thumbnail pickers,
// target chips, cards): a hairline at rest, a quiet fill on hover, and when
// selected an accent-tinted fill (with a check badge where it fits). No
// outline ring.
func ChoiceStyle(e ui.Element, base s.Color, selected bool) ui.Element {
	p := design.Of()
	if selected {
		return e.Style(s.Background(p.ChoiceFill.Over(base)), s.BorderWidth(1), s.BorderColor(p.FieldStroke))
	}
	return e.Style(
		s.Background(base),
		s.BorderWidth(1),
		s.BorderColor(p.FieldStroke),
		s.Hover(s.Background(p.Hover.Over(base))),
		s.FocusVisible(s.Background(p.Hover.Over(base))),
	)
}

// CheckBadge is the small filled accent check that marks the chosen tile;
// it pops in.
func CheckBadge(size float32) ui.Element {
	b := ui.Box().Key("check").Style(
		s.Width(size), s.Height(size), s.Radius(size/2),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(ldAccent), s.BorderWidth(1.5), s.BorderColor(ldWindow),
	).PassThrough(true).AccessHidden(true)
	b.Children(func() { Glyph(icons.Check, size*0.62, ldTextOnAcc) })
	return Pop(b)
}

// ChoiceTile is a selectable preview, as an appearance picker: the picture
// in a tile with ChoiceStyle and a check badge when chosen, its label (and
// detail) under it. The chosen label is primary text at 600; the others
// are secondary.
func ChoiceTile(label, sub string, selected bool, w, h float32, pic func()) ui.Element {
	p := design.Of()
	b := ui.ButtonBase().Label(label).Description(sub).Style(
		s.Direction(s.Vertical), s.Align(s.Center), s.Gap(7), s.Cursor(s.CursorPointer),
		s.Disabled(s.Opacity(0.6)),
		PressStyle(2),
	).Role(ui.RoleRadio).Checked(selected).FocusRing(false)
	b.Children(func() {
		frame := ui.Box().Style(s.Width(w+8), s.Height(h+8), s.Padding(3.5), s.Radius(design.RadiusCard), design.Transition())
		ChoiceStyle(frame, p.Raised, selected)
		frame.Children(func() {
			FocusMark(b, 16) // keyboard focus: an underline, no ring
			ui.Box().Style(s.Width(w), s.Height(h), s.Radius(design.RadiusCard-3.5), s.Overflow(s.Clip)).Children(pic)
			if selected {
				CheckBadge(16).Style(s.Position(s.Absolute), s.Top(-6), s.Right(-6))
			}
		})
		fg, wt := ldTextSecondary, design.WeightRegular
		if selected {
			fg, wt = ldText, design.WeightSemibold
		}
		ui.Text(label).Style(s.FontSize(design.FontSmall), s.FontWeight(s.Weight(wt)), s.TextColor(fg), s.SingleLine(true), s.MaxWidth(w+16))
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(design.FontMicro), s.TextColor(ldTextTertiary), s.SingleLine(true), s.FontFeatures("tnum"), s.Margin(-4, 0, 0, 0))
		}
	})
	return b
}

// ChoiceTileSmall is ChoiceTile for a single row of compact options in an
// inspector: a tile exactly slot wide (its picture keeps aspect at h/w),
// a 12 pt label and, when sub is set, a small tabular detail under it.
func ChoiceTileSmall(label, sub string, selected bool, slot, aspect float32, pic func()) ui.Element {
	p := design.Of()
	w := slot - 6
	h := w * aspect
	b := ui.ButtonBase().Label(label).Description(sub).Style(
		s.Direction(s.Vertical), s.Width(slot), s.NoShrink(true), s.Align(s.Center), s.Gap(0), s.Cursor(s.CursorPointer),
		s.Disabled(s.Opacity(0.6)),
	).Role(ui.RoleRadio).Checked(selected).FocusRing(false)
	b.Children(func() {
		frame := ui.Box().Style(s.Width(slot), s.Height(h+6), s.Padding(3), s.Radius(design.RadiusCard-2), design.Transition())
		ChoiceStyle(frame, p.Raised, selected)
		frame.Children(func() {
			FocusMark(b, 14)
			ui.Box().Style(s.Width(w), s.Height(h), s.Radius(design.RadiusCard-5), s.Overflow(s.Clip)).Children(pic)
			if selected {
				CheckBadge(14).Style(s.Position(s.Absolute), s.Top(-5), s.Right(-5))
			}
		})
		fg, wt := ldTextSecondary, design.WeightRegular
		if selected {
			fg, wt = ldText, design.WeightSemibold
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Weight(wt)), s.TextColor(fg), s.SingleLine(true), s.MaxWidth(slot), s.Margin(5, 0, 0, 0))
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(10.5), s.TextColor(ldTextSecondary), s.FontFeatures("tnum"), s.SingleLine(true), s.MaxWidth(slot), s.Margin(1, 0, 0, 0))
		}
	})
	return b
}
