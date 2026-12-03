// Package webext turns an unpacked browser extension (a folder with a
// WebExtension manifest.json, Manifest V2 or V3) into a MyPack userscript.
//
// MyPack runs no extension engine of its own. The content scripts of the
// extension (content_scripts: matches, exclude_matches, include_globs,
// exclude_globs, js, css, run_at, all_frames) become one generated
// userscript, which the userscript store installs and every app runs as any
// other script. A small shim gives the content scripts a subset of the
// chrome.* / browser.* API on top of the GM_* API:
//
//   - chrome.storage.local, .sync and .session (get, set, remove, clear,
//     getBytesInUse, onChanged); local and sync are kept in the script's GM
//     values, session only in the page
//   - chrome.runtime.id, getManifest, getURL, sendMessage, onMessage,
//     lastError (there is no background context: sendMessage fails with
//     Chrome's "Receiving end does not exist" error)
//   - chrome.i18n.getMessage, getUILanguage, getAcceptLanguages
//   - chrome.extension.getURL (Manifest V2)
//
// Other namespaces are not there (undefined), as in a browser that does
// not have them. Background pages and service workers, popups, options
// pages and the other parts of an extension do not run; Convert reports
// them as warnings for the install review.
//
// The scripts run in the page's JavaScript world, as all MyPack userscripts
// do (MyGo has no isolated worlds): chrome and browser are parameters of
// the script's function, not globals of the page.
package webext

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"mypack.dev/mypack/runtime/userscript"
)

// Limits keep a large extension from bloating every page.
const (
	MaxResources = 64
	// ResourceScheme is the scheme of the @resource addresses Convert
	// writes; Fetcher serves them from the extension folder.
	ResourceScheme = "webext"
)

