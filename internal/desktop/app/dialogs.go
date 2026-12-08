package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/appservice"
	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

var (
	dlgGroup  = s.LightDark(design.Light.Group, design.Dark.Group)
	dlgDanger = s.LightDark(design.Light.Danger, design.Dark.Danger)
)

type dialogs struct {
	approving        string
	installing       string
	installConflict  bool
	conflictArtifact string

	identity  identityDialog
	reset     resetDialog
	uninstall uninstallDialog
	update    installDialog
	repair    installDialog
	details   detailsDialog
	group     groupDialog

	importSkip importSkip

	shortcuts      bool // Help › Keyboard Shortcuts
	shortcutsQuery string
}

type identityDialog struct {
	open       bool
	ed         *editorState
	newID      string
	newProfile bool
	fromSave   bool
}

type resetDialog struct {
	open bool
	ed   *editorState
}

type uninstallDialog struct {
	open      bool
	id        string
	clearData bool
	busy      bool
	err       *domain.Error
}

type installDialog struct {
	open bool
	id   string
	busy bool
	err  *domain.Error // the last attempt failed: said in the sheet
}

type detailsDialog struct {
	open bool
	id   string
}

func (d *dialogs) openUpdate(in *domain.Installation) {
	d.update = installDialog{open: true, id: in.ID}
}

func bgctx() context.Context { return context.Background() }

// mygoSave asks for a save path (call off the main thread).
func mygoSave(a *App, name string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, DefaultPath: name,
		Filters: []mygo.FileFilter{{Name: "mypack.json", Extensions: []string{"json"}}}})
}

func (a *App) install(id string) *domain.Installation {
	for i := range a.installs {
		if a.installs[i].ID == id {
			return &a.installs[i]
		}
	}
	return nil
}

// sheetFor bridges a boolean open field on App to kit.Sheet's reactive signal.
func (a *App) sheetFor(get func() bool, set func(bool), width float32, body func()) {
	open := ui.NewSignal(get())
	ui.Watch(func() bool {
		a.rev.Get()
		return get()
	}, func(want, _ bool) {
		if open.Peek() != want {
			open.Set(want)
		}
	})
	ui.Watch(open.Get, func(v, _ bool) {
		if !v && get() {
			set(false)
			a.bump()
		}
	})
	kit.Sheet(open, width, body)
}

