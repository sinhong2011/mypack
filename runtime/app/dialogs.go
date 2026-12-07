//go:build !mypack_lite

package app

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Native UI dialogs of the full runtime. The Lite runtime (mypack_lite) has
// no UI toolkit: its sign-in prompt is a small web page (lite.go) and it
// has no find bar (webview.findInPage selects the full runtime).

func (f *credForm) view() {
	user := ui.NewSignal(f.user)
	pass := ui.NewSignal(f.pass)
	submit := func() {
		f.submit(user.Peek(), pass.Peek())
	}
	ui.Shortcut(0, ui.KeyEscape, f.cancel)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
		ui.Text("Sign in to " + f.host).Style(s.FontWeight(s.Bold))
		if f.realm != "" {
			ui.Text(f.realm).Style(s.TextColor(s.Palette.TextMuted))
		}
		u := ui.TextInput(user).Placeholder("Username").OnSubmit(submit).Label("Username")
		p := ui.TextInput(pass).Placeholder("Password").Password(true).OnSubmit(submit).Label("Password")
		if f.focusPass {
			p.AutoFocus()
		} else {
			u.AutoFocus()
		}
		ui.Spacer()
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(f.cancel)
			ui.PrimaryButton("Sign In").OnClick(submit)
		})
	})
}

// openCredentialsWindow shows f in a native UI window.
func openCredentialsWindow(opts mygo.WindowOptions, f *credForm) *mygo.Window {
	opts.Content = ui.View(f.view)
	return mygo.NewWindow(opts)
}

// ---- Find in page (webview.findInPage) ------------------------------------

type findBar struct {
	page    *mygo.Page
	win     *mygo.Window
	query   *ui.Signal[string]
	matches *ui.Signal[int]
	active  *ui.Signal[int]
	case_   bool
	close   func()
}

func (f *findBar) run(next, backward bool) {
	q, mc := f.query.Peek(), f.case_
	go func() {
		if q == "" {
			f.page.StopFindInPage()
			f.win.Update(func() {
				f.matches.Set(0)
				f.active.Set(0)
			})
			return
		}
		res, err := f.page.FindInPage(q, mygo.FindOptions{MatchCase: mc, Backward: backward, FindNext: next})
		if err != nil {
			return
		}
		f.win.Update(func() {
			f.matches.Set(res.Matches)
			f.active.Set(res.Active)
		})
	}()
}

func (f *findBar) view() {
	ui.Shortcut(0, ui.KeyEscape, f.close)
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
		ui.TextInput(f.query).
			Placeholder("Find in page").
			OnSubmit(func() { f.run(true, false) }).
			OnChange(func() { f.run(false, false) }).
			Label("Find").
			AutoFocus().
			Style(s.Grow(1))
		ui.Show(func() bool { return f.query.Get() != "" }, func() {
			ui.Text(func() string {
				m := f.matches.Get()
				if m == 0 {
					return "No matches"
				}
				return fmt.Sprintf("%d / %d", f.active.Get(), m)
			}).Style(s.TextColor(s.Palette.TextMuted))
		})
		ui.Button("Prev").OnClick(func() {
			f.run(true, true)
		})
		ui.Button("Next").OnClick(func() {
			f.run(true, false)
		})
		ui.Button("Done").OnClick(f.close)
	})
}

func (a *App) openFind(win *mygo.Window) {
	w, p := a.pageFor(win)
	if p == nil {
		return
	}
	a.mu.Lock()
	if ex := a.finds[w]; ex != nil && !ex.IsDestroyed() {
		a.mu.Unlock()
		ex.Show()
		ex.Focus()
		return
	}
	a.mu.Unlock()
	f := &findBar{
		page:    p,
		query:   ui.NewSignal(""),
		matches: ui.NewSignal(0),
		active:  ui.NewSignal(0),
	}
	f.close = func() {
		p.StopFindInPage()
		a.mu.Lock()
		fw := a.finds[w]
		delete(a.finds, w)
		a.mu.Unlock()
		if fw != nil {
			go fw.Close()
		}
	}
	b := w.Bounds()
	fw := mygo.NewWindow(mygo.WindowOptions{
		Title: "Find", Width: 460, Height: 56, DisableResize: true, Parent: w,
		X: b.X + max(0, b.Width-480), Y: b.Y + 60,
		Content: ui.View(f.view),
	})
	f.win = fw
	a.mu.Lock()
	a.finds[w] = fw
	a.mu.Unlock()
	fw.OnClosed(func() {
		p.StopFindInPage()
		a.mu.Lock()
		if a.finds[w] == fw {
			delete(a.finds, w)
		}
		a.mu.Unlock()
	})
}
