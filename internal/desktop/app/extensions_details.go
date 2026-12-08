package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/catalog"
	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/runtime/userscript"
)

// The details sheet: everything about one extension, and where it is
// managed (on/off, which apps it runs in, update, remove). It opens from an
// installed row or a hub card; a hub entry that is not installed shows what
// the hub says about it and Install.

type extDetail struct {
	open          bool
	id            string // installed entry id ("" when not installed)
	hubURL        string // hub entry URL ("" when not from the hub)
	confirmRemove bool
	pickApps      bool // "Selected apps" is chosen, even before an app is ticked
}

func (a *App) openExtDetail(id, hubURL string) {
	a.ext.detail = extDetail{open: true, id: id, hubURL: hubURL}
	if e := a.installedByID(id); e != nil && len(e.Apps) > 0 {
		a.ext.detail.pickApps = true
	}
	a.bump()
}

func (a *App) installedByID(id string) *userscript.Entry {
	if id == "" {
		return nil
	}
	for i := range a.ext.installed {
		if a.ext.installed[i].ID == id {
			return &a.ext.installed[i]
		}
	}
	return nil
}

func (a *App) hubByURL(u string) *catalog.Script {
	for i := range a.ext.hub {
		if a.ext.hub[i].URL == u {
			return &a.ext.hub[i]
		}
	}
	return nil
}

// hubFor finds the hub entry an installed script came from.
func (a *App) hubFor(e userscript.Entry) *catalog.Script {
	for i, s := range a.ext.hub {
		if s.URL == e.SourceURL || strings.EqualFold(s.Name, e.Name) {
			return &a.ext.hub[i]
		}
	}
	return nil
}

// extApp is an app the scope picker offers.
type extApp struct {
	id, name string
	icon     []byte
}

