package app

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
	"mypack.dev/mypack/internal/domain"
	"mypack.dev/mypack/pkg/config"
)

// runtimeCustomValue is the Advanced Settings picker choice that reveals a
// text field for any version, published or not.
const runtimeCustomValue = "custom"

// runtimeVerRe matches config.versionRe: a runtime pin like 1.0.10.
var runtimeVerRe = regexp.MustCompile(`^\d+(\.\d+){0,3}$`)

// runtimeVersionOptions is every unique published runtime, newest first,
// plus the project's current pin and the recommended default so a version
// that is already chosen never disappears from the list. Advanced Settings
// appends a Custom choice on top of this.
func runtimeVersionOptions(all []domain.RuntimeInfo, current, recommended string) []kit.Option {
	seen := map[string]bool{}
	var vers []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || v == runtimeCustomValue || seen[v] || !runtimeVerRe.MatchString(v) {
			return
		}
		seen[v] = true
		vers = append(vers, v)
	}
	add(recommended)
	add(current)
	for _, rt := range all {
		add(rt.Version)
	}
	sort.Slice(vers, func(i, j int) bool { return versionNewer(vers[i], vers[j]) })
	opts := make([]kit.Option, 0, len(vers))
	for _, v := range vers {
		label := v
		if v == recommended {
			label = v + " · " + T("set.runtime.recommended")
		}
		opts = append(opts, kit.Option{Value: v, Label: label})
	}
	return opts
}

// versionNewer reports whether a should sort before b (newest first).
func versionNewer(a, b string) bool {
	if a == b {
		return false
	}
	if config.RuntimeAtLeast(a, b) {
		return true
	}
	if config.RuntimeAtLeast(b, a) {
		return false
	}
	return a > b
}

// shownRuntimes keeps every platform of the runtime this MyPack pins new
// projects to, and older or newer versions only where a copy is on disk.
// The registry lists every version ever published, so without this a fresh
// install shows a full table of downloads nobody needs per old version.
func shownRuntimes(all []domain.RuntimeInfo, current string) []domain.RuntimeInfo {
	out := make([]domain.RuntimeInfo, 0, len(all))
	for _, rt := range all {
		if rt.Version == current || rt.Cached {
			out = append(out, rt)
		}
	}
	return out
}

