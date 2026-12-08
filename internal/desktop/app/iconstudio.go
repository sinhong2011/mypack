package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	mpicons "mypack.dev/mypack/internal/icons"
	"mypack.dev/mypack/pkg/config"
)

// The Icon Studio: a sheet that dresses an app icon up — letters or an
// emoji instead of the image, a new background (solid, gradient, glass),
// the glyph's size and colour, and a badge ("Work", "Beta"). The result is
// a style in the config (app.icon.style), drawn by internal/icons: the
// preview here is exactly what the build makes.

type iconStudio struct {
	open      bool
	projectID string // "" = the app being made in New App
	name      string
	base      []byte // the image beneath the style
	baseNew   bool   // the user chose a new image here
	st        config.IconStyle

	letters string
	emoji   string
	c1, c2  *ui.Signal[style.Color] // custom background colours
	tintC   *ui.Signal[style.Color]
	scale   *ui.Signal[float64]
	rev     *ui.Signal[uint64]

	cache map[string]*ui.Bitmap
}

func (s *iconStudio) bump() {
	if s.rev != nil {
		s.rev.Set(s.rev.Peek() + 1)
	}
}

// Studio choices, in the order they are shown.
var (
	studioGlyphs      = []string{config.GlyphImage, config.GlyphText, config.GlyphEmoji}
	studioFonts       = []string{"bold", "regular", "mono", "rounded"}
	studioBackgrounds = []string{config.BackgroundNone, config.BackgroundAuto, config.BackgroundSolid, config.BackgroundGradient, config.BackgroundGlass}
	studioTints       = []string{"", config.TintWhite, config.TintBlack, config.TintColor}
	studioEmoji       = []string{
		"🚀", "💬", "📮", "📅", "📝", "📊", "🎵", "🎬", "🛒", "💼", "🏠", "🔥",
		"⚡", "🌈", "🌙", "☀️", "🍀", "🌊", "🎨", "🧠", "🤖", "👾", "🐙", "🦊",
		"🐱", "🐶", "🦄", "🍕", "☕", "🎮", "📚", "💡", "🔒", "⭐", "❤️", "✅",
	}
	studioBadgeColors = []string{"#e5484d", "#f97316", "#eab308", "#16a34a", "#2563eb", "#7c3aed", "#db2777", "#1d1d1f"}
)

func studioIndex(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return 0
}

// openIconStudio opens the studio for a project, or for New App when
// projectID is "".
func (a *App) openIconStudio(projectID string) {
	s := &a.studio
	*s = iconStudio{
		open:      true,
		projectID: projectID,
		cache:     map[string]*ui.Bitmap{},
		c1:        ui.NewSignal(style.Color{}),
		c2:        ui.NewSignal(style.Color{}),
		tintC:     ui.NewSignal(style.RGB(255, 255, 255)),
		scale:     ui.NewSignal(float64(64)),
		rev:       ui.NewSignal(uint64(1)),
	}
	var st *config.IconStyle
	if projectID == "" {
		s.name = a.create.displayName()
		s.base = a.createBaseIcon()
		st = a.create.iconStyle
	} else if pr := a.project(projectID); pr != nil {
		s.name = pr.Config.App.Name
		st = pr.Config.App.Icon.Style
		if ed := a.editors[projectID]; ed != nil {
			st = ed.cfg.App.Icon.Style
		}
		s.base = pr.IconPNG
		if st != nil {
			// The styled icon is what the Library shows; fetch the image beneath.
			id := projectID
			go func() {
				b, err := a.svc.ProjectIconImage(context.Background(), id)
				if err == nil {
					a.win.Update(func() {
						if a.studio.open && a.studio.projectID == id && !a.studio.baseNew {
							a.studio.base = b
							a.studio.bump()
						}
					})
				}
			}()
		}
	}
	if st != nil {
		s.st = *st
		s.st.Colors = append([]string(nil), st.Colors...)
	} else {
		s.st.Background = config.BackgroundNone
	}
	switch s.st.Glyph {
	case config.GlyphText:
		s.letters = s.st.Text
	case config.GlyphEmoji:
		s.emoji = s.st.Text
	}
	if s.letters == "" {
		s.letters = initials(s.name)
	}
	if s.emoji == "" {
		s.emoji = "🚀"
	}
	if len(s.st.Colors) > 0 {
		c1 := colorOf(s.st.Colors[0])
		c2 := c1
		if len(s.st.Colors) > 1 {
			c2 = colorOf(s.st.Colors[1])
		}
		s.c1.Set(c1)
		s.c2.Set(c2)
	} else {
		top, bottom := kit.PlaceholderColors(s.name)
		s.c1.Set(top)
		s.c2.Set(bottom)
	}
	if config.IsHexColor(s.st.TintColor) {
		s.tintC.Set(colorOf(s.st.TintColor))
	}
	if s.st.Scale != 0 {
		s.scale.Set(float64(s.st.Scale))
	}
	a.bump()
}

