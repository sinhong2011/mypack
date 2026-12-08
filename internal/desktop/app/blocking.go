package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/pkg/config"
)

// Content blocking (webview.blocking): one choice in Look & Behaviour, and
// the switches, allow list and hide list in Advanced Settings.

const (
	blockOff    = "off"
	blockTrack  = "trackers"
	blockAll    = "all" // trackers and cookie banners
	blockCustom = "custom"
)

// blockingMode summarises cfg's blocking for the Look & Behaviour choice.
func blockingMode(cfg *config.Config) string {
	b := cfg.WebView.Blocking
	switch {
	case b == nil || !b.Trackers && !b.CookieBanners:
		return blockOff
	case b.Trackers && b.CookieBanners:
		return blockAll
	case b.Trackers:
		return blockTrack
	}
	return blockCustom // banners alone (Advanced Settings)
}

func setBlockingMode(cfg *config.Config, mode string) {
	b := ensureBlocking(cfg)
	b.Trackers = mode == blockTrack || mode == blockAll
	b.CookieBanners = mode == blockAll
	tidyBlocking(cfg)
}

func ensureBlocking(cfg *config.Config) *config.BlockingConfig {
	if cfg.WebView.Blocking == nil {
		cfg.WebView.Blocking = &config.BlockingConfig{}
	}
	return cfg.WebView.Blocking
}

// tidyBlocking drops a blocking section that holds nothing, so mypack.json
// stays as it was.
func tidyBlocking(cfg *config.Config) {
	if b := cfg.WebView.Blocking; b != nil && !b.Active() && len(b.Allow) == 0 {
		cfg.WebView.Blocking = nil
	}
}

// blockingRow is the Look & Behaviour row.
func (a *App) blockingRow(cfg *config.Config, changed func()) {
	a.lookRow(icons.Shield, style.Color{}, T("look.blocking"), T("look.blocking.desc"), func() {
		cur := blockingMode(cfg)
		v := cur
		opts := []kit.Option{{Value: blockOff, Label: T("look.blocking.off")}, {Value: blockTrack, Label: T("look.blocking.trackers")},
			{Value: blockAll, Label: T("look.blocking.all")}}
		if cur == blockCustom {
			opts = append(opts, kit.Option{Value: blockCustom, Label: T("look.blocking.custom")})
		}
		kit.PopUp(&v, opts, T("look.blocking")).Key("pp-blk").Style(style.Width(150)).OnChange(func() {
			if v != cur && v != blockCustom {
				setBlockingMode(cfg, v)
				changed()
			}
		})
	})
}

// chipList edits a list of short strings as removable chips and a field
// that adds one (norm cleans what was typed; "" refuses it).
func chipList(list *[]string, buf *string, placeholder string, mono bool, norm func(string) string, changed func()) {
	ldHover := style.LightDark(design.Light.Hover, design.Dark.Hover)
	ldPressed := style.LightDark(design.Light.Pressed, design.Dark.Pressed)
	ui.Column().Style(style.Gap(8)).Children(func() {
		if len(*list) > 0 {
			ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
				for i, d := range *list {
					idx := i
					ui.Row().Key(d).Style(style.Height(26), style.Padding(0, 4, 0, 10), style.Gap(4), style.Align(style.Center), style.Radius(13), style.Background(ldHover)).Children(func() {
						attrs := []style.Attr{style.FontSize(design.FontSmall), style.TextColor(ldText)}
						if mono {
							attrs = append(attrs, style.Font(kit.MonoFont))
						}
						ui.Text(d).Style(attrs...)
						x := ui.ButtonBase().Label(T("common.remove")+" "+d).Style(
							style.Width(18), style.Height(18), style.Radius(9),
							style.Align(style.Center), style.Justify(style.Center),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(ldPressed)),
						)
						x.Children(func() { kit.Glyph(icons.Close, 11, ldTextSec) })
						x.OnClick(func() {
							*list = append((*list)[:idx:idx], (*list)[idx+1:]...)
							changed()
						})
					})
				}
			})
		}
		add := func() {
			v := norm(*buf)
			if v == "" {
				return
			}
			for _, x := range *list {
				if x == v {
					*buf = ""
					changed()
					return
				}
			}
			*list = append(*list, v)
			*buf = ""
			changed()
		}
		v := norm(*buf)
		bad := strings.TrimSpace(*buf) != "" && v == ""
		ui.Row().Style(style.Gap(8)).Children(func() {
			kit.TextField(buf, placeholder, kit.FieldOpts{Placeholder: placeholder, Invalid: bad, Mono: mono, OnSubmit: add}).Key("new").Style(style.Grow(1))
			kit.Button(T("common.add"), kit.ButtonOpts{}).Key("add").OnClick(add)
		})
	})
}

// cssSelector accepts what can sit in a hide rule.
func cssSelector(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 300 || strings.ContainsAny(s, "{}") {
		return ""
	}
	return s
}
