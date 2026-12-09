package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

// ---- Field chrome --------------------------------------------------------------

var (
	ldFieldRest  = s.LightDark(design.Light.FieldRest, design.Dark.FieldRest)
	ldFieldFocus = s.LightDark(design.Light.FieldFocus, design.Dark.FieldFocus)
	ldFieldFill  = s.LightDark(design.Light.FieldFill, design.Dark.FieldFill)
	ldDanger75   = s.LightDark(design.Fade(design.Light.Danger, 0.75), design.Fade(design.Dark.Danger, 0.75))
	ldSwitchOff  = s.LightDark(design.Light.Fill.Over(design.Light.Raised), design.Dark.BorderStrong)
	ldSegPill    = s.LightDark(design.Light.Raised, design.Ink[7])
	ldShadow     = s.LightDark(design.Light.Shadow, design.Dark.Shadow)
	ldDragFill   = s.LightDark(design.Light.AccentSoft.Over(design.Light.FieldFocus), design.Dark.AccentSoft.Over(design.Dark.FieldFocus))
)

// FieldStyleAttr returns the style attributes for a text field's border and background.
func FieldStyleAttr(focused, invalid bool) s.Attr {
	switch {
	case invalid:
		return s.Of(s.Background(ldFieldFocus), s.BorderWidth(1), s.BorderColor(ldDanger75))
	case focused:
		return s.Of(s.Background(ldFieldFocus), s.BorderWidth(1), s.BorderColor(ldBorderStrong))
	}
	return s.Of(s.Background(ldFieldRest), s.BorderWidth(1), s.BorderColor(ldFieldStroke))
}

// FieldStyle is the one look of a text field: a sunken fill with a 1 px
// hairline at rest; focused, the fill brightens a step and the hairline
// darkens a little. Nothing outside the field: no ring, no glow.
func FieldStyle(box ui.Element, focused, invalid bool) ui.Element {
	return box.Style(FieldStyleAttr(focused, invalid))
}

// fieldChrome styles a field box reactively for focus and invalid states.
func fieldChrome(box ui.Element, focused func() bool, invalid bool, radius float32) {
	box.Style(
		s.Radius(radius),
		s.Dynamic(func() s.Attr { return FieldStyleAttr(focused(), invalid) }),
		design.Transition(),
	)
}

// ---- Hero URL field ----------------------------------------------------------------

// URLFieldOpts configures URLField.
type URLFieldOpts struct {
	Placeholder string
	Label       string
	Loading     bool
	Invalid     bool
	Action      string // trailing prominent button label; "" = none
	ActionOff   bool
	Paste       string // trailing Paste button label (shown while empty); "" = none
	Open        string // trailing "Open…" button label (shown while empty); "" = none
	AutoFocus   bool
	Ref         *ui.Element
	Height      float32 // 0 = 52
	// Compact is the small field of the menu bar flyout: body-size text,
	// and Paste and the action as round icon buttons named by tooltips.
	Compact bool
	// OnPaste sees a paste before it is inserted (main thread); return true
	// to take it.
	OnPaste func(text string) bool

	OnChange   func(string)
	OnSubmit   func()
	OnAction   func()
	OnPasteBtn func()
	OnOpen     func()
	OnDrop     func(files []string)
	OnDragOver func(over bool)
}