func (a *App) dialogs() {
	d := &a.dlg
	a.groupSheet()
	a.shortcutsSheet()

	// Identity change (spec §9C.2: explain and confirm).
	a.sheetFor(func() bool { return d.identity.open && d.identity.ed != nil }, func(v bool) { d.identity.open = v }, 480, func() {
		id := &d.identity
		kit.SheetHeader(T("identity.title"), nil)
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(T("identity.body")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.LineHeight(1.45))
			kit.Note(icons.Warning, T("identity.warning"), kit.ToneWarning)
			newIDRev := ui.NewSignal(0)
			kit.TextField(&id.newID, T("set.identifier"), kit.FieldOpts{Placeholder: "app.mypack.example", Mono: true}).Key("newid").
				OnChange(func() { newIDRev.Set(newIDRev.Peek() + 1) })
			kit.Checkbox(&id.newProfile, T("identity.newProfile")).Key("np")
			ui.Dynamic(func() {
				newIDRev.Get()
				disabled := id.newID == "" || (id.ed != nil && id.newID == id.ed.cfg.App.Identifier && !id.fromSave)
				kit.SheetFooter(T("common.cancel"), T("identity.confirm"), kit.Danger, false, disabled, func() {
					id.open = false
					if id.fromSave && id.ed != nil {
						if pr := a.project(id.ed.projectID); pr != nil {
							id.ed.cfg.App.Identifier = pr.Config.App.Identifier
						}
						id.ed.dirty = false
					}
					a.bump()
				}, func() {
					if id.ed == nil {
						return
					}
					id.ed.cfg.App.Identifier = id.newID
					if id.newProfile {
						id.ed.cfg.App.ProfileID = id.newID
					}
					id.open = false
					a.saveEditor(id.ed, true, id.ed.rev)
					a.bump()
				})
			})
		})
	})

	// Reset to recommended defaults.
	a.sheetFor(func() bool { return d.reset.open && d.reset.ed != nil }, func(v bool) { d.reset.open = v }, 440, func() {
		r := &d.reset
		kit.SheetHeader(T("reset.title"), nil)
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(T("reset.body")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.LineHeight(1.45))
			kit.SheetFooter(T("common.cancel"), T("reset.confirm"), kit.Primary, false, false, func() {
				r.open = false
				a.bump()
			}, func() {
				if r.ed == nil {
					return
				}
				old := r.ed.cfg
				n := config.New(old.App.Name, old.App.Source, a.host)
				n.App.Identifier, n.App.ProfileID, n.App.Icon, n.App.Version = old.App.Identifier, old.App.ProfileID, old.App.Icon, old.App.Version
				n.Build.Targets = old.Build.Targets
				*r.ed.cfg = *n
				r.ed.inited = false
				r.ed.changed()
				r.open = false
				a.toast(T("reset.done"), "", 1)
				a.bump()
			})
		})
	})

	// Uninstall (website data unchecked by default, irreversible warning).
	a.sheetFor(func() bool { return d.uninstall.open && a.install(d.uninstall.id) != nil }, func(v bool) { d.uninstall.open = v }, 460, func() {
		u := &d.uninstall
		in := a.install(u.id)
		if in == nil {
			return
		}
		kit.SheetHeader(T("uninstall.title", "name", in.Name), nil)
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(T("uninstall.body")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.LineHeight(1.45))
			clearSig := ui.NewSignal(u.clearData)
			ui.Column().Style(s.Gap(6), s.Padding(12, 14), s.Radius(design.RadiusCard), s.Background(dlgGroup), s.BorderWidth(0.5), s.BorderColor(ldGroupBorder)).Children(func() {
				kit.Checkbox(&u.clearData, T("uninstall.clearData")).Key("cd").
					OnChange(func() { clearSig.Set(u.clearData) })
				ui.Show(clearSig.Get, func() {
					ui.Text(T("uninstall.clearData.warning")).Style(s.FontSize(design.FontSmall), s.TextColor(dlgDanger), s.LineHeight(1.4))
				}, func() {
					kit.Caption(T("uninstall.keepData"))
				})
			})
			ui.Dynamic(func() {
				a.rev.Get()
				if u.err != nil {
					a.failureBody(u.err, "", a.fixesFor(u.err, "", nil))
				}
				kit.SheetFooter(T("common.cancel"), T("action.uninstall"), kit.Danger, u.busy, false, func() {
					u.open = false
					a.bump()
				}, func() {
					u.busy = true
					a.bump()
					id, clear, name := u.id, u.clearData, in.Name
					a.do(func(ctx context.Context) error { return a.svc.Uninstall(ctx, id, clear, "gui") }, func(err error) {
						u.busy = false
						if err != nil {
							// Said in the sheet, which stays open to try again.
							u.err = errInfo(err)
							a.bump()
							return
						}
						u.open, u.err = false, nil
						a.toast(T("uninstall.done", "name", name), "", 1)
						a.bump()
					})
				})
			})
		})
	})

	// Update review ("What's changing").
	a.sheetFor(func() bool { return d.update.open && a.install(d.update.id) != nil }, func(v bool) { d.update.open = v }, 480, func() {
		u := &d.update
		in := a.install(u.id)
		if in == nil {
			return
		}
		kit.SheetHeader(T("update.title", "name", in.Name), nil)
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(T("update.body")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.LineHeight(1.45))
			kit.Overline(T("update.changing"))
			ui.Column().Style(s.Gap(8), s.Padding(12, 14), s.Radius(design.RadiusCard), s.Background(dlgGroup), s.BorderWidth(0.5), s.BorderColor(ldGroupBorder)).Children(func() {
				row := func(icon *ui.SVG, text string) {
					ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
						kit.Glyph(icon, 14, ldTextSec).Style(s.Margin(1, 0, 0, 0))
						ui.Text(text).Style(s.FontSize(design.FontBody), s.TextColor(ldText), s.Grow(1), s.MinWidth(0), s.LineHeight(1.4))
					})
				}
				row(icons.Update, in.UpdateReason)
				row(icons.Shield, T("update.profileKept"))
				row(icons.Retry, T("update.rollback"))
			})
			ui.Dynamic(func() {
				a.rev.Get()
				if u.err != nil {
					a.failureBody(u.err, "", a.fixesFor(u.err, in.ProjectID, nil))
				}
				kit.SheetFooter(T("action.later"), T("action.update"), kit.Primary, u.busy, false, func() {
					u.open = false
					a.bump()
				}, func() {
					u.busy = true
					a.bump()
					id, pid := in.ID, in.ProjectID
					a.do(func(ctx context.Context) error {
						j, err := a.svc.UpdateInstallation(ctx, id, "gui")
						if err == nil {
							a.win.Update(func() { a.watch[pid] = j.ID; a.upsertJob(j); a.bump() })
						}
						return err
					}, func(err error) {
						u.busy = false
						if err != nil {
							// Said in the sheet, which stays open to try again.
							u.err = errInfo(err)
							a.bump()
							return
						}
						u.open, u.err = false, nil
						if pid != "" {
							a.openProject(pid, 0)
						}
						a.bump()
					})
				})
			})
		})
	})

	// Repair review.
	a.sheetFor(func() bool { return d.repair.open && a.install(d.repair.id) != nil }, func(v bool) { d.repair.open = v }, 460, func() {
		u := &d.repair
		in := a.install(u.id)
		if in == nil {
			return
		}
		kit.SheetHeader(T("repair.title", "name", in.Name), nil)
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(T("repair.body")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.LineHeight(1.45))
			ui.Dynamic(func() {
				a.rev.Get()
				if u.err != nil {
					a.failureBody(u.err, "", a.fixesFor(u.err, in.ProjectID, nil))
				}
				kit.SheetFooter(T("common.cancel"), T("action.repair"), kit.Primary, u.busy, false, func() {
					u.open = false
					a.bump()
				}, func() {
					u.busy = true
					a.bump()
					id, pid := in.ID, in.ProjectID
					a.do(func(ctx context.Context) error {
						j, err := a.svc.RepairInstallation(ctx, id, "gui")
						if err == nil {
							a.win.Update(func() { a.watch[pid] = j.ID; a.upsertJob(j); a.bump() })
						}
						return err
					}, func(err error) {
						u.busy = false
						if err != nil {
							// Said in the sheet, which stays open to try again.
							u.err = errInfo(err)
							a.bump()
							return
						}
						u.open, u.err = false, nil
						a.openProject(pid, 0)
						a.bump()
					})
				})
			})
		})
	})

	// Installed app details.
	a.sheetFor(func() bool { return d.details.open && a.install(d.details.id) != nil }, func(v bool) { d.details.open = v }, 520, func() {
		a.detailsModal(&d.details)
	})

	a.iconStudioSheet()
	a.importSkipSheet()

	// Install conflict.
	a.sheetFor(func() bool { return d.installConflict }, func(v bool) { d.installConflict = v }, 440, func() {
		kit.SheetHeader(T("installConflict.title"), nil)
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(T("installConflict.body")).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSec), s.LineHeight(1.45))
			kit.SheetFooter(T("common.cancel"), T("installConflict.replace"), kit.Danger, false, false, func() {
				d.installConflict = false
				a.bump()
			}, func() {
				d.installConflict = false
				a.installArtifact(d.conflictArtifact, true)
				a.bump()
			})
		})
	})
}

