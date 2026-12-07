package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/design"
	"mypack.dev/mypack/internal/desktop/kit"
	"mypack.dev/mypack/internal/desktop/kit/icons"
)

var (
	scFill         = style.LightDark(design.Light.Fill, design.Dark.Fill)
	scBorder       = style.LightDark(design.Light.Border, design.Dark.Border)
	scBorderStrong = style.LightDark(design.Light.BorderStrong, design.Dark.BorderStrong)
	scTextTert     = style.LightDark(design.Light.TextTertiary, design.Dark.TextTertiary)
	scWarning      = style.LightDark(design.Light.Warning, design.Dark.Warning)
	scFieldRest    = style.LightDark(design.Light.FieldRest, design.Dark.FieldRest)
	scRecBorder    = style.LightDark(design.Fade(design.Light.Text, 0.45), design.Fade(design.Dark.Text, 0.45))
)

// Keyboard shortcuts: the keys MyPack's menus and quick launcher answer.
// Each has a default the user can change, or clear, in Settings ›
// Shortcuts; Help › Keyboard Shortcuts lists them all. They are kept as
// accelerators ("CmdOrCtrl+Shift+N"), which the menus take as they are
// and kit.HotkeyText shows the platform's way.

// Shortcut IDs, which ui-state.json keeps the user's choices under.
const (
	scLauncher   = "launcher"
	scPalette    = "palette"
	scSettings   = "settings"
	scShortcuts  = "shortcuts"
	scNewApp     = "newApp"
	scNewGroup   = "newGroup"
	scBuild      = "build"
	scOpen       = "open"
	scLibrary    = "library"
	scDiscover   = "discover"
	scBuilds     = "builds"
	scRuntimes   = "runtimes"
	scExtensions = "extensions"
	scFind       = "find"
)

type shortcutDef struct {
	id    string
	label string // message ID
	group string // message ID of its group
	def   string // the default accelerator
	// global shortcuts work while another app is in front.
	global bool
}

// shortcutDefs lists the shortcuts the user can change, in the order
// Settings and the reference show them.
func shortcutDefs() []shortcutDef {
	const gen, file, view = "shortcuts.group.general", "menu.file", "menu.view"
	return []shortcutDef{
		{scLauncher, "launcher.setting", "shortcuts.group.global", launcherDefault(), true},
		{scPalette, "shortcuts.palette", gen, "CmdOrCtrl+K", false},
		{scSettings, "nav.settings", gen, "CmdOrCtrl+,", false},
		{scShortcuts, "menu.shortcuts", gen, shortcutsDefault(), false},
		{scNewApp, "menu.newApp", file, "CmdOrCtrl+N", false},
		{scNewGroup, "shortcuts.newGroup", file, "CmdOrCtrl+Shift+N", false},
		{scBuild, "menu.build", file, "CmdOrCtrl+B", false},
		{scOpen, "shortcuts.open", file, "CmdOrCtrl+O", false},
		{scLibrary, "nav.library", view, "CmdOrCtrl+1", false},
		{scDiscover, "nav.discover", view, "CmdOrCtrl+2", false},
		{scBuilds, "nav.builds", view, "CmdOrCtrl+3", false},
		{scRuntimes, "nav.runtimes", view, "CmdOrCtrl+4", false},
		{scExtensions, "nav.extensions", view, "CmdOrCtrl+5", false},
		{scFind, "menu.find", view, "CmdOrCtrl+F", false},
	}
}

// launcherDefault is the quick launcher's default shortcut: Option-Shift-
// Space on macOS, where Option-Space is the shortcut of many launchers
// and chat apps; Alt-Space opens the window menu on Windows, and
// Alt-Shift switches its keyboard layout, so Ctrl+Alt+Space elsewhere.
func launcherDefault() string {
	if runtime.GOOS == "darwin" {
		return "Alt+Shift+Space"
	}
	return "Ctrl+Alt+Space"
}

// shortcutsDefault opens the shortcut reference: ⌃⇧/ on macOS, as in
// Triwarden (⌘? is the system's Help search), Ctrl+Shift+/ elsewhere.
func shortcutsDefault() string {
	if runtime.GOOS == "darwin" {
		return "Ctrl+Shift+/"
	}
	return "CmdOrCtrl+Shift+/"
}

