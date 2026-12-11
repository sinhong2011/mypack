package app

import (
	"github.com/egoist/mygo"
	"log"
	"net/url"
	"runtime"
	"strings"
	"time"

	"mypack.dev/mypack/runtime/navigation"
	"mypack.dev/mypack/runtime/routing"
)

// openLink opens an http(s) link that leaves this app: in the MyPack app that
// owns its host when link routing finds one, else in the default browser.
func (a *App) openLink(raw string) {
	if e, ok := a.routeTarget(raw); ok {
		name, args, err := routing.Command(runtime.GOOS, e, raw)
		if err == nil {
			log.Printf("mypack-runtime: link-routing: %s -> %s (%s %s)", hostOf(raw), e.Identifier, name, redactArgs(args, raw))
			go func() {
				if err := routing.Start(name, args...); err != nil {
					log.Printf("mypack-runtime: link-routing: cannot start %s: %v; using the browser", e.Identifier, err)
					openExternal(raw)
				}
			}()
			return
		}
		log.Printf("mypack-runtime: link-routing: %v; using the browser", err)
	}
	openExternal(raw)
}

// routeTarget returns the other installed MyPack app that owns raw's host.
func (a *App) routeTarget(raw string) (routing.Entry, bool) {
	if !a.cfg.Native.LinkRoutingEnabled() {
		return routing.Entry{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return routing.Entry{}, false
	}
	return a.routes.Lookup(u.Hostname(), a.cfg.App.Identifier)
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return "?"
}

// redactArgs keeps URLs out of logs (paths and queries can be private).
func redactArgs(args []string, raw string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == raw {
			a = "<url:" + hostOf(raw) + ">"
		}
		out[i] = a
	}
	return strings.Join(out, " ")
}

// firstWebURL returns the first http(s) URL among command-line arguments.
func firstWebURL(args []string) string {
	for _, a := range args {
		if isWebURL(a) {
			return a
		}
	}
	return ""
}

func isWebURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && !strings.ContainsAny(s, " \t\r\n")
}

// decoratePageContextMenu puts "Open in Browser" on a page's context menu:
// a link's item at the top, the stock "Open Link in New Window" so it
// actually leaves the app, and "Open Page in Browser" for the current
// address. Sites often ship their own "Open in browser" link to the same
// host; that stays inside the app. These items always use the default
// browser.
func decoratePageContextMenu(menu *mygo.Menu, linkURL, pageURL string, open func(string)) {
	if menu == nil || open == nil {
		return
	}
	if isWebURL(linkURL) {
		menu.Insert(0, &mygo.MenuItem{
			Label: "Open Link in Browser",
			Click: func(*mygo.MenuItem, *mygo.Window) { open(linkURL) },
		})
		if it := menu.ItemByID(mygo.ContextMenuOpenLinkInNewWindow); it != nil {
			it.Click = func(*mygo.MenuItem, *mygo.Window) { open(linkURL) }
		}
	}
	if isWebURL(pageURL) {
		menu.Append(mygo.Separator(), &mygo.MenuItem{
			Label: "Open Page in Browser",
			Click: func(*mygo.MenuItem, *mygo.Window) { open(pageURL) },
		})
	}
}

func (a *App) decorateContextMenu(p *mygo.Page, e *mygo.ContextMenuEvent) {
	if a == nil || e == nil {
		return
	}
	pageURL := ""
	if p != nil {
		pageURL = p.URL()
	}
	decoratePageContextMenu(e.Menu, e.LinkURL, pageURL, openExternal)
	if e.Menu == nil || a.policy == nil || !isWebURL(e.LinkURL) {
		return
	}
	// WebKitGTK's "Open Link" is often not a user gesture, so the
	// navigation policy would keep another site inside the app. When the
	// link would leave on a click, make the stock item do that.
	if a.policy.Navigate(e.LinkURL, true) != navigation.External {
		return
	}
	if it := e.Menu.ItemByID(mygo.ContextMenuOpenLink); it != nil {
		u := e.LinkURL
		it.Click = func(*mygo.MenuItem, *mygo.Window) { a.openLink(u) }
	}
}

// incomingAction decides what to do with a URL another app handed to this one:
// open it in the main window when it belongs to this app, else in the
// browser. It is never routed on to a third app (no hand-off loops).
func (a *App) incomingAction(raw string) navigation.Action {
	if !incomingOK(raw, a.policy) {
		return navigation.Block
	}
	// Treated as a user click: the user followed a link in another app.
	switch a.policy.Navigate(raw, true) {
	case navigation.Internal:
		return navigation.Internal
	default:
		return navigation.External
	}
}

// rememberIncoming is true the first time raw is seen in a one-second
// window. macOS may deliver the same launch URL as argv and as OnOpenURL.
func (a *App) rememberIncoming(raw string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if raw == a.lastIncoming && time.Since(a.lastIncomingAt) < time.Second {
		return false
	}
	a.lastIncoming, a.lastIncomingAt = raw, time.Now()
	return true
}

// handleIncomingURL receives a URL from OnOpenURL / a second instance.
func (a *App) handleIncomingURL(raw string) {
	raw = a.rewriteIncoming(raw)
	if raw == "" || !a.rememberIncoming(raw) {
		return
	}
	if a.group != nil {
		a.mu.Lock()
		started := a.started
		if !started {
			a.pendingIncoming = raw
		}
		a.mu.Unlock()
		if started && a.group.handleIncoming(raw) {
			return
		}
		if !started {
			return
		}
	}
	act := a.incomingAction(raw)
	log.Printf("mypack-runtime: incoming url host=%s -> %s", hostOf(raw), act)
	switch act {
	case navigation.Internal:
		a.mu.Lock()
		started := a.started
		if !started {
			a.startURL = raw // the first window has not been created yet
		}
		a.mu.Unlock()
		if started {
			a.mu.Lock()
			tabs := a.tabs
			a.mu.Unlock()
			if tabs != nil {
				a.showMain()
				mygo.RunOnMain(func() { tabs.open(raw, true) })
				return
			}
			a.navigateMain(raw)
		}
	case navigation.External:
		openExternal(raw)
	}
}

// useLaunchURL applies a URL passed on the command line at launch.
func (a *App) useLaunchURL(raw string) {
	raw = a.rewriteIncoming(raw)
	if raw == "" || !a.rememberIncoming(raw) {
		return
	}
	act := a.incomingAction(raw)
	log.Printf("mypack-runtime: launch url host=%s -> %s", hostOf(raw), act)
	if a.group != nil {
		a.pendingIncoming = raw
		return
	}
	switch act {
	case navigation.Internal:
		a.startURL = raw
	case navigation.External:
		openExternal(raw)
	}
}

// navigateMain loads raw in the main window and brings it to the front.
func (a *App) navigateMain(raw string) {
	a.mu.Lock()
	w := a.main
	p := a.windows[w]
	a.mu.Unlock()
	if w == nil || w.IsDestroyed() || p == nil {
		// Closed main window (macOS keeps the app alive): reopen on the URL.
		nw, np := a.openWindow(true, raw, "main", false)
		a.mu.Lock()
		a.main = nw
		a.mu.Unlock()
		a.attachMain(nw, np)
		return
	}
	if err := p.LoadURL(raw); err != nil {
		log.Printf("mypack-runtime: cannot open incoming url: %v", err)
	}
	a.showMain()
}