// URLField is the big "paste a website" field: a raised slab with a globe,
// the address in 17 pt, and a Paste or Continue button inside it. It
// accepts typing, paste (auto-detected by the caller) and dropped HTML
// files.
func URLField(value *string, o URLFieldOpts) ui.Element {
	sig := ui.NewSignal(*value)
	focused := ui.NewSignal(false)
	dragOver := ui.NewSignal(false)

	h := o.Height
	if h == 0 {
		h = 52
	}
	padL, gap, glyph, font := float32(18), float32(12), float32(18), design.FontHeroField
	if o.Compact {
		padL, gap, glyph, font = 12, 8, 15, design.FontBody+1
	}
	bh := design.Control
	if h >= 48 {
		bh = design.Control + 2
	} else if o.Compact {
		bh = h - 10
	}
	box := ui.Row().Style(
		s.Height(h), s.Padding(0, (h-bh)/2, 0, padL), s.Gap(gap), s.Align(s.Center), s.Cursor(s.CursorText),
		s.Radius(design.RadiusField),
		s.Dynamic(func() s.Attr {
			if dragOver.Get() {
				return s.Of(s.Background(ldDragFill), s.BorderWidth(1), s.BorderColor(ldBorderStrong))
			}
			return FieldStyleAttr(focused.Get(), false)
		}),
		design.Transition(),
	)
	design.Elevate(box, design.Lifted)
	box.OnFileDragOver(func(over bool) {
		dragOver.Set(over)
		if o.OnDragOver != nil {
			o.OnDragOver(over)
		}
	})
	if o.OnDrop != nil {
		box.OnFileDrop(o.OnDrop)
	}

	var in ui.Element
	box.Children(func() {
		ic, col := icons.Globe, ldTextTertiary
		if o.Invalid {
			ic, col = icons.Warning, ldWarning
		}
		Glyph(ic, glyph, col)
		inp := ui.TextInputBase(sig).Placeholder(o.Placeholder)
		if o.OnPaste != nil {
			inp.OnPaste(o.OnPaste)
		}
		if o.OnSubmit != nil {
			inp.OnSubmit(o.OnSubmit)
		}
		in = inp.Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(font),
			s.PlaceholderColor(ldTextTertiary), s.TextColor(ldText),
		).FocusRing(false).Label(o.Label).
			OnFocus(func(f bool) { focused.Set(f) }).
			OnChange(func() {
				*value = sig.Peek()
				if o.OnChange != nil {
					o.OnChange(*value)
				}
			})
		if o.AutoFocus {
			in.AutoFocus()
		}
		if o.Ref != nil {
			in.Ref(o.Ref)
		}
		TrackTyping(in)
		if o.Loading {
			Spinner(16, ldTextTertiary).Style(s.Margin(0, 8, 0, 0))
		}
		ui.Dynamic(func() {
			empty := sig.Get() == ""
			switch {
			case o.Compact && o.Paste != "" && empty:
				b := Button("", ButtonOpts{Size: bh, Variant: Ghost, Icon: icons.Paste, Tooltip: o.Paste, Hotkey: "mod+v"}).Key("paste").Label(o.Paste)
				if o.OnPasteBtn != nil {
					b.OnClick(o.OnPasteBtn)
				}
			case o.Compact && o.Action != "":
				b := Button("", ButtonOpts{Variant: Primary, Size: bh, Disabled: o.ActionOff, Icon: icons.ArrowRight, Tooltip: o.Action}).Key("action").Label(o.Action)
				if o.OnAction != nil {
					b.OnClick(o.OnAction)
				}
			case o.Paste != "" && empty:
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					pb := Button(o.Paste, ButtonOpts{Size: bh, Icon: icons.Paste}).Key("paste")
					if o.OnPasteBtn != nil {
						pb.OnClick(o.OnPasteBtn)
					}
					if o.Open != "" {
						ob := Button("", ButtonOpts{Size: bh, Icon: icons.Folder, Tooltip: o.Open, Hotkey: "mod+o"}).Key("open").Label(o.Open)
						if o.OnOpen != nil {
							ob.OnClick(o.OnOpen)
						}
					}
				})
			case o.Action != "":
				ab := Button(o.Action, ButtonOpts{Variant: Primary, Size: bh, Disabled: o.ActionOff, Trailing: icons.ArrowRight}).Key("action")
				if o.OnAction != nil {
					ab.OnClick(o.OnAction)
				}
			default:
				ui.Box().Style(s.Width(6))
			}
		})
	})
	box.OnClick(func() {
		if in.Valid() {
			in.Focus()
		}
	})
	return box
}

// ---- Grouped rows ---------------------------------------------------------------

// Group is a titled box of rows.
func Group(title string, body func()) { GroupWith(title, "", body) }

// GroupWith is Group with a footer note under the box.
func GroupWith(title, footer string, body func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		if title != "" {
			Eyebrow(title).Style(s.Padding(0, 2))
		}
		GroupBox().Children(body)
		if footer != "" {
			ui.Text(footer).Style(s.FontSize(design.FontCaption), s.TextColor(ldTextSecondary), s.Padding(0, 2), s.LineHeight(1.35))
		}
	})
}

// GroupBox is the box of a group: a raised sheet with hairline rows.
func GroupBox() ui.Element {
	b := ui.Column().Style(
		s.Background(ldRaised), s.BorderWidth(0.5), s.BorderColor(ldGroupBorder),
		s.Radius(design.RadiusCard), s.Overflow(s.Clip),
	).Dividers(s.Rule{Width: 0.5, Color: ldDivider})
	return design.Elevate(b, design.Lifted)
}