func shortcutByID(id string) (shortcutDef, bool) {
	for _, d := range shortcutDefs() {
		if d.id == id {
			return d, true
		}
	}
	return shortcutDef{}, false
}

// accel is shortcut id's accelerator: the user's choice, else its
// default; "" when the user cleared it.
func (a *App) accel(id string) string {
	if v, ok := a.ui.Shortcuts[id]; ok {
		return v
	}
	d, _ := shortcutByID(id)
	return d.def
}

// menuAccel is id's accelerator for a menu item: none while a shortcut
// is being recorded, so that the keys reach the recorder.
func (a *App) menuAccel(id string) string {
	if a.set.recording != "" {
		return ""
	}
	return a.accel(id)
}

// hotkey is id's shortcut as the UI shows it, "" for none.
func (a *App) hotkey(id string) string { return kit.HotkeyText(a.accel(id)) }

func (a *App) shortcutCustomized(id string) bool {
	d, _ := shortcutByID(id)
	v, ok := a.ui.Shortcuts[id]
	return ok && normAccel(v, isMac()) != normAccel(d.def, isMac())
}

// setShortcut keeps acc ("" for none) as id's shortcut and puts it in
// force.
func (a *App) setShortcut(id, acc string) {
	d, _ := shortcutByID(id)
	if normAccel(acc, isMac()) == normAccel(d.def, isMac()) {
		delete(a.ui.Shortcuts, id)
	} else {
		if a.ui.Shortcuts == nil {
			a.ui.Shortcuts = map[string]string{}
		}
		a.ui.Shortcuts[id] = acc
	}
	a.ui.save()
	a.applyShortcuts()
}

func (a *App) resetShortcuts() {
	a.ui.Shortcuts = nil
	a.ui.save()
	a.applyShortcuts()
}

// applyShortcuts puts the shortcuts in force: the menus' and the
// launcher's.
func (a *App) applyShortcuts() {
	a.installMenu()
	a.syncLauncherShortcut()
	a.bump()
	a.redrawSettings()
}

func isMac() bool { return runtime.GOOS == "darwin" }

// normAccel is an accelerator in one spelling, for comparing two: its
// modifiers in a fixed order, the platform's command key as CmdOrCtrl.
func normAccel(s string, mac bool) string {
	if s == "" {
		return ""
	}
	parts := strings.Split(s, "+")
	if strings.HasSuffix(s, "++") {
		parts = append(parts[:len(parts)-2], "+")
	}
	var cmd, ctrl, alt, shift, super bool
	key := ""
	for i, p := range parts {
		lp := strings.ToLower(p)
		if i == len(parts)-1 {
			key = strings.ToUpper(lp)
			break
		}
		switch lp {
		case "cmdorctrl", "commandorcontrol", "mod":
			cmd = true
		case "cmd", "command", "super", "meta", "win":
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
		case "alt", "option", "opt":
			alt = true
		case "shift":
			shift = true
		}
	}
	var out []string
	for _, m := range []struct {
		on bool
		s  string
	}{{cmd, "CmdOrCtrl"}, {ctrl, "Ctrl"}, {super, "Super"}, {alt, "Alt"}, {shift, "Shift"}} {
		if m.on {
			out = append(out, m.s)
		}
	}
	return strings.Join(append(out, key), "+")
}

// reservedAccels are the system's and the Edit menu's shortcuts, which no
// shortcut of MyPack's takes.
var reservedAccels = []string{
	"CmdOrCtrl+Q", "CmdOrCtrl+W", "CmdOrCtrl+H", "CmdOrCtrl+M", "CmdOrCtrl+Alt+H",
	"CmdOrCtrl+C", "CmdOrCtrl+V", "CmdOrCtrl+X", "CmdOrCtrl+A", "CmdOrCtrl+Z", "CmdOrCtrl+Shift+Z",
	"CmdOrCtrl+Space", "CmdOrCtrl+Tab",
}

// accelKeyNames names the keys a shortcut may end with.
var accelKeyNames = func() map[ui.Key]string {
	m := map[ui.Key]string{
		ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete",
		ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
		ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
		ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/",
		ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]",
		ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
	}
	letters := []ui.Key{ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM,
		ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ}
	for i, k := range letters {
		m[k] = string(rune('A' + i))
	}
	for i, k := range []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		m[k] = string(rune('0' + i))
	}
	for i, k := range []ui.Key{ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12} {
		m[k] = "F" + string(rune('1'+i))
		if i >= 9 {
			m[k] = "F1" + string(rune('0'+i-9))
		}
	}
	return m
}()