// Manifest is the part of manifest.json that MyPack reads.
type Manifest struct {
	ManifestVersion int    `json:"manifest_version"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Description     string `json:"description"`
	Author          any    `json:"author"`
	HomepageURL     string `json:"homepage_url"`
	DefaultLocale   string `json:"default_locale"`
	Key             string `json:"key"`

	ContentScripts []ContentScript `json:"content_scripts"`
	Permissions    []any           `json:"permissions"`
	OptionalPerms  []any           `json:"optional_permissions"`
	HostPerms      []string        `json:"host_permissions"`
	WebAccessible  []any           `json:"web_accessible_resources"`

	Background      json.RawMessage `json:"background"`
	Action          json.RawMessage `json:"action"`
	BrowserAction   json.RawMessage `json:"browser_action"`
	PageAction      json.RawMessage `json:"page_action"`
	OptionsPage     string          `json:"options_page"`
	OptionsUI       json.RawMessage `json:"options_ui"`
	DevtoolsPage    string          `json:"devtools_page"`
	SidePanel       json.RawMessage `json:"side_panel"`
	Commands        json.RawMessage `json:"commands"`
	URLOverrides    json.RawMessage `json:"chrome_url_overrides"`
	DNR             json.RawMessage `json:"declarative_net_request"`
	Externally      json.RawMessage `json:"externally_connectable"`
	BrowserSettings json.RawMessage `json:"browser_specific_settings"`
}

// ContentScript is one content_scripts entry.
type ContentScript struct {
	Matches         []string `json:"matches"`
	ExcludeMatches  []string `json:"exclude_matches"`
	IncludeGlobs    []string `json:"include_globs"`
	ExcludeGlobs    []string `json:"exclude_globs"`
	JS              []string `json:"js"`
	CSS             []string `json:"css"`
	RunAt           string   `json:"run_at"`
	AllFrames       bool     `json:"all_frames"`
	MatchAboutBlank bool     `json:"match_about_blank"`
	World           string   `json:"world"`
}

// Package is a converted extension.
type Package struct {
	Dir      string
	Manifest Manifest
	// ID is the extension's id as Chrome derives it: from manifest "key"
	// when it has one, else from its name (Chrome uses the folder path).
	ID string
	// Script is the generated userscript.
	Script []byte
	// Warnings name the parts of the extension that do not run in MyPack.
	Warnings []string
}

// Fetcher serves the generated script's @resource addresses from the
// extension folder, so the userscript store can install it like any
// script, without the network.
func (p *Package) Fetcher() userscript.Fetcher { return Fetcher(p.Dir) }

// Fetcher serves webext:///<path> from dir.
func Fetcher(dir string) userscript.Fetcher {
	return func(_ context.Context, rawURL string) ([]byte, string, error) {
		u, err := url.Parse(rawURL)
		if err != nil || u.Scheme != ResourceScheme {
			return nil, "", fmt.Errorf("%s: not a file of the extension", rawURL)
		}
		rel, err := cleanRel(u.Path)
		if err != nil {
			return nil, "", err
		}
		b, err := readFile(dir, rel, userscript.MaxResourceBytes)
		if err != nil {
			return nil, "", err
		}
		return b, mime.TypeByExtension(path.Ext(rel)), nil
	}
}

// IsExtensionDir reports whether dir holds a manifest.json.
func IsExtensionDir(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, "manifest.json"))
	return err == nil && fi.Mode().IsRegular()
}

// ErrNoContentScripts means the extension has nothing MyPack can run.
var ErrNoContentScripts = errors.New("the extension has no content scripts, the only part of an extension MyPack runs")

// Convert reads the unpacked extension in dir and generates its userscript.
func Convert(dir string) (*Package, error) {
	raw, err := readFile(dir, "manifest.json", 1<<20)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &m); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	var manifestAny map[string]any
	_ = json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &manifestAny)
	if m.ManifestVersion != 2 && m.ManifestVersion != 3 {
		return nil, fmt.Errorf("manifest.json: manifest_version %d is not supported (2 or 3)", m.ManifestVersion)
	}
	locales, err := readLocales(dir)
	if err != nil {
		return nil, err
	}
	def := m.DefaultLocale
	if def == "" {
		def = "en"
	}
	msg := func(s string) string { return localize(s, locales[def]) }
	name := strings.TrimSpace(msg(m.Name))
	if name == "" {
		return nil, errors.New("manifest.json has no name")
	}
	if len(m.ContentScripts) == 0 {
		return nil, ErrNoContentScripts
	}

	p := &Package{Dir: dir, Manifest: m}
	p.ID = extensionID(m.Key, "mypack-webext\x00"+name)
	p.Warnings = warnings(m)

	type entry struct {
		Inc       []userscript.Rule `json:"inc"`
		Exc       []userscript.Rule `json:"exc"`
		RunAt     string            `json:"runAt"`
		AllFrames bool              `json:"allFrames,omitempty"`
		CSS       []int             `json:"css,omitempty"`
		JS        int               `json:"js"` // index in the bodies, -1 for none
	}
	var (
		entries  []entry
		bodies   []string
		css      []string
		cssIndex = map[string]int{}
		matches  []string
		seenM    = map[string]bool{}
		runAt    = "document-idle"
		frames   = false
	)
	order := map[string]int{"document-start": 0, "document-end": 1, "document-idle": 2}
	for i, cs := range m.ContentScripts {
		if len(cs.Matches) == 0 {
			return nil, fmt.Errorf("content_scripts[%d] has no matches", i)
		}
		e := entry{RunAt: cs.RunAt, AllFrames: cs.AllFrames, JS: -1}
		switch e.RunAt {
		case "document_start":
			e.RunAt = "document-start"
		case "document_end":
			e.RunAt = "document-end"
		default:
			e.RunAt = "document-idle"
		}
		if order[e.RunAt] < order[runAt] {
			runAt = e.RunAt
		}
		frames = frames || cs.AllFrames
		var inc, incGlobs []userscript.Rule
		for _, pat := range cs.Matches {
			r, err := userscript.MatchPattern(pat)
			if err != nil {
				return nil, fmt.Errorf("content_scripts[%d]: %w", i, err)
			}
			inc = append(inc, r)
			if !seenM[pat] {
				seenM[pat] = true
				matches = append(matches, pat)
			}
		}
		for _, pat := range cs.ExcludeMatches {
			r, err := userscript.MatchPattern(pat)
			if err != nil {
				return nil, fmt.Errorf("content_scripts[%d]: %w", i, err)
			}
			e.Exc = append(e.Exc, r)
		}
		for _, g := range cs.IncludeGlobs {
			incGlobs = append(incGlobs, chromeGlob(g))
		}
		for _, g := range cs.ExcludeGlobs {
			e.Exc = append(e.Exc, chromeGlob(g))
		}
		// Chrome: the URL must match a pattern, and one of the
		// include_globs when there are some. The page tests e.Inc as
		// "every group matches"; a group is stored as one rule.
		e.Inc = []userscript.Rule{anyOf(inc)}
		if len(incGlobs) > 0 {
			e.Inc = append(e.Inc, anyOf(incGlobs))
		}
		for _, f := range cs.CSS {
			rel, err := cleanRel(f)
			if err != nil {
				return nil, fmt.Errorf("content_scripts[%d].css: %w", i, err)
			}
			if _, ok := cssIndex[rel]; !ok {
				b, err := readFile(dir, rel, userscript.MaxScriptBytes)
				if err != nil {
					return nil, fmt.Errorf("content_scripts[%d].css: %w", i, err)
				}
				cssIndex[rel] = len(css)
				css = append(css, string(b))
			}
			e.CSS = append(e.CSS, cssIndex[rel])
		}
		if len(cs.JS) > 0 {
			var body strings.Builder
			for _, f := range cs.JS {
				rel, err := cleanRel(f)
				if err != nil {
					return nil, fmt.Errorf("content_scripts[%d].js: %w", i, err)
				}
				b, err := readFile(dir, rel, userscript.MaxScriptBytes)
				if err != nil {
					return nil, fmt.Errorf("content_scripts[%d].js: %w", i, err)
				}
				fmt.Fprintf(&body, "// --- %s\n", rel)
				body.Write(b)
				body.WriteString("\n;\n")
			}
			e.JS = len(bodies)
			bodies = append(bodies, body.String())
		}
		entries = append(entries, e)
	}

	files, err := webAccessible(dir, m.WebAccessible)
	if err != nil {
		return nil, err
	}
	res := map[string]string{} // path -> @resource name
	var hdrRes []string
	for i, f := range files {
		n := fmt.Sprintf("webext-%d", i)
		res[f] = n
		hdrRes = append(hdrRes, fmt.Sprintf("// @resource     %s %s", n, (&url.URL{Scheme: ResourceScheme, Path: "/" + f}).String()))
	}

	cfg := map[string]any{
		"id":            p.ID,
		"manifest":      manifestAny,
		"entries":       entries,
		"css":           css,
		"files":         res,
		"messages":      locales,
		"defaultLocale": def,
	}
	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	line := func(k, v string) {
		v = strings.Join(strings.Fields(v), " ")
		if v != "" {
			fmt.Fprintf(&b, "// @%-12s %s\n", k, v)
		}
	}
	b.WriteString("// ==UserScript==\n")
	line("name", name)
	line("namespace", "webextension:"+p.ID)
	line("version", m.Version)
	line("description", msg(m.Description))
	line("author", author(m.Author))
	if strings.HasPrefix(m.HomepageURL, "https://") || strings.HasPrefix(m.HomepageURL, "http://") {
		line("homepage", m.HomepageURL)
	}
	for _, pat := range matches {
		line("match", pat)
	}
	line("run-at", runAt)
	for _, g := range []string{"GM_getValue", "GM_setValue", "GM_deleteValue", "GM_listValues", "GM_addStyle", "GM_getResourceURL"} {
		line("grant", g)
	}
	for _, r := range hdrRes {
		b.WriteString(r + "\n")
	}
	if !frames {
		b.WriteString("// @noframes\n")
	}
	b.WriteString("// ==/UserScript==\n")
	fmt.Fprintf(&b, "// Generated by MyPack from the unpacked extension %q %s (manifest V%d).\n", name, m.Version, m.ManifestVersion)
	b.WriteString("// Install the folder again to update it: changes made here are lost.\n")
	b.WriteString("(function () {\nvar __MYPACK_WEXT__ = ")
	b.WriteString(jsSafe(string(cfgJSON)))
	b.WriteString(";\nvar __MYPACK_WEXT_BODIES__ = [\n")
	for i, body := range bodies {
		if i > 0 {
			b.WriteString(",\n")
		}
		// Sloppy mode, as in a browser's content script. The trailing
		// newline ends a final line comment.
		b.WriteString("function (chrome, browser) {\n")
		b.WriteString(body)
		b.WriteString("\n}")
	}
	b.WriteString("\n];\n")
	b.WriteString(shimJS)
	b.WriteString("})();\n")

	if b.Len() > userscript.MaxScriptBytes {
		return nil, fmt.Errorf("the extension's content scripts and styles are larger than %d MB", userscript.MaxScriptBytes>>20)
	}
	p.Script = []byte(b.String())
	if _, err := userscript.Parse(b.String()); err != nil {
		return nil, fmt.Errorf("generated script: %w", err)
	}
	return p, nil
}

// anyOf joins rules into one: the URL matches one of them.
func anyOf(rules []userscript.Rule) userscript.Rule {
	if len(rules) == 1 {
		return rules[0]
	}
	// Match patterns and Chrome globs are case-sensitive rules, so the
	// sources join without a flag.
	parts := make([]string, len(rules))
	for i, r := range rules {
		parts[i] = "(?:" + r.Source + ")"
	}
	return userscript.Rule{Source: strings.Join(parts, "|")}
}

// chromeGlob is an include_globs / exclude_globs value: * any characters,
// ? one character, the whole URL, case-sensitive.
func chromeGlob(g string) userscript.Rule {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range g {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	return userscript.Rule{Source: b.String()}
}

// extensionID derives an id the way Chrome does: the first 128 bits of the
// SHA-256 of the public key (manifest "key", base64 DER), written with the
// letters a-p. Without a key, seed stands in for the key.
func extensionID(key, seed string) string {
	data := []byte(seed)
	if k, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(key), "")); err == nil && len(k) > 0 {
		data = k
	}
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:16])
	out := make([]byte, len(h))
	for i := 0; i < len(h); i++ {
		c := h[i]
		if c >= 'a' {
			out[i] = 'a' + 10 + (c - 'a')
		} else {
			out[i] = 'a' + (c - '0')
		}
	}
	return string(out)
}

func author(v any) string {
	switch a := v.(type) {
	case string:
		return a
	case map[string]any:
		if s, ok := a["email"].(string); ok {
			return s
		}
	}
	return ""
}

// cleanRel makes a manifest path a clean path inside the extension.
func cleanRel(p string) (string, error) {
	p = strings.TrimPrefix(strings.ReplaceAll(p, "\\", "/"), "/")
	c := path.Clean(p)
	if p == "" || c == "." || c == ".." || strings.HasPrefix(c, "../") || strings.Contains(c, "\x00") {
		return "", fmt.Errorf("%q is not a file inside the extension", p)
	}
	return c, nil
}

// readFile reads rel inside dir, refusing symlinks that leave it.
func readFile(dir, rel string, max int64) ([]byte, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	if r, err := filepath.Rel(root, full); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%s is outside the extension folder", rel)
	}
	fi, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", rel)
	}
	if fi.Size() > max {
		return nil, fmt.Errorf("%s is larger than %d MB", rel, max>>20)
	}
	return os.ReadFile(full)
}

// Locale messages: _locales/<locale>/messages.json.
type message struct {
	Message      string `json:"message"`
	Placeholders map[string]struct {
		Content string `json:"content"`
	} `json:"placeholders,omitempty"`
}

func readLocales(dir string) (map[string]map[string]message, error) {
	out := map[string]map[string]message{}
	ents, err := os.ReadDir(filepath.Join(dir, "_locales"))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		b, err := readFile(dir, "_locales/"+e.Name()+"/messages.json", 1<<20)
		if err != nil {
			continue
		}
		var msgs map[string]message
		if err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &msgs); err != nil {
			return nil, fmt.Errorf("_locales/%s/messages.json: %w", e.Name(), err)
		}
		lower := map[string]message{}
		for k, v := range msgs {
			lower[strings.ToLower(k)] = v
		}
		out[e.Name()] = lower
	}
	return out, nil
}

var msgRef = regexp.MustCompile(`__MSG_(\w+)__`)

// localize replaces __MSG_name__ in a manifest value.
func localize(s string, msgs map[string]message) string {
	return msgRef.ReplaceAllStringFunc(s, func(m string) string {
		k := strings.ToLower(msgRef.FindStringSubmatch(m)[1])
		if v, ok := msgs[k]; ok {
			return v.Message
		}
		return m
	})
}

// webAccessible lists the files of web_accessible_resources (V2: paths
// and globs; V3: objects with "resources"), which chrome.runtime.getURL
// turns into data: URLs.
func webAccessible(dir string, list []any) ([]string, error) {
	var pats []string
	for _, v := range list {
		switch x := v.(type) {
		case string:
			pats = append(pats, x)
		case map[string]any:
			if rs, ok := x["resources"].([]any); ok {
				for _, r := range rs {
					if s, ok := r.(string); ok {
						pats = append(pats, s)
					}
				}
			}
		}
	}
	if len(pats) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []string
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		for _, pat := range pats {
			pat = strings.TrimPrefix(pat, "/")
			if ok, _ := path.Match(pat, rel); ok || pat == "*" || (strings.HasSuffix(pat, "/*") && strings.HasPrefix(rel, strings.TrimSuffix(pat, "*"))) {
				if !seen[rel] {
					seen[rel] = true
					out = append(out, rel)
				}
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	if len(out) > MaxResources {
		return nil, fmt.Errorf("web_accessible_resources names %d files; MyPack takes up to %d", len(out), MaxResources)
	}
	return out, nil
}

// supportedPerms are the permissions whose API the shim has.
var supportedPerms = map[string]bool{"storage": true, "unlimitedStorage": true}

func warnings(m Manifest) []string {
	var w []string
	if len(m.Background) > 0 && string(m.Background) != "null" {
		w = append(w, "The background script (or service worker) does not run: chrome.runtime.sendMessage has no receiver.")
	}
	if len(m.Action) > 0 || len(m.BrowserAction) > 0 || len(m.PageAction) > 0 {
		w = append(w, "The toolbar button and its popup are not shown.")
	}
	if m.OptionsPage != "" || len(m.OptionsUI) > 0 {
		w = append(w, "The options page is not shown.")
	}
	for _, x := range []struct {
		set  bool
		what string
	}{
		{m.DevtoolsPage != "", "devtools_page"}, {len(m.SidePanel) > 0, "side_panel"}, {len(m.Commands) > 0, "commands"},
		{len(m.URLOverrides) > 0, "chrome_url_overrides"}, {len(m.DNR) > 0, "declarative_net_request"},
		{len(m.Externally) > 0, "externally_connectable"},
	} {
		if x.set {
			w = append(w, fmt.Sprintf("%s is not supported.", x.what))
		}
	}
	var perms []string
	for _, p := range append(append([]any{}, m.Permissions...), m.OptionalPerms...) {
		s, ok := p.(string)
		if !ok || supportedPerms[s] || strings.Contains(s, "://") || s == "<all_urls>" {
			continue
		}
		perms = append(perms, s)
	}
	if len(perms) > 0 {
		sort.Strings(perms)
		w = append(w, "These APIs are not available: chrome."+strings.Join(perms, ", chrome.")+".")
	}
	frames, blank, isolated := false, false, false
	for _, cs := range m.ContentScripts {
		frames = frames || cs.AllFrames
		blank = blank || cs.MatchAboutBlank
		isolated = isolated || cs.World != "MAIN"
	}
	if isolated {
		w = append(w, "Content scripts run in the page's own JavaScript world, not an isolated one: the page can see and change what they do.")
	}
	if frames {
		w = append(w, "all_frames: frames run the scripts only where the app's preload reaches them.")
	}
	if blank {
		w = append(w, "match_about_blank is ignored.")
	}
	return w
}

// jsSafe keeps JSON from closing a <script> or breaking a JS string.
func jsSafe(s string) string {
	return strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "\u2028", `\u2028`, "\u2029", `\u2029`).Replace(s)
}
