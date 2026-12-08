package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
)

type buildsState struct {
	filter   int
	expanded map[string]bool
}

func (a *App) buildsView() {
	b := &a.builds
	if b.expanded == nil {
		b.expanded = map[string]bool{}
	}
	page(func() {
		// The same counted chips as the Library's filters; an empty one
		// is left out, and a filter left empty goes back to All.
		var n [3]int
		for _, j := range a.jobs {
			for f := 0; f < 3; f++ {
				if jobMatches(j, f) {
					n[f]++
				}
			}
		}
		if b.filter != 0 && n[b.filter] == 0 {
			b.filter = 0
		}
		labels := [3]string{T("builds.filter.all"), T("builds.filter.active"), T("builds.filter.failed")}
		if n[1]+n[2] > 0 {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Role(ui.RoleRadioGroup).Label(T("builds.filter.label")).FocusGroup(ui.Horizontal).
				Children(func() {
					for f := 0; f < 3; f++ {
						if f != 0 && n[f] == 0 {
							continue
						}
						ff := f
						filterChip(labels[ff], n[ff], func() bool { return b.filter == ff }, func() {
							b.filter = ff
							a.bump()
						}).Key(ff)
					}
				})
		}
		var list []domain.BuildJob
		for _, j := range a.jobs {
			if jobMatches(j, b.filter) {
				list = append(list, j)
			}
		}
		if len(list) == 0 {
			kit.EmptyState(icons.Builds, T("builds.empty.title"), T("builds.empty.body"), nil)
			return
		}
		design.Well(ui.Column().Style(style.Radius(design.RadiusCard), style.Overflow(style.Clip))).Role(ui.RoleTable).Label(T("nav.builds")).Children(func() {
			kit.TableHeader(buildCols(true), 14)
			for i, j := range list {
				a.jobRow(j, true, i)
			}
		})
	})
}

// jobMatches reports whether a job shows under Builds filter f (All,
// Running, Failed).
func jobMatches(j domain.BuildJob, f int) bool {
	switch f {
	case 1:
		return j.Status == domain.JobRunning || j.Status == domain.JobQueued || j.Status == domain.JobAwaitingApproval
	case 2:
		return j.Status == domain.JobFailed
	}
	return true
}

// buildCols are the Builds table's columns. With the project shown, the
// status icon sits in the Status column beside its word (one place for
// status); in an app's own history the status is the row's name. Who
// started a build is in the Started cell's tooltip, not a column of its own.
func buildCols(showProject bool) []kit.TableColumn {
	var cols []kit.TableColumn
	if showProject {
		cols = []kit.TableColumn{{Title: T("list.col.name")}, {Title: T("list.col.status"), Width: 150}}
	} else {
		cols = []kit.TableColumn{{Width: 18}, {Title: T("list.col.status")}}
	}
	return append(cols,
		kit.TableColumn{Title: T("builds.col.targets"), Width: 150},
		kit.TableColumn{Title: T("builds.col.duration"), Width: 64, End: true},
		kit.TableColumn{Title: T("builds.col.started"), Width: 104, End: true},
		kit.TableColumn{Width: 14})
}

func jobTone(j domain.BuildJob) (*ui.SVG, kit.Tone, string) {
	switch j.Status {
	case domain.JobSucceeded:
		return icons.Success, kit.ToneSuccess, T("status.built")
	case domain.JobFailed:
		return icons.Failed, kit.ToneDanger, T("status.failed")
	case domain.JobCancelled:
		return icons.Cancelled, kit.ToneNeutral, T("status.cancelled")
	case domain.JobAwaitingApproval:
		return icons.Download, kit.ToneWarning, T("stage.awaitingApproval")
	}
	return nil, kit.ToneAccent, stageLabel(j)
}

// jobRow is one build history row (Activity Monitor style); it expands
// into details and actions.
func (a *App) jobRow(j domain.BuildJob, showProject bool, i int) {
	p := design.Of()
	b := &a.builds
	if b.expanded == nil {
		b.expanded = map[string]bool{}
	}
	open := b.expanded[j.ID]
	ui.Column().Key(j.ID).Children(func() {
		row := ui.ButtonBase().Label(j.Snapshot.App.Name).Style(style.Direction(style.Horizontal), style.Justify(style.Start), style.Height(38), style.Padding(0, 14, 0, 14), style.Gap(12), style.Align(style.Center), style.Cursor(style.CursorPointer)).Expanded(open).Role(ui.RoleRow)
		kit.TableRowBG(row, i, open)
		row.Children(func() {
			icon, tone, label := jobTone(j)
			fg, _ := kit.ToneColors(p, tone)
			glyph := func(size float32) {
				if j.Status == domain.JobRunning || j.Status == domain.JobQueued {
					kit.BuildingSpinner(size-2, ldAccent)
				} else if icon != nil {
					kit.Glyph(icon, size, fg)
				}
			}
			if !showProject {
				ui.Row().Style(style.Width(18), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() { glyph(16) })
			}
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
				if showProject {
					var png []byte
					if pr := a.project(j.ProjectID); pr != nil {
						png = pr.IconPNG
					}
					kit.AppIconOpts(png, j.Snapshot.App.Name, 20, kit.IconOpts{})
					ui.Text(j.Snapshot.App.Name).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightMedium)), style.TextColor(ldText), style.SingleLine(true))
				} else {
					ui.Text(label).Style(style.FontSize(design.FontBody), style.TextColor(ldText), style.SingleLine(true))
				}
			})
			if showProject {
				ui.Row().Style(style.Width(150), style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
					glyph(14)
					ui.Text(label).Style(style.FontSize(design.FontSmall), style.TextColor(fg), style.SingleLine(true), style.MinWidth(0))
				})
			}
			var ts []string
			for _, t := range j.Targets {
				ts = append(ts, targetLabel(t))
			}
			ui.Text(strings.Join(ts, ", ")).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.SingleLine(true), style.Width(150), style.NoShrink(true))
			dur := "—"
			if j.StartedAt != nil && j.FinishedAt != nil {
				dur = duration(j.FinishedAt.Sub(*j.StartedAt))
			}
			ui.Text(dur).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.Width(64), style.NoShrink(true), style.TextAlign(style.End), style.FontFeatures("tnum"))
			ui.Text(ago(j.CreatedAt)).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.Width(104), style.NoShrink(true), style.TextAlign(style.End), style.SingleLine(true)).
				Tooltip(T("builds.startedFrom", "actor", actorLabel(j.Actor)))
			turn := float32(0)
			if open {
				turn = 90
			}
			kit.Glyph(icons.ChevronRt, 10, style.LightDark(design.Light.TextTertiary, design.Dark.TextTertiary)).Style(style.Width(14), style.Rotate(turn))
		})
		row.OnClick(func() {
			b.expanded[j.ID] = !open
			if !open {
				if _, ok := a.logs[j.ID]; !ok {
					a.logs[j.ID] = nil
					id := j.ID
					go func() {
						lines, err := a.svc.JobLog(context.Background(), id)
						if err == nil && a.win != nil {
							a.win.Update(func() { a.logs[id] = lines; a.bump() })
						}
					}()
				}
			}
			a.bump()
		})
		if open {
			a.jobDetails(j)
		}
	})
}