// initials is up to two letters of a name ("Google Mail" → "GM").
func initials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		for _, r := range w {
			if len(out) < 2 && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 0x2e80) {
				out = append(out, r)
			}
			break
		}
	}
	if len(out) == 0 {
		return "A"
	}
	return strings.ToUpper(string(out))
}

func colorOf(hex string) style.Color {
	if !config.IsHexColor(hex) {
		return style.RGB(142, 142, 147)
	}
	return style.Hex(hex)
}

func hexOfColor(c style.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// plainStyle reports whether st changes nothing (the icon as it is).
func plainStyle(st config.IconStyle) bool {
	return (st.Glyph == "" || st.Glyph == config.GlyphImage) && st.Background == config.BackgroundNone &&
		st.Tint == "" && strings.TrimSpace(st.Badge) == "" && (st.Scale == 0 || st.Scale == 100)
}

// finalStyle is the style the studio applies (nil = no style).
func (s *iconStudio) finalStyle() *config.IconStyle {
	st := s.st
	st.Badge = strings.TrimSpace(st.Badge)
	if st.Glyph == config.GlyphImage {
		st.Glyph, st.Text, st.Font = "", "", ""
	}
	if st.Background == config.BackgroundAuto {
		st.Background = ""
	}
	if st.Background == config.BackgroundNone || st.Background == "" {
		st.Colors = nil
	}
	if st.Tint != config.TintColor {
		st.TintColor = ""
	}
	if st.Badge == "" {
		st.BadgeColor = ""
	}
	cmp := st
	if cmp.Background == "" {
		cmp.Background = config.BackgroundAuto
	}
	if plainStyle(cmp) {
		return nil
	}
	return &st
}

// render draws st at px pixels, cached.
func (s *iconStudio) render(st config.IconStyle, px int) *ui.Bitmap {
	b, _ := json.Marshal(st)
	key := fmt.Sprintf("%d|%p|%s", px, firstByte(s.base), b)
	if bm, ok := s.cache[key]; ok {
		return bm
	}
	if len(s.cache) > 64 {
		s.cache = map[string]*ui.Bitmap{}
	}
	bm := ui.NewBitmap(mpicons.StyledImage(s.base, st, s.name, px))
	s.cache[key] = bm
	return bm
}

func firstByte(b []byte) *byte {
	if len(b) == 0 {
		return nil
	}
	return &b[0]
}

func (a *App) iconStudioSheet() {
	ui.Effect(func() {
		a.rev.Get()
		a.e2eStudioHook()
	})
	a.sheetFor(func() bool { return a.studio.open }, func(v bool) { a.studio.open = v }, 760, func() {
		s := &a.studio
		p := design.Of()
		kit.SheetHeader(T("studio.title"), func() {
			kit.SymbolTile(icons.Wand, p.Accent, 26)
		})
		ui.Row().Style(style.Gap(24), style.Align(style.Start)).Children(func() {
			a.studioPreview()
			ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.MaxHeight(470)).Children(func() {
				ui.Column().Style(style.Gap(18), style.Padding(0, 6, 4, 0)).Children(func() {
					a.studioGlyph()
					a.studioBackground()
					a.studioGlyphLook()
					a.studioBadge()
				})
			})
		})
		kit.SheetFooter(T("common.cancel"), T("studio.apply"), kit.Primary, false, false, func() {
			s.open = false
			a.bump()
		}, func() {
			a.applyIconStudio()
		})
	})
}

