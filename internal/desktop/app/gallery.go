package app

import (
	"os"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

// The kit gallery is a hidden review page (MYPACK_KIT_GALLERY=1): every
// kit component in its states, a motion-speed slider, and the build scene
// at each stage. Developer-only: its words are not translated.

func galleryEnabled() bool { return os.Getenv("MYPACK_KIT_GALLERY") == "1" }

// init slows every spring and tween by MYPACK_MOTION_SPEED (0.1–1), for
// reviewing motion frame by frame.
func init() {
	if v, err := strconv.ParseFloat(os.Getenv("MYPACK_MOTION_SPEED"), 32); err == nil && v > 0 {
		design.SetSpeed(float32(v))
	}
}

type galleryState struct {
	speed    float64
	speedSig *ui.Signal[float64]
	on, chk  bool
	seg      int
	text     string
	invalid  bool
	query    string
	querySig *ui.Signal[string]
	open     bool
	sheet    bool
	stage    int
	stageAt  time.Time
	loading  bool
	progress float64
}

func (a *App) galleryView() {
	c := ui.Current()
	g := &a.gallery
	if g.speed == 0 {
		g.speed, g.progress = 1, 0.42
	}
	if g.speedSig == nil {
		g.speedSig = ui.NewSignal(g.speed)
	}
	if g.querySig == nil {
		g.querySig = ui.NewSignal(g.query)
	}
	p := design.Of()
	if beat := os.Getenv("MYPACK_SCENE_BEAT"); beat != "" {
		a.sceneBeat(beat)
		return
	}
	page(func() {
		kit.LargeTitle("Kit")
		kit.Group("Motion", func() {
			kit.SettingRow("Speed", "Slows every spring and tween", func() {
				ui.Slider(g.speedSig, 0.1, 1).Key("speed").Style(s.Width(220)).Label("Motion speed").OnChange(func() {
					g.speed = g.speedSig.Peek()
					design.SetSpeed(float32(g.speed))
				})
			})
		})
		kit.Group("Buttons", func() {
			// Every variant at every size: all pills, icon-only ones circles.
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				for _, h := range []float32{design.ControlSM, design.Control, design.ControlLG, design.ControlXL} {
					h := h
					ui.Row().Key(h).Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						kit.Button("Primary", kit.ButtonOpts{Variant: kit.Primary, Size: h, Icon: icons.Build}).Key("p")
						kit.Button("Secondary", kit.ButtonOpts{Size: h}).Key("s")
						kit.Button("Ghost", kit.ButtonOpts{Variant: kit.Ghost, Size: h}).Key("g")
						kit.Button("Danger", kit.ButtonOpts{Variant: kit.Danger, Size: h}).Key("d")
						kit.Button("Link", kit.ButtonOpts{Variant: kit.Plain, Size: h}).Key("l")
						kit.Button("", kit.ButtonOpts{Variant: kit.Primary, Size: h, Icon: icons.Plus, Tooltip: "Add"}).Key("i")
						kit.Button("", kit.ButtonOpts{Size: h, Icon: icons.More, Tooltip: "More"}).Key("j")
						kit.Button("Disabled", kit.ButtonOpts{Size: h, Disabled: true}).Key("x")
					})
				}
				ui.Row().Key("tb").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					kit.NewPill("New App", "mod+n", false).Key("np")
					kit.NewPill("New App", "mod+n", true).Key("npc")
					kit.ToolbarIcon(icons.More, "More").Key("ti")
					kit.IconButton(icons.Settings, "Settings").Key("ib")
					kit.GlassIcon(icons.Plus, "Add", "", true).Key("gi")
					sel := 0
					kit.PillSegmented(&sel, []kit.PillSegment{{Icon: icons.Grid, Label: "Grid"}, {Icon: icons.List, Label: "List"}}, "View", false)
					kit.Button("Save", kit.ButtonOpts{Variant: kit.Primary, Loading: g.loading}).Key("b6").OnClick(func() {
						g.loading = true
						a.bump()
						go func() {
							time.Sleep(1500 * time.Millisecond)
							a.win.Update(func() { g.loading = false; a.bump() })
						}()
					})
				})
			})
		})
		kit.Group("Controls", func() {
			kit.SettingRow("Switch", "Elastic thumb", func() { kit.Switch(&g.on, "Switch").Key("sw") })
			kit.SettingRow("Checkbox", "Draw-on check", func() { kit.Checkbox(&g.chk, "Checkbox").Key("ck") })
			kit.SettingRow("Segmented", "Gliding indicator", func() {
				kit.Segmented(&g.seg, []string{"One", "Two", "Three"}, false).Key("seg").Label("Segmented")
			})
			kit.SettingRow("Text field", "Focus glow, shake on invalid", func() {
				kit.TextField(&g.text, "Text", kit.FieldOpts{Placeholder: "Type", Invalid: g.invalid}).Key("tf").Style(s.Width(200))
				kit.Checkbox(&g.invalid, "Invalid").Key("inv").OnChange(func() { a.bump() })
			})
			kit.SettingRow("Search", "", func() { kit.SearchField(g.querySig, "Search", nil, 220).Key("sf") })
		})
		kit.Group("Feedback", func() {
			ui.Row().Style(s.Padding(14), s.Gap(14), s.Wrap(true), s.Align(s.Center)).Children(func() {
				kit.StatusPill("Installed", kit.ToneSuccess)
				kit.StatusPill("Update", kit.ToneAccent)
				kit.StatusDot("Verified", kit.ToneSuccess)
				kit.StatusDot("Missing", kit.ToneWarning)
				kit.Spinner(16, p.Accent)
				kit.BuildingSpinner(16, p.Accent)
				kit.ProgressRing(28, 3, g.progress, p.Accent, p.Fill)
				ui.Box().Style(s.Width(160)).Children(func() { kit.ProgressBar(g.progress) })
				kit.Shimmer(80, 14, 7)
				kit.Button("Toast", kit.ButtonOpts{}).Key("toast").OnClick(func() {
					c.ToastAction("Moved to Trash", "Undo", func() {})
				})
				kit.Button("Sheet", kit.ButtonOpts{}).Key("sheet").OnClick(func() {
					g.sheet = true
					a.bump()
				})
			})
			kit.Disclosure(&g.open, "Disclosure", "opens its height").Key("disc").Style(s.Margin(0, 6)).OnClick(func() {
				g.open = !g.open
				a.bump()
			})
			if g.open {
				kit.Reveal(ui.Column().Key("rev").Style(s.Padding(0, 14, 14, 14))).Children(func() {
					kit.Note(icons.Info, "Revealed content grows its height on a spring.", kit.ToneAccent)
				})
			}
		})
		kit.Group("App icons", func() {
			ui.Row().Style(s.Padding(18), s.Gap(22)).Children(func() {
				for i, b := range []kit.BadgeKind{kit.BadgeNone, kit.BadgeUpdate, kit.BadgeWarning, kit.BadgeFailed, kit.BadgeLocked, kit.BadgeDone} {
					ui.Box().Key(i).Style(s.Width(56), s.Height(56)).Children(func() {
						name := templates[i].name
						kit.AppIconOpts(templateIcon(name), name, 56, kit.IconOpts{Shadow: true})
						kit.IconBadge(b, 56)
					})
				}
			})
		})
		kit.Group("Build scene", func() {
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				if g.stageAt.IsZero() {
					g.stageAt = time.Now()
				}
				kit.Segmented(&g.stage, []string{"Validate", "Download", "Assemble", "Sign", "Verify", "Done", "Failed"}, true).Key("stage").Label("Stage").OnChange(func() {
					c.Post(func() {
						g.stageAt = time.Now()
						a.bump()
					})
				})
				st := min(g.stage, kit.SceneDone)
				kit.BuildScene(kit.SceneOpts{Stage: st, StageAt: g.stageAt, Progress: g.progress, Failed: g.stage == 6,
					Icon: templateIcon("Linear"), Name: "Linear", Host: "linear.app", Tint: kit.IconTint(templateIcon("Linear"), "Linear"), Height: 300})
			})
		})
	})
	if g.sheet {
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(v, _ bool) {
			if !v && g.sheet {
				g.sheet = false
				a.bump()
			}
		})
		kit.Sheet(open, 420, func() {
			kit.SheetHeader("A sheet", nil)
			kit.SheetBody("It drops in from under the toolbar on a soft spring, and leaves the same way.")
			closeSheet := func() {
				g.sheet = false
				open.Set(false)
				a.bump()
			}
			kit.SheetFooter("Cancel", "Done", kit.Primary, false, false, closeSheet, closeSheet)
		})
	}
}