// scopeApps lists the Library's apps by identifier, plus identifiers in
// the scope that are no longer in the Library (so they can be unticked).
func (a *App) scopeApps(scope []string) []extApp {
	var out []extApp
	seen := map[string]bool{}
	for _, pr := range a.projects {
		id := pr.Config.App.Identifier
		if id == "" || seen[strings.ToLower(id)] {
			continue
		}
		seen[strings.ToLower(id)] = true
		out = append(out, extApp{id: id, name: pr.Config.App.Name, icon: pr.IconPNG})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
	for _, id := range scope {
		if !seen[strings.ToLower(id)] {
			out = append(out, extApp{id: id, name: id})
		}
	}
	return out
}

func (a *App) setExtApps(id string, apps []string) {
	if _, err := a.extStore().SetApps(id, apps); err != nil {
		a.toastErr(err)
	}
	a.reloadInstalledExtensions()
	a.bump()
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// grantLines says in words what a script may use.
func grantLines(m userscript.Meta) []string {
	g := m.Grants()
	var can []string
	if g["values"] {
		can = append(can, T("ext.grant.values"))
	}
	if g["setclipboard"] {
		can = append(can, T("ext.grant.clipboard"))
	}
	if g["xmlhttprequest"] {
		to := strings.Join(m.Connect, ", ")
		if to == "" {
			to = T("ext.grant.self")
		}
		if len(m.Connect) == 1 && m.Connect[0] == "*" {
			to = T("ext.sites.all")
		}
		can = append(can, T("ext.grant.requests", "hosts", to))
	}
	if len(can) == 0 {
		can = append(can, T("ext.grant.none"))
	}
	return can
}

func (a *App) extDetailSheet() {
	d := &a.ext.detail
	if !d.open {
		return
	}
	e := a.installedByID(d.id)
	hub := a.hubByURL(d.hubURL)
	if e != nil && hub == nil {
		hub = a.hubFor(*e)
	}
	if e == nil && hub == nil {
		d.open = false // removed meanwhile
		return
	}
	var m userscript.Meta
	if e != nil {
		m = a.ext.metas[e.ID]
	}
	name, desc := m.Name, m.Description
	if name == "" && e != nil {
		name = e.Name
	}
	if hub != nil {
		if name == "" {
			name = hub.Name
		}
		if desc == "" {
			desc = hub.Description
		}
	}
	p := design.Of()
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(v, _ bool) {
		if !v && d.open {
			d.open = false
			a.bump()
		}
	})
	kit.Sheet(open, 560, func() {
		// Header: icon, name, version · author, status.
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			kit.Placeholder(name, 48)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(name).Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(p.Text), style.LetterSpacing(design.TrackTitle), style.SingleLine(true)).Role(ui.RoleHeading)

				var sub []string
				if m.Version != "" {
					sub = append(sub, T("ext.detail.version", "v", m.Version))
				}
				author := m.Author
				if author == "" && hub != nil {
					author = hub.Author
				}
				if author != "" {
					sub = append(sub, author)
				}
				if len(sub) > 0 {
					ui.Text(strings.Join(sub, " · ")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.SingleLine(true))
				}
			})
			// Whether it is on is the switch below; no pill repeats it.
		})
		// What it is and where it comes from stay in view, above the
		// scrolling part (the sheet's focus scrolls to its first switch).
		if desc != "" {
			kit.SheetBody(desc)
		}
		if e != nil && e.Edited {
			kit.Note(icons.Edit, T("ext.detail.edited"), kit.ToneAccent)
		} else if hub != nil && (e == nil || a.extVerified(*e)) {
			kit.Note(icons.Shield, T("ext.review.reviewed"), kit.ToneNeutral)
		} else if hub != nil {
			kit.Note(icons.Refresh, T("ext.detail.behindHub"), kit.ToneAccent)
		} else if e != nil {
			kit.Note(icons.Warning, T("ext.detail.unreviewed"), kit.ToneWarning)
		}
		ui.ScrollView().Style(style.MaxHeight(440)).Children(func() {
			ui.Column().Style(style.Gap(14), style.Padding(0, 2, 2, 2)).Children(func() {
				if e != nil {
					a.extManageGroup(e)
					a.extOptionsGroup(e)
				}
				a.extFactsGroup(e, hub, m)
			})
		})
		// Footer actions.
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
			if e != nil {
				if d.confirmRemove {
					ui.Text(T("ext.detail.removeAsk")).Style(style.FontSize(design.FontSmall), style.TextColor(p.TextSecondary), style.Grow(1), style.MinWidth(0))
					kit.Button(T("common.cancel"), kit.ButtonOpts{}).Key("rm-no").OnClick(func() {
						d.confirmRemove = false
						a.bump()
					})
					kit.Button(T("ext.remove"), kit.ButtonOpts{Variant: kit.Danger}).Key("rm-yes").OnClick(func() {
						d.open = false
						open.Set(false)
						a.removeExtension(*e)
					})
					return
				}
				kit.Button(T("ext.remove"), kit.ButtonOpts{Icon: icons.Trash, Danger: true}).Key("rm").OnClick(func() {
					d.confirmRemove = true
					a.bump()
				})
				ui.Spacer()
				if e.SourceURL != "" || hub != nil {
					kit.Button(T("ext.detail.checkUpdate"), kit.ButtonOpts{Icon: icons.Refresh, Loading: a.extBusy(e.ID)}).Key("upd").OnClick(func() {
						d.open = false
						open.Set(false)
						a.updateExtension(*e)
					})
				}
				kit.Button(T("ext.detail.done"), kit.ButtonOpts{Variant: kit.Primary}).Key("done").Style(style.MinWidth(84)).OnClick(func() {
					d.open = false
					open.Set(false)
					a.bump()
				})
				return
			}
			ui.Spacer()
			kit.Button(T("common.close"), kit.ButtonOpts{}).Key("close").OnClick(func() {
				d.open = false
				open.Set(false)
				a.bump()
			})
			kit.Button(T("ext.install"), kit.ButtonOpts{Variant: kit.Primary, Loading: a.extBusy(hub.URL)}).Key("get").Style(style.MinWidth(84)).OnClick(func() {
				d.open = false
				open.Set(false)
				a.fetchForReview(hub.URL, hub.URL, hub.SHA256, true)
			})
		})
	})
}