// studioPreview is the big live icon, how it looks small on light and dark,
// and Surprise Me / Reset.
func (a *App) studioPreview() {
	s := &a.studio
	p := design.Of()
	ui.Column().Style(style.Width(220), style.NoShrink(true), style.Gap(14), style.Align(style.Center)).Children(func() {
		ui.Dynamic(func() {
			if s.rev != nil {
				s.rev.Get()
			}
			bm := s.render(s.st, 512)
			stage := ui.Box().Style(style.Width(220), style.Height(220), style.Align(style.Center), style.Justify(style.Center), style.Radius(design.RadiusCard+4), style.Background(p.Group), style.BorderWidth(0.5), style.BorderColor(p.GroupBorder))
			stage.Children(func() {
				iconImage(bm, 188).Label(T("studio.preview"))
			})
			ui.Row().Style(style.Gap(8)).AccessHidden(true).Children(func() {
				for i, bg := range []style.Color{style.RGB(246, 246, 248), style.RGB(30, 30, 34)} {
					ui.Row().Key(fmt.Sprint("chip", i)).Style(style.Width(106), style.Height(54), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Radius(12), style.Background(bg), style.BorderWidth(0.5), style.BorderColor(p.GroupBorder)).Children(func() {
						iconImage(bm, 36)
						iconImage(bm, 18)
					})
				}
			})
		})
		ui.Row().Style(style.Gap(6)).Children(func() {
			kit.Button(T("studio.surprise"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Sparkles}).Key("shuffle").OnClick(func() {
				a.studioSurprise()
			})
			kit.Button(T("studio.reset"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Undo}).Key("reset").OnClick(func() {
				s.st = config.IconStyle{Background: config.BackgroundNone}
				if s.scale != nil {
					s.scale.Set(64)
				}
				s.bump()
			})
		})
	})
}

// iconImage shows a rendered icon clipped to the app-icon shape, as the
// Dock masks it (styled icons sit inside that shape already).
func iconImage(bm *ui.Bitmap, size float32) ui.Element {
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(design.AppIconRadius(size)), style.Overflow(style.Clip))
	box.Children(func() { ui.Image(bm).Style(style.Width(size), style.Height(size)) })
	return box
}

func studioLabel(s string) {
	p := design.Of()
	ui.Text(s).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.TextSecondary)).Role(ui.RoleHeading)
}

