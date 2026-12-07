package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

// siteLink is a website's host as a quiet pill link: the link glyph, the
// host and an arrow that brightens on hover. Clicking it opens url in the
// default browser; the tooltip shows the full address.
func (a *App) siteLink(url, host string, fontSize float32) ui.Element {
	ldHover := s.LightDark(design.Light.Hover, design.Dark.Hover)
	ldFill := s.LightDark(design.Light.Fill, design.Dark.Fill)
	ldAccentText := s.LightDark(design.Light.AccentText, design.Dark.AccentText)
	hovered := ui.NewSignal(false)
	b := ui.ButtonBase().Key("site-link").Label(host).Style(
		s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center),
		s.Padding(2, 8, 2, 7), s.Radius(999), s.MinWidth(0), s.Shrink(1),
		s.Cursor(s.CursorPointer),
		s.TextColor(ldTextSec),
		s.Hover(s.Background(ldHover), s.TextColor(ldAccentText)),
		s.FocusVisible(s.Background(ldHover), s.TextColor(ldAccentText)),
		s.Pressed(s.Background(ldFill)),
		design.Transition(),
	).Tooltip(url).OnHover(func(in bool) { hovered.Set(in) })
	b.Children(func() {
		ui.Icon(icons.Link).Style(s.FontSize(12), s.NoShrink(true)).AccessHidden(true)
		ui.Text(host).Style(s.FontSize(fontSize), s.FontWeight(s.Weight(design.WeightMedium)), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
		op := ui.Spring(func() float32 {
			if hovered.Get() || b.FocusVisible() {
				return 1
			}
			return 0.55
		})
		ui.Box().Style(s.Dynamic(func() s.Attr { return s.Opacity(op.Get()) })).PassThrough(true).Children(func() {
			ui.Icon(icons.External).Style(s.FontSize(10), s.NoShrink(true)).AccessHidden(true)
		})
	})
	b.OnClick(func() {
		a.do(func(ctx context.Context) error { return a.svc.OpenURL(ctx, url) }, a.toastErr)
	})
	return b
}

// projectSource is where a project comes from: a clickable site link for a
// website, the quiet folder path otherwise.
func (a *App) projectSource(pr *domain.Project, fontSize float32) {
	src := pr.Config.App.Source
	if src.Type == config.SourceURL {
		a.siteLink(src.Value, domainOf(src), fontSize)
		return
	}
	ldTextTert := s.LightDark(design.Light.TextTertiary, design.Dark.TextTertiary)
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
		kit.Glyph(icons.Folder, 12, ldTextTert)
		ui.Text(domainOf(src)).Style(s.FontSize(fontSize), s.TextColor(ldTextSec), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
	})
}
