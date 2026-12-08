package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

var (
	ldScrim        = style.LightDark(design.Light.Scrim, design.Dark.Scrim)
	ldOverlay      = style.LightDark(design.Light.Overlay, design.Dark.Overlay)
	ldBorderStrong = style.LightDark(design.Light.BorderStrong, design.Dark.BorderStrong)
	ldWarning      = style.LightDark(design.Light.Warning, design.Dark.Warning)
)

// Sheet shows a modal sheet while open is true: the window dims, and an
// overlay panel drops in from under the toolbar on a soft spring (and
// leaves the same way). Escape or a click outside closes it; the dialog
// keeps the keyboard (focus trap) while open.
func Sheet(open *ui.Signal[bool], width float32, body func()) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		fade := design.Tween(design.MotionBase, design.EaseStd)
		backdrop.Style(
			style.Background(ldScrim),
			style.Justify(style.Start),
			style.Padding(design.TitleBarH+4, 24, 24, 24),
			style.Enter(style.Opacity(0)),
			style.Exit(style.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: fade, Opacity: true}),
		)
		MarkModal()
		panel.Style(
			style.Width(width),
			style.MaxWidth(style.Percent(100)),
			style.Padding(22, 22, 18, 22),
			style.Gap(14),
			style.Radius(design.RadiusPanel),
			style.Background(ldOverlay),
			style.BorderWidth(0.5),
			style.BorderColor(ldBorderStrong),
			style.Enter(style.Y(-8), style.Scale(0.96), style.Opacity(0)),
			style.Exit(style.Y(-4), style.Scale(0.96), style.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true, Opacity: true}),
		)
		design.Elevate(panel, design.Modal)
		body()
	})
}

// SheetHeader is a sheet's title (and optional lead on the left).
func SheetHeader(title string, lead func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		if lead != nil {
			lead()
		}
		ui.Text(title).Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackTitle), style.Grow(1), style.MinWidth(0)).Role(ui.RoleHeading)
	})
}

// SheetBody is a sheet's explanatory text.
func SheetBody(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontBody), style.TextColor(ldTextSecondary), style.LineHeight(1.45))
}

// SheetFooter draws right-aligned Cancel + default action buttons (the
// default answers Return).
func SheetFooter(cancel, action string, v Variant, busy, disabled bool, onCancel, onOK func()) {
	ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Margin(6, 0, 0, 0)).Children(func() {
		cb := Button(cancel, ButtonOpts{}).Key("cancel").Style(style.MinWidth(84))
		if onCancel != nil {
			cb.OnClick(onCancel)
		}
		okb := Button(action, ButtonOpts{Variant: v, Loading: busy, Disabled: disabled}).Key("ok").Style(style.MinWidth(84))
		if onOK != nil {
			okb.OnClick(onOK)
			if !busy && !disabled {
				ui.Shortcut(0, ui.KeyEnter, onOK)
			}
		}
	})
}

// KeyValues is a two-column list of labels and values in a group box.
func KeyValues(rows [][2]string, mono map[int]bool) ui.Element {
	return GroupBox().Children(func() {
		for i, kv := range rows {
			ui.Row().Key(i).Style(style.MinHeight(32), style.Padding(7, 12), style.Gap(16), style.Align(style.Center)).Children(func() {
				ui.Text(kv[0]).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSecondary), style.Width(110), style.NoShrink(true))
				if mono[i] {
					Mono(kv[1]).Style(style.MinWidth(0), style.Grow(1)).Selectable()
				} else {
					ui.Text(kv[1]).Style(style.FontSize(design.FontSmall), style.TextColor(ldText), style.MinWidth(0), style.Grow(1)).Selectable()
				}
			})
		}
	})
}

// Strings are the few words the kit says itself, set by the app in the
// user's language.
var Strings = struct{ Close string }{Close: "Close"}

// Toasts draws the window's toasts: overlay cards stacked at the bottom
// center, each sliding up on a spring and leaving downward, with an icon
// for its type and an optional action.
func Toasts() {
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.Style(
			style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(20),
			style.Align(style.Center), style.Gap(8),
		).PassThrough(true)
	}, func(parts ui.ToastParts) {
		card := parts.Root.Style(
			style.Direction(style.Horizontal), style.Gap(10), style.Padding(10, 12),
			style.Radius(design.RadiusCard), style.Align(style.Center),
			style.Background(ldOverlay), style.BorderWidth(0.5), style.BorderColor(ldBorderStrong),
			style.MaxWidth(460),
			style.Enter(style.Y(18), style.Scale(0.96), style.Opacity(0)),
			style.Exit(style.Y(12), style.Collapse(true), style.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: design.Spring, Pose: true, Size: true, Opacity: true}),
		)
		design.Elevate(card, design.Floating)
		card.Children(func() {
			ic, col := icons.Info, ldTextSecondary
			switch parts.Type {
			case "success":
				ic, col = icons.Success, ldSuccess
			case "error":
				ic, col = icons.Alert, ldDanger
			case "star":
				ic, col = icons.Star, ldWarning
			}
			Glyph(ic, 16, col)
			ui.Column().Style(style.Gap(1), style.MinWidth(0), style.Shrink(1)).Children(func() {
				ui.Text(parts.Title).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(ldText))
				if parts.Description != "" {
					ui.Text(parts.Description).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSecondary))
				}
			})
			if parts.Action != "" {
				parts.ActionButton().Style(
					style.Height(24), style.Padding(0, 10), style.Radius(6),
					style.Background(ldFill), style.Cursor(style.CursorPointer),
				).Children(func() {
					ui.Text(parts.Action).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldAccentText))
				})
			}
			parts.CloseButton().Label(Strings.Close).Style(
				style.Width(20), style.Height(20), style.Radius(10),
				style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
			).Children(func() {
				Glyph(icons.Close, 12, ldTextTertiary)
			})
		})
	})
}
