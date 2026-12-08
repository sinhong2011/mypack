package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

// Preview + inspector: the left column is the live preview (flexible);
// the right is an inspector of settings (inspectorWidth) that scrolls on its own, set
// off by a hairline, with its primary action pinned in a footer. Below
// ~900 pt the inspector moves under the preview in one column. Tab order
// follows: the preview's controls, then the inspector's, then its footer.
//
// The inspector's left edge is a drag handle. A double-click restores the
// default width. The chosen width is kept in ui-state.json.

const (
	inspectorNarrow     float32 = 960 // window width below which it is one column
	inspectorMin        float32 = 400
	inspectorDefaultMax float32 = 480 // cap of the automatic width
	inspectorMax        float32 = 720 // farthest a drag may go
	inspectorPreviewMin float32 = 460 // preview keeps at least this beside it
	inspectorResizeGrip float32 = 6
)

// inspectorWidth is the settings column: a remembered drag, else ~38 % of
// the content area between inspectorMin and inspectorDefaultMax.
func (a *App) inspectorWidth() float32 {
	if a.ui.InspectorWidth > 0 {
		return a.clampInspectorWidth(a.ui.InspectorWidth)
	}
	return a.clampInspectorWidth(min(max(a.toolbarW*0.38, inspectorMin), inspectorDefaultMax))
}

func (a *App) clampInspectorWidth(w float32) float32 {
	maxW := inspectorMax
	if a.toolbarW > 0 {
		maxW = min(maxW, max(a.toolbarW-inspectorPreviewMin, inspectorMin))
	}
	return min(max(w, inspectorMin), maxW)
}

func (a *App) setInspectorWidth(w float32) {
	a.ui.InspectorWidth = a.clampInspectorWidth(w)
}

// inspectorScroll is the settings column's scroll. a.bump() remakes the
// page (and this ScrollView); without TrackScroll the offset jumps to the
// top on every edit. One ScrollState per section/project keeps the place
// while editing, and resets when the project or page changes.
func (a *App) inspectorScroll() *ui.ScrollState {
	key := string(a.section) + "/" + a.projectID
	if a.inspScrl == nil || a.inspScrlKey != key {
		a.inspScrl = ui.NewScrollState()
		a.inspScrlKey = key
	}
	return a.inspScrl
}

// head, when given, is pinned above the inspector's scroll (its search).
// inspectorNarrow reports whether preview and inspector stack in one
// column (no room for both side by side).
func (a *App) inspectorNarrow() bool {
	return a.toolbarW > 0 && (a.toolbarW < inspectorNarrow-design.SidebarWidth-design.CanvasInset || a.toolbarW-a.inspectorWidth() < inspectorPreviewMin)
}

func (a *App) previewInspector(preview, inspector, footer func(), head ...func()) {
	p := design.Of()
	// One column when the preview would get less than ~460 pt beside the
	// inspector (or the window is under ~960 pt): never clip the inspector.
	narrow := a.inspectorNarrow()
	if narrow {
		ui.ScrollView().Style(s.Grow(1), s.Basis(0)).ScrollbarInsets(s.Edges{Top: design.TitleBarH}).TrackScroll(pageScroll).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(design.TitleBarH+12, 24, 32, 24)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Gap(24)).Children(func() {
					preview()
					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(p.Divider))
					for _, h := range head {
						h()
					}
					inspector()
					if footer != nil {
						ui.Column().Style(s.Gap(10)).Children(footer)
					}
				})
			})
		})
		return
	}
	inspW := ui.NewSignal(a.inspectorWidth())
	ui.Row().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		// The preview: centred in the space left of the inspector.
		sc := ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).ScrollbarInsets(s.Edges{Top: design.TitleBarH}).TrackScroll(pageScroll)
		a.previewBox = sc.Bounds()
		sc.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinHeight(s.Percent(100)), s.Align(s.Center), s.Padding(design.TitleBarH+12, 32, 32, 32)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.Grow(1), s.Gap(0), s.Align(s.Center)).Children(preview)
			})
		})
		// The inspector: a hairline, its own scroll, a pinned footer.
		ui.Column().Style(
			s.Width(func() s.Length { return s.Px(inspW.Get()) }),
			s.NoShrink(true),
			s.BorderColor(p.Divider),
			s.BorderWidth(0, 0, 0, 1),
		).Children(func() {
			a.inspectorResize(inspW)
			top, inset := design.TitleBarH+12, design.TitleBarH
			if len(head) > 0 {
				// Pinned under the title bar, level with the preview's first row.
				ui.Column().Key("head").Style(s.Padding(design.TitleBarH+12, 20, 12, 20)).Children(head[0])
				top, inset = 4, 0
			}
			ui.ScrollView().Key("inspector:"+string(a.section)+a.projectID).Style(s.Grow(1), s.Basis(0)).ScrollbarInsets(s.Edges{Top: inset}).TrackScroll(a.inspectorScroll()).Children(func() {
				// Its first heading lines up with the preview's first row.
				ui.Column().Style(s.Width(s.Fill), s.Gap(22), s.Padding(top, 20, 24, 20)).Children(inspector)
			})
			if footer != nil {
				ui.Column().Style(s.Gap(10), s.Padding(14, 20, 18, 20), s.BorderColor(p.Divider), s.BorderWidth(1, 0, 0, 0)).Children(footer)
			}
		})
	})
}

// inspectorResize is the settings column's left edge: drag to resize,
// double-click to restore the default width.
func (a *App) inspectorResize(inspW *ui.Signal[float32]) {
	p := design.Of()
	dragging := ui.NewSignal(a.inspDrag)
	var startX, startW float32
	edge := ui.Box().Key("insp-resize").Style(
		s.Position(s.Absolute),
		s.Left(-inspectorResizeGrip/2),
		s.Top(0),
		s.Width(inspectorResizeGrip),
		s.Height(s.Fill),
		s.Cursor(s.CursorResizeEW),
		s.Hover(s.Background(p.Accent)),
		s.Dynamic(func() s.Attr {
			if dragging.Get() {
				return s.Background(p.Accent)
			}
			return s.Attr{}
		}),
	).Role(ui.RoleSeparator).Label(T("inspector.resize"))
	edge.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks >= 2 {
				a.inspDrag = false
				dragging.Set(false)
				a.ui.InspectorWidth = 0
				a.ui.save()
				inspW.Set(a.inspectorWidth())
				a.bump()
				return
			}
			startX = ev.Window.X
			startW = a.inspectorWidth()
			a.inspDrag = true
			dragging.Set(true)
		case ui.PointerMove:
			if !a.inspDrag {
				return
			}
			dx := ev.Window.X - startX
			a.setInspectorWidth(startW - dx)
			inspW.Set(a.inspectorWidth())
		case ui.PointerRelease, ui.PointerCancel:
			if a.inspDrag {
				a.inspDrag = false
				dragging.Set(false)
				a.ui.save()
				a.bump()
			}
		}
	})
}