// SettingRow is one row in a Group: label (and description) left, control
// right.
func SettingRow(label, desc string, control func()) {
	SettingIconRow(nil, s.Color{}, label, desc, control)
}

// SettingIconRow is a SettingRow led by an icon.
func SettingIconRow(ic *ui.SVG, tint s.Color, label, desc string, control func()) {
	ui.Row().Style(s.MinHeight(design.Row+4), s.Padding(10, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		if ic != nil {
			rowGlyph(ic)
		}
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightMedium)), s.TextColor(ldText))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSecondary), s.LineHeight(1.35))
			}
		})
		if control != nil {
			ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(control)
		}
	})
}

// SettingIconRowStacked is SettingIconRow with its control under the text,
// for narrow inspectors where a wide control would squeeze the label.
func SettingIconRowStacked(ic *ui.SVG, tint s.Color, label, desc string, control func()) {
	ui.Row().Style(s.MinHeight(design.Row+4), s.Padding(10, 14), s.Gap(12), s.Align(s.Start)).Children(func() {
		if ic != nil {
			rowGlyph(ic)
		}
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightMedium)), s.TextColor(ldText))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSecondary), s.LineHeight(1.35))
			}
			if control != nil {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Margin(8, 0, 0, 0)).Children(control)
			}
		})
	})
}

// rowGlyph is a settings row's icon: the glyph alone, in secondary ink,
// in a 20 pt slot. No tinted square behind it.
func rowGlyph(ic *ui.SVG) {
	ui.Row().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Margin(1, 0, 0, 0)).Children(func() {
		Glyph(ic, 16, ldTextSecondary)
	})
}

// SymbolTile is a quiet tile holding an icon in a tint: tinted ink on a
// soft wash of the same hue, never a loud gradient.
func SymbolTile(ic *ui.SVG, tint s.Color, size float32) ui.Element {
	if tint.A == 0 {
		tint = ldTextSecondary
	}
	wash := tint.Alpha(0.14)
	return ui.Row().Style(
		s.Width(size), s.Height(size), s.Radius(size*0.28),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(wash),
	).Children(func() { Glyph(ic, size*0.56, tint) }).AccessHidden(true)
}

// SettingBlock is a full-width row (label above a wide control).
func SettingBlock(label, desc string, control func()) {
	ui.Column().Style(s.Padding(12, 14), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightMedium)), s.TextColor(ldText))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSecondary), s.LineHeight(1.35))
			}
		})
		control()
	})
}

// ---- Controls ------------------------------------------------------------------

// Option is one PopUp choice.
type Option struct {
	Value, Label string
}

// PopUp is a pop-up button choosing one option's Value into *selected.
// OnChange handlers the caller chains run after *selected is updated, so
// they always see the new Value (Watch alone can race the caller's
// OnChange depending on flush order).
func PopUp(selected *string, options []Option, label string) ui.Element {
	labels := make([]string, len(options))
	cur := ""
	for i, o := range options {
		labels[i] = o.Label
		if o.Value == *selected {
			cur = o.Label
		}
	}
	if cur == "" && len(options) > 0 {
		cur = options[0].Label
	}
	apply := func(v string) {
		for _, o := range options {
			if o.Label == v {
				*selected = o.Value
				return
			}
		}
	}
	apply(cur) // keep *selected aligned when we fell back to options[0]
	sig := ui.NewSignal(cur)
	e := ui.Select(sig, labels).Label(label).Style(
		s.Height(design.Control), s.Radius(design.RadiusControl),
		s.Background(ldButtonFill), s.BorderWidth(0.5), s.BorderColor(ldBorderStrong),
	)
	// First OnChange: write Value before any caller OnChange (they chain after).
	e.OnChange(func() { apply(sig.Peek()) })
	design.Elevate(e, design.Lifted)
	return e
}