// studioGlyph: the image, letters or an emoji.
func (a *App) studioGlyph() {
	s := &a.studio
	p := design.Of()
	ui.Column().Key("glyph").Style(style.Gap(10)).Children(func() {
		studioLabel(T("studio.symbol"))
		labels := []string{T("studio.symbol.image"), T("studio.symbol.letters")}
		if mpicons.EmojiAvailable() {
			labels = append(labels, T("studio.symbol.emoji"))
		}
		glyphSig := ui.NewSignal(s.st.Glyph)
		ui.Effect(func() {
			if s.rev != nil {
				s.rev.Get()
			}
			if glyphSig.Peek() != s.st.Glyph {
				glyphSig.Set(s.st.Glyph)
			}
		})
		gi := min(studioIndex(studioGlyphs, s.st.Glyph), len(labels)-1)
		kit.Segmented(&gi, labels, false).Key("seg").OnChange(func() {
			s.st.Glyph = studioGlyphs[gi]
			switch s.st.Glyph {
			case config.GlyphText:
				s.st.Text = strings.TrimSpace(s.letters)
				if s.st.Text == "" {
					s.st.Text = initials(s.name)
				}
			case config.GlyphEmoji:
				s.st.Text = strings.TrimSpace(s.emoji)
			default:
				s.st.Text, s.st.Font = "", ""
			}
			glyphSig.Set(s.st.Glyph)
			s.bump()
		})
		ui.Dynamic(func() {
			switch glyphSig.Get() {
			case config.GlyphText:
				ui.Row().Key("letters").Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					kit.TextField(&s.letters, T("studio.letters"), kit.FieldOpts{Placeholder: initials(s.name)}).Key("tf").Style(style.Width(96)).OnChange(func() {
						if r := []rune(s.letters); len(r) > config.MaxIconText {
							s.letters = string(r[:config.MaxIconText])
						}
						s.st.Text = strings.TrimSpace(s.letters)
						if s.st.Text == "" {
							s.st.Text = initials(s.name)
						}
						s.bump()
					})
					fi := studioIndex(studioFonts, s.st.Font)
					kit.Segmented(&fi, []string{T("studio.font.bold"), T("studio.font.regular"), T("studio.font.mono"), T("studio.font.rounded")}, true).Key("font").OnChange(func() {
						s.st.Font = studioFonts[fi]
						if fi == 0 {
							s.st.Font = ""
						}
						s.bump()
					})
				})
			case config.GlyphEmoji:
				ui.Box().Key("emoji").Style(style.Columns(style.Repeat(12, style.Fr(1))), style.Gap(2)).Children(func() {
					for _, e := range studioEmoji {
						e := e
						b := ui.ButtonBase().Key(e).Label(e).Style(
							style.Height(34), style.Align(style.Center), style.Justify(style.Center), style.Radius(8), style.Cursor(style.CursorPointer), style.FontSize(20),
							style.Hover(style.Background(p.Hover)),
							style.Dynamic(func() style.Attr {
								if s.rev != nil {
									s.rev.Get()
								}
								if e == s.emoji {
									return style.Of(style.Background(p.AccentSoft), style.BorderWidth(1), style.BorderColor(p.Accent))
								}
								return style.Attr{}
							}),
						)
						b.Children(func() { ui.Text(e).Style(style.FontSize(20)) })
						b.OnClick(func() {
							s.emoji = e
							s.st.Text = strings.TrimSpace(s.emoji)
							s.bump()
						})
					}
				})
				ui.Row().Key("etype").Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					kit.TextField(&s.emoji, T("studio.emoji.type"), kit.FieldOpts{Placeholder: "🚀"}).Key("tf").Style(style.Width(96)).OnChange(func() {
						s.st.Text = strings.TrimSpace(s.emoji)
						s.bump()
					})
					ui.Show(func() bool {
						if s.rev != nil {
							s.rev.Get()
						}
						return !mpicons.HasEmoji(s.emoji) && strings.TrimSpace(s.emoji) != ""
					}, func() {
						ui.Text(T("studio.emoji.missing")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary))
					})
				})
			default:
				ui.Row().Key("img").Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					kit.Button(T("create.icon.choose"), kit.ButtonOpts{Size: design.ControlSM, Icon: icons.Photo}).Key("choose").OnClick(func() {
						a.chooseIcon(func(b []byte) {
							if n, err := mpicons.Normalize(b); err == nil {
								b = n
							}
							s.base, s.baseNew = b, true
							s.bump()
						})
					})
					ui.Text(T("studio.image.hint")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary), style.Grow(1), style.MinWidth(0))
				})
			}
		})
	})
}

