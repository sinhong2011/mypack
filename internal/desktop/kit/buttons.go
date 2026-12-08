package kit

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

// Variant is a button style.
type Variant int

const (
	Secondary_     Variant = iota // raised neutral face with a hairline
	Primary                       // solid brand blue
	Ghost                         // borderless: fill on hover only
	Danger                        // solid destructive
	Plain                         // text link in the accent color
	Glass                         // toolbar: quiet raised chip
	GlassProminent                // toolbar: accent chip
)

// ButtonOpts configures Button.
type ButtonOpts struct {
	Variant  Variant
	Size     float32 // height; 0 = design.Control (30)
	Icon     *ui.SVG
	Trailing *ui.SVG
	Disabled bool
	Loading  bool
	Grow     bool
	Tooltip  string
	Hotkey   string // tooltip hotkey hint, e.g. "mod+b"
	Danger   bool   // red text on a neutral face (destructive secondary)
}

// PillRadius is the one radius rule for buttons: every button is a pill
// (half its height) and every icon-only button a circle.
func PillRadius(h float32) float32 { return h / 2 }

// btnGeom is a button's box: its height, its radius, its width when it is
// icon-only (a circle), else its side padding.
type btnGeom struct{ h, radius, w, padX float32 }

// buttonGeometry gives every variant and size its box by the pill rule.
func buttonGeometry(v Variant, h float32, iconOnly bool) btnGeom {
	g := btnGeom{h: h, radius: PillRadius(h), padX: max(12, h*0.5)}
	switch {
	case iconOnly:
		g.w, g.padX = h, 0
	case v == Plain:
		g.padX = max(8, h*0.3) // a link with a hover fill: still a pill
	}
	return g
}

// FocusMark shows keyboard focus on a control without a ring: the caller
// gives it the hover fill, and this adds a short 1.5 pt accent underline
// centred at its foot. Call it inside the control's children, passing the
// control element; width is the underline's (0: 18 pt).
func FocusMark(owner ui.Element, width float32) {
	if width <= 0 || width > 18 {
		width = 18
	}
	ui.Show(owner.FocusVisible, func() {
		ui.Row().Key("focus").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(2.5), style.Justify(style.Center)).PassThrough(true).AccessHidden(true).Children(func() {
			ui.Box().Style(style.Width(width), style.Height(1.5), style.Radius(0.75), style.Background(ldAccent))
		})
	})
}

var (
	ldHover        = style.LightDark(design.Light.Hover, design.Dark.Hover)
	ldPressed      = style.LightDark(design.Light.Pressed, design.Dark.Pressed)
	ldDanger       = style.LightDark(design.Light.Danger, design.Dark.Danger)
	ldSuccess      = style.LightDark(design.Light.Success, design.Dark.Success)
	ldAccentText   = style.LightDark(design.Light.AccentText, design.Dark.AccentText)
	ldButtonFill   = style.LightDark(design.Light.ButtonFill, design.Dark.ButtonFill)
	ldButtonHover  = style.LightDark(design.Light.ButtonHover, design.Dark.ButtonHover)
	ldButtonStroke = style.LightDark(design.Light.ButtonStroke, design.Dark.ButtonStroke)
	ldBorder       = style.LightDark(design.Light.Border, design.Dark.Border)

	ldAccentHover   = style.LightDark(design.Light.Accent.MixOklab(style.RGB(255, 255, 255), 0.08), design.Dark.Accent.MixOklab(style.RGB(255, 255, 255), 0.08))
	ldAccentPressed = style.LightDark(design.Light.Accent.MixOklab(style.RGB(0, 0, 0), 0.08), design.Dark.Accent.MixOklab(style.RGB(0, 0, 0), 0.08))
	ldDangerHover   = style.LightDark(design.Light.Danger.MixOklab(style.RGB(255, 255, 255), 0.08), design.Dark.Danger.MixOklab(style.RGB(255, 255, 255), 0.08))
	ldDangerPressed = style.LightDark(design.Light.Danger.MixOklab(style.RGB(0, 0, 0), 0.08), design.Dark.Danger.MixOklab(style.RGB(0, 0, 0), 0.08))
	ldButtonPressed = style.LightDark(design.Light.ButtonHover.MixOklab(style.RGB(0, 0, 0), 0.06), design.Dark.ButtonHover.MixOklab(style.RGB(0, 0, 0), 0.06))
)