// runtimesToolbar holds Refresh registry, as Discover holds its catalog refresh.
func (a *App) runtimesToolbar() {
	if a.rtBusy["@refresh"] != "" {
		ui.Box().Key("refresh").Style(style.Width(design.ToolbarControl), style.Height(design.ToolbarControl), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
			Role(ui.RoleProgress).Label(T("runtimes.refreshing")).Children(func() {
			kit.Spinner(16, design.Of().TextSecondary)
		})
		return
	}
	kit.ToolbarIcon(icons.Refresh, T("runtimes.refresh")).Key("refresh").OnClick(func() {
		a.runtimePageAction("refresh")
	})
}

func (a *App) runtimesView() {
	ldFill := style.LightDark(design.Light.Fill, design.Dark.Fill)
	ldTextTert := style.LightDark(design.Light.TextTertiary, design.Dark.TextTertiary)
	page(func() {
		kit.Secondary(T("runtimes.intro")).Style(style.LineHeight(1.45))

		// Storage, as macOS's Storage settings: a total over a segmented bar.
		st := a.storage
		total := st.RuntimeCache + st.Artifacts + st.Profiles
		kit.Card().Style(style.Padding(18, 20), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Align(style.Baseline), style.Gap(8)).Children(func() {
				kit.Heading(T("runtimes.storage"))
				ui.Spacer()
				ui.Text(bytesLabel(total)).Style(style.FontSize(design.FontTitle1), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.FontFeatures("tnum"))
			})
			cols := []struct {
				label string
				n     int64
				color style.Color
			}{
				{T("runtimes.storage.runtimes"), st.RuntimeCache, ldAccent},
				{T("runtimes.storage.builds"), st.Artifacts, design.Blue[3]},
				// A third step of the brand ramp, never grey: grey reads as
				// the empty track, so the bar looked unfilled.
				{T("runtimes.storage.data"), st.Profiles, design.Blue[9]},
			}
			ui.Row().Style(style.Height(16), style.Radius(8), style.Overflow(style.Clip), style.Background(ldFill), style.Gap(2), style.Align(style.Stretch)).Children(func() {
				for i, s := range cols {
					if total > 0 && s.n > 0 {
						ui.Box().Key(i).Style(style.Grow(float32(s.n)/float32(total)*100), style.Basis(0), style.Background(s.color))
					}
				}
				if total == 0 {
					ui.Box().Style(style.Grow(1))
				}
			})
			ui.Row().Style(style.Gap(24), style.Wrap(true)).Children(func() {
				for i, s := range cols {
					ui.Row().Key(i).Style(style.Gap(7), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Width(9), style.Height(9), style.Radius(4.5), style.Background(s.color))
						ui.Text(s.label).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec))
						ui.Text(bytesLabel(s.n)).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldText), style.FontFeatures("tnum"))
					})
				}
			})
			kit.Caption(T("runtimes.storage.note"))
			ui.Row().Style(style.Gap(8), style.Padding(4, 0, 0, 0)).Children(func() {
				clearBusy := a.rtBusy["@clear"] != ""
				kit.Button(T("runtimes.clearCache"), kit.ButtonOpts{Size: design.ControlSM, Variant: kit.Ghost, Icon: icons.Trash, Loading: clearBusy, Disabled: clearBusy || a.rtBusy["@refresh"] != ""}).Key("clear-cache").OnClick(func() {
					a.runtimePageAction("clear")
				})
			})
		})

		// Runtime table.
		ui.Column().Style(style.Gap(10)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Padding(0, 4)).Children(func() {
				ui.Text(T("runtimes.table")).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldText)).Role(ui.RoleHeading)
				ui.Spacer()
				kit.Glyph(icons.Folder, 12, ldTextTert)
				kit.Mono(a.runtimeCacheDir()).Style(style.FontSize(design.FontCaption), style.SingleLine(true))
			})
			design.Well(ui.Column().Style(style.Radius(design.RadiusCard), style.Overflow(style.Clip))).Role(ui.RoleTable).Label(T("runtimes.table")).Children(func() {
				kit.TableHeader([]kit.TableColumn{
					{Title: T("runtimes.col.platform")}, {Title: T("runtimes.col.version"), Width: 64},
					{Title: T("runtimes.col.size"), Width: 76, End: true}, {Title: T("runtimes.col.status"), Width: 130},
					{Title: T("runtimes.col.lastUsed"), Width: 104}, {Width: 150},
				}, 14)
				for i, rt := range shownRuntimes(a.runtimes, config.DefaultRuntimeVersion) {
					a.runtimeRow(rt, i)
				}
			})
			kit.Footnote(T("runtimes.source", "url", a.settings.RegistryURL)).Style(style.Padding(0, 4))
		})
	})
}

