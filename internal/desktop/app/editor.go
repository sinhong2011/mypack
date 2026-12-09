package app

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/appservice"
	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

// editorState is the Advanced Settings editor for one project (or for the
// pending config on Create when local is true).
type editorState struct {
	projectID string
	cfg       *config.Config
	rev       int64
	local     bool

	dirty    bool
	editSeq  int
	lastEdit time.Time
	saving   bool
	savedAt  time.Time
	saveErr  string
	conflict bool

	query     string
	querySig  *ui.Signal[string]
	statusSig *ui.Signal[uint64]
	onChange  func()
	saveTimer *time.Timer

	search   searchState // the header's search: icon → field
	group    int
	headers  map[string]*ui.Element // accordion rows, for ↑/↓
	openSigs map[string]*ui.Signal[bool] // accordion open, survives bump/search remakes
	newDom   string
	newAllow string
	newHide  string
	cssBuf   string
	jsBuf    string
	nums     map[string]string // number fields' text while being edited
	rtCustom bool              // Runtime version picker is on Custom
	inited   bool
}

func (ed *editorState) querySignal() *ui.Signal[string] {
	if ed.querySig == nil {
		ed.querySig = ui.NewSignal(ed.query)
	}
	return ed.querySig
}

// settingOpenSig is the durable open signal for one Advanced Settings
// group. initial is used only the first time; later toggles keep the
// signal so Reveal and the chevron spring are not remade away.
func (ed *editorState) settingOpenSig(key string, initial bool) *ui.Signal[bool] {
	if ed.openSigs == nil {
		ed.openSigs = map[string]*ui.Signal[bool]{}
	}
	if sig := ed.openSigs[key]; sig != nil {
		return sig
	}
	sig := ui.NewSignal(initial)
	ed.openSigs[key] = sig
	return sig
}

func (ed *editorState) statusSignal() *ui.Signal[uint64] {
	if ed.statusSig == nil {
		ed.statusSig = ui.NewSignal[uint64](0)
	}
	return ed.statusSig
}

func (ed *editorState) bumpStatus() {
	if ed.statusSig != nil {
		ed.statusSig.Set(ed.statusSig.Peek() + 1)
	}
}

func (a *App) editorFor(pr *domain.Project) *editorState {
	ed := a.editors[pr.ID]
	if ed == nil {
		ed = &editorState{projectID: pr.ID, cfg: pr.Config.Clone(), rev: pr.Revision}
		a.editors[pr.ID] = ed
	}
	ed.onChange = func() { a.scheduleAutosave(ed) }
	return ed
}

// syncEditors adopts newer revisions for editors without local edits.
func (a *App) syncEditors() {
	for id, ed := range a.editors {
		pr := a.project(id)
		if pr == nil {
			delete(a.editors, id)
			continue
		}
		if pr.Revision > ed.rev && !ed.dirty && !ed.saving {
			ed.cfg, ed.rev, ed.inited, ed.rtCustom = pr.Config.Clone(), pr.Revision, false, false
		}
	}
}

func (ed *editorState) changed() {
	ed.dirty = true
	ed.editSeq++
	ed.lastEdit = time.Now()
	ed.bumpStatus()
	if ed.onChange != nil {
		ed.onChange()
	}
}

// scheduleAutosave writes after a short pause (spec §9.5 Autosave).
func (a *App) scheduleAutosave(ed *editorState) {
	if ed.local || !ed.dirty || ed.saving || ed.conflict {
		return
	}
	if ed.saveTimer != nil {
		ed.saveTimer.Stop()
	}
	ed.saveTimer = time.AfterFunc(700*time.Millisecond, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if !ed.local && ed.dirty && !ed.saving && !ed.conflict {
				a.saveEditor(ed, false, ed.rev)
			}
		})
	})
}

func (a *App) saveEditor(ed *editorState, confirmIdentity bool, rev int64) {
	if err := ed.cfg.Validate(); err != nil {
		ed.saveErr = validationText(err)
		ed.dirty = false
		ed.bumpStatus()
		return
	}
	ed.saving, ed.saveErr = true, ""
	ed.bumpStatus()
	cfg, seq := ed.cfg.Clone(), ed.editSeq
	var out domain.Project
	a.do(func(ctx context.Context) error {
		var err error
		out, err = a.svc.UpdateProject(ctx, appservice.UpdateRequest{ID: ed.projectID, ExpectedRevision: rev, Config: cfg,
			ConfirmIdentityChange: confirmIdentity, Actor: "gui"})
		return err
	}, func(err error) {
		ed.saving = false
		switch errCode(err) {
		case "":
			ed.rev = out.Revision
			ed.savedAt = time.Now()
			if ed.editSeq == seq {
				ed.dirty = false
			}
		case appservice.CodeRevisionConflict:
			ed.conflict = true
			a.bump()
		case appservice.CodeIdentityChange:
			a.dlg.identity = identityDialog{open: true, ed: ed, newID: cfg.App.Identifier, fromSave: true}
			a.bump()
		default:
			ed.saveErr = friendly(err)
			ed.dirty = false
		}
		ed.bumpStatus()
	})
}

func validationText(err error) string {
	if ve, ok := err.(*config.ValidationError); ok && len(ve.Issues) > 0 {
		return ve.Issues[0].Field + ": " + ve.Issues[0].Message
	}
	return err.Error()
}

// saveIndicator is the quiet save-state pill under the app's name.
func (a *App) saveIndicator(ed *editorState) ui.Element {
	p := design.Of()
	// Plain status text, never a filled pill: a pill reads as a button.
	pill := ui.Row().Style(style.Height(24), style.Gap(6), style.Align(style.Center)).Role(ui.RoleStatus)
	return pill.Children(func() {
		ui.Dynamic(func() {
			ed.statusSignal().Get()
			switch {
			case ed.saveErr != "":
				kit.Glyph(icons.Warning, 13, p.Warning)
				ui.Text(ed.saveErr).Style(style.FontSize(design.FontSmall), style.TextColor(p.Warning), style.SingleLine(true), style.MaxWidth(360))
			case ed.saving || ed.dirty:
				kit.Spinner(12, p.TextTertiary)
				kit.Caption(T("editor.saving"))
			case !ed.savedAt.IsZero():
				kit.Glyph(icons.Check, 13, p.Success)
				kit.Caption(T("editor.saved"))
			default:
				kit.Caption(T("editor.autosave"))
			}
		})
	})
}

