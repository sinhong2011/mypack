package webext

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mypack.dev/mypack/runtime/inject"
	"mypack.dev/mypack/runtime/userscript"
)

func TestConvertSample(t *testing.T) {
	p, err := Convert("testdata/sample")
	if err != nil {
		t.Fatal(err)
	}
	m, err := userscript.Parse(string(p.Script))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Sample Highlighter" || m.Version != "1.2.0" || m.Description != "Highlights things" {
		t.Errorf("header: %+v", m)
	}
	if m.RunAt != "document-start" {
		t.Errorf("run-at should be the earliest entry's: %s", m.RunAt)
	}
	if strings.Join(m.Match, " ") != "https://example.com/* https://*.other.org/*" {
		t.Errorf("matches: %v", m.Match)
	}
	if !m.NoFrames {
		t.Error("no entry asks for all_frames: @noframes expected")
	}
	if g := m.Grants(); !g["values"] || g["xmlhttprequest"] {
		t.Errorf("grants: %v", g)
	}
	if len(m.Resource) != 1 || m.Resource[0].URL != "webext:///img/dot.svg" {
		t.Errorf("resources: %v", m.Resource)
	}
	if len(p.ID) != 32 || strings.Trim(p.ID, "abcdefghijklmnop") != "" {
		t.Errorf("id: %q", p.ID)
	}
	w := strings.Join(p.Warnings, "\n")
	for _, want := range []string{"background", "popup", "chrome.contextMenus, chrome.tabs", "isolated"} {
		if !strings.Contains(w, want) {
			t.Errorf("warnings miss %q:\n%s", want, w)
		}
	}
	if probs := userscript.Check(string(p.Script)); userscript.HasErrors(probs) {
		t.Errorf("generated header has problems: %v", probs)
	}
}

func TestExtensionIDFromKey(t *testing.T) {
	// Chrome's documented derivation: SHA-256 of the key, first 32 hex
	// digits mapped 0-f to a-p. "AAAA" is the base64 of three zero bytes.
	if got := extensionID("AAAA", "x"); got != "hajoiamiieihkcebbobooenpljpcckig" {
		t.Fatalf("id: %s", got)
	}
	if extensionID("", "a") == extensionID("", "b") {
		t.Fatal("seeds should give different ids")
	}
}

func TestConvertErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Convert(dir); err == nil {
		t.Error("no manifest should fail")
	}
	write("manifest.json", `{"manifest_version":3,"name":"x","version":"1"}`)
	if _, err := Convert(dir); err != ErrNoContentScripts {
		t.Errorf("want ErrNoContentScripts, got %v", err)
	}
	write("manifest.json", `{"manifest_version":3,"name":"x","version":"1","content_scripts":[{"matches":["https://a.com/*"],"js":["../escape.js"]}]}`)
	if _, err := Convert(dir); err == nil || !strings.Contains(err.Error(), "inside the extension") {
		t.Errorf("a path out of the folder should fail: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "secret.js")
	_ = os.WriteFile(outside, []byte("1"), 0o644)
	if err := os.Symlink(outside, filepath.Join(dir, "link.js")); err == nil {
		write("manifest.json", `{"manifest_version":3,"name":"x","version":"1","content_scripts":[{"matches":["https://a.com/*"],"js":["link.js"]}]}`)
		if _, err := Convert(dir); err == nil || !strings.Contains(err.Error(), "outside") {
			t.Errorf("a symlink out of the folder should fail: %v", err)
		}
	}
	write("manifest.json", `{"manifest_version":1,"name":"x"}`)
	if _, err := Convert(dir); err == nil {
		t.Error("manifest_version 1 should fail")
	}
	write("manifest.json", `{"manifest_version":2,"name":"x","version":"1","content_scripts":[{"matches":["not a pattern"],"js":["a.js"]}]}`)
	write("a.js", "1")
	if _, err := Convert(dir); err == nil {
		t.Error("a bad match pattern should fail")
	}
}

func TestFetcherStaysInFolder(t *testing.T) {
	f := Fetcher("testdata/sample")
	if b, _, err := f(context.Background(), "webext:///img/dot.svg"); err != nil || len(b) == 0 {
		t.Fatalf("dot.svg: %v", err)
	}
	for _, u := range []string{"webext:///../webext.go", "https://example.com/a.js", "webext:///nope.js"} {
		if _, _, err := f(context.Background(), u); err == nil {
			t.Errorf("%s should fail", u)
		}
	}
}

// pageHarness runs the preload's userscript dispatcher in a fake page, with
// window.mygo.call keeping GM values in memory.
const pageHarness = `
const fs = require('fs');
const [,, scriptPath, href, lang] = process.argv;
const vals = {};
global.window = global;
global.window.top = global;
global.chrome = 'page-chrome';
global.location = { href, origin: new URL(href).origin };
Object.defineProperty(global, 'navigator', { value: { language: lang, languages: [lang], userAgent: 'Mac' }, configurable: true });
global.styles = [];
global.document = { readyState: 'complete', head: { appendChild(el) { styles.push(el.textContent); } },
  documentElement: {}, createElement() { return {}; }, addEventListener() {} };
global.seen = {};
global.mygo = { call(method, tok, k, v) {
  vals[tok] = vals[tok] || {};
  switch (method) {
    case 'mypack.GMValues': return Promise.resolve(vals[tok]);
    case 'mypack.GMSetValue': vals[tok][k] = JSON.parse(v); return Promise.resolve(null);
    case 'mypack.GMDeleteValue': delete vals[tok][k]; return Promise.resolve(null);
    default: return Promise.reject(new Error('unexpected ' + method));
  }
} };
const orig = console.warn; global.warns = []; console.warn = (...a) => warns.push(a.join(' '));
eval(fs.readFileSync(scriptPath, 'utf8'));
setTimeout(() => { console.log(JSON.stringify({ seen, styles, vals, warns })); }, 100);
`

// TestSampleRunsInPage installs the converted sample in a userscript store,
// loads it as an app would and runs it in a fake page.
func TestSampleRunsInPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	p, err := Convert("testdata/sample")
	if err != nil {
		t.Fatal(err)
	}
	st := userscript.Store{Dir: t.TempDir()}
	if _, _, err := st.Install(context.Background(), p.Script, userscript.InstallOptions{Fetch: p.Fetcher()}); err != nil {
		t.Fatal(err)
	}
	scripts, errs := st.Load("dev.mypack.test")
	if len(errs) > 0 || len(scripts) != 1 {
		t.Fatalf("load: %v %d", errs, len(scripts))
	}
	s := scripts[0]
	us := inject.UserScript{Token: "tok", Name: s.Name, Namespace: s.Meta.Namespace, Version: s.Meta.Version,
		RunAt: s.Meta.RunAt, NoFrames: s.Meta.NoFrames, Code: s.Code, Requires: s.Requires}
	for _, r := range s.Include {
		us.Include = append(us.Include, inject.URLRule{Source: r.Source, IgnoreCase: r.IgnoreCase})
	}
	for _, r := range s.Exclude {
		us.Exclude = append(us.Exclude, inject.URLRule{Source: r.Source, IgnoreCase: r.IgnoreCase})
	}
	for _, r := range s.Resources {
		us.Resources = append(us.Resources, inject.Resource{Name: r.Name, MIME: r.MIME, Data: r.Data})
	}
	dir := t.TempDir()
	harness, script := filepath.Join(dir, "h.js"), filepath.Join(dir, "s.js")
	_ = os.WriteFile(harness, []byte(pageHarness), 0o644)
	_ = os.WriteFile(script, []byte(inject.Build(inject.Options{UserScripts: []inject.UserScript{us}})), 0o644)

	type result struct {
		Seen   map[string]any            `json:"seen"`
		Styles []string                  `json:"styles"`
		Vals   map[string]map[string]any `json:"vals"`
		Warns  []string                  `json:"warns"`
	}
	run := func(href, lang string) result {
		out, err := exec.Command(node, harness, script, href, lang).CombinedOutput()
		if err != nil {
			t.Fatalf("node: %v\n%s", err, out)
		}
		var r result
		if err := json.Unmarshal(out, &r); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return r
	}
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }

	r := run("https://example.com/page", "en-US")
	want := map[string]string{
		"lib": `"lib-ok"`, "id": js(p.ID), "sameBrowser": "true", "name": `"__MSG_extName__"`,
		"greet": `"Hello Leo!"`, "img": `"data:image/svg+"`, "other": js("chrome-extension://" + p.ID + "/page.html"),
		"tabs": `"undefined"`, "pageChrome": "true",
		"before": `{"count":0,"missing":"def"}`, "after": `{"count":1}`, "sync": `{}`,
		"changed":   `["local",["count"],null,1]`,
		"lastError": `"Could not establish connection. Receiving end does not exist."`,
		"rejected":  `"Could not establish connection. Receiving end does not exist."`,
	}
	for k, v := range want {
		if got := js(r.Seen[k]); got != v {
			t.Errorf("%s = %s, want %s", k, got, v)
		}
	}
	if len(r.Styles) != 1 || !strings.Contains(r.Styles[0], ".sample-hl") || !strings.Contains(r.Styles[0], "Sample Highlighter") {
		t.Errorf("styles: %v", r.Styles)
	}
	if js(r.Vals["tok"]) != `{"chrome.storage.local:count":1}` {
		t.Errorf("GM values: %v", r.Vals)
	}
	if !strings.Contains(strings.Join(r.Warns, "\n"), "chrome.tabs is not available") {
		t.Errorf("reading chrome.tabs should warn: %v", r.Warns)
	}

	if r := run("https://example.com/page", "fr-FR"); js(r.Seen["greet"]) != `"Bonjour Leo !"` {
		t.Errorf("fr greet: %v", r.Seen["greet"])
	}
	if r := run("https://example.com/private/x", "en"); len(r.Seen) != 0 || len(r.Styles) != 0 {
		t.Errorf("exclude_matches should skip the entry: %v %v", r.Seen, r.Styles)
	}
	if r := run("https://a.other.org/x?ok=1", "en"); js(r.Seen) != `{"other":true}` {
		t.Errorf("other.org with the glob: %v", r.Seen)
	}
	if r := run("https://a.other.org/x", "en"); len(r.Seen) != 0 {
		t.Errorf("include_globs should skip: %v", r.Seen)
	}
}