// extManageGroup: on/off and the apps it runs in.
func (a *App) extManageGroup(e *userscript.Entry) {
	c := ui.Current()
	d := &a.ext.detail
	kit.Group(T("ext.detail.manage"), func() {
		kit.SettingRow(T("ext.detail.enabled"), T("ext.detail.enabled.desc"), func() {
			on := e.Enabled
			kit.Switch(&on, T("ext.enabled", "name", e.Name)).Key("on").OnChange(func() {
				a.setExtEnabled(e.ID, on)
			})
		})
		kit.SettingBlock(T("ext.detail.apps"), T("ext.detail.apps.desc"), func() {
			sel := 0
			if d.pickApps || len(e.Apps) > 0 {
				sel = 1
			}
			kit.Segmented(&sel, []string{T("ext.scope.all"), T("ext.detail.apps.some")}, true).Key("scope").OnChange(func() {
				c.Post(func() {
					if sel == 0 {
						d.pickApps = false
						a.setExtApps(e.ID, nil)
					} else {
						d.pickApps = true
						a.bump()
					}
				})
			})
			if sel == 0 {
				return
			}
			apps := a.scopeApps(e.Apps)
			if len(apps) == 0 {
				kit.Caption(T("ext.detail.apps.none"))
				return
			}
			if len(e.Apps) == 0 {
				kit.Caption(T("ext.detail.apps.pick"))
			}
			ui.Column().Key("apps").Style(style.Gap(6), style.Margin(6, 0, 0, 0)).Children(func() {
				for _, ap := range apps {
					ap := ap
					ui.Row().Key(ap.id).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						checked := containsFold(e.Apps, ap.id)
						kit.CheckboxLead(&checked, ap.name, func() {
							kit.AppIconOpts(ap.icon, ap.name, 18, kit.IconOpts{})
						}).Key("cb").Style(style.Grow(1), style.MinWidth(0)).OnChange(func() {
							var next []string
							for _, x := range e.Apps {
								if !strings.EqualFold(x, ap.id) {
									next = append(next, x)
								}
							}
							if checked {
								next = append(next, ap.id)
							}
							if len(next) == 0 {
								// Unticking the last app would mean "all apps";
								// keep the choice open instead.
								d.pickApps = true
							}
							a.setExtApps(e.ID, next)
						})
						ui.Text(ap.id).Style(style.FontSize(design.FontCaption), style.TextColor(design.Of().TextTertiary), style.SingleLine(true))
					})
				}
			})
		})
	})
}

// extFactsGroup: where it runs, what it may do, where it came from.
func (a *App) extFactsGroup(e *userscript.Entry, hub *catalog.Script, m userscript.Meta) {
	var rows [][2]string
	sites := hub != nil && e == nil
	if e != nil {
		rows = append(rows, [2]string{T("ext.review.runsOn"), sitesLabel(m.Sites())})
		if len(m.Exclude)+len(m.ExcludeMatch) > 0 {
			rows = append(rows, [2]string{T("ext.detail.except"), strings.Join(append(append([]string{}, m.Exclude...), m.ExcludeMatch...), "\n")})
		}
		rows = append(rows, [2]string{T("ext.review.can"), strings.Join(grantLines(m), "\n")})
		if m.RunAt != "" {
			rows = append(rows, [2]string{T("ext.detail.runAt"), runAtLabel(m.RunAt)})
		}
	} else if sites {
		rows = append(rows, [2]string{T("ext.review.runsOn"), strings.Join(hub.Sites, ", ")})
		rows = append(rows, [2]string{T("ext.review.can"), T("ext.detail.canOnInstall")})
	}
	if e != nil && len(e.Requires) > 0 {
		rows = append(rows, [2]string{T("ext.review.requires"), strings.Join(m.Require, "\n")})
	}
	if e != nil && len(e.Resources) > 0 {
		var rs []string
		for _, r := range e.Resources {
			rs = append(rs, r.Name+" ("+r.MIME+")")
		}
		rows = append(rows, [2]string{T("ext.detail.resources"), strings.Join(rs, "\n")})
	}
	src := ""
	switch {
	case e != nil && e.SourceURL != "":
		src = e.SourceURL
	case e != nil:
		src = T("ext.detail.fromFile")
	case hub != nil:
		src = hub.URL
	}
	if src != "" {
		rows = append(rows, [2]string{T("ext.review.source"), src})
	}
	if hub != nil {
		rows = append(rows, [2]string{T("ext.detail.sha"), hub.SHA256})
	}
	if e != nil {
		rows = append(rows, [2]string{T("ext.detail.installed"), e.Installed.Local().Format("2006-01-02 15:04")})
		if !e.Updated.Equal(e.Installed) {
			rows = append(rows, [2]string{T("ext.detail.updated"), e.Updated.Local().Format("2006-01-02 15:04")})
		}
		rows = append(rows, [2]string{T("ext.detail.id"), e.ID})
	}
	kit.Group(T("ext.detail.about"), func() {
		kit.KeyValues(rows, map[int]bool{})
	})
	// Links: homepage, and the script on disk.
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		home := m.Homepage
		if home == "" && hub != nil {
			home = hub.Homepage
		}
		if home != "" {
			kit.Button(T("ext.detail.homepage"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.External}).Key("home").OnClick(func() {
				a.do(func(ctx context.Context) error { return a.svc.OpenURL(ctx, home) }, a.toastErr)
			})
		}
		if e != nil {
			kit.Button(T("ext.detail.editCode"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Code}).Key("code").OnClick(func() {
				a.openExtEditor(e.ID)
			})
			kit.Button(T("ext.detail.reveal"), kit.ButtonOpts{Variant: kit.Ghost, Size: design.ControlSM, Icon: icons.Folder}).Key("reveal").OnClick(func() {
				a.reveal(filepath.Join(userscript.Dir(), e.ID, "script.user.js"))
			})
		}
	})
}