func (a *App) conflictBanner(pr *domain.Project, ed *editorState) {
	if !ed.conflict {
		return
	}
	p := design.Of()
	ui.Row().Style(style.Gap(10), style.Padding(10, 14), style.Radius(design.RadiusCard-2), style.Background(p.WarningSoft), style.Align(style.Center)).Children(func() {
		kit.Glyph(icons.Warning, 15, p.Warning)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(T("editor.conflict.title")).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(p.Text))
			ui.Text(T("editor.conflict.body")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary))
		})
		kit.Button(T("editor.conflict.reload"), kit.ButtonOpts{Size: design.ControlSM}).Key("reload").OnClick(func() {
			ed.conflict, ed.dirty = false, false
			ed.cfg, ed.rev, ed.inited = pr.Config.Clone(), pr.Revision, false
			a.reload("projects")
			a.bump()
		})
		kit.Button(T("editor.conflict.keep"), kit.ButtonOpts{Variant: kit.Primary, Size: design.ControlSM}).Key("keep").OnClick(func() {
			ed.conflict = false
			a.bump()
			id := ed.projectID
			a.do(func(ctx context.Context) error {
				cur, err := a.svc.GetProject(ctx, id)
				if err == nil {
					a.win.Update(func() { a.saveEditor(ed, false, cur.Revision) })
				}
				return err
			}, a.toastErr)
		})
	})
}

// ---- declarative settings ---------------------------------------------------------

type setting struct {
	label, desc string
	wide        bool
	hidden      bool // does not apply to the current configuration
	control     func()
}

type settingGroup struct {
	id    string
	title string
	icon  *ui.SVG
	rows  []setting
	// summary is a quiet line of the group's current values; modified
	// reports a change from the recommended defaults; reset restores
	// them for this group only (nil: no reset).
	summary  func() string
	modified func() bool
	reset    func()
}

// settingOrder is the accordion's order, most-used first.
var settingOrder = []string{"window", "webview", "custom", "native", "network", "identity", "runtime", "packaging", "diagnostics"}

func matches(q string, s setting) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return q == "" || strings.Contains(strings.ToLower(s.label), q) || strings.Contains(strings.ToLower(s.desc), q)
}