// Button is mypack's button. Hover brightens, press sinks on a spring,
// and Loading morphs the label into a spinner in the same slot (the button
// keeps its width).
func Button(label string, o ButtonOpts) ui.Element {
	h := o.Size
	if h == 0 {
		h = design.Control
	}
	fs := design.FontBody
	switch {
	case h <= design.ControlSM:
		fs = design.FontSmall
	case h >= design.ControlXL:
		fs = design.FontTitle3
	case h >= design.ControlLG:
		fs = design.FontBodyLG
	}
	g := buttonGeometry(o.Variant, h, label == "")
	attrs := []style.Attr{
		style.Direction(style.Horizontal),
		style.Height(g.h),
		style.Gap(6),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(g.radius),
		style.FontSize(fs),
		style.FontWeight(style.Weight(design.WeightMedium)),
		style.Cursor(style.CursorPointer),
		style.NoShrink(true),
		style.Padding(0, g.padX),
		design.Transition(),
		PressStyle(0),
	}
	if g.w > 0 {
		attrs = append(attrs, style.Width(g.w))
	}
	if o.Grow {
		attrs = append(attrs, style.Grow(1))
	}
	disabled := o.Disabled || o.Loading
	var fg style.Color
	switch o.Variant {
	case Primary, Danger, GlassProminent:
		bg, bgHov, bgPr := ldAccent, ldAccentHover, ldAccentPressed
		if o.Variant == Danger {
			bg, bgHov, bgPr = ldDanger, ldDangerHover, ldDangerPressed
		}
		fg = ldTextOnAcc
		attrs = append(attrs,
			style.Background(bg),
			style.TextColor(fg),
			style.FontWeight(style.Weight(design.WeightSemibold)),
			style.Hover(style.Background(bgHov)),
			style.FocusVisible(style.Background(bgHov)),
			style.Pressed(style.Background(bgPr)),
		)
	case Ghost:
		fg = ldTextSecondary
		attrs = append(attrs,
			style.TextColor(fg),
			style.Hover(style.Background(ldHover), style.TextColor(ldText)),
			style.FocusVisible(style.Background(ldHover), style.TextColor(ldText)),
			style.Pressed(style.Background(ldPressed), style.TextColor(ldText)),
		)
	case Plain:
		fg = ldAccentText
		attrs = append(attrs,
			style.TextColor(fg),
			style.Hover(style.Background(ldHover)),
			style.FocusVisible(style.Background(ldHover)),
		)
	default:
		fg = ldText
		if o.Danger {
			fg = ldDanger
		}
		attrs = append(attrs,
			style.Background(ldButtonFill),
			style.BorderWidth(1),
			style.BorderColor(ldButtonStroke),
			style.TextColor(fg),
			style.Hover(style.Background(ldButtonHover)),
			style.FocusVisible(style.Background(ldButtonHover)),
			style.Pressed(style.Background(ldButtonPressed)),
		)
	}
	if o.Disabled && !o.Loading {
		attrs = append(attrs, style.Opacity(0.45))
	}
	b := ui.ButtonBase().Label(label).Style(attrs...).FocusRing(false).Disabled(disabled)
	isz := fs + 1
	b.Children(func() {
		FocusMark(b, g.h/2)
		showOp := float32(1)
		if o.Loading {
			showOp = 0
		}
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Opacity(showOp)).Children(func() {
			if o.Icon != nil {
				ui.Icon(o.Icon).Style(style.FontSize(isz), style.NoShrink(true)).AccessHidden(true)
			}
			if label != "" {
				ui.Text(label).Style(style.SingleLine(true))
			}
			if o.Trailing != nil {
				ui.Icon(o.Trailing).Style(style.FontSize(isz-1), style.Opacity(0.85), style.NoShrink(true)).AccessHidden(true)
			}
		})
		if o.Loading {
			ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() { Spinner(isz, fg) })
		}
	})
	tip := o.Tooltip
	if tip == "" && o.Hotkey != "" {
		tip = label
	}
	if tip != "" {
		if hk := HotkeyText(o.Hotkey); hk != "" {
			tip += "  " + hk
		}
		b.Tooltip(tip)
	}
	return b
}