// sceneBeats are the build scene's beats held still, for review
// (MYPACK_SCENE_BEAT=1…8): stage, time, progress.
var sceneBeats = []struct {
	name  string
	stage int
	t     float64
	prog  float64
}{
	{"Checking the website", kit.SceneValidate, 1.0, -1},
	{"Getting the app engine", kit.SceneDownload, 1.2, 0.6},
	{"Making it an app", kit.SceneAssemble, 0.55, -1},
	{"Signing", kit.SceneSign, 0.7, -1},
	{"Checking everything", kit.SceneVerify, 0.35, -1},
	{"In the Dock", kit.SceneDone, 2.6, -1},
}

func (a *App) sceneBeat(beat string) {
	p := design.Of()
	i, _ := strconv.Atoi(beat)
	i = min(max(i, 1), len(sceneBeats)) - 1
	b := sceneBeats[i]
	icon := templateIcon("Linear")
	opts := kit.SceneOpts{Stage: b.stage, StageAt: time.Now(), At: b.t, Progress: b.prog, Icon: icon, Name: "Linear", Host: "linear.app",
		Tint: kit.IconTint(icon, "Linear")}
	ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Padding(design.TitleBarH+8, 24, 24, 24), s.Gap(16)).Children(func() {
		ui.Textf("%d · %s", i+1, b.name).Style(s.FontSize(design.FontTitle2), s.FontWeight(s.Weight(design.WeightBold)), s.TextColor(p.Text))
		ui.Row().Style(s.Gap(24), s.Align(s.End)).Children(func() {
			big := opts
			big.Height = 300
			ui.Box().Style(s.Width(400)).Children(func() { kit.BuildScene(big) })
			small := opts
			small.Height = 132
			ui.Box().Style(s.Width(176)).Children(func() { kit.BuildScene(small) })
		})
	})
}