// settingsEditor renders Advanced Settings as an accordion (§9C.2): one
// full-width row per group (icon, name, a dot when it differs from the
// recommended defaults, a quiet summary of its values, a chevron), opening
// in place; several can be open, remembered per project. Search filters to
// matching settings, opens their groups and marks the matches; clearing
// it restores what was open.
func (a *App) settingsEditor(ed *editorState, pr *domain.Project) {
	p := design.Of()
	if !ed.inited {
		ed.inited = true
		ed.cssBuf, ed.jsBuf = injection(ed.cfg, "css"), injection(ed.cfg, "js")
	}
	groups := a.settingGroups(ed, pr)
	a.describeGroups(ed, groups)
	sort.SliceStable(groups, func(i, j int) bool {
		return slices.Index(settingOrder, groups[i].id) < slices.Index(settingOrder, groups[j].id)
	})
	scope := "create"
	if pr != nil {
		scope = pr.ID
	}
	key := func(gid string) string { return scope + "/" + gid }
	if a.ui.SettingsOpen == nil {
		a.ui.SettingsOpen = map[string]bool{}
	}
	if ed.headers == nil {
		ed.headers = map[string]*ui.Element{}
	}
	q := strings.TrimSpace(ed.query)
	// The same grouped card as the common settings above: each group is a
	// row (icon, name, summary, chevron) and opens in place into its own
	// hairline rows, flush with the card's edge.
	type shownGroup struct {
		g    settingGroup
		rows []setting
	}
	var list []shownGroup
	for _, g := range groups {
		var rows []setting
		for _, r := range g.rows {
			if !r.hidden && matches(q, r) {
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			list = append(list, shownGroup{g, rows})
		}
	}
	shown := make([]string, len(list))
	for i, sg := range list {
		shown[i] = sg.g.id
		if q != "" {
			a.settingHits += len(sg.rows)
		}
	}
	ui.Column().Style(style.Gap(0)).Children(func() {
		if len(list) > 0 {
			kit.Follow(kit.GroupBox().Key("card")).Children(func() {
				for idx, sg := range list {
					idx, g, rows := idx, sg.g, sg.rows
					h := ed.headers[g.id]
					if h == nil {
						h = &ui.Element{}
						ed.headers[g.id] = h
					}
					openSig := ed.settingOpenSig(key(g.id), a.ui.SettingsOpen[key(g.id)])
					// Searching forces every match open without writing the
					// persisted map; otherwise the durable signal decides.
					isOpen := func() bool {
						return strings.TrimSpace(ed.querySignal().Get()) != "" || openSig.Get()
					}
					kit.Follow(ui.Column().Key(g.id)).Children(func() {
						hdr := ui.ButtonBase().Key("h").Label(g.title).Style(
							style.Direction(style.Horizontal), style.Justify(style.Start),
							style.MinHeight(design.Row+4), style.Padding(10, 14), style.Gap(12),
							style.Align(style.Center), style.Cursor(style.CursorPointer),
							style.Hover(style.Background(p.Hover)),
							style.FocusVisible(style.Background(p.Hover)),
							design.Transition(),
						).Role(ui.RoleDisclosure).Expanded(isOpen).FocusRing(false).Ref(h)
						hdr.Children(func() {
							kit.FocusMark(hdr, 0)
							ui.Row().Style(style.Width(20), style.Height(20), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() { kit.Glyph(g.icon, 16, p.TextSecondary) })
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
									ui.Text(g.title).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(p.Text), style.SingleLine(true))
									if g.modified != nil && g.modified() {
										ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(p.Accent)).Label(T("editor.modified"))
									}
								})
								if g.summary != nil {
									if sm := g.summary(); sm != "" {
										ui.Text(sm).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.SingleLine(true), style.MinWidth(0))
									}
								}
							})
							// Spring like kit.Disclosure: survives without bump.
							turn := ui.Spring(func() float32 {
								if isOpen() {
									return 90
								}
								return 0
							})
							kit.Glyph(icons.ChevronRt, 14, p.TextTertiary).Style(
								style.Dynamic(func() style.Attr { return style.Rotate(turn.Get()) }),
							)
						})
						hdr.OnClick(func() {
							// While searching, rows stay forced open; do not
							// toggle or bump (bump would remake the page and
							// discard Reveal / Follow motion).
							if strings.TrimSpace(ed.querySignal().Peek()) != "" {
								return
							}
							next := !openSig.Peek()
							openSig.Set(next)
							a.ui.SettingsOpen[key(g.id)] = next
							a.ui.save()
						})
						// ↑/↓ move between the rows.
						if idx > 0 {
							prevID := shown[idx-1]
							hdr.OnShortcut(0, ui.KeyUp, func() {
								if ph := ed.headers[prevID]; ph != nil && ph.Valid() {
									ph.Focus()
								}
							})
						}
						if idx+1 < len(shown) {
							nextID := shown[idx+1]
							hdr.OnShortcut(0, ui.KeyDown, func() {
								if nh := ed.headers[nextID]; nh != nil && nh.Valid() {
									nh.Focus()
								}
							})
						}
						// Show remounts only this body so kit.Reveal can play;
						// a page-wide bump would throw the animation away.
						ui.Show(isOpen, func() {
							kit.Reveal(ui.Column().Key("body").Style(style.Padding(0, 0, 4, 0), style.BorderColor(p.Divider), style.BorderWidth(0.5, 0, 0, 0)).
								Dividers(style.Rule{Width: 0.5, Color: p.Divider})).Children(func() {
								for k, r := range rows {
									r := r
									row := ui.Column().Key(k)
									row.Children(func() {
										if r.wide {
											kit.SettingBlock(r.label, r.desc, r.control)
										} else {
											kit.SettingRow(r.label, r.desc, r.control)
										}
									})
								}
								if g.reset != nil {
									reset := g.reset
									ui.Show(func() bool { return strings.TrimSpace(ed.querySignal().Get()) == "" }, func() {
										ui.Row().Key("resetrow").Style(style.Padding(6, 8)).Children(func() {
											kit.Button(T("editor.resetGroup"), kit.ButtonOpts{Variant: kit.Ghost, Size: 26}).Key("reset").Style(style.FontWeight(style.Weight(design.WeightRegular))).OnClick(func() {
												reset()
												ed.changed()
												a.bump()
											})
										})
									})
								}
							})
						})
					})
				}
			})
		}
		if q == "" {
			// In a row of its own that follows the card as groups open
			// (the button keeps its quick hover transition).
			kit.Follow(ui.Row().Key("resetallrow").Style(style.Margin(10, 0, 0, 0))).Children(func() {
				kit.Button(T("editor.reset"), kit.ButtonOpts{Variant: kit.Ghost, Size: 26}).Key("resetall").Style(style.FontWeight(style.Weight(design.WeightRegular))).OnClick(func() {
					a.dlg.reset = resetDialog{open: true, ed: ed}
					a.bump()
				})
			})
		}
	})
}

// searchState is the Advanced Settings header's search.
type searchState struct {
	h ui.Element
}

// settingsSearch is the inspector's search, pinned at its top: it filters
// every setting in the column, common and advanced. ⌘F focuses it; Esc
// clears it.
func (a *App) settingsSearch(ed *editorState) {
	s := &ed.search
	qSig := ed.querySignal()
	ui.Watch(qSig.Get, func(v, _ string) {
		ed.query = v
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if s.h.Valid() {
			s.h.Focus()
		}
	})
	kit.SearchField(qSig, T("editor.search"), &s.h, 0).Key("search")
	if s.h.Valid() {
		s.h.OnShortcut(0, ui.KeyEscape, func() {
			ed.query = ""
			qSig.Set("")
		})
	}
}

// searchEmpty is the column's empty state when the search matched nothing.
func (a *App) searchEmpty() {
	if a.settingsQ != "" && a.settingHits == 0 {
		kit.EmptyState(icons.Search, T("editor.noResults"), "", nil)
	}
}

