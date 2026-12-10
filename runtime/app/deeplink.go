package app

import (
	"net/url"
	"strings"

	"mypack.dev/mypack/pkg/config"
	"mypack.dev/mypack/runtime/navigation"
)

// rewriteIncoming maps this app's custom URL scheme onto an http(s) URL of
// the wrapped site. Other URLs are returned unchanged; "" means drop.
func (a *App) rewriteIncoming(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || a.cfg == nil {
		return raw
	}
	scheme := config.URLScheme(a.cfg.App.Identifier)
	if scheme == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, scheme) {
		return raw
	}
	origin := a.home
	if origin == "" {
		origin = a.cfg.App.Source.Value
	}
	hosts := a.deeplinkHosts()
	out, ok := resolveAppURL(raw, origin, hosts)
	if !ok {
		return ""
	}
	return out
}

func (a *App) deeplinkHosts() []string {
	var hosts []string
	if a.policy != nil {
		hosts = append(hosts, a.policy.SafeDomains...)
	}
	if h := config.RegistrableHost(a.home); h != "" {
		hosts = append(hosts, h)
	}
	if a.cfg != nil {
		if h := config.RegistrableHost(a.cfg.App.Source.Value); h != "" {
			hosts = append(hosts, h)
		}
		hosts = append(hosts, a.cfg.WebView.Navigation.SafeDomains...)
		if a.cfg.IsGroup() {
			for _, m := range a.cfg.App.Group.Members {
				if h := config.RegistrableHost(m.URL); h != "" {
					hosts = append(hosts, h)
				}
			}
		}
	}
	return hosts
}

// resolveAppURL maps scheme://path onto origin, or onto a registered host
// when the deeplink's host is one of hosts.
//
//	app-mypack-com-x://i/status/1  →  https://x.com/i/status/1
func resolveAppURL(raw, origin string, hosts []string) (string, bool) {
	in, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || in.Scheme == "" {
		return "", false
	}
	base, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", false
	}
	switch strings.ToLower(base.Scheme) {
	case "http", "https":
	default:
		return "", false
	}
	out := *base
	out.User = nil
	out.RawQuery = in.RawQuery
	out.Fragment = in.Fragment
	host := strings.ToLower(in.Hostname())
	switch {
	case host == "":
		if in.Path != "" {
			out.Path = in.Path
		}
		out.RawPath = in.RawPath
	case hostAllowed(host, hosts, out.Hostname()):
		out.Host = in.Host
		if in.Path != "" {
			out.Path = in.Path
		} else {
			out.Path = "/"
		}
		out.RawPath = in.RawPath
	default:
		path := "/" + host
		if in.Path != "" && in.Path != "/" {
			path += in.Path
		} else if strings.HasSuffix(in.Path, "/") || strings.HasSuffix(raw, "/") && in.Path == "/" {
			path += "/"
		}
		out.Path = path
		out.RawPath = ""
	}
	if !hostAllowed(strings.ToLower(out.Hostname()), hosts, base.Hostname()) {
		return "", false
	}
	if out.Path == "" {
		out.Path = "/"
	}
	return out.String(), true
}

func hostAllowed(host string, hosts []string, originHost string) bool {
	if host == "" {
		return false
	}
	if originHost != "" && navigationHostMatch(host, strings.ToLower(originHost)) {
		return true
	}
	for _, d := range hosts {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(d, "*.")
		if d != "" && navigationHostMatch(host, d) {
			return true
		}
	}
	return false
}

func navigationHostMatch(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// firstIncomingArg returns the first http(s) or this-app-scheme URL in args.
func (a *App) firstIncomingArg(args []string) string {
	scheme := ""
	if a.cfg != nil {
		scheme = config.URLScheme(a.cfg.App.Identifier)
	}
	for _, s := range args {
		if isWebURL(s) {
			return s
		}
		if scheme == "" {
			continue
		}
		u, err := url.Parse(s)
		if err == nil && strings.EqualFold(u.Scheme, scheme) && !strings.ContainsAny(s, " \t\r\n") {
			return s
		}
	}
	return ""
}

func (a *App) applyPendingIncoming() {
	a.mu.Lock()
	pending := a.pendingIncoming
	a.pendingIncoming = ""
	a.mu.Unlock()
	if pending == "" || a.group == nil {
		return
	}
	a.group.handleIncoming(pending)
}

// incomingOK reports whether raw is a URL this app may be asked to open:
// http(s) of the wrapped site, or a local scheme serving it. javascript:
// and other page-internal schemes are never accepted from outside.
func incomingOK(raw string, p *navigation.Policy) bool {
	if p == nil || strings.ContainsAny(raw, " \t\r\n\x00") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "javascript", "data", "blob", "about", "file", "vbscript", "chrome", "chrome-extension", "view-source":
		return false
	default:
		return p.Navigate(raw, true) == navigation.Internal
	}
}