func actorLabel(actor string) string {
	switch {
	case actor == "gui":
		return T("actor.app")
	case actor == "cli":
		return "CLI"
	case strings.HasPrefix(actor, "mcp"):
		return T("actor.agent")
	}
	return actor
}

func (a *App) jobDetails(j domain.BuildJob) {
	c := ui.Current()
	ldAlt := style.LightDark(design.Light.Alt, design.Dark.Alt)
	ui.Column().Style(style.Padding(10, 14, 16, 44), style.Gap(12), style.Background(ldAlt)).Children(func() {
		if j.Error != nil {
			a.failureBody(j.Error, j.ID, a.fixesFor(j.Error, j.ProjectID, nil))
		}
		for _, art := range j.Artifacts {
			art := art
			ui.Box().Key(art.ID).Style(style.Columns(style.Tracks(style.FitContent(), style.Fr(1), style.FitContent())), style.GapX(14), style.GapY(6), style.Align(style.Center)).Children(func() {
				kit.Caption(T("builds.artifact"))
				kit.Mono(art.Path).Style(style.SingleLine(true), style.MinWidth(0)).Selectable()
				kit.CopyButton(art.Path, T("action.copyPath")).Key("cp1")
				kit.Caption(T("builds.checksum"))
				kit.Mono("sha256:" + art.SHA256[:min(16, len(art.SHA256))] + "…").Selectable()
				kit.CopyButton(art.SHA256, T("common.copy")).Key("cp2")
				kit.Caption(T("builds.size"))
				ui.Text(bytesLabel(art.Size)+" · "+signatureLabel(art.Signature)).Style(style.FontSize(design.FontSmall), style.TextColor(ldText))
				ui.Box()
			})
		}
		ui.Row().Style(style.Gap(8)).Children(func() {
			if len(j.Artifacts) > 0 {
				path := j.Artifacts[0].Path
				kit.Button(T("action.openFolder"), kit.ButtonOpts{Size: design.ControlSM, Icon: icons.Folder}).Key("of").OnClick(func() {
					a.reveal(path)
				})
				kit.Button(T("action.copyPath"), kit.ButtonOpts{Size: design.ControlSM, Icon: icons.Copy}).Key("cp").OnClick(func() {
					c.WriteClipboard(path)
					a.toast(T("common.copied"), "", 1)
				})
			}
			if j.Status == domain.JobFailed || j.Status == domain.JobCancelled {
				kit.Button(T("action.retry"), kit.ButtonOpts{Size: design.ControlSM, Icon: icons.Retry}).Key("rt").OnClick(func() {
					a.startBuild(j.ProjectID, j.Targets)
				})
			}
			if j.Status == domain.JobFailed {
				jj := j
				kit.Button(T("error.copyDiagnostic"), kit.ButtonOpts{Size: design.ControlSM, Variant: kit.Ghost}).Key("diag").OnClick(func() {
					c.WriteClipboard(a.diagnostic(&jj))
					a.toast(T("error.copied"), "", 1)
				})
			}
			ui.Spacer()
			kit.Button(T("builds.openProject"), kit.ButtonOpts{Size: design.ControlSM, Variant: kit.Ghost}).Key("pr").OnClick(func() {
				a.watch[j.ProjectID] = j.ID
				a.openProject(j.ProjectID, 0)
			})
		})
		var lines []kit.LogLine
		for _, l := range a.logs[j.ID] {
			lines = append(lines, kit.LogLine{Time: l.Time.Format("15:04:05"), Level: l.Level, Text: l.Message})
		}
		kit.LogViewer(lines, 180)
	})
}

func signatureLabel(s string) string {
	switch s {
	case "adhoc":
		return T("signature.adhoc")
	case "unsigned":
		return T("signature.unsigned")
	case "signed":
		return T("signature.signed")
	case "notarized":
		return T("signature.notarized")
	}
	return s
}
