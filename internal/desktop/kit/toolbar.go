package kit

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

// The toolbar's controls: one quiet cluster of pills, all 30 pt high and
// 8 pt apart, sitting on the canvas with no box of their own.

const tb = design.ToolbarControl

var (
	ldDivider = style.LightDark(design.Light.Divider, design.Dark.Divider)
	ldThumbBg = style.LightDark(design.Light.Raised, design.Dark.ButtonHover)
)

// ToolbarSearchOpts configures ToolbarSearch.
type ToolbarSearchOpts struct {
	Placeholder string
	Hotkey      string // the palette's hotkey, shown as a chip ("mod+k")
	Rest, Open  float32
	// Query, when set, makes it a field that filters in place; nil makes
	// it a button that opens the palette (OnPalette).
	Query     *ui.Signal[string]
	Ref       *ui.Element
	OnPalette func()
	OnChange  func(string)
}

// ToolbarSearch is the search pill: a magnifier, "Search" and a ⌘K chip
// on a sunken pill that widens smoothly while it is in use. As a field it
// filters in place (the chip still opens the palette); as a button it
// opens the palette.
func ToolbarSearch(o ToolbarSearchOpts) ui.Element {
	rest, open := o.Rest, o.Open
	if rest == 0 {
		rest = 176
	}
	if open == 0 {
		open = 280
	}
	focused := ui.NewSignal(false)
	var box ui.Element
	if o.Query == nil {
		box = ui.ButtonBase().Label(o.Placeholder).Style(style.Cursor(style.CursorPointer))
	} else {
		box = ui.Row().Style(style.Cursor(style.CursorText))
	}
	w := ui.Spring(func() float32 {
		if focused.Get() || (o.Query != nil && o.Query.Get() != "") {
			return open
		}
		return rest
	})
	box.Style(
		style.Direction(style.Horizontal),
		style.Height(tb), style.Radius(tb/2),
		style.Padding(0, 5, 0, 11), style.Gap(7),
		style.Align(style.Center), style.Shrink(1), style.MinWidth(120),
		style.Width(func() style.Length { return style.Px(w.Get()) }),
		style.Dynamic(func() style.Attr { return FieldStyleAttr(focused.Get(), false) }),
		style.Hover(style.Background(style.LightDark(
			design.Light.FieldRest.Mix(design.Light.FieldFocus, 0.5),
			design.Dark.FieldRest.Mix(design.Dark.FieldFocus, 0.5),
		))),
		design.Transition(),
	)
	var in ui.Element
	box.Children(func() {
		Glyph(icons.Search, 14, ldTextTertiary)
		if o.Query == nil {
			ui.Text(o.Placeholder).Style(style.FontSize(design.FontBody), style.TextColor(ldTextTertiary), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		} else {
			in = ui.TextInputBase(o.Query).
				Placeholder(o.Placeholder).
				Style(style.Grow(1), style.MinWidth(0), style.FontSize(design.FontBody), style.PlaceholderColor(ldTextTertiary), style.TextColor(ldText)).
				FocusRing(false).
				Label(o.Placeholder).
				OnFocus(func(f bool) { focused.Set(f) }).
				OnChange(func() {
					if o.OnChange != nil {
						o.OnChange(o.Query.Peek())
					}
				})
			if o.Ref != nil {
				in.Ref(o.Ref)
			}
			TrackTyping(in)
		}
		if o.Query != nil {
			ui.Show(func() bool { return o.Query.Get() != "" }, func() {
				x := ui.ButtonBase().Key("clear").Label(o.Placeholder).Style(
					style.Width(16), style.Height(16), style.Radius(8),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(ldTextTertiary), style.Cursor(style.CursorPointer),
				)
				Pop(x)
				x.Children(func() { Glyph(icons.Close, 10, ldWindow) })
				x.OnClick(func() {
					o.Query.Set("")
					if o.OnChange != nil {
						o.OnChange("")
					}
				})
			}, func() {
				toolbarHotkeyChip(o.Hotkey, o.OnPalette)
			})
		} else {
			toolbarHotkeyChip(o.Hotkey, o.OnPalette)
		}
	})
	box.OnClick(func() {
		if o.Query == nil {
			if o.OnPalette != nil {
				o.OnPalette()
			}
		} else if in.Valid() {
			in.Focus()
		}
	})
	return box
}

func toolbarHotkeyChip(hotkey string, onPalette func()) {
	if hotkey == "" {
		return
	}
	chip := ui.ButtonBase().Key("k").Label(HotkeyText(hotkey)).Style(
		style.Height(20), style.Padding(0, 6, 0, 6), style.Radius(PillRadius(20)),
		style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer), style.Background(ldFill),
		style.Hover(style.Background(ldPressed)),
		design.Transition(),
	).FocusRing(false)
	chip.Children(func() {
		ui.Text(HotkeyText(hotkey)).Style(style.FontSize(design.FontCaption), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(ldTextSecondary), style.SingleLine(true))
	})
	if onPalette != nil {
		chip.OnClick(onPalette)
	}
}