// accelFromKey is the accelerator of a key pressed with mods: "" and
// false for a key no shortcut takes; "" and true for a modifier on its own,
// or a key that needs a modifier pressed alone (only function keys go
// without one).
func accelFromKey(k ui.Key, mods ui.Modifiers, mac bool) (string, bool) {
	name, ok := accelKeyNames[k]
	if !ok {
		return "", k == ui.KeyUnknown
	}
	cmdMod := ui.Ctrl
	if mac {
		cmdMod = ui.Super
	}
	var parts []string
	if mods&cmdMod != 0 {
		parts = append(parts, "CmdOrCtrl")
	}
	if mac && mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if !mac && mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if len(parts) == 0 && !(len(name) > 1 && name[0] == 'F' && name[1] >= '0' && name[1] <= '9') {
		return "", true // a key alone, or with Shift alone, is typing
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	return strings.Join(append(parts, name), "+"), true
}

// shortcutClash names what else answers acc: another shortcut's label,
// or the system's message for a reserved one; "" for none.
func (a *App) shortcutClash(id, acc string) string {
	mac := isMac()
	n := normAccel(acc, mac)
	for _, r := range reservedAccels {
		if normAccel(r, mac) == n {
			return T("shortcuts.reserved")
		}
	}
	for _, d := range shortcutDefs() {
		if d.id != id && normAccel(a.accel(d.id), mac) == n {
			return T("shortcuts.taken", "name", T(d.label))
		}
	}
	return ""
}

// ---- recording ---------------------------------------------------------------

// startRecording takes the next keys pressed as id's shortcut. The menus
// and the launcher let go of theirs meanwhile, so that pressing one of
// them records it rather than runs it.
func (a *App) startRecording(id string) {
	s := &a.set
	s.recording, s.recFocused, s.recErr, s.recErrID = id, false, "", id
	a.applyShortcuts()
}

func (a *App) stopRecording() {
	if a.set.recording == "" {
		return
	}
	a.set.recording, a.set.recFocused, a.set.recErr = "", false, ""
	a.applyShortcuts()
}

// recordKey takes one key pressed while id records; it reports whether
// it took it.
func (a *App) recordKey(id string, ev ui.KeyEvent) bool {
	if a.set.recording != id {
		return false
	}
	if ev.Mods == 0 {
		switch ev.Key {
		case ui.KeyEscape:
			a.stopRecording()
			return true
		case ui.KeyBackspace, ui.KeyDelete:
			a.set.recErr = ""
			a.setShortcutStop(id, "")
			return true
		case ui.KeyTab:
			a.stopRecording()
			return false // the focus moves on
		}
	}
	k := ev.Key
	if k == ui.KeyUnknown {
		k = ev.Physical
	}
	acc, ok := accelFromKey(k, ev.Mods, isMac())
	switch {
	case acc == "" && ok && k == ui.KeyUnknown:
		return true // a modifier on its own: wait for the key
	case acc == "":
		a.set.recErr = T("shortcuts.needsModifier")
		if !isMac() {
			a.set.recErr = T("shortcuts.needsModifier.other")
		}
		a.bump()
		return true
	}
	if clash := a.shortcutClash(id, acc); clash != "" {
		a.set.recErr = clash
		a.bump()
		return true
	}
	a.set.recErr = ""
	a.setShortcutStop(id, acc)
	return true
}

func (a *App) setShortcutStop(id, acc string) {
	a.set.recording, a.set.recFocused = "", false
	a.setShortcut(id, acc)
}

// keycaps draws a hotkey's keys one keycap each, as Settings › Shortcuts
// and the reference show them.
func keycaps(acc string) {
	ui.Row().Style(style.Gap(3), style.Align(style.Center), style.NoShrink(true)).AccessHidden(true).Children(func() {
		for i, k := range kit.HotkeyParts(acc) {
			ui.Text(k).Key(i).Style(
				style.FontSize(design.FontCaption),
				style.FontWeight(style.Weight(design.WeightSemibold)),
				style.TextColor(ldText),
				style.MinWidth(20), style.Height(20), style.Padding(0, 5, 0, 5),
				style.Align(style.Center), style.Justify(style.Center), style.TextAlign(style.Center),
				style.Radius(5), style.Background(scFill), style.BorderWidth(0.5), style.BorderColor(scBorder),
				style.SingleLine(true),
			)
		}
	})
}

// shortcutRecorder is a shortcut's field, as System Settings' are: its
// keys as keycaps, or a dashed "Record Shortcut" when it has none. A click
// records new keys (Esc gives up); ✕, on hover, turns it off. Why keys
// were refused shows under it.
func (a *App) shortcutRecorder(id string) {
	st := &a.set
	rec := st.recording == id
	acc := a.accel(id)
	d, _ := shortcutByID(id)
	ui.Column().Key("rec-"+id).Style(style.Gap(4), style.Align(style.End), style.NoShrink(true)).Children(func() {
		bHov := ui.NewSignal(false)
		xHov := ui.NewSignal(false)
		attrs := []style.Attr{
			style.Direction(style.Horizontal),
			style.Width(156), style.Height(30),
			style.Padding(0, 8, 0, 8), style.Gap(4),
			style.Align(style.Center), style.Justify(style.Center),
			style.Radius(design.RadiusControl), style.Cursor(style.CursorPointer),
			design.Transition(),
		}
		switch {
		case rec:
			attrs = append(attrs, style.BorderWidth(1.5), style.BorderColor(scRecBorder), style.Background(scFill))
		case st.recErr != "" && st.recErrID == id:
			attrs = append(attrs, style.BorderWidth(1), style.BorderColor(scWarning))
		case acc == "":
			attrs = append(attrs, style.BorderWidth(1), style.BorderColor(scBorderStrong), style.BorderStyle(style.Dashed))
		default:
			attrs = append(attrs, style.BorderWidth(1), style.BorderColor(scBorder), style.Background(scFieldRest))
		}
		b := ui.ButtonBase().Key("field").Label(T(d.label)).Description(kit.HotkeyText(acc)).
			Style(attrs...).FocusRing(false)
		b.OnKey(func(ev ui.KeyEvent) bool { return a.recordKey(id, ev) })
		b.OnHover(func(in bool) { bHov.Set(in) })
		if rec {
			b.AutoFocus()
			b.OnFocus(func(f bool) {
				if f {
					st.recFocused = true
				} else if st.recFocused {
					a.stopRecording() // the focus went elsewhere: give up
				}
			})
		} else {
			b.OnClick(func() {
				a.startRecording(id)
			})
		}
		b.Children(func() {
			switch {
			case rec:
				ui.Text(T("shortcuts.recording")).Style(style.FontSize(design.FontSmall), style.TextColor(ldTextSec), style.SingleLine(true))
			case acc == "":
				ui.Text(T("shortcuts.recordNew")).Style(style.FontSize(design.FontSmall), style.TextColor(scTextTert), style.SingleLine(true))
			default:
				keycaps(acc)
			}
		})
		// ✕ turns it off: over the field's right end, while hovered.
		ui.Show(func() bool { return acc != "" && !rec && (bHov.Get() || xHov.Get()) }, func() {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Height(30), style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				x := ui.ButtonBase().Key("off").Label(T("shortcuts.turnOff")).Tooltip(T("shortcuts.turnOff")).
					Style(style.Width(18), style.Height(18), style.Align(style.Center), style.Justify(style.Center), style.Radius(9), style.Cursor(style.CursorPointer)).FocusRing(false)
				x.OnHover(func(in bool) { xHov.Set(in) })
				x.Children(func() { kit.Glyph(icons.Close, 11, scTextTert) })
				x.OnClick(func() {
					st.recErr = ""
					a.setShortcut(id, "")
				})
			})
		})
		if st.recErr != "" && st.recErrID == id {
			ui.Text(st.recErr).Style(style.FontSize(design.FontCaption), style.TextColor(scWarning), style.MaxWidth(220), style.TextAlign(style.End))
		}
	})
}