// Switch is mypack's switch: the thumb travels on a spring and stretches
// while pressed, the track fills with the accent.
// OnChange handlers the caller chains run after *on is updated, so they
// always see the new value (Watch alone can race the caller's OnChange
// depending on flush order — same fix as PopUp).
func Switch(on *bool, label string) ui.Element {
	sig := ui.NewSignal(*on)
	pressed := ui.NewSignal(false)
	const w, h, pad = 36, 21, 2
	track := ui.SwitchBase(sig).Style(
		s.Width(w), s.Height(h), s.Padding(pad), s.Radius(h/2), s.Cursor(s.CursorPointer),
		s.Disabled(s.Opacity(0.6)),
		s.Dynamic(func() s.Attr {
			if sig.Get() {
				return s.Background(ldAccent)
			}
			return s.Background(ldSwitchOff)
		}),
		ui.Animate(&ui.Transition{Animation: design.Tween(design.MotionBase, design.EaseStd), Colors: true}),
	).Label(label).FocusRing(false)
	// First OnChange: write *on before any caller OnChange (they chain after).
	track.OnChange(func() { *on = sig.Peek() })
	ui.Watch(sig.Get, func(v, _ bool) {
		*on = v
	})
	track.OnPress(func(p bool) {
		pressed.Set(p)
	})
	track.Children(func() {
		knob := float32(h - 2*pad)
		kw := ui.Spring(func() float32 {
			if pressed.Get() {
				return knob + 5
			}
			return knob
		})
		kx := ui.Spring(func() float32 {
			if sig.Get() {
				return w - 2*pad - kw.Get()
			}
			return 0
		})
		ui.Box().Style(
			s.Height(knob), s.Radius(knob/2),
			s.Background(s.RGB(255, 255, 255)), s.BorderWidth(0.5), s.BorderColor(s.RGBA(0, 0, 0, 0.1)),
			s.Dynamic(func() s.Attr {
				return s.Of(s.Width(kw.Get()), s.X(kx.Get()))
			}),
		)
		FocusMark(track, 8)
	})
	return track
}

// Checkbox is mypack's checkbox: the box fills with the accent and the
// check draws itself on.
func Checkbox(checked *bool, label string) ui.Element {
	return CheckboxLead(checked, label, nil)
}

// CheckboxLead is a Checkbox with something (an app icon) drawn between
// the box and the label; the whole row toggles.
func CheckboxLead(checked *bool, label string, lead func()) ui.Element {
	sig := ui.NewSignal(*checked)
	row := ui.CheckboxBase(sig).Style(
		s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
	).Label(label).FocusRing(false)
	ui.Watch(sig.Get, func(v, _ bool) {
		*checked = v
	})
	row.Children(func() {
		FocusMark(row, 0)
		box := ui.Box().Style(
			s.Width(16), s.Height(16), s.Radius(4.5),
			s.Dynamic(func() s.Attr {
				if sig.Get() {
					return s.Background(ldAccent)
				}
				return s.Of(s.Background(ldFieldFill), s.BorderWidth(1), s.BorderColor(ldBorderStrong))
			}),
			design.Transition(),
		)
		drawn := ui.AnimateTo(func() float32 {
			if sig.Get() {
				return 1
			}
			return 0
		}, design.Tween(design.MotionBase, design.EaseArrive))
		ui.Effect(func() {
			drawn.Get()
			box.Repaint()
		})
		box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			d := drawn.Peek()
			if d <= 0.01 {
				return
			}
			path := (&ui.Path{}).MoveTo(r.X+4, r.Y+8.3).LineTo(r.X+7, r.Y+11.2).LineTo(r.X+12.2, r.Y+5)
			pt.StrokePath(path.Trim(0, d), 1.9, design.Of().TextOnAccent)
		})
		if lead != nil {
			lead()
		}
		ui.Text(label).Style(s.FontSize(design.FontBody), s.TextColor(ldText), s.SingleLine(true), s.MinWidth(0))
	})
	return row
}

// FieldOpts configures TextField.
type FieldOpts struct {
	Placeholder string
	Invalid     bool
	Mono        bool
	OnSubmit    func()
}

// TextField is mypack's text field: raised face, focus glow.
func TextField(value *string, label string, o FieldOpts) ui.Element {
	sig := ui.NewSignal(*value)
	focused := ui.NewSignal(false)
	attrs := []s.Attr{
		s.PlaceholderColor(ldTextTertiary), s.Height(design.Control), s.Padding(0, 10),
		s.FontSize(design.FontBody), s.TextColor(ldText),
	}
	if o.Mono {
		attrs = append(attrs, s.Font(MonoFont), s.FontSize(design.FontSmall))
	}
	inp := ui.TextInputBase(sig).Placeholder(o.Placeholder)
	if o.OnSubmit != nil {
		inp.OnSubmit(o.OnSubmit)
	}
	in := inp.Style(attrs...).Label(label).FocusRing(false).
		OnFocus(func(f bool) { focused.Set(f) })
	ui.Watch(sig.Get, func(v, _ string) {
		*value = v
	})
	fieldChrome(in, focused.Get, o.Invalid, design.RadiusField)
	TrackTyping(in)
	return in
}

