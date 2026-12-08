package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/domain"
)

// A failure, said once and plainly, where it happened (the failed step of
// a build, an update or repair sheet): what happened in one sentence, up
// to two buttons that fix it, and the details folded away (the code, the
// cause and the last lines of the log, with Copy). No box, no tinted
// fill: red is kept for the ✕ and the word "failed".

// plainError is what happened, in plain words, for the codes we know.
func plainError(e *domain.Error) string {
	if e == nil {
		return T("build.failed.generic")
	}
	switch e.Code {
	case "PROJECT_BUILD_FAILED":
		return T("fail.projectBuild")
	case "NODE_NOT_FOUND":
		return T("fail.node")
	case "PROJECT_OUTPUT_MISSING":
		return T("fail.output")
	case "RUNTIME_DOWNLOAD_FAILED":
		return T("fail.download")
	case "SIGNING_FAILED":
		return T("fail.signing")
	case "INSTALL_CONFLICT":
		return T("fail.conflict")
	case "APP_RUNNING":
		return T("fail.running")
	}
	if e.Message != "" {
		return e.Message
	}
	return T("build.failed.generic")
}

// fix is one button that fixes a failure.
type fix struct {
	label string
	run   func()
}

// fixesFor are the (at most two) fixes for a failure. retry reruns what
// failed; projectID, when set, is the project it belongs to.
func (a *App) fixesFor(e *domain.Error, projectID string, retry func()) []fix {
	var out []fix
	code := ""
	if e != nil {
		code = e.Code
	}
	switch code {
	case "NODE_NOT_FOUND":
		out = append(out, fix{T("projectBuild.getNode"), func() {
			a.do(func(ctx context.Context) error { return a.svc.OpenURL(ctx, "https://nodejs.org") }, a.toastErr)
		}})
	case "PROJECT_OUTPUT_MISSING", "PROJECT_BUILD_FAILED":
		if projectID != "" {
			id := projectID
			out = append(out, fix{T("fail.projectSettings"), func() { a.openProject(id, 1) }})
		}
	case "RUNTIME_DOWNLOAD_FAILED":
		out = append(out, fix{T("fail.openSettings"), func() { a.openSettings(paneAdvanced) }})
	}
	if retry != nil && len(out) < 2 {
		out = append(out, fix{T("action.retry"), retry})
	}
	return out
}

// failureBody draws a failure at the current indent: what happened, the
// fixes (or the remediation when no button covers it), then Details.
// jobID, when set, gives the log its tail.
func (a *App) failureBody(e *domain.Error, jobID string, fixes []fix) {
	ldSunken := s.LightDark(design.Light.Sunken, design.Dark.Sunken)
	if e == nil {
		e = &domain.Error{Code: "BUILD_FAILED"}
	}
	ui.Column().Key("failure").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(plainError(e)).Style(s.FontSize(13), s.TextColor(ldText), s.LineHeight(1.35))
		if len(fixes) > 0 {
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				for i, f := range fixes {
					run := f.run
					kit.Button(f.label, kit.ButtonOpts{Size: 26}).Key(i).OnClick(run)
				}
			})
		}
		if e.Remediation != "" && (len(fixes) == 0 || len(fixes) == 1 && fixes[0].label == T("action.retry")) {
			ui.Text(e.Remediation).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSec), s.LineHeight(1.35))
		}
		// Details, folded away.
		key := "fail-details:" + jobID + e.Code
		open := ui.NewSignal(a.logOpen[key])
		v := open.Peek()
		kit.Disclosure(&v, T("fail.details"), "").Key("details").Style(s.Margin(0, -8)).OnClick(func() {
			next := !open.Peek()
			a.logOpen[key] = next
			open.Set(next)
		})
		ui.Show(open.Get, func() {
			ui.Column().Key("detail").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(e.Code).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSec), s.Font(kit.MonoFont)).Selectable()
				cause := strings.TrimSpace(e.Cause)
				tail := a.logTail(jobID, 12)
				if e.Code == "PROJECT_BUILD_FAILED" && cause != "" {
					tail, cause = cause, "" // its last lines are the cause
				}
				if cause != "" {
					ui.Text(cause).Style(s.FontSize(design.FontSmall), s.TextColor(ldTextSec), s.LineHeight(1.35)).Selectable()
				}
				if tail != "" {
					ui.Box().Key("tail").Style(s.Width(s.Fill), s.Radius(8), s.Background(ldSunken)).Children(func() {
						ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Padding(10, 40, 10, 12), s.Gap(2)).Selectable().Children(func() {
								for i, l := range strings.Split(tail, "\n") {
									ui.Text(l).Key(i).Style(s.Font(kit.MonoFont), s.FontSize(11), s.TextColor(ldTextSec), s.SingleLine(true))
								}
							})
						})
						ui.Box().Style(s.Position(s.Absolute), s.Top(4), s.Right(4)).Children(func() {
							kit.CopyButton(tail, T("common.copy")).Key("copy")
						})
					})
				}
			})
		})
	})
}

// logTail is the last n lines of a build's log, one per line.
func (a *App) logTail(jobID string, n int) string {
	if jobID == "" {
		return ""
	}
	ls := a.logs[jobID]
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(l.Message)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