// settingsShortcuts is Settings › Shortcuts: the keys that work anywhere
// (the quick launcher's), then those of MyPack's menus.
func (a *App) settingsShortcuts() {
	st := &a.set
	row := func(d shortcutDef) {
		label := T(d.label)
		if d.id == scLauncher {
			label = T("shortcuts.launcherKeys") // under the launcher's own row
		}
		kit.SettingRow(label, "", func() {
			if a.shortcutCustomized(d.id) && st.recording != d.id {
				kit.IconButton(icons.Undo, T("shortcuts.reset", "keys", kit.HotkeyText(d.def))).Key("reset").
					Style(style.Width(24), style.Height(24)).OnClick(func() {
					st.recErr = ""
					a.setShortcut(d.id, d.def)
				})
			}
			a.shortcutRecorder(d.id)
		})
	}
	kit.Group(T("shortcuts.group.global"), func() {
		on := a.launcherEnabled()
		desc := T("shortcuts.launcher.desc")
		if on && a.launcher.registered == "" && a.accel(scLauncher) != "" && st.recording != scLauncher {
			desc = T("launcher.setting.taken", "keys", a.hotkey(scLauncher))
		}
		kit.SettingIconRow(icons.Search, style.Color{}, T("launcher.setting"), desc, func() {
			v := on
			kit.Switch(&v, T("launcher.setting")).Key("sw-launcher").OnChange(func() {
				a.ui.LauncherOff = !v
				a.ui.save()
				a.syncLauncherShortcut()
				a.bump()
			})
		})
		if on {
			d, _ := shortcutByID(scLauncher)
			row(d)
		}
	})
	group := ""
	var defs []shortcutDef
	flush := func() {
		if len(defs) == 0 {
			return
		}
		list := defs
		kit.Group(T(group), func() {
			for _, d := range list {
				row(d)
			}
		})
		defs = nil
	}
	for _, d := range shortcutDefs() {
		if d.global {
			continue
		}
		if d.group != group {
			flush()
			group = d.group
		}
		defs = append(defs, d)
	}
	flush()
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		kit.Caption(T("shortcuts.hint")).Style(style.Grow(1), style.MinWidth(0))
		kit.Button(T("shortcuts.resetAll"), kit.ButtonOpts{Size: design.ControlSM, Disabled: len(a.ui.Shortcuts) == 0}).Key("reset-all").OnClick(func() {
			st.recErr = ""
			a.resetShortcuts()
		})
	})
}

