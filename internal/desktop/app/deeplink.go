package app

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"mypack.dev/mypack/internal/appservice"
	"mypack.dev/mypack/internal/domain"
)

type deepLinkKind int

const (
	kindNone deepLinkKind = iota
	kindLibrary
	kindDiscover
	kindSettings
	kindCreate
	kindProject
	kindOpen
	kindApp
	kindInput
)

// deepLink is a mypack:// URL, or a file/website handed to the Builder.
type deepLink struct {
	kind       deepLinkKind
	projectID  string
	identifier string
	url        string
	pane       settingsPane
	input      string
}

func parseDeepLink(s string) deepLink {
	s = strings.TrimSpace(s)
	if s == "" {
		return deepLink{}
	}
	if rest, ok := rawQueryURL(s, "mypack://create?url="); ok {
		return deepLink{kind: kindCreate, url: rest}
	}
	if rest, ok := rawQueryURL(s, "mypack://open?url="); ok {
		return deepLink{kind: kindOpen, url: rest}
	}
	u, err := url.Parse(s)
	if err != nil || !strings.EqualFold(u.Scheme, "mypack") {
		return deepLink{kind: kindInput, input: s}
	}
	host := strings.ToLower(u.Host)
	path := strings.Trim(u.Path, "/")
	switch host {
	case "", "library":
		return deepLink{kind: kindLibrary}
	case "discover":
		return deepLink{kind: kindDiscover}
	case "settings":
		return deepLink{kind: kindSettings, pane: settingsPaneOf(path)}
	case "create":
		return deepLink{kind: kindCreate, url: u.Query().Get("url")}
	case "project":
		id, _, _ := strings.Cut(path, "/")
		return deepLink{kind: kindProject, projectID: id}
	case "open":
		return deepLink{kind: kindOpen, url: u.Query().Get("url")}
	case "app":
		id := path
		if i := strings.IndexByte(path, '/'); i >= 0 {
			id = path[:i]
		}
		target := u.Query().Get("url")
		if rest, ok := rawQueryURL(s, "mypack://app/"+id+"?url="); ok {
			target = rest
		}
		return deepLink{kind: kindApp, identifier: id, url: target}
	default:
		return deepLink{}
	}
}

// rawQueryURL reads the rest of a mypack://…?url= value: unencoded URLs keep
// their own query string; percent-encoded values are decoded.
func rawQueryURL(raw, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(raw, prefix)
	if !ok {
		return "", false
	}
	if !strings.Contains(rest, "://") {
		if dec, err := url.QueryUnescape(rest); err == nil && strings.Contains(dec, "://") {
			return dec, true
		}
	}
	return rest, true
}

func settingsPaneOf(id string) settingsPane {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return ""
	}
	for _, p := range settingsPanes() {
		if string(p.id) == id {
			return p.id
		}
	}
	return ""
}

// takeLaunchURL applies mypack:// arguments from a cold start. Library,
// Discover, Create and Project set the first-frame section; every kind is
// also queued so Settings / open / app still run after the window exists
// even if OnOpenURL never repeats the argv URL.
func (a *App) takeLaunchURL(args []string) {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "mypack://") {
			continue
		}
		switch d := parseDeepLink(arg); d.kind {
		case kindLibrary:
			a.section = secLibrary
		case kindDiscover:
			a.section = secDiscover
		case kindCreate:
			a.section = secCreate
			if d.url != "" {
				a.create.setInput(d.url)
			}
		case kindProject:
			if validID(d.projectID) {
				a.section, a.projectID = secProject, d.projectID
			}
		}
		a.openExternalInput(arg)
	}
}

// openExternalInput handles a URL/file given by the OS (open-with, deep link).
func (a *App) openExternalInput(s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	// macOS may deliver the launch URL as an Apple Event and again as a
	// command-line argument; Windows/Linux as both OnOpenURL and args.
	if s == a.lastInput && time.Since(a.lastInputAt) < time.Second {
		return
	}
	a.lastInput, a.lastInputAt = s, time.Now()
	if a.win == nil {
		a.pendingInput = s
		return
	}
	a.applyDeepLink(parseDeepLink(s))
}

func (a *App) drainPendingInput() {
	if a.pendingInput == "" {
		return
	}
	s := a.pendingInput
	a.pendingInput = ""
	a.applyDeepLink(parseDeepLink(s))
}

func (a *App) applyDeepLink(d deepLink) {
	switch d.kind {
	case kindLibrary:
		a.win.Update(func() { a.nav(secLibrary); a.showWindow() })
	case kindDiscover:
		a.win.Update(func() { a.nav(secDiscover); a.showWindow() })
	case kindSettings:
		a.win.Update(func() { a.showWindow(); a.openSettings(d.pane) })
	case kindCreate:
		a.win.Update(func() {
			a.create.reset(a.host)
			if d.url != "" {
				a.create.setInput(d.url)
			}
			a.nav(secCreate)
			a.showWindow()
		})
	case kindProject:
		if validID(d.projectID) {
			a.win.Update(func() { a.openProject(d.projectID, 0); a.showWindow() })
		}
	case kindOpen:
		if d.url == "" {
			a.win.Update(func() { a.nav(secLibrary); a.showWindow() })
			return
		}
		a.openRoutedURL("", d.url)
	case kindApp:
		if d.identifier == "" {
			a.win.Update(func() { a.showWindow() })
			return
		}
		a.openRoutedURL(d.identifier, d.url)
	case kindInput:
		a.win.Update(func() {
			a.create.reset(a.host)
			a.create.setInput(d.input)
			a.nav(secCreate)
			a.showWindow()
		})
	default:
		a.win.Update(func() { a.showWindow() })
	}
}

// openRoutedURL asks the service to open raw in an installed app. When no
// app owns the host, Create is offered with that address filled in.
func (a *App) openRoutedURL(identifier, raw string) {
	if isFake() {
		err := a.svc.OpenAppURL(context.Background(), identifier, raw)
		a.onOpenAppURL(identifier, raw, err)
		return
	}
	a.do(func(ctx context.Context) error {
		return a.svc.OpenAppURL(ctx, identifier, raw)
	}, func(err error) { a.onOpenAppURL(identifier, raw, err) })
}

func (a *App) onOpenAppURL(identifier, raw string, err error) {
	var de *domain.Error
	if errors.As(err, &de) && de.Code == appservice.CodeNotFound && identifier == "" && raw != "" {
		a.create.reset(a.host)
		a.create.setInput(raw)
		a.nav(secCreate)
		a.showWindow()
		return
	}
	if err != nil {
		a.toastErr(err)
		a.showWindow()
	}
}