// describeGroups gives the groups their summaries, default checks and
// resets, against a fresh config with the recommended defaults.
func (a *App) describeGroups(ed *editorState, groups []settingGroup) {
	cfg := ed.cfg
	def := config.New(cfg.App.Name, cfg.App.Source, a.host)
	for i := range groups {
		g := &groups[i]
		switch g.id {
		case "window":
			g.summary = func() string {
				w := cfg.Window
				tb := map[string]string{tbStandard: T("look.titleBar.standard"), tbSeamless: T("look.titleBar.seamless"), tbGlass: T("look.titleBar.glass")}[titleBarKind(w.TitleBarStyle)]
				ap := map[string]string{"": T("appearance.system"), "system": T("appearance.system"), "light": T("appearance.light"), "dark": T("appearance.dark")}[w.DarkMode]
				size := fmt.Sprintf("%d × %d", w.Width, w.Height)
				if w.Maximized {
					size = T("look.size.fullScreen")
				}
				parts := []string{tb, ap, size}
				if !titleBarApplies(cfg) {
					parts = parts[1:]
				}
				return strings.Join(parts, " · ")
			}
			g.modified = func() bool { return !reflect.DeepEqual(cfg.Window, def.Window) }
			g.reset = func() { cfg.Window = def.Window }
		case "webview":
			g.summary = func() string {
				ua := map[string]string{config.UAPresetSafari: "Safari", config.UAPresetChrome: "Chrome", config.UAPresetEdge: "Edge",
					config.UAPresetFirefox: "Firefox", config.UAPresetMobileSafari: T("set.userAgent.mobileSafari"),
					config.UAPresetCustom: T("set.userAgent.custom")}[cfg.WebView.EffectiveUAPreset()]
				links := T("editor.sum.linksBrowser")
				if e := cfg.WebView.Navigation.ExternalByDefault; e != nil && !*e {
					links = T("editor.sum.linksApp")
				}
				return T("editor.sum.ua", "ua", ua) + " · " + links
			}
			g.modified = func() bool {
				a, b := cfg.WebView, def.WebView
				a.Injections, b.Injections = nil, nil
				return !reflect.DeepEqual(a, b)
			}
			g.reset = func() {
				inj := cfg.WebView.Injections
				cfg.WebView = def.WebView
				cfg.WebView.Injections = inj
			}
		case "custom":
			g.summary = func() string {
				var parts []string
				if injection(cfg, "css") != "" {
					parts = append(parts, "CSS")
				}
				if injection(cfg, "js") != "" {
					parts = append(parts, "JavaScript")
				}
				if len(parts) == 0 {
					return T("editor.sum.none")
				}
				return strings.Join(parts, " · ")
			}
			g.modified = func() bool { return len(cfg.WebView.Injections) > 0 }
			g.reset = func() { cfg.WebView.Injections, ed.cssBuf, ed.jsBuf = nil, "", "" }
		case "native":
			g.summary = func() string {
				n := map[string]string{"allow": T("look.notifications.allow"), "ask": T("look.notifications.ask"), "deny": T("look.notifications.off")}[cfg.Native.NotificationsMode()]
				parts := []string{T("editor.sum.notifications", "mode", n)}
				if cfg.Native.Tray {
					parts = append(parts, T("editor.sum.menuBar"))
				}
				return strings.Join(parts, " · ")
			}
			g.modified = func() bool { return !reflect.DeepEqual(cfg.Native, def.Native) }
			g.reset = func() { cfg.Native = def.Native; cfg.Window.HideOnClose = def.Window.HideOnClose }
		case "network":
			g.summary = func() string {
				if cfg.Network.Proxy != "" {
					return T("editor.sum.proxy", "proxy", cfg.Network.Proxy)
				}
				return T("editor.sum.direct")
			}
			g.modified = func() bool { return !reflect.DeepEqual(cfg.Network, def.Network) }
			g.reset = func() { cfg.Network = def.Network }
		case "identity":
			g.summary = func() string { return cfg.App.Identifier + " · " + cfg.App.Version }
		case "runtime":
			g.summary = func() string { return T("editor.sum.runtime", "version", cfg.Runtime.Version) }
			g.modified = func() bool { return cfg.Runtime.Version != def.Runtime.Version }
			g.reset = func() { cfg.Runtime = def.Runtime; ed.rtCustom = false }
		}
	}
}

func injection(cfg *config.Config, typ string) string {
	for _, in := range cfg.WebView.Injections {
		if in.Type == typ && in.Path == "" {
			return in.Content
		}
	}
	return ""
}

func setInjection(cfg *config.Config, typ, content string) {
	var out []config.Injection
	for _, in := range cfg.WebView.Injections {
		if in.Type == typ && in.Path == "" {
			continue
		}
		out = append(out, in)
	}
	if strings.TrimSpace(content) != "" {
		out = append(out, config.Injection{Type: typ, Content: content})
	}
	cfg.WebView.Injections = out
}

// runtimeVersionPicker is the Advanced Settings runtime control: every
// published version, a Custom field for any other pin, and a note when the
// current settings need a newer runtime than the one chosen.
func (a *App) runtimeVersionPicker(ed *editorState) {
	p := design.Of()
	cfg := ed.cfg
	listed := runtimeVersionOptions(a.runtimes, cfg.Runtime.Version, config.DefaultRuntimeVersion)
	known := make(map[string]bool, len(listed))
	for _, o := range listed {
		known[o.Value] = true
	}
	opts := append(append([]kit.Option(nil), listed...), kit.Option{Value: runtimeCustomValue, Label: T("set.runtime.custom")})
	// display is what the pop-up shows; cfg.Runtime.Version stays the pin
	// (including while Custom is open and the user types).
	display := cfg.Runtime.Version
	if ed.rtCustom || !known[display] {
		display = runtimeCustomValue
	}
	wasCustom := display == runtimeCustomValue
	kit.PopUp(&display, opts, T("set.runtime")).Key("rt").Style(style.Width(240)).OnChange(func() {
		nowCustom := display == runtimeCustomValue
		ed.rtCustom = nowCustom
		if nowCustom {
			if !wasCustom {
				a.bump() // reveal the custom field
			}
			return
		}
		if cfg.Runtime.Version != display {
			cfg.Runtime.Version = display
			ed.changed()
		}
		if wasCustom {
			a.bump() // hide the custom field
		}
		// Picking another published version: no bump. The Select already
		// shows it; statusSignal refreshes the save pill; bump would remake
		// the inspector and was snapping the choice back on a stale redraw.
	})
	if display == runtimeCustomValue {
		ver := strings.TrimSpace(cfg.Runtime.Version)
		bad := !runtimeVerRe.MatchString(ver)
		kit.TextField(&cfg.Runtime.Version, T("set.runtime"), kit.FieldOpts{
			Placeholder: config.DefaultRuntimeVersion, Invalid: bad, Mono: true,
		}).Key("rt-custom").Style(style.Width(240)).OnChange(func() {
			ed.changed()
		})
		if bad {
			ui.Text(T("set.runtime.invalid")).Style(style.FontSize(design.FontSmall), style.TextColor(p.Danger))
		}
	}
	if min := cfg.MinRuntime(); min != "" && runtimeVerRe.MatchString(strings.TrimSpace(cfg.Runtime.Version)) && !config.RuntimeAtLeast(cfg.Runtime.Version, min) {
		ui.Text(T("set.runtime.min", "version", min)).Style(style.FontSize(design.FontSmall), style.TextColor(p.Warning))
	}
}