func (a *App) runtimeRow(rt domain.RuntimeInfo, i int) {
	ldAccentText := style.LightDark(design.Light.AccentText, design.Dark.AccentText)
	key := rt.Version + "/" + rt.Key
	busy := a.rtBusy[key]
	parts := strings.SplitN(rt.Key, "-", 2)
	osName, arch := parts[0], ""
	if len(parts) > 1 {
		arch = parts[1]
	}
	row := ui.Row().Key(key).Style(style.MinHeight(design.Row), style.Padding(0, 14, 0, 14), style.Gap(12), style.Align(style.Center)).Role(ui.RoleRow)
	kit.TableRowBG(row, i, false)
	row.Children(func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).Children(func() {
			icon := icons.Monitor
			if osName == "darwin" {
				icon = icons.Laptop
			}
			kit.Glyph(icon, 17, ldTextSec)
			ui.Column().Style(style.Gap(0), style.MinWidth(0)).Children(func() {
				ui.Text(osLabel(osName)+" · "+archLabel(osName, arch)).Style(style.FontSize(design.FontBody), style.TextColor(ldText), style.SingleLine(true))
				if osName == a.host.OS && arch == a.host.Arch {
					ui.Text(T("runtimes.thisDevice")).Style(style.FontSize(design.FontCaption), style.TextColor(ldAccentText))
				}
			})
		})
		ui.Text(rt.Version).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.Width(64), style.NoShrink(true), style.FontFeatures("tnum"))
		size := bytesLabel(rt.Size)
		if rt.Cached && rt.CacheSize > 0 {
			size = bytesLabel(rt.CacheSize)
		}
		ui.Text(size).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.Width(76), style.NoShrink(true), style.TextAlign(style.End), style.FontFeatures("tnum"))
		ui.Row().Style(style.Width(130), style.NoShrink(true)).Children(func() {
			switch {
			case busy == "download":
				ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
					kit.Caption(fmt.Sprintf("%s %d%%", T("runtimes.downloading"), int(a.rtProg[key]*100)))
					kit.ProgressBar(a.rtProg[key])
				})
			case rt.Cached && rt.Verified:
				kit.StatusDot(T("runtimes.verified"), kit.ToneSuccess)
			case rt.Cached:
				kit.StatusDot(T("runtimes.cached"), kit.ToneWarning)
			default:
				kit.StatusDot(T("runtimes.notDownloaded"), kit.ToneNeutral)
			}
		})
		last := "—"
		if !rt.LastUsed.IsZero() {
			last = ago(rt.LastUsed)
		}
		ui.Text(last).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.Width(104), style.NoShrink(true), style.SingleLine(true))
		ui.Row().Style(style.Width(150), style.NoShrink(true), style.Gap(6), style.Justify(style.End), style.Align(style.Center)).Children(func() {
			if !rt.Cached {
				kit.Button(T("action.download"), kit.ButtonOpts{Size: design.ControlSM, Icon: icons.Download, Loading: busy != ""}).Key("dl").OnClick(func() {
					a.runtimeAction(rt, "download")
				})
				return
			}
			kit.Button(T("action.verify"), kit.ButtonOpts{Size: design.ControlSM, Loading: busy == "verify", Disabled: busy != ""}).Key("v").OnClick(func() {
				a.runtimeAction(rt, "verify")
			})
			kit.Button("", kit.ButtonOpts{Size: design.ControlSM, Variant: kit.Ghost, Icon: icons.Trash,
				Tooltip: T("action.delete"), Disabled: busy != ""}).Key("d").Label(T("action.delete")).OnClick(func() {
				a.runtimeAction(rt, "delete")
			})
		})
	})
}

func (a *App) runtimeAction(rt domain.RuntimeInfo, what string) {
	key := rt.Version + "/" + rt.Key
	a.rtBusy[key] = what
	a.rtProg[key] = 0
	a.bump()
	a.do(func(ctx context.Context) error {
		switch what {
		case "download":
			_, err := a.svc.DownloadRuntime(ctx, rt.Version, rt.Key, func(done, total int64) {
				if total > 0 && a.win != nil {
					f := float64(done) / float64(total)
					a.win.Update(func() { a.rtProg[key] = f; a.bump() })
				}
			})
			return err
		case "verify":
			return a.svc.VerifyRuntime(ctx, rt.Version, rt.Key)
		default:
			return a.svc.DeleteRuntime(ctx, rt.Version, rt.Key)
		}
	}, func(err error) {
		delete(a.rtBusy, key)
		if err != nil {
			a.toastErr(err)
		} else if what == "verify" {
			a.toast(T("runtimes.verifiedToast"), "", 1)
		}
		a.reload("runtimes", "storage")
	})
}

// runtimePageAction runs Refresh registry or Clear runtime cache for the page.
func (a *App) runtimePageAction(what string) {
	key := "@" + what
	if what == "refresh" {
		key = "@refresh"
	} else {
		key = "@clear"
	}
	if a.rtBusy["@refresh"] != "" || a.rtBusy["@clear"] != "" {
		return
	}
	a.rtBusy[key] = what
	a.bump()
	var removed int
	a.do(func(ctx context.Context) error {
		switch what {
		case "refresh":
			return a.svc.RefreshRegistry(ctx)
		default:
			n, err := a.svc.ClearRuntimeCache(ctx)
			removed = n
			return err
		}
	}, func(err error) {
		delete(a.rtBusy, key)
		if err != nil {
			a.toastErr(err)
		} else if what == "refresh" {
			a.toast(T("runtimes.refresh.toast"), "", 1)
		} else if removed == 0 {
			a.toast(T("runtimes.clearCache.empty"), "", 1)
		} else {
			a.toast(T("runtimes.clearCache.toast", "n", removed), "", 1)
		}
		a.reload("runtimes", "storage")
	})
}