func (a *App) detailsModal(u *detailsDialog) {
	ui.Dynamic(func() {
		a.rev.Get()
		in := a.install(u.id)
		if in == nil {
			return
		}
		ui.Column().Style(s.Gap(16)).Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(72), s.Height(72)).Children(func() {
					kit.AppIconOpts(in.IconPNG, in.Name, 72, kit.IconOpts{Shadow: true})
				})
				ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
					kit.PageTitle(in.Name).Style(s.SingleLine(true))
					kit.Secondary(a.installDomain(in)).Style(s.SingleLine(true))
					st, tone := a.installStatus(in)
					kit.StatusPill(st, tone).Style(s.Margin(2, 0, 0, 0))
				})
				// The primary action sits top right, beside the name, so it
				// keeps one place whatever the secondary actions below are.
				ui.Box().Style(s.AlignSelf(s.Start), s.NoShrink(true)).Children(func() {
					if in.State == domain.InstallMissing {
						kit.Button(T("action.locate"), kit.ButtonOpts{Variant: kit.Primary, Icon: icons.Folder}).Key("locate").Style(s.MinWidth(96)).OnClick(func() {
							a.locateApp(in.ID)
						})
					} else {
						kit.Button(T("action.open"), kit.ButtonOpts{Variant: kit.Primary, Icon: icons.Rocket}).Key("open").Style(s.MinWidth(96)).OnClick(func() {
							a.openInstall(in.ID)
						})
					}
				})
			})
			switch in.State {
			case domain.InstallMissing:
				kit.Note(icons.Warning, T("myapps.missing"), kit.ToneWarning)
				kit.Caption(T("locate.hint"))
			case domain.InstallExternal:
				kit.Note(icons.Lock, T("myapps.readOnly"), kit.ToneNeutral)
			}
			if in.UpdateReason != "" {
				if in.State != domain.InstallExternal {
					// The update's next step sits in its own callout.
					kit.NoteAction(icons.Update, T("myapps.updateAvailable"), kit.ToneAccent, T("library.updates.review"), func() {
						u.open = false
						a.dlg.openUpdate(in)
						a.bump()
					})
				} else {
					kit.Note(icons.Update, T("myapps.updateAvailable"), kit.ToneAccent)
				}
			}
			rows := [][2]string{{T("app.version"), in.Version}}
			mono := map[int]bool{}
			if in.RuntimeVersion != "" {
				rows = append(rows, [2]string{T("app.runtime"), in.RuntimeVersion})
			}
			mono[len(rows)] = true
			rows = append(rows, [2]string{T("app.location"), in.Path})
			mono[len(rows)] = true
			rows = append(rows, [2]string{T("app.identifier"), in.Identifier})
			if in.ProfileDir != "" {
				mono[len(rows)] = true
				rows = append(rows, [2]string{T("app.profile"), in.ProfileDir})
			}
			rows = append(rows, [2]string{T("app.lastManaged"), ago(in.LastManagedAt)})
			kit.KeyValues(rows, mono)
			a.detailsActions(u, in)
			if in.State != domain.InstallExternal {
				kit.Hairline()
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					kit.Caption(T("uninstall.keepData")).Style(s.Grow(1), s.MinWidth(0))
					kit.Button(T("action.uninstall"), kit.ButtonOpts{Icon: icons.Trash, Danger: true}).Key("un").OnClick(func() {
						u.open = false
						a.dlg.uninstall = uninstallDialog{open: true, id: in.ID}
						a.bump()
					})
				})
			}
		})
	})
}