// IconButton is a borderless square icon button with a tooltip.
func IconButton(ic *ui.SVG, title string) ui.Element {
	b := ui.ButtonBase().Label(title).Style(
		style.Width(28), style.Height(28),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(PillRadius(28)),
		style.Cursor(style.CursorPointer), style.NoShrink(true),
		style.TextColor(ldTextSecondary),
		style.Hover(style.Background(ldHover), style.TextColor(ldText)),
		style.FocusVisible(style.Background(ldHover), style.TextColor(ldText)),
		style.Pressed(style.Background(ldPressed), style.TextColor(ldText)),
		design.Transition(),
		PressStyle(0),
	).FocusRing(false)
	b.Children(func() {
		ui.Icon(ic).Style(style.FontSize(16), style.NoShrink(true)).AccessHidden(true)
		FocusMark(b, 9)
	})
	b.Tooltip(title)
	return b
}

// GlassIcon is a round toolbar button holding one icon: a raised chip, or
// the accent chip when prominent.
func GlassIcon(ic *ui.SVG, title, hotkey string, prominent bool) ui.Element {
	const sz = design.ToolbarControl
	attrs := []style.Attr{
		style.Width(sz), style.Height(sz),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(PillRadius(sz)),
		style.Cursor(style.CursorPointer), style.NoShrink(true),
		design.Transition(),
		PressStyle(0),
	}
	if prominent {
		attrs = append(attrs,
			style.Background(ldAccent),
			style.TextColor(ldTextOnAcc),
			style.Hover(style.Background(ldAccentHover)),
			style.FocusVisible(style.Background(ldAccentHover)),
			style.Pressed(style.Background(ldAccentPressed)),
		)
	} else {
		attrs = append(attrs,
			style.TextColor(ldTextSecondary),
			style.Hover(style.Background(ldHover), style.TextColor(ldText)),
			style.FocusVisible(style.Background(ldHover), style.TextColor(ldText)),
			style.Pressed(style.Background(ldPressed), style.TextColor(ldText)),
		)
	}
	b := ui.ButtonBase().Label(title).Style(attrs...).FocusRing(false)
	hovered := ui.NewSignal(false)
	if prominent {
		b.OnHover(func(in bool) { hovered.Set(in) })
	}
	b.Children(func() {
		FocusMark(b, sz/2-5)
		g := ui.Icon(ic).Style(style.FontSize(17), style.NoShrink(true)).AccessHidden(true)
		if prominent {
			// The plus turns a quarter on hover: the same strokes, a hint
			// of "make".
			turn := ui.Spring(func() float32 {
				if hovered.Get() || b.FocusVisible() {
					return 90
				}
				return 0
			})
			g.Style(style.Dynamic(func() style.Attr { return style.Rotate(turn.Get()) }))
		}
	})
	tip := title
	if hk := HotkeyText(hotkey); hk != "" {
		tip += "  " + hk
	}
	b.Tooltip(tip)
	return b
}

// CopyButton copies content to the clipboard; its icon becomes a check for a moment.
func CopyButton(content, title string) ui.Element {
	c := ui.Current()
	done := ui.NewSignal(false)
	var cancelTimer func()
	b := ui.ButtonBase().Label(title).Style(
		style.Width(28), style.Height(28),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(PillRadius(28)),
		style.Cursor(style.CursorPointer), style.NoShrink(true),
		style.Hover(style.Background(ldHover)),
		style.FocusVisible(style.Background(ldHover)),
	).FocusRing(false)
	b.Children(func() {
		FocusMark(b, 9)
		ui.Show(done.Get, func() {
			Pop(Glyph(icons.Check, 15, ldSuccess)).Key("copied")
		}, func() {
			Glyph(icons.Copy, 15, ldTextSecondary).Key("copy")
		})
	})
	b.Tooltip(title)
	b.OnClick(func() {
		c.WriteClipboard(content)
		done.Set(true)
		if cancelTimer != nil {
			cancelTimer()
		}
		cancelTimer = c.After(1400*time.Millisecond, func() { done.Set(false) })
	})
	ui.OnCleanup(func() {
		if cancelTimer != nil {
			cancelTimer()
		}
	})
	return b
}

// Kbd shows a keyboard shortcut as key chips.
func Kbd(keys string) ui.Element {
	return ui.Text(HotkeyText(keys)).Style(
		style.FontSize(design.FontCaption),
		style.FontWeight(style.Weight(design.WeightMedium)),
		style.TextColor(ldTextSecondary),
		style.Padding(1, 6),
		style.Radius(5),
		style.Background(ldFill),
		style.BorderWidth(0.5),
		style.BorderColor(ldBorder),
	).AccessHidden(true)
}
