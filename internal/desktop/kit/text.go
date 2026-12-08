// Package kit is mypack's own motion-first component library on base MyGo
// ui: buttons, fields, switches, segmented controls, grouped rows, sheets,
// toasts, progress, app icons and the build scene. Every component reads
// design tokens only and has its motion built in (hover, press, focus,
// enter/exit, state changes) through one engine (motion.go), honouring
// Reduce Motion. Components render state handed to them and report user
// intent; they never call the application service.
package kit

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
)

var (
	ldText          = style.LightDark(design.Light.Text, design.Dark.Text)
	ldTextSecondary = style.LightDark(design.Light.TextSecondary, design.Dark.TextSecondary)
	ldTextTertiary  = style.LightDark(design.Light.TextTertiary, design.Dark.TextTertiary)
)

// LargeTitle is the Display style (28 bold, tight tracking).
func LargeTitle(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontDisplay), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackDisplay)).Role(ui.RoleHeading)
}

// Eyebrow is a small uppercase label over a section (10 semibold, open
// tracking), as editorial layouts set them.
func Eyebrow(s string) ui.Element {
	return ui.Text(strings.ToUpper(s)).Style(style.FontSize(design.FontMicro+0.5), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldTextTertiary), style.LetterSpacing(design.TrackEyebrow)).Role(ui.RoleHeading)
}

// PageTitle is the Title style (20 semibold).
func PageTitle(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontTitle1), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldText), style.LetterSpacing(design.TrackTitle)).Role(ui.RoleHeading)
}

// Heading is a section heading (15 semibold).
func Heading(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldText)).Role(ui.RoleHeading)
}

// Headline is the Headline style (13 semibold).
func Headline(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontBody), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldText))
}

// Body is primary body text.
func Body(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontBody), style.TextColor(ldText))
}

// Secondary is secondary-label body text.
func Secondary(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontBody), style.TextColor(ldTextSecondary))
}

// Caption is small secondary text (11).
func Caption(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontCaption), style.TextColor(ldTextSecondary))
}

// Footnote is 12 pt tertiary text.
func Footnote(s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextTertiary))
}

// Overline is a section header above grouped content.
func Overline(s string) ui.Element { return Eyebrow(s) }

// SectionHeader is a library section title with an optional count.
func SectionHeader(title, count string) ui.Element {
	return ui.Row().Style(style.Gap(8), style.Align(style.Baseline)).Children(func() {
		ui.Text(title).Style(style.FontSize(design.FontTitle2), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackTitle)).Role(ui.RoleHeading)
		if count != "" {
			ui.Text(count).Style(style.FontSize(design.FontBody), style.TextColor(ldTextTertiary), style.FontFeatures("tnum"))
		}
	})
}

// Mono is monospaced text (paths, hashes, logs).
func Mono(s string) ui.Element {
	return ui.Text(s).Style(style.Font(MonoFont), style.FontSize(design.FontSmall), style.TextColor(ldTextSecondary))
}

// MonoFont is the platform's monospaced UI font.
var MonoFont = func() string {
	switch runtime.GOOS {
	case "darwin":
		return "Menlo"
	case "windows":
		return "Cascadia Mono"
	}
	return "monospace"
}()

// HotkeyText renders "mod+shift+n", or an accelerator such as
// "CmdOrCtrl+Shift+N" or "Alt+Space", the platform way: ⇧⌘N and ⌥Space
// on macOS, Ctrl+Shift+N and Alt+Space elsewhere.
func HotkeyText(keys string) string {
	return hotkeyText(keys, runtime.GOOS == "darwin")
}

// HotkeyParts is a hotkey's keys one by one, as keycaps show them: ⌥ ⇧
// Space on macOS, Alt Shift Space elsewhere.
func HotkeyParts(keys string) []string {
	return hotkeyParts(keys, runtime.GOOS == "darwin")
}

func hotkeyText(keys string, mac bool) string {
	if mac {
		return strings.Join(hotkeyParts(keys, mac), "")
	}
	return strings.Join(hotkeyParts(keys, mac), "+")
}

func hotkeyParts(keys string, mac bool) []string {
	if keys == "" {
		return nil
	}
	parts := strings.Split(keys, "+")
	if strings.HasSuffix(keys, "++") { // "Ctrl++" is Ctrl and the + key
		parts = append(parts[:len(parts)-2], "+")
	}
	var cmd, ctrl, alt, shift, super bool
	key := ""
	for _, k := range parts {
		switch strings.ToLower(k) {
		case "mod", "cmdorctrl", "commandorcontrol":
			cmd = true
		case "cmd", "command":
			// "cmd" has always been the platform's modifier here.
			cmd = true
		case "super", "meta", "win":
			if mac {
				cmd = true
			} else {
				super = true
			}
		case "ctrl", "control":
			if mac {
				ctrl = true
			} else {
				cmd = true
			}
		case "shift":
			shift = true
		case "alt", "opt", "option":
			alt = true
		default:
			key = keyText(k, mac)
		}
	}
	type mod struct {
		on bool
		s  string
	}
	order := []mod{{cmd, "Ctrl"}, {super, "Win"}, {alt, "Alt"}, {shift, "Shift"}}
	if mac {
		order = []mod{{ctrl, "⌃"}, {alt, "⌥"}, {shift, "⇧"}, {cmd, "⌘"}}
	}
	var out []string
	for _, m := range order {
		if m.on {
			out = append(out, m.s)
		}
	}
	if key != "" {
		out = append(out, key)
	}
	return out
}

// keyText is one key of a hotkey as a keycap shows it.
func keyText(k string, mac bool) string {
	switch strings.ToLower(k) {
	case "space":
		return "Space"
	case "enter", "return":
		if mac {
			return "↩"
		}
		return "Enter"
	case "escape", "esc":
		return "Esc"
	case "tab":
		if mac {
			return "⇥"
		}
		return "Tab"
	case "backspace":
		if mac {
			return "⌫"
		}
		return "Backspace"
	case "delete", "del":
		if mac {
			return "⌦"
		}
		return "Delete"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case "pageup":
		return "PgUp"
	case "pagedown":
		return "PgDn"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "plus":
		return "+"
	}
	return strings.ToUpper(k)
}
