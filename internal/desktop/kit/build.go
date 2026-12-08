package kit

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

// StepState is one timeline step's state.
type StepState int

const (
	StepPending StepState = iota
	StepActive
	StepDone
	StepFailed
	StepSkipped
)

// Step is one visible pipeline stage.
type Step struct {
	Label    string
	Detail   string // right-aligned detail, e.g. "4.2 of 9.8 MB"
	State    StepState
	Progress float64 // 0..1 when measurable, <0 otherwise (active only)
}

// LogLine is one rendered log line.
type LogLine struct {
	Time, Level, Text string
}

var (
	ldWell        = s.LightDark(design.Light.Well, design.Dark.Well)
	ldGroupBorder = s.LightDark(design.Light.GroupBorder, design.Dark.GroupBorder)
	ldAccentSoft  = s.LightDark(design.Light.AccentSoft, design.Dark.AccentSoft)
	ldAlt         = s.LightDark(design.Light.Alt, design.Dark.Alt)
)

// LogViewer shows structured log lines in a monospaced well.
func LogViewer(lines []LogLine, maxHeight float32) ui.Element {
	return ui.ScrollView().Style(s.MaxHeight(maxHeight), s.Background(ldWell), s.Radius(design.RadiusCard), s.BorderWidth(0.5), s.BorderColor(ldGroupBorder)).
		Children(func() {
			ui.Column().Style(s.Padding(10, 14), s.Gap(3)).Selectable().Children(func() {
				if len(lines) == 0 {
					Mono("—")
				}
				for i, l := range lines {
					ui.Row().Key(i).Style(s.Gap(12), s.Align(s.Start)).Children(func() {
						ui.Text(l.Time).Style(s.Font(MonoFont), s.FontSize(11), s.TextColor(ldTextTertiary), s.NoShrink(true))
						col := ldTextSecondary
						switch strings.ToLower(l.Level) {
						case "error":
							col = ldDanger
						case "warn":
							col = ldWarning
						}
						ui.Text(l.Text).Style(s.Font(MonoFont), s.FontSize(11), s.TextColor(col), s.Grow(1), s.MinWidth(0))
					})
				}
			})
		}).Label("Build log")
}

// RuntimeDownloadInfo is what the first-time runtime card shows.
type RuntimeDownloadInfo struct {
	Title, Body                      string
	SizeLabel, SourceLabel, CacheLbl string
	Size, Source, Cache              string
	Approve, Cancel                  string
	Busy                             bool
	OnApprove, OnCancel              func()
}

// RuntimeDownloadCard asks once for the runtime download (spec §9C.9).
func RuntimeDownloadCard(d RuntimeDownloadInfo) {
	Card().Style(s.Padding(22), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Gap(14), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				Heading(d.Title)
				ui.Text(d.Body).Style(s.FontSize(design.FontBody), s.TextColor(ldTextSecondary), s.LineHeight(1.4))
			})
		})
		KeyValues([][2]string{{d.SizeLabel, d.Size}, {d.SourceLabel, d.Source}, {d.CacheLbl, d.Cache}}, map[int]bool{2: true})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			cb := Button(d.Cancel, ButtonOpts{}).Key("cancel")
			if d.OnCancel != nil {
				cb.OnClick(d.OnCancel)
			}
			ab := Button(d.Approve, ButtonOpts{Variant: Primary, Loading: d.Busy, Icon: icons.Download}).Key("approve")
			if d.OnApprove != nil {
				ab.OnClick(d.OnApprove)
				if !d.Busy {
					ui.Shortcut(0, ui.KeyEnter, d.OnApprove)
				}
			}
		})
	})
}

// TableColumn is one column of a Table header.
type TableColumn struct {
	Title string
	Width float32 // 0 = flexible
	End   bool    // right-aligned
}

// TableHeader draws a Finder-style column header row.
func TableHeader(cols []TableColumn, padX float32) {
	ui.Row().Style(s.Height(28), s.Padding(0, padX, 0, padX), s.Gap(12), s.Align(s.Center)).Children(func() {
		for _, col := range cols {
			attrs := []s.Attr{s.FontSize(design.FontCaption), s.FontWeight(s.Weight(design.WeightSemibold)), s.TextColor(ldTextSecondary), s.SingleLine(true)}
			if col.Width > 0 {
				attrs = append(attrs, s.Width(col.Width), s.NoShrink(true))
			} else {
				attrs = append(attrs, s.Grow(1), s.Basis(0), s.MinWidth(0))
			}
			if col.End {
				attrs = append(attrs, s.TextAlign(s.End))
			}
			ui.Text(col.Title).Style(attrs...)
		}
	})
	Hairline()
}

// TableRowBG gives table row i its alternating fill and hover.
func TableRowBG(row ui.Element, i int, selected bool) {
	if selected {
		row.Style(s.Background(ldAccentSoft))
		return
	}
	var attrs []s.Attr
	if i%2 == 1 {
		attrs = append(attrs, s.Background(ldAlt))
	}
	attrs = append(attrs, s.Hover(s.Background(ldHover)), s.FocusVisible(s.Background(ldHover)))
	row.Style(attrs...)
}