// TextArea is the multi-line field.
func TextArea(value *string, label, placeholder string, minLines, maxLines int, mono bool) ui.Element {
	sig := ui.NewSignal(*value)
	focused := ui.NewSignal(false)
	attrs := []s.Attr{
		s.PlaceholderColor(ldTextTertiary), s.Padding(8, 10),
		s.FontSize(design.FontBody), s.TextColor(ldText),
	}
	if mono {
		attrs = append(attrs, s.Font(MonoFont), s.FontSize(design.FontSmall))
	}
	in := ui.TextAreaBase(sig).Placeholder(placeholder).
		Lines(minLines, maxLines).
		Style(attrs...).Label(label).FocusRing(false).
		OnFocus(func(f bool) { focused.Set(f) })
	ui.Watch(sig.Get, func(v, _ string) {
		*value = v
	})
	fieldChrome(in, focused.Get, false, design.RadiusField)
	TrackTyping(in)
	return in
}

// segMatch pairs the sliding indicator across frames.
type segMatch struct{ selected *int }

// Segmented is a segmented control over labels; *selected is an index.
// The raised indicator glides to the chosen segment on a spring.
func Segmented(selected *int, labels []string, small bool) ui.Element {
	sig := ui.NewSignal(*selected)
	h, pad, fs := float32(28), float32(13), design.FontBody
	if small {
		h, pad, fs = 24, 10, design.FontSmall
	}
	parts := ui.SegmentedBase(sig)
	track := parts.Group.Style(
		s.Padding(2), s.Gap(0), s.Radius(design.RadiusControl+1),
		s.Background(ldFill), s.AlignSelf(s.Start),
	)
	ui.Watch(sig.Get, func(v, _ int) {
		*selected = v
	})
	track.Children(func() {
		for i, l := range labels {
			idx := i
			on := func() bool { return sig.Get() == idx }
			seg := parts.Segment().Style(
				s.Height(h), s.Padding(0, pad), s.Radius(design.RadiusControl-1),
				s.FontSize(fs), s.FontWeight(s.Weight(design.WeightMedium)),
				s.Cursor(s.CursorPointer), s.TextColor(ldTextSecondary),
				s.Hover(s.Background(ldHover)),
				s.Dynamic(func() s.Attr {
					if on() {
						return s.Of(s.TextColor(ldText), s.FontWeight(s.Weight(design.WeightSemibold)))
					}
					return s.Attr{}
				}),
			)
			seg.Children(func() {
				ui.Show(on, func() {
					ind := ui.Box().Style(
						s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
						s.Radius(design.RadiusControl-1), s.ZIndex(-1),
						s.Background(ldSegPill), s.BorderWidth(0.5), s.BorderColor(ldButtonStroke),
						s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: ldShadow}),
					).PassThrough(true)
					design.RaisedControl(ind)
					Glide(ind, segMatch{selected})
				})
				ui.Text(l).Style(s.SingleLine(true))
			})
		}
	})
	return track
}