var sizePresets = []struct {
	id   string
	w, h int
}{{"compact", 1000, 700}, {"standard", 1200, 780}, {"large", 1440, 900}}

func (a *App) settingGroups(ed *editorState, pr *domain.Project) []settingGroup {
	c := ui.Current()
	p := design.Of()
	cfg := ed.cfg
	sw := func(key string, v *bool, label string) {
		kit.Switch(v, label).Key(key).OnChange(func() {
			ed.changed()
		})
	}
	text := func(key string, v *string, label, placeholder string, width float32) {
		kit.TextField(v, label, kit.FieldOpts{Placeholder: placeholder}).Key(key).Style(style.Width(width)).OnChange(func() {
			ed.changed()
		})
	}
	sel := func(key string, v *string, opts []kit.Option, label string, width float32) {
		kit.PopUp(v, opts, label).Key(key).Style(style.Width(width)).OnChange(func() {
			ed.changed()
		})
	}
	// num is a compact numeric field (no stepper buttons): typing applies
	// as soon as the text is a whole number in range; anything else is
	// kept as typed and marked invalid until it is fixed.
	num := func(key string, v *int, lo, hi float64, onValid ...func()) {
		if ed.nums == nil {
			ed.nums = map[string]string{}
		}
		buf, ok := ed.nums[key]
		if !ok || (buf != strconv.Itoa(*v) && validInt(buf, lo, hi)) {
			buf = strconv.Itoa(*v)
		}
		bad := !validInt(buf, lo, hi)
		kit.TextField(&buf, T("set.dimensions"), kit.FieldOpts{Invalid: bad}).Key(key).Style(style.Width(72)).OnChange(func() {
			ed.nums[key] = buf
			if validInt(buf, lo, hi) {
				n, _ := strconv.Atoi(strings.TrimSpace(buf))
				if n != *v {
					*v = n
					ed.changed()
					for _, fn := range onValid {
						fn()
					}
				}
			}
		})
	}

	// Identity & Version.
	identity := settingGroup{id: "identity", title: T("group.identity"), icon: icons.Package, rows: []setting{
		{label: T("set.name"), desc: T("set.name.desc"), control: func() { text("name", &cfg.App.Name, T("set.name"), T("set.name"), 240) }},
		{label: T("set.title"), desc: T("set.title.desc"), control: func() { text("title", &cfg.App.Title, T("set.title"), cfg.App.Name, 240) }},
		{label: T("set.version"), control: func() { text("version", &cfg.App.Version, T("set.version"), "1.0.0", 120) }},
		{label: T("set.identifier"), desc: T("set.identifier.desc"), control: func() {
			kit.Mono(cfg.App.Identifier).Style(style.SingleLine(true), style.MaxWidth(260))
			if !ed.local {
				kit.Button(T("set.identifier.change"), kit.ButtonOpts{Size: design.ControlSM}).Key("chid").OnClick(func() {
					a.dlg.identity = identityDialog{open: true, ed: ed, newID: cfg.App.Identifier}
					a.bump()
				})
			}
		}},
		{label: T("set.executable"), desc: T("set.executable.desc"), control: func() {
			kit.Mono(config.ExecutableName(cfg.App.Name))
		}},
	}}

	// Runtime & Compatibility: every published version, plus Custom to type one.
	webview := map[string]string{"darwin": "WKWebView (WebKit)", "windows": "WebView2 (Edge)", "linux": "WebKitGTK"}[a.host.OS]
	runtimeG := settingGroup{id: "runtime", title: T("group.runtime"), icon: icons.Runtimes, rows: []setting{
		{label: T("set.runtime"), desc: T("set.runtime.desc"), wide: true, control: func() { a.runtimeVersionPicker(ed) }},
		{label: T("set.webview"), desc: T("set.webview.desc"), control: func() { kit.Secondary(webview) }},
		{label: T("set.minOS"), control: func() {
			kit.Secondary(map[string]string{"darwin": "macOS 12", "windows": "Windows 10", "linux": "glibc 2.31"}[a.host.OS])
		}},
	}}

	// Window & Appearance.
	zoomOpts := []kit.Option{}
	for _, z := range []int{80, 90, 100, 110, 125, 150} {
		zoomOpts = append(zoomOpts, kit.Option{Value: strconv.Itoa(z), Label: fmt.Sprintf("%d%%", z)})
	}
	windowG := settingGroup{id: "window", title: T("group.window"), icon: icons.Window, rows: []setting{
		{label: T("set.dimensions"), control: func() {
			num("w", &cfg.Window.Width, 320, 7680)
			kit.Caption("×")
			num("h", &cfg.Window.Height, 240, 4320)
			kit.Caption("pt")
		}},
		{label: T("set.panelSize"), desc: T("set.panelSize.desc"), hidden: cfg.Window.EffectiveMode() == config.ModeWindow, control: func() {
			pw, ph := cfg.Window.PanelSize()
			syncPanel := func() {
				cfg.Window.PanelWidth, cfg.Window.PanelHeight = pw, ph
				if pw == config.DefaultPanelWidth && ph == config.DefaultPanelHeight {
					cfg.Window.PanelWidth, cfg.Window.PanelHeight = 0, 0 // the default is never written
				}
			}
			num("pw", &pw, 240, 1600, syncPanel)
			kit.Caption("×")
			num("ph", &ph, 240, 1600, syncPanel)
			kit.Caption("pt")
		}},
		{label: T("set.sidebarEdge"), hidden: cfg.Window.EffectiveMode() != config.ModeSidebar, control: func() {
			v := cfg.Window.EffectiveSidebarEdge()
			kit.PopUp(&v, []kit.Option{{Value: config.EdgeLeft, Label: T("set.sidebarEdge.left")}, {Value: config.EdgeRight, Label: T("set.sidebarEdge.right")}}, T("set.sidebarEdge")).Key("sb-edge").Style(style.Width(100)).OnChange(func() {
				cfg.Window.SidebarEdge = v
				if v == config.EdgeRight {
					cfg.Window.SidebarEdge = "" // the default is never written
				}
				ed.changed()
			})
		}},
		{label: T("set.sidebarAutoHide"), desc: T("set.sidebarAutoHide.desc"), hidden: cfg.Window.EffectiveMode() != config.ModeSidebar, control: func() {
			sw("sb-ah", &cfg.Window.SidebarAutoHide, T("set.sidebarAutoHide"))
		}},
		{label: T("set.minSize"), control: func() {
			num("mw", &cfg.Window.MinWidth, 0, 7680)
			kit.Caption("×")
			num("mh", &cfg.Window.MinHeight, 0, 4320)
			kit.Caption("pt")
		}},
		{label: T("set.zoom"), control: func() {
			z := strconv.Itoa(cfg.Window.Zoom)
			kit.PopUp(&z, zoomOpts, T("set.zoom")).Key("zoom").Style(style.Width(100)).OnChange(func() {
				cfg.Window.Zoom, _ = strconv.Atoi(z)
				ed.changed()
			})
		}},
		{label: T("set.alwaysOnTop"), control: func() { sw("aot", &cfg.Window.AlwaysOnTop, T("set.alwaysOnTop")) }},
		{label: T("set.fullscreen"), control: func() { sw("fs", &cfg.Window.Fullscreen, T("set.fullscreen")) }},
	}}

	// WebView & Navigation.
	regexErr := ""
	if r := cfg.WebView.Navigation.InternalURLRegex; r != "" {
		if _, err := regexp.Compile(r); err != nil {
			regexErr = T("set.regex.invalid")
		}
	}
	webG := settingGroup{id: "webview", title: T("group.webview"), icon: icons.Globe, rows: []setting{
		{label: T("set.safeDomains"), desc: T("set.safeDomains.desc"), wide: true, control: func() { a.domainList(ed) }},
		{label: T("set.regex"), desc: T("set.regex.desc"), wide: true, control: func() {
			kit.TextField(&cfg.WebView.Navigation.InternalURLRegex, T("set.regex"), kit.FieldOpts{Placeholder: `^https://(www\.)?example\.com/`, Invalid: regexErr != "", Mono: true}).Key("regex").OnChange(func() {
				ed.changed()
			})
			if regexErr != "" {
				ui.Text(regexErr).Style(style.FontSize(design.FontSmall), style.TextColor(p.Danger))
			}
		}},
		{label: T("set.popups"), control: func() {
			sel("popups", &cfg.WebView.Navigation.Popups, []kit.Option{{Value: "internal", Label: T("set.popups.internal")},
				{Value: "external", Label: T("set.popups.external")}, {Value: "block", Label: T("set.popups.block")}}, T("set.popups"), 220)
		}},
		{label: T("set.userAgent"), desc: T("set.userAgent.desc"), wide: true, control: func() {
			// A preset by default; Custom shows the text field.
			preset := cfg.WebView.EffectiveUAPreset()
			v := preset
			kit.PopUp(&v, []kit.Option{{Value: config.UAPresetSafari, Label: "Safari"}, {Value: config.UAPresetChrome, Label: "Chrome"},
				{Value: config.UAPresetEdge, Label: "Edge"}, {Value: config.UAPresetFirefox, Label: "Firefox"},
				{Value: config.UAPresetMobileSafari, Label: T("set.userAgent.mobileSafari")}, {Value: config.UAPresetCustom, Label: T("set.userAgent.custom")}},
				T("set.userAgent")).Key("uap").Style(style.Width(200)).OnChange(func() {
				cfg.WebView.UserAgentPreset = v
				if v != config.UAPresetCustom {
					cfg.WebView.UserAgent = ""
				}
				ed.changed()
				a.bump()
			})
			if v == config.UAPresetCustom {
				kit.TextField(&cfg.WebView.UserAgent, T("set.userAgent"), kit.FieldOpts{Placeholder: T("set.userAgent.placeholder")}).Key("ua").OnChange(func() {
					ed.changed()
				})
			}
		}},
		{label: T("set.restore"), desc: T("set.restore.desc"), control: func() { sw("restore", &cfg.WebView.RestoreLastURL, T("set.restore")) }},
		{label: T("set.find"), control: func() { sw("find", &cfg.WebView.FindInPage, T("set.find")) }},
	}}

	// Network & Privacy.
	netG := settingGroup{id: "network", title: T("group.network"), icon: icons.Network, rows: []setting{
		{label: T("set.proxy"), desc: T("set.proxy.desc"), control: func() { text("proxy", &cfg.Network.Proxy, T("set.proxy"), "http://127.0.0.1:7890", 240) }},
		{label: T("set.basicAuth"), desc: T("set.basicAuth.desc"), control: func() {
			text("bau", &cfg.Network.BasicAuthUser, T("set.basicAuth"), T("set.basicAuth.placeholder"), 200)
		}},
		{label: T("set.blockTrackers"), desc: T("set.blockTrackers.desc"), control: func() {
			on := cfg.WebView.Blocking != nil && cfg.WebView.Blocking.Trackers
			kit.Switch(&on, T("set.blockTrackers")).Key("bt").OnChange(func() {
				ensureBlocking(cfg).Trackers = on
				tidyBlocking(cfg)
				ed.changed()
				a.bump()
			})
		}},
		{label: T("set.blockBanners"), desc: T("set.blockBanners.desc"), control: func() {
			on := cfg.WebView.Blocking != nil && cfg.WebView.Blocking.CookieBanners
			kit.Switch(&on, T("set.blockBanners")).Key("bb").OnChange(func() {
				ensureBlocking(cfg).CookieBanners = on
				tidyBlocking(cfg)
				ed.changed()
				a.bump()
			})
		}},
		{label: T("set.blockAllow"), desc: T("set.blockAllow.desc"), wide: true, hidden: cfg.WebView.Blocking == nil || !(cfg.WebView.Blocking.Trackers || cfg.WebView.Blocking.CookieBanners), control: func() {
			b := ensureBlocking(cfg)
			chipList(&b.Allow, &ed.newAllow, T("set.blockAllow.add"), false, config.NormalizeAllowDomain, func() { tidyBlocking(cfg); ed.changed(); a.bump() })
			tidyBlocking(cfg)
		}},
		{label: T("set.downloads"), desc: T("set.downloads.desc"), control: func() {
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ph := a.settings.DownloadDir
					if ph == "" {
						ph = "~/Downloads"
					}
					kit.TextField(&cfg.Network.DownloadDirectory, T("set.downloads"), kit.FieldOpts{Placeholder: ph}).Key("dl").Style(style.Width(200)).OnChange(func() {
						ed.changed()
					})
					kit.Button(T("common.choose"), kit.ButtonOpts{}).Key("dlc").OnClick(func() {
						go func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Directory: true, CreateDirectories: true})
							if err == nil && len(paths) > 0 {
								a.win.Update(func() { cfg.Network.DownloadDirectory = paths[0]; ed.changed(); a.bump() })
							}
						}()
					})
				})
				resolved, ok := downloadFolderStatus(cfg.Network.DownloadDirectory)
				switch {
				case cfg.Network.DownloadDirectory == "":
					if a.settings.DownloadDir != "" {
						kit.Caption(T("set.downloads.rebuild", "path", shortPath(a.settings.DownloadDir)))
					} else {
						kit.Caption(T("set.downloads.system"))
					}
				case !ok:
					ui.Text(T("set.downloads.unusable")).Style(style.FontSize(design.FontSmall), style.TextColor(p.Danger))
				default:
					kit.Caption(T("set.downloads.using", "path", shortPath(resolved)))
				}
			})
		}},
	}}

	// Customization.
	custG := settingGroup{id: "custom", title: T("group.custom"), icon: icons.Code, rows: []setting{
		{label: T("set.css"), desc: T("set.css.desc"), wide: true, control: func() {
			cssSig := ui.NewSignal(ed.cssBuf)
			ui.TextArea(cssSig).Placeholder("/* body { font-size: 15px } */").Lines(3, 10).Key("css").Style(style.Font(kit.MonoFont), style.FontSize(12), style.Radius(design.RadiusControl)).Label(T("set.css")).OnChange(func() {
				ed.cssBuf = cssSig.Peek()
				setInjection(cfg, "css", ed.cssBuf)
				ed.changed()
			})
		}},
		{label: T("set.hide"), desc: T("set.hide.desc"), wide: true, control: func() {
			b := ensureBlocking(cfg)
			chipList(&b.Hide, &ed.newHide, T("set.hide.add"), true, cssSelector, func() { tidyBlocking(cfg); ed.changed(); a.bump() })
			tidyBlocking(cfg)
		}},
		{label: T("set.js"), desc: T("set.js.desc"), wide: true, control: func() {
			ui.Text(T("set.js.risk")).Style(style.FontSize(design.FontCaption), style.TextColor(p.TextTertiary))
			jsSig := ui.NewSignal(ed.jsBuf)
			ui.TextArea(jsSig).Placeholder("// document.title = 'Hello'").Lines(3, 10).Key("js").Style(style.Font(kit.MonoFont), style.FontSize(12), style.Radius(design.RadiusControl)).Label(T("set.js")).OnChange(func() {
				ed.jsBuf = jsSig.Peek()
				setInjection(cfg, "js", ed.jsBuf)
				ed.changed()
			})
		}},
	}}

	// Native.
	nativeG := settingGroup{id: "native", title: T("group.native"), icon: icons.Layers, rows: []setting{
		{label: T("set.startTray"), desc: T("set.startTray.desc"), control: func() {
			if !cfg.Native.Tray {
				cfg.Native.StartToTray = false
			}
			kit.Switch(&cfg.Native.StartToTray, T("set.startTray")).Key("st").Disabled(!cfg.Native.Tray).OnChange(func() {
				ed.changed()
			})
		}},
		{label: T("set.shortcut"), desc: T("set.shortcut.desc"), control: func() { text("gs", &cfg.Native.GlobalShortcut, T("set.shortcut"), "CmdOrCtrl+Shift+Space", 200) }},
		{label: T("set.linkRouting"), desc: T("set.linkRouting.desc"), control: func() {
			on := cfg.Native.LinkRoutingEnabled()
			kit.Switch(&on, T("set.linkRouting")).Key("lr").OnChange(func() {
				if on {
					cfg.Native.LinkRouting = nil
				} else {
					off := false
					cfg.Native.LinkRouting = &off
				}
				ed.changed()
			})
		}},
		{label: T("set.camera"), desc: T("set.camera.desc"), control: func() { sw("cam", &cfg.Native.Camera, T("set.camera")) }},
		{label: T("set.mic"), desc: T("set.mic.desc"), control: func() { sw("mic", &cfg.Native.Microphone, T("set.mic")) }},
		{label: T("set.dragDrop"), control: func() { sw("dd", &cfg.Native.DragDrop, T("set.dragDrop")) }},
	}}

	// Packaging.
	packG := settingGroup{id: "packaging", title: T("group.packaging"), icon: icons.Package, rows: []setting{
		// Create picks platforms under Build for, which wins at build time.
		{label: T("set.targets"), desc: T("set.targets.desc"), wide: true, hidden: ed.local, control: func() { a.targetEditor(ed) }},
		{label: T("set.output"), desc: T("set.output.desc"), control: func() { kit.Mono(shortPath(a.settings.OutputDir)) }},
	}}

	groups := []settingGroup{identity, runtimeG, windowG, webG, netG, custG, nativeG, packG}

	// Diagnostics (projects only).
	if pr != nil {
		diag := settingGroup{id: "diagnostics", title: T("group.diagnostics"), icon: icons.Stethoscope, rows: []setting{
			{label: T("set.diag.config"), desc: T("set.diag.config.desc"), control: func() {
				kit.Button(T("common.copy"), kit.ButtonOpts{Size: design.ControlSM, Icon: icons.Copy}).Key("cc").OnClick(func() {
					b, _ := cfg.Marshal()
					c.Clipboard().SetText(string(b))
					a.toast(T("set.diag.copied"), "", 1)
				})
				kit.Button(T("action.export"), kit.ButtonOpts{Size: design.ControlSM}).Key("ex").OnClick(func() {
					a.exportProjectConfig(pr.ID, pr.Config.App.Name)
				})
			}},
			{label: T("set.diag.revision"), control: func() { kit.Mono(fmt.Sprintf("rev %d · %s", ed.rev, pr.ID)) }},
			{label: T("set.diag.profile"), desc: T("set.diag.profile.desc"), control: func() { kit.Mono(cfg.App.ProfileID).Style(style.SingleLine(true), style.MaxWidth(280)) }},
			{label: T("set.diag.lastBuild"), control: func() {
				if j := a.latestJob(pr.ID); j != nil {
					kit.Secondary(stageLabel(*j) + " · " + ago(j.CreatedAt))
					kit.Button(T("build.viewLog"), kit.ButtonOpts{Size: design.ControlSM}).Key("vl").OnClick(func() {
						a.projTab = 0
						a.watch[pr.ID] = j.ID
						a.logOpen[j.ID] = true
						a.bump()
					})
				} else {
					kit.Caption(T("set.diag.never"))
				}
			}},
		}}
		groups = append(groups, diag)
	}
	return groups
}