// ---- Help › Keyboard Shortcuts -------------------------------------------------

// showShortcuts shows the keyboard shortcut reference in the main window.
func (a *App) showShortcuts() {
	a.showWindow()
	a.palette.open = false
	a.dlg.shortcuts, a.dlg.shortcutsQuery = true, ""
	a.bump()
}

type scLine struct{ label, keys string } // keys: an accelerator

type scSection struct {
	title string
	lines []scLine
}

// shortcutSections is every key MyPack answers to, by where it works:
// anywhere (the launcher), its menus' (as the user set them), then the
// keys of the launcher and the palette, and of its windows.
func (a *App) shortcutSections() []scSection {
	var secs []scSection
	for _, d := range shortcutDefs() {
		if d.global && !a.launcherEnabled() {
			continue
		}
		if len(secs) == 0 || secs[len(secs)-1].title != T(d.group) {
			secs = append(secs, scSection{title: T(d.group)})
		}
		s := &secs[len(secs)-1]
		s.lines = append(s.lines, scLine{T(d.label), a.accel(d.id)})
	}
	return append(secs, scSection{T("shortcuts.group.lists"), []scLine{
		{T("shortcuts.move"), "Up  Down"},
		{T("shortcuts.choose"), "Enter"},
		{T("shortcuts.second"), "CmdOrCtrl+Enter"},
		{T("launcher.close"), "Esc"},
	}}, scSection{T("shortcuts.group.window"), []scLine{
		{T("shortcuts.closeWindow"), "CmdOrCtrl+W"},
		{T("menu.quit"), "CmdOrCtrl+Q"},
	}})
}

// filterShortcuts keeps the lines matching q; a section's own title
// matching keeps all of it.
func filterShortcuts(secs []scSection, q string) []scSection {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return secs
	}
	var out []scSection
	for _, s := range secs {
		if strings.Contains(strings.ToLower(s.title), q) {
			out = append(out, s)
			continue
		}
		var keep []scLine
		for _, l := range s.lines {
			if strings.Contains(strings.ToLower(l.label), q) || strings.Contains(strings.ToLower(kit.HotkeyText(l.keys)), q) {
				keep = append(keep, l)
			}
		}
		if len(keep) > 0 {
			out = append(out, scSection{s.title, keep})
		}
	}
	return out
}