// SearchField is a compact search field.
func SearchField(query *ui.Signal[string], placeholder string, ref *ui.Element, width float32) ui.Element {
	focused := ui.NewSignal(false)
	attrs := []s.Attr{
		s.Height(design.Control), s.Padding(0, 8, 0, 10), s.Gap(7),
		s.Align(s.Center), s.Cursor(s.CursorText),
		s.Radius(design.RadiusField),
		s.Dynamic(func() s.Attr {
			if focused.Get() {
				return FieldStyleAttr(true, false)
			}
			return s.Of(s.Background(s.LightDark(design.Light.Sunken, design.Dark.Sunken)), s.BorderWidth(1), s.BorderColor(ldBorder))
		}),
		design.Transition(),
	}
	if width > 0 {
		attrs = append(attrs, s.Width(width))
	}
	box := ui.Row().Style(attrs...)
	var in ui.Element
	box.Children(func() {
		Glyph(icons.Search, 14, ldTextTertiary)
		in = ui.TextInputBase(query).
			Placeholder(placeholder).
			Style(s.Grow(1), s.MinWidth(0), s.FontSize(design.FontBody), s.PlaceholderColor(ldTextTertiary), s.TextColor(ldText)).
			FocusRing(false).Label(placeholder).
			OnFocus(func(f bool) { focused.Set(f) })
		if ref != nil {
			in.Ref(ref)
		}
		TrackTyping(in)
		ui.Show(func() bool { return query.Get() != "" }, func() {
			x := ui.ButtonBase().Key("clear").Label(placeholder).Style(
				s.Width(16), s.Height(16), s.Radius(8),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(ldTextTertiary), s.Cursor(s.CursorPointer),
			)
			Pop(x)
			x.Children(func() { Glyph(icons.Close, 10, ldWindow) })
			x.OnClick(func() { query.Set("") })
		})
	})
	box.OnClick(func() {
		if in.Valid() {
			in.Focus()
		}
	})
	return box
}

// Disclosure is a clickable header that toggles *open; put its content in
// Reveal so it opens its height.
func Disclosure(open *bool, title, subtitle string) ui.Element {
	sig := ui.NewSignal(*open)
	b := ui.ButtonBase().Label(title).Style(
		s.Direction(s.Horizontal), s.Justify(s.Start), s.Height(36),
		s.Padding(0, 8, 0, 8), s.Gap(8), s.Align(s.Center),
		s.Radius(design.RadiusControl), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(ldHover)),
		s.FocusVisible(s.Background(ldHover)),
		design.Transition(),
	).Role(ui.RoleDisclosure).Expanded(sig.Get).FocusRing(false)
	b.Children(func() {
		FocusMark(b, 8)
		turn := ui.Spring(func() float32 {
			if sig.Get() {
				return 90
			}
			return 0
		})
		Glyph(icons.ChevronRt, 14, ldTextSecondary).Style(s.Dynamic(func() s.Attr { return s.Rotate(turn.Get()) }))
		ui.Text(title).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(ldText), s.SingleLine(true))
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(design.FontBody), s.TextColor(ldTextTertiary), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
		}
	})
	b.OnClick(func() {
		next := !sig.Peek()
		*open = next
		sig.Set(next)
	})
	return b
}

// TargetChip is a selectable platform tile with an optional reason.
func TargetChip(ic *ui.SVG, label, sub string, selected, disabled bool) ui.Element {
	p := design.Of()
	attrs := []s.Attr{
		s.Direction(s.Horizontal), s.Justify(s.Start), s.Height(52),
		s.Padding(0, 12), s.Gap(10), s.Align(s.Center),
		s.Radius(design.RadiusCard), s.Cursor(s.CursorPointer),
		design.Transition(),
	}
	if !disabled {
		attrs = append(attrs, PressStyle(2))
	} else {
		attrs = append(attrs, s.Opacity(0.5), s.Cursor(s.CursorNotAllowed))
	}
	b := ui.ButtonBase().Label(label).Style(attrs...).Disabled(disabled).
		Role(ui.RoleCheckBox).Checked(selected).FocusRing(false)
	ChoiceStyle(b, p.Raised, selected)
	b.Children(func() {
		FocusMark(b, 12)
		col := ldTextSecondary
		if selected {
			col = ldAccentText
		}
		Glyph(ic, 20, col)
		ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
			ui.Text(label).Style(s.FontSize(design.FontBody), s.FontWeight(s.Weight(design.WeightMedium)), s.TextColor(ldText), s.SingleLine(true))
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(design.FontCaption), s.TextColor(ldTextSecondary), s.SingleLine(true))
			}
		})
		ui.Spacer().Style(s.MinWidth(8))
		if selected {
			// The check sits INSIDE the filled dot (one indicator, not two).
			ui.Row().Style(s.Width(18), s.Height(18), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(ldAccent)).Children(func() {
				Pop(Glyph(icons.Check, 11, ldTextOnAcc)).Key("check")
			})
		} else {
			ui.Row().Style(s.Width(18), s.Height(18), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1.5), s.BorderColor(ldBorderStrong))
		}
	})
	return b
}

// Tone is a semantic status color.
type Tone int

const (
	ToneNeutral Tone = iota
	ToneAccent
	ToneSuccess
	ToneWarning
	ToneDanger
)