func (a *App) domainList(ed *editorState) {
	p := design.Of()
	nav := &ed.cfg.WebView.Navigation
	domEmpty := ui.NewSignal(strings.TrimSpace(ed.newDom) == "")
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
			for i, d := range nav.SafeDomains {
				idx := i
				ui.Row().Key(d).Style(style.Height(26), style.Padding(0, 4, 0, 10), style.Gap(4), style.Align(style.Center), style.Radius(13), style.Background(p.Hover)).Children(func() {
					ui.Text(d).Style(style.FontSize(design.FontSmall), style.TextColor(p.Text))
					x := ui.ButtonBase().Label(T("common.remove")+" "+d).Style(
						style.Width(18), style.Height(18), style.Radius(9),
						style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
						style.Hover(style.Background(p.Pressed)),
					)
					x.Children(func() { kit.Glyph(icons.Close, 11, p.TextSecondary) })
					x.OnClick(func() {
						nav.SafeDomains = append(nav.SafeDomains[:idx:idx], nav.SafeDomains[idx+1:]...)
						ed.changed()
						a.bump()
					})
				})
			}
		})
		add := func() {
			d := strings.ToLower(strings.TrimSpace(ed.newDom))
			d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
			d = strings.TrimSuffix(d, "/")
			if d == "" {
				return
			}
			for _, x := range nav.SafeDomains {
				if x == d {
					ed.newDom = ""
					domEmpty.Set(true)
					a.bump()
					return
				}
			}
			nav.SafeDomains = append(nav.SafeDomains, d)
			ed.newDom = ""
			domEmpty.Set(true)
			ed.changed()
			a.bump()
		}
		ui.Row().Style(style.Gap(8)).Children(func() {
			kit.TextField(&ed.newDom, T("set.safeDomains.add"), kit.FieldOpts{Placeholder: T("set.safeDomains.add"), OnSubmit: add}).Key("newdom").Style(style.Grow(1)).OnChange(func() {
				domEmpty.Set(strings.TrimSpace(ed.newDom) == "")
			})
			ui.Dynamic(func() {
				kit.Button(T("common.add"), kit.ButtonOpts{Disabled: domEmpty.Get()}).Key("adddom").OnClick(add)
			})
		})
	})
}