// splitShortcuts is where the reference's second column starts: the
// section that leaves the two columns closest in height (a section's
// heading counts as two lines).
func splitShortcuts(secs []scSection) int {
	h := func(s []scSection) (n int) {
		for _, x := range s {
			n += len(x.lines) + 2
		}
		return n
	}
	best, bestH := len(secs), h(secs)
	for i := 1; i < len(secs); i++ {
		if m := max(h(secs[:i]), h(secs[i:])); m < bestH {
			best, bestH = i, m
		}
	}
	return best
}

// shortcutsSheet is Help › Keyboard Shortcuts: a filterable two-column
// list of every key, drawn as keycaps, with what the modifier symbols
// mean.
func (a *App) shortcutsSheet() {
	a.sheetFor(func() bool { return a.dlg.shortcuts }, func(v bool) { a.dlg.shortcuts = v }, 680, func() {
		qSig := ui.NewSignal(a.dlg.shortcutsQuery)
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center), style.Radius(9), style.Background(scFill), style.NoShrink(true)).Children(func() {
				kit.Glyph(icons.Keyboard, 17, ldTextSec)
			})
			ui.Text(T("menu.shortcuts")).Style(style.FontSize(design.FontTitle3), style.FontWeight(style.Weight(design.WeightBold)), style.TextColor(ldText), style.LetterSpacing(design.TrackTitle), style.Grow(1), style.MinWidth(0)).Role(ui.RoleHeading)
			kit.SearchField(qSig, T("shortcuts.filter"), nil, 200)
		})
		ui.ScrollView().Style(style.MaxHeight(440)).Children(func() {
			ui.Dynamic(func() {
				a.rev.Get()
				q := qSig.Get()
				a.dlg.shortcutsQuery = q
				secs := filterShortcuts(a.shortcutSections(), q)
				if len(secs) == 0 {
					kit.Secondary(T("palette.empty")).Style(style.Padding(24, 0))
					return
				}
				split := splitShortcuts(secs)
				ui.Row().Style(style.Gap(28), style.Align(style.Start)).Children(func() {
					for col, part := range [][]scSection{secs[:split], secs[split:]} {
						ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(16)).Children(func() {
							for _, s := range part {
								ui.Column().Key(s.title).Style(style.Gap(1)).Children(func() {
									kit.Eyebrow(s.title).Style(style.Padding(0, 0, 4, 0))
									for _, l := range s.lines {
										ui.Row().Key(l.label).Style(style.Height(28), style.Gap(10), style.Align(style.Center)).Children(func() {
											ui.Text(l.label).Style(style.FontSize(design.FontBody), style.TextColor(ldText), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
											switch {
											case l.keys == "":
												ui.Text(T("shortcuts.none")).Style(style.FontSize(design.FontSmall), style.TextColor(scTextTert))
											case strings.Contains(l.keys, "  "): // alternatives
												ui.Row().Style(style.Gap(6)).Children(func() {
													for _, k := range strings.Split(l.keys, "  ") {
														keycaps(k)
													}
												})
											default:
												keycaps(l.keys)
											}
										})
									}
								})
							}
						})
					}
				})
			})
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
			// What the symbols mean, on the Mac's keyboards.
			if isMac() {
				ui.Row().Style(style.Gap(12), style.Grow(1), style.MinWidth(0)).Children(func() {
					for _, m := range [][2]string{{"⌘", "shortcuts.key.command"}, {"⌃", "shortcuts.key.control"}, {"⌥", "shortcuts.key.option"}, {"⇧", "shortcuts.key.shift"}} {
						ui.Row().Key(m[0]).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
							ui.Text(m[0]).Style(style.FontSize(design.FontSmall), style.FontWeight(style.Weight(design.WeightSemibold)), style.TextColor(ldTextSec))
							kit.Caption(T(m[1]))
						})
					}
				})
			} else {
				ui.Spacer()
			}
			kit.Button(T("shortcuts.customize"), kit.ButtonOpts{Icon: icons.Sliders}).Key("customize").OnClick(func() {
				a.dlg.shortcuts = false
				a.openSettings(paneShortcuts)
				a.bump()
			})
			kit.Button(T("common.close"), kit.ButtonOpts{Variant: kit.Primary}).Key("done").Style(style.MinWidth(84)).OnClick(func() {
				a.dlg.shortcuts = false
				a.bump()
			})
		})
	})
}