// ToneColors returns the foreground and soft background of a tone.
func ToneColors(p *design.Palette, t Tone) (fg, bg s.Color) {
	switch t {
	case ToneAccent:
		return p.AccentText, p.AccentSoft
	case ToneSuccess:
		return p.Success, p.SuccessSoft
	case ToneWarning:
		return p.Warning, p.WarningSoft
	case ToneDanger:
		return p.Danger, p.DangerSoft
	}
	return p.TextSecondary, p.Fill
}

func toneColorsLD(t Tone) (fg, bg s.Color) {
	lfg, lbg := ToneColors(&design.Light, t)
	dfg, dbg := ToneColors(&design.Dark, t)
	return s.LightDark(lfg, dfg), s.LightDark(lbg, dbg)
}

// StatusDot is a colored dot and label.
func StatusDot(label string, tone Tone) ui.Element {
	fg, _ := toneColorsLD(tone)
	dot := fg
	if tone == ToneNeutral {
		dot = ldTextTertiary
	}
	return ui.Row().Style(s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(dot))
		ui.Text(label).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSecondary), s.SingleLine(true))
	})
}

// StatusPill is a compact pill label.
func StatusPill(label string, tone Tone) ui.Element {
	fg, bg := toneColorsLD(tone)
	return ui.Row().Style(s.Height(20), s.Padding(0, 8, 0, 8), s.Gap(5), s.Radius(6), s.Background(bg), s.Align(s.Center), s.NoShrink(true), s.AlignSelf(s.Start)).Children(func() {
		ui.Text(label).Style(s.FontSize(design.FontCaption), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(fg), s.SingleLine(true))
	})
}

// Note is an inline callout: a tinted rule on the left, quiet text.
func Note(ic *ui.SVG, text string, tone Tone) ui.Element {
	fg, bg := toneColorsLD(tone)
	return ui.Row().Style(s.Gap(10), s.Padding(10, 12), s.Radius(design.RadiusControl+2), s.Background(bg), s.Align(s.Start)).Children(func() {
		Glyph(ic, 15, fg).Style(s.Margin(1, 0, 0, 0))
		ui.Text(text).Style(s.FontSize(design.FontSmall), s.TextColor(ldText), s.LineHeight(1.4), s.Grow(1), s.MinWidth(0))
	})
}

// NoteAction is a Note with one small button at its right, for the
// callout's own next step (Review an update).
func NoteAction(ic *ui.SVG, text string, tone Tone, action string, onAction func()) {
	fg, bg := toneColorsLD(tone)
	ui.Row().Style(s.Gap(10), s.Padding(8, 8, 8, 12), s.Radius(design.RadiusControl+2), s.Background(bg), s.Align(s.Center)).Children(func() {
		Glyph(ic, 15, fg)
		ui.Text(text).Style(s.FontSize(design.FontSmall), s.TextColor(ldText), s.LineHeight(1.4), s.Grow(1), s.MinWidth(0))
		b := Button(action, ButtonOpts{Size: design.ControlSM}).Key("action")
		if onAction != nil {
			b.OnClick(onAction)
		}
	})
}

// EmptyState is a centered, calm empty message on a patch of the
// workbench dot grid.
func EmptyState(ic *ui.SVG, title, body string, actions func()) {
	ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Padding(44, 24)).Children(func() {
		Glyph(ic, 24, ldTextTertiary).Style(s.Margin(0, 0, 6, 0))
		ui.Text(title).Style(s.FontSize(design.FontTitle3), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(ldText), s.TextAlign(s.Center))
		if body != "" {
			ui.Text(body).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSecondary), s.TextAlign(s.Center), s.MaxWidth(380), s.LineHeight(1.45))
		}
		if actions != nil {
			ui.Row().Style(s.Gap(8), s.Margin(10, 0, 0, 0)).Children(actions)
		}
	})
}

// Hairline is a 0.5 DIP separator.
func Hairline() ui.Element {
	return ui.Box().Style(s.Height(0.5), s.Width(s.Fill), s.Background(ldDivider), s.NoShrink(true))
}

// Card is a raised surface with a hairline, elevation and inner
// highlight.
func Card() ui.Element {
	b := ui.Column().Style(s.Background(ldRaised), s.BorderWidth(0.5), s.BorderColor(ldGroupBorder), s.Radius(design.RadiusPanel))
	return design.Elevate(b, design.Lifted)
}