// studioBackground: Original, Auto, Solid, Gradient or Glass, and colours.
func (a *App) studioBackground() {
	s := &a.studio
	p := design.Of()
	ui.Column().Key("bg").Style(style.Gap(10)).Children(func() {
		studioLabel(T("studio.background"))
		ui.Dynamic(func() {
			if s.rev != nil {
				s.rev.Get()
			}
			cur := s.st.Background
			if cur == "" {
				cur = config.BackgroundAuto
			}
			names := []string{T("studio.bg.original"), T("studio.bg.auto"), T("studio.bg.solid"), T("studio.bg.gradient"), T("studio.bg.glass")}
			ui.Row().Key("tiles").Style(style.Gap(8)).Children(func() {
				for i, bg := range studioBackgrounds {
					bg := bg
					st := s.st
					st.Background = bg
					if bg == config.BackgroundAuto {
						st.Colors = nil
					} else if bg != config.BackgroundNone && len(st.Colors) == 0 {
						st.Colors = []string{hexOfColor(s.c1.Peek()), hexOfColor(s.c2.Peek())}
					}
					thumb := s.render(st, 112)
					colors := st.Colors
					kit.ChoiceTileSmall(names[i], "", cur == bg, 72, 1, func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Background(p.Group)).Children(func() {
							iconImage(thumb, 58)
						})
					}).Key(bg).OnClick(func() {
						s.st.Background, s.st.Colors = bg, colors
						if bg == config.BackgroundSolid && len(s.st.Colors) > 1 {
							s.st.Colors = s.st.Colors[:1]
						}
						s.bump()
					})
				}
			})
			if cur == config.BackgroundNone {
				return
			}
			// Colours: Auto, the ready-made gradients, and custom wells.
			ui.Row().Key("swatches").Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				autoAttrs := []style.Attr{style.Width(24), style.Height(24), style.Radius(12), style.Cursor(style.CursorPointer), style.BorderWidth(1.5), style.BorderColor(p.BorderStrong), style.Align(style.Center), style.Justify(style.Center)}
				if len(s.st.Colors) == 0 {
					autoAttrs = append(autoAttrs, style.BorderWidth(2), style.BorderColor(p.Accent))
				}
				auto := ui.ButtonBase().Key("auto").Label(T("studio.colors.auto")).Style(autoAttrs...)
				auto.Children(func() { kit.Glyph(icons.Wand, 12, p.TextSecondary) })
				auto.Tooltip(T("studio.colors.auto"))
				auto.OnClick(func() {
					s.st.Colors = nil // keep the shape, take the colours from the image
					s.bump()
				})
				for i, g := range mpicons.SuggestedColors() {
					g := g
					swAttrs := []style.Attr{
						style.Width(24), style.Height(24), style.Radius(12), style.Cursor(style.CursorPointer),
						ui.GradientFill(ui.LinearGradient{From: colorOf(g[0]), To: colorOf(g[1]), Angle: 180}),
					}
					if len(s.st.Colors) > 0 && s.st.Colors[0] == g[0] {
						swAttrs = append(swAttrs, style.BorderWidth(2), style.BorderColor(p.Accent))
					} else {
						swAttrs = append(swAttrs, style.Hover(style.Of(style.BorderWidth(2), style.BorderColor(p.BorderStrong))))
					}
					sw := ui.ButtonBase().Key(fmt.Sprint("sw", i)).Label(g[0]).Style(swAttrs...)
					sw.OnClick(func() {
						s.c1.Set(colorOf(g[0]))
						s.c2.Set(colorOf(g[1]))
						s.st.Colors = []string{g[0], g[1]}
						if s.st.Background == config.BackgroundSolid {
							s.st.Colors = []string{g[1]}
						}
						if s.st.Background == "" || s.st.Background == config.BackgroundAuto {
							s.st.Background = config.BackgroundGradient
						}
						s.bump()
					})
				}
			})
			applyCustomColors := func() {
				s.st.Colors = []string{hexOfColor(s.c1.Peek()), hexOfColor(s.c2.Peek())}
				if s.st.Background == config.BackgroundSolid {
					s.st.Colors = s.st.Colors[:1]
				}
				if s.st.Background == "" || s.st.Background == config.BackgroundAuto {
					s.st.Background = config.BackgroundGradient
				}
				s.bump()
			}
			ui.Row().Key("wells").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(T("studio.colors.custom")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary))
				ui.ColorWell(s.c1).Key("w1").Label(T("studio.colors.top")).OnChange(applyCustomColors)
				if s.st.Background != config.BackgroundSolid {
					ui.ColorWell(s.c2).Key("w2").Label(T("studio.colors.bottom")).OnChange(applyCustomColors)
				}
			})
		})
	})
}

// studioGlyphLook: the glyph's size and colour.
func (a *App) studioGlyphLook() {
	s := &a.studio
	p := design.Of()
	ui.Column().Key("look").Style(style.Gap(10)).Children(func() {
		// The image as it is has no size to change.
		ui.Show(func() bool {
			if s.rev != nil {
				s.rev.Get()
			}
			return !(s.st.Background == config.BackgroundNone && s.st.Glyph == config.GlyphImage)
		}, func() {
			studioLabel(T("studio.size"))
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Slider(s.scale, 20, 100).Key("scale").Style(style.Width(260)).Label(T("studio.size")).OnChange(func() {
					s.st.Scale = int(s.scale.Peek() + 0.5)
					if s.st.Scale == 64 {
						s.st.Scale = 0
					}
					s.bump()
				})
				ui.Text(func() string { return fmt.Sprintf("%d%%", int(s.scale.Get()+0.5)) }).Style(style.FontSize(design.FontSmall), style.FontFeatures("tnum"), style.TextColor(p.TextSecondary))
			})
		})
		studioLabel(T("studio.tint"))
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ti := studioIndex(studioTints, s.st.Tint)
			kit.Segmented(&ti, []string{T("studio.tint.original"), T("studio.tint.white"), T("studio.tint.black"), T("studio.tint.custom")}, true).Key("tint").OnChange(func() {
				s.st.Tint = studioTints[ti]
				if s.st.Tint == config.TintColor {
					s.st.TintColor = hexOfColor(s.tintC.Peek())
				}
				s.bump()
			})
			ui.Show(func() bool {
				if s.rev != nil {
					s.rev.Get()
				}
				return s.st.Tint == config.TintColor
			}, func() {
				ui.ColorWell(s.tintC).Key("tw").Label(T("studio.tint.custom")).OnChange(func() {
					s.st.TintColor = hexOfColor(s.tintC.Peek())
					s.bump()
				})
			})
		})
	})
}