// locateApp asks where a moved app went and reconnects the library entry to
// it. The service refuses a different app (NOT_SAME_APP).
func (a *App) locateApp(id string) {
	in := a.install(id)
	if in == nil {
		return
	}
	name, start := in.Name, filepath.Dir(in.Path)
	if _, err := os.Stat(start); err != nil {
		start = a.settings.InstallDir
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: T("locate.title"), DefaultPath: start,
			Filters: []mygo.FileFilter{{Name: T("import.filter"), Extensions: []string{"app", "exe", "AppImage"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		a.relocate(id, name, paths[0])
	}()
}

// relocate reconnects installation id to path (main-thread safe).
func (a *App) relocate(id, name, path string) {
	a.do(func(ctx context.Context) error {
		_, err := a.svc.RelocateInstallation(ctx, id, path, "gui")
		return err
	}, func(err error) {
		switch {
		case errCode(err) == appservice.CodeNotSameApp:
			a.toast(T("locate.notSame", "name", name), errInfo(err).Remediation, 2)
		case err != nil:
			a.toastErr(err)
		default:
			a.toast(T("locate.done", "name", name), "", 1)
		}
	})
}

// forgetApp drops the library entry only; files and website data stay.
func (a *App) forgetApp(id, name string) {
	a.do(func(ctx context.Context) error { return a.svc.ForgetInstallation(ctx, id, "gui") }, func(err error) {
		if err != nil {
			a.toastErr(err)
			return
		}
		a.toast(T("locate.removed", "name", name), "", 1)
	})
}

// detailsActions is the App Details action bar: quiet secondary actions
// at the left (Show in Finder, or Remove from Library for a missing app,
// and a More menu with the maintenance ones), the one main action at the
// right.
func (a *App) detailsActions(u *detailsDialog, in *domain.Installation) {
	managed := in.State != domain.InstallExternal
	missing := in.State == domain.InstallMissing
	ghost := kit.ButtonOpts{Variant: kit.Ghost}
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Margin(4, 0, 0, 0)).Children(func() {
		if missing {
			kit.Button(T("locate.remove"), ghost).Key("forget").OnClick(func() {
				u.open = false
				a.forgetApp(in.ID, in.Name)
				a.bump()
			})
		} else {
			o := ghost
			o.Icon = icons.Folder
			kit.Button(T("action.reveal"), o).Key("reveal").OnClick(func() {
				a.reveal(in.Path)
			})
		}
		if managed && in.ProjectID != "" {
			// Rebuild from the project as it is now, or Repair; the build
			// panel or the repair sheet takes over, so the sheet closes.
			j := a.latestJob(in.ProjectID)
			busy := j != nil && (j.Status == domain.JobRunning || j.Status == domain.JobQueued)
			more := kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Icon: icons.More, Tooltip: T("common.more")}).Key("more").Label(T("common.more"))
			more.Menu(func(m *ui.Menu) {
				m.Item(T("action.rebuild")).Disabled(busy).OnClick(func() {
					u.open = false
					a.startBuild(in.ProjectID, nil)
					a.bump()
				})
				m.Item(T("action.repair")).OnClick(func() {
					u.open = false
					a.dlg.repair = installDialog{open: true, id: in.ID}
					a.bump()
				})
			})
		}
		ui.Spacer().Style(s.MinWidth(8))
		if !managed && in.SourceURL != "" {
			kit.Button(T("action.createCopy"), kit.ButtonOpts{}).Key("copy").OnClick(func() {
				u.open = false
				a.create.reset(a.host)
				a.create.setInput(in.SourceURL)
				a.nav(secCreate)
				a.bump()
			})
		}
	})
}