// PillSegment is one choice of a PillSegmented: an icon or a label.
type PillSegment struct {
	Icon  *ui.SVG
	Label string // the visible text; with Icon, the tooltip
	Count string // a small count badge after the label ("" for none)
}

type pillMatch struct{ sel *int }

// PillSegmented is a small segmented pill (30 pt): a soft track and one
// raised thumb under the chosen segment that glides on a spring.
func PillSegmented(sel *int, segs []PillSegment, label string, tabs bool, onChange ...func(int)) {
	const h = tb - 6 // segment and thumb height
	cur := ui.NewSignal(*sel)
	grp := ui.Row().Style(
		style.Height(tb), style.Padding(3), style.Gap(2), style.Radius(tb/2),
		style.Align(style.Center), style.Background(ldFill),
		style.BorderWidth(0.5), style.BorderColor(ldDivider),
	).Label(label)
	if tabs {
		grp.Role(ui.RoleTabList)
	} else {
		grp.Role(ui.RoleRadioGroup)
	}
	grp.Children(func() {
		for i, seg := range segs {
			idx := i
			chosen := func() bool { return cur.Get() == idx }
			attrs := []style.Attr{
				style.Height(h), style.Radius(PillRadius(h)),
				style.Align(style.Center), style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				style.TextColor(ldTextSecondary),
				style.Hover(style.TextColor(ldText)),
				style.FocusVisible(style.TextColor(ldText)),
				style.Dynamic(func() style.Attr {
					if chosen() {
						return style.TextColor(ldText)
					}
					return style.Attr{}
				}),
				design.Transition(),
			}
			if seg.Icon != nil {
				attrs = append(attrs, style.Width(32))
			} else {
				attrs = append(attrs, style.Gap(6))
				if seg.Count != "" {
					attrs = append(attrs, style.Padding(0, 6, 0, 12))
				} else {
					attrs = append(attrs, style.Padding(0, 12))
				}
			}
			if tabs {
				// Selected (below) brings mygo's own look, the accent while
				// checked; the thumb is this pill's look, so keep the
				// segment clear, or the accent shows as the thumb glides.
				attrs = append(attrs,
					style.Background(style.Transparent),
					style.Checked(style.Background(style.Transparent), style.TextColor(ldText)),
				)
			}
			b := ui.ButtonBase().Key(idx).Style(attrs...).FocusRing(false)
			if seg.Icon != nil {
				b.Label(seg.Label).Tooltip(seg.Label)
			} else {
				b.Label(strings.TrimSpace(seg.Label + " " + seg.Count))
			}
			if tabs {
				b.Role(ui.RoleTab).Selected(chosen)
			} else {
				b.Role(ui.RoleRadio).Checked(chosen)
			}
			b.Children(func() {
				ui.Show(chosen, func() {
					thumb := ui.Box().Key("thumb").Style(
						style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
						style.Radius(PillRadius(h)), style.ZIndex(-1),
						style.Background(ldThumbBg), style.BorderWidth(0.5), style.BorderColor(ldBorderStrong),
					).PassThrough(true).AccessHidden(true)
					Glide(thumb, pillMatch{sel})
					design.Elevate(thumb, design.Lifted)
				})
				FocusMark(b, 8)
				if seg.Icon != nil {
					ui.Icon(seg.Icon).Style(style.FontSize(14), style.NoShrink(true)).AccessHidden(true)
				} else {
					ui.Text(seg.Label).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.SingleLine(true))
					if seg.Count != "" {
						ui.Text(seg.Count).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextTertiary), style.SingleLine(true))
					}
				}
			})
			b.OnClick(func() {
				if cur.Peek() != idx {
					*sel = idx
					cur.Set(idx)
					for _, fn := range onChange {
						if fn != nil {
							fn(idx)
						}
					}
				}
			})
		}
	})
}

// NewPill is the toolbar's primary action: a labelled accent pill with a
// plus, or a 30 pt circle when compact.
func NewPill(label, hotkey string, compact bool) ui.Element {
	if compact {
		b := Button("", ButtonOpts{Variant: Primary, Size: tb, Icon: icons.Plus, Tooltip: label, Hotkey: hotkey})
		return b.Label(label)
	}
	return Button(label, ButtonOpts{Variant: Primary, Size: tb, Icon: icons.Plus, Hotkey: hotkey})
}

// ToolbarIcon is a quiet 30 pt circle holding one icon (more, back): no
// fill until hovered.
func ToolbarIcon(ic *ui.SVG, title string) ui.Element {
	b := ui.ButtonBase().Label(title).Style(
		style.Width(tb), style.Height(tb),
		style.Radius(PillRadius(tb)),
		style.Align(style.Center), style.Justify(style.Center),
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