// studioBadge: a short label on a ribbon.
func (a *App) studioBadge() {
	s := &a.studio
	p := design.Of()
	ui.Column().Key("badge").Style(style.Gap(10)).Children(func() {
		studioLabel(T("studio.badge"))
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			kit.TextField(&s.st.Badge, T("studio.badge"), kit.FieldOpts{Placeholder: T("studio.badge.placeholder")}).Key("tf").Style(style.Width(150)).OnChange(func() {
				if r := []rune(s.st.Badge); len(r) > config.MaxIconBadge {
					s.st.Badge = string(r[:config.MaxIconBadge])
				}
				s.bump()
			})
			for _, h := range studioBadgeColors {
				h := h
				sw := ui.ButtonBase().Key(h).Label(h).Style(
					style.Width(20), style.Height(20), style.Radius(10), style.Background(colorOf(h)), style.Cursor(style.CursorPointer),
					style.Dynamic(func() style.Attr {
						if s.rev != nil {
							s.rev.Get()
						}
						cur := s.st.BadgeColor
						if cur == "" {
							cur = mpicons.DefaultBadgeColor
						}
						if cur == h {
							return style.Of(style.BorderWidth(2), style.BorderColor(p.Accent))
						}
						return style.Attr{}
					}),
				)
				sw.OnClick(func() {
					s.st.BadgeColor = h
					if h == mpicons.DefaultBadgeColor {
						s.st.BadgeColor = ""
					}
					s.bump()
				})
			}
		})
	})
}

// studioSurprise picks a random, good-looking style.
func (a *App) studioSurprise() {
	s := &a.studio
	g := mpicons.SuggestedColors()[rand.IntN(len(mpicons.SuggestedColors()))]
	s.c1.Set(colorOf(g[0]))
	s.c2.Set(colorOf(g[1]))
	bgs := []string{config.BackgroundGradient, config.BackgroundGlass, config.BackgroundGlass, config.BackgroundSolid}
	st := config.IconStyle{Background: bgs[rand.IntN(len(bgs))], Colors: []string{g[0], g[1]}, Badge: s.st.Badge, BadgeColor: s.st.BadgeColor}
	if st.Background == config.BackgroundSolid {
		st.Colors = st.Colors[:1]
	}
	switch n := rand.IntN(3); {
	case n == 0 && mpicons.EmojiAvailable():
		s.emoji = studioEmoji[rand.IntN(len(studioEmoji))]
		st.Glyph, st.Text = config.GlyphEmoji, s.emoji
	case n == 1:
		st.Glyph, st.Text = config.GlyphText, s.letters
		st.Font = studioFonts[rand.IntN(len(studioFonts))]
		if st.Font == "bold" {
			st.Font = ""
		}
	default:
		st.Tint = config.TintWhite
	}
	s.st = st
	s.scale.Set(64)
	s.bump()
}

// applyIconStudio saves the style (and a newly chosen image).
func (a *App) applyIconStudio() {
	s := &a.studio
	s.open = false
	a.bump()
	st := s.finalStyle()
	if s.projectID == "" {
		a.create.iconStyle = st
		if s.baseNew {
			a.create.iconPNG, a.create.iconCustom, a.create.iconDoc = s.base, true, ""
		}
		return
	}
	pr := a.project(s.projectID)
	if pr == nil {
		return
	}
	ed := a.editorFor(pr)
	save := func() {
		ed.cfg.App.Icon.Style = st
		ed.changed()
		a.saveEditor(ed, false, ed.rev)
	}
	if !s.baseNew {
		save()
		return
	}
	id, base := pr.ID, s.base
	var out domain.Project
	a.do(func(ctx context.Context) error {
		var err error
		out, err = a.svc.SetProjectIcon(ctx, id, base, "gui")
		return err
	}, func(err error) {
		if err != nil {
			a.toastErr(err)
			return
		}
		if !ed.dirty {
			ed.cfg = out.Config.Clone()
		}
		ed.rev = out.Revision
		save()
	})
}
