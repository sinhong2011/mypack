package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/domain"
)

// Pinned apps sit in the sidebar, one click from any page. A pin is keyed
// by the project (so a draft stays pinned once it is installed), or by
// the installation for an app with no project (an imported one).

// installPinKey is the pin key of an installed app.
func installPinKey(in *domain.Installation) string {
	if in.ProjectID != "" {
		return in.ProjectID
	}
	return in.ID
}

func (u *uiState) isPinned(key string) bool { return slices.Contains(u.Pinned, key) }

// togglePin pins key at the end of the list, or unpins it.
func (u *uiState) togglePin(key string) {
	if i := slices.Index(u.Pinned, key); i >= 0 {
		u.Pinned = slices.Delete(u.Pinned, i, i+1)
	} else {
		u.Pinned = append(u.Pinned, key)
	}
	u.save()
}

// pinMenuItem is the Pin to Sidebar / Unpin item of an app's menus.
func (a *App) pinMenuItem(m *ui.Menu, key string) {
	label := T("action.pin")
	if a.ui.isPinned(key) {
		label = T("action.unpin")
	}
	m.Item(label).OnClick(func() {
		a.ui.togglePin(key)
		a.syncTray() // its Pinned list
		a.bump()
	})
}

// pinnedItem is one pinned app as the sidebar shows it: installed, or a
// project not installed yet.
type pinnedItem struct {
	key     string
	install *domain.Installation
	project *domain.Project
}

func (p pinnedItem) name() string {
	if p.install != nil {
		return p.install.Name
	}
	return p.project.Config.App.Name
}

func (p pinnedItem) icon() []byte {
	if p.install != nil {
		return p.install.IconPNG
	}
	return p.project.IconPNG
}

// pinnedItems is the pinned apps in pin order; pins whose app is gone are
// skipped (and kept, should it come back from sync).
func (a *App) pinnedItems() []pinnedItem {
	var out []pinnedItem
	for _, key := range a.ui.Pinned {
		it := pinnedItem{key: key}
		for i := range a.installs {
			if installPinKey(&a.installs[i]) == key {
				it.install = &a.installs[i]
				break
			}
		}
		if it.install == nil {
			it.project = a.project(key)
		} else if it.install.ProjectID != "" {
			it.project = a.project(it.install.ProjectID)
		}
		if it.install != nil || it.project != nil {
			out = append(out, it)
		}
	}
	return out
}

// sidebarPinned draws the sidebar's Pinned list: a click opens the app
// (or, not installed yet, its project); right-click has its full menu.
func (a *App) sidebarPinned(items []pinnedItem) {
	p := design.Of()
	kit.Eyebrow(T("nav.pinned")).Style(s.Padding(20, 10, 8, 10))
	ui.Column().Style(s.Gap(1)).Role(ui.RoleList).Label(T("nav.pinned")).Children(func() {
		for _, it := range items {
			it := it
			active := it.install == nil && a.section == secProject && a.projectID == it.key
			fg := ldTextSec
			if active {
				fg = ldText
			}
			row := ui.ButtonBase().Key("pin-"+it.key).Label(it.name()).Style(
				s.Direction(s.Horizontal), s.Justify(s.Start), s.Height(30),
				s.Padding(0, 8, 0, 8), s.Gap(9), s.Align(s.Center), s.Cursor(s.CursorPointer),
				s.TextColor(fg), s.Hover(s.TextColor(ldText)),
			)
			kit.NavRow(row, active)
			if it.install != nil {
				in := *it.install
				row.ContextMenu(func(m *ui.Menu) { a.appMenu(m, in) })
				st, _ := a.installStatus(&in)
				row.Description(st)
			} else {
				pr := *it.project
				row.ContextMenu(func(m *ui.Menu) { a.projectMenu(m, &pr) })
			}
			row.Children(func() {
				kit.FocusMark(row, 10)
				if active {
					a.navPill()
				}
				kit.AppIconOpts(it.icon(), it.name(), 18, kit.IconOpts{})
				ui.Text(it.name()).Style(s.FontSize(design.FontBody), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
				switch {
				case it.project != nil && a.building(it.project.ID):
					kit.BuildingSpinner(12, ldAccent)
				case it.install != nil:
					// A dot when the app needs something: an update, or
					// it went missing.
					if _, tone := a.installStatus(it.install); tone == kit.ToneAccent || tone == kit.ToneWarning || tone == kit.ToneDanger {
						dotFg, _ := kit.ToneColors(p, tone)
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dotFg), s.NoShrink(true)).AccessHidden(true)
					}
				}
			})
			row.OnClick(func() {
				switch {
				case it.install != nil && it.install.State == domain.InstallMissing:
					a.dlg.details = detailsDialog{open: true, id: it.install.ID}
					a.bump()
				case it.install != nil:
					a.openInstall(it.install.ID)
				default:
					a.openProject(it.project.ID, 0)
				}
			})
		}
	})
}

// building reports whether a build of project id is queued or running.
func (a *App) building(id string) bool {
	j := a.latestJob(id)
	return j != nil && (j.Status == domain.JobRunning || j.Status == domain.JobQueued)
}