func (a *App) targetEditor(ed *editorState) {
	p := design.Of()
	all := append([]config.Target{config.DefaultTarget(a.host)}, otherTargets(a.host)...)
	has := func(t config.Target) int {
		for i, x := range ed.cfg.Build.Targets {
			if x.OS == t.OS && x.Arch == t.Arch {
				return i
			}
		}
		return -1
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		for _, t := range all {
			t := t
			i := has(t)
			unsupported := t.OS == "darwin" && a.host.OS != "darwin"
			label := targetLabel(t)
			if t.OS == a.host.OS && t.Arch == a.host.Arch {
				label = thisDevice(a.host)
			}
			ui.Row().Key(t.Key()).Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				on := i >= 0
				kit.Checkbox(&on, label).Disabled(unsupported).OnChange(func() {
					if on {
						ed.cfg.Build.Targets = append(ed.cfg.Build.Targets, t)
					} else if cur := has(t); cur >= 0 && len(ed.cfg.Build.Targets) > 1 {
						ed.cfg.Build.Targets = append(ed.cfg.Build.Targets[:cur:cur], ed.cfg.Build.Targets[cur+1:]...)
					}
					ed.changed()
					a.bump()
				})
				ui.Spacer()
				reason := map[string]string{"darwin": T("target.reason.darwin"), "windows": T("target.reason.windows"), "linux": T("target.reason.linux")}[t.OS]
				if unsupported {
					reason = T("target.needsMac")
				}
				ui.Text(reason).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextTertiary), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
			})
		}
	})
}

// validInt reports whether s is a whole number within [lo, hi].
func validInt(s string, lo, hi float64) bool {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil && float64(n) >= lo && float64(n) <= hi
}