// extOptionsGroup renders declarative @mypack-options as native controls.
func (a *App) extOptionsGroup(e *userscript.Entry) {
	st := a.extStore()
	eff, schema, ok, err := st.EffectiveSettings(e.ID)
	if err != nil {
		a.toastErr(err)
		return
	}
	if !ok {
		return
	}
	kit.Group(T("ext.detail.options"), func() {
		kit.Caption(T("ext.detail.options.desc"))
		for _, o := range schema.Options {
			o := o
			raw := eff[o.Key]
			switch o.Type {
			case "boolean":
				on := false
				_ = json.Unmarshal(raw, &on)
				kit.SettingRow(o.Label, o.Description, func() {
					kit.Switch(&on, o.Label).Key("opt-" + o.Key).OnChange(func() {
						b, _ := json.Marshal(on)
						if err := st.SetSetting(e.ID, o.Key, b); err != nil {
							a.toastErr(err)
							return
						}
						a.toast(T("ext.detail.options.saved"), T("ext.restartHint"), 1)
					})
				})
			case "select":
				cur := ""
				_ = json.Unmarshal(raw, &cur)
				opts := make([]kit.Option, 0, len(o.Choices))
				for _, c := range o.Choices {
					opts = append(opts, kit.Option{Value: c.Value, Label: c.Label})
				}
				kit.SettingBlock(o.Label, o.Description, func() {
					kit.PopUp(&cur, opts, o.Label).Key("opt-" + o.Key).OnChange(func() {
						b, _ := json.Marshal(cur)
						if err := st.SetSetting(e.ID, o.Key, b); err != nil {
							a.toastErr(err)
							return
						}
						a.toast(T("ext.detail.options.saved"), T("ext.restartHint"), 1)
					})
				})
			case "string", "number":
				val := ""
				if o.Type == "string" {
					_ = json.Unmarshal(raw, &val)
				} else {
					var n float64
					if json.Unmarshal(raw, &n) == nil {
						val = strconv.FormatFloat(n, 'f', -1, 64)
					}
				}
				ph := o.Placeholder
				kit.SettingBlock(o.Label, o.Description, func() {
					save := func() {
						var b []byte
						var err error
						if o.Type == "number" {
							n, e2 := strconv.ParseFloat(strings.TrimSpace(val), 64)
							if e2 != nil {
								a.toastErr(e2)
								return
							}
							b, err = json.Marshal(n)
						} else {
							b, err = json.Marshal(val)
						}
						if err != nil {
							a.toastErr(err)
							return
						}
						if err := st.SetSetting(e.ID, o.Key, b); err != nil {
							a.toastErr(err)
							return
						}
						a.toast(T("ext.detail.options.saved"), T("ext.restartHint"), 1)
					}
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						kit.TextField(&val, o.Label, kit.FieldOpts{Placeholder: ph, OnSubmit: save}).Key("opt-" + o.Key).Style(style.Grow(1))
						kit.Button(T("ext.detail.options.apply"), kit.ButtonOpts{}).Key("opt-apply-" + o.Key).OnClick(save)
					})
				})
			}
		}
	})
}

func runAtLabel(s string) string {
	switch s {
	case "document-start":
		return T("ext.runAt.start")
	case "document-end":
		return T("ext.runAt.end")
	}
	return T("ext.runAt.idle")
}

// extMatches reports whether an extension matches the page's search.
func extMatches(q string, fields ...string) bool {
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}
