package app

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"mypack.dev/mypack/pkg/config"
	"mypack.dev/mypack/runtime/navigation"
	"mypack.dev/mypack/runtime/routing"
)

func testApp(t *testing.T, routesFile string) *App {
	t.Helper()
	cfg := &config.Config{}
	cfg.App.Identifier = "com.test.self"
	a, _ := New(cfg, t.TempDir())
	p, err := navigation.New([]string{"self.example"}, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	a.policy = p
	a.routes = &routing.Table{Path: routesFile}
	return a
}

func writeRoutes(t *testing.T, es ...routing.Entry) string {
	t.Helper()
	dir := t.TempDir()
	for i := range es {
		if es[i].BundlePath == "" {
			es[i].BundlePath = filepath.Join(dir, es[i].Identifier+".app")
		}
		_ = os.MkdirAll(es[i].BundlePath, 0o755)
	}
	p := filepath.Join(dir, "routes.json")
	if err := routing.Write(p, es); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRouteTarget(t *testing.T) {
	p := writeRoutes(t,
		routing.Entry{Identifier: "com.test.other", Hosts: []string{"other.example"}},
		routing.Entry{Identifier: "com.test.self", Hosts: []string{"self.example"}},
	)
	a := testApp(t, p)
	if e, ok := a.routeTarget("https://www.other.example/x?y=1"); !ok || e.Identifier != "com.test.other" {
		t.Fatalf("other: %+v %v", e, ok)
	}
	if _, ok := a.routeTarget("https://self.example/x"); ok {
		t.Fatal("must never route to itself")
	}
	if _, ok := a.routeTarget("https://nobody.example/"); ok {
		t.Fatal("unknown host")
	}
	if _, ok := a.routeTarget("mailto:a@other.example"); ok {
		t.Fatal("non-web scheme")
	}
	off := false
	a.cfg.Native.LinkRouting = &off
	if _, ok := a.routeTarget("https://other.example/"); ok {
		t.Fatal("linkRouting=false must disable routing")
	}
}

func TestOpenLinkCommand(t *testing.T) {
	p := writeRoutes(t, routing.Entry{Identifier: "com.test.other", Hosts: []string{"other.example"}})
	// darwin launches with `open -a <bundle>`. Windows and Linux need a real
	// executable in the folder, or openLink falls through to the browser and
	// blocks on the UI loop.
	bundle := filepath.Join(filepath.Dir(p), "com.test.other.app")
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(bundle, filepath.Base(bundle)+".exe"), []byte("MZ"), 0o755); err != nil {
			t.Fatal(err)
		}
	} else if runtime.GOOS != "darwin" {
		if err := os.WriteFile(filepath.Join(bundle, "app"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := testApp(t, p)
	got := make(chan []string, 1)
	old := routing.Start
	routing.Start = func(name string, args ...string) error {
		got <- append([]string{name}, args...)
		return nil
	}
	defer func() { routing.Start = old }()
	a.openLink("https://other.example/doc/1")
	var cmd []string
	select {
	case cmd = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("link was not handed to the other app")
	}
	e, _ := a.routes.Lookup("other.example", "x")
	wantName, wantArgs, _ := routing.Command("darwin", e, "https://other.example/doc/1")
	if cmd[0] == "" || len(cmd) < 2 || cmd[len(cmd)-1] != "https://other.example/doc/1" {
		t.Fatalf("cmd = %v (darwin form would be %s %v)", cmd, wantName, wantArgs)
	}
}

func TestIncomingAction(t *testing.T) {
	a := testApp(t, "")
	cases := map[string]navigation.Action{
		"https://self.example/inbox":     navigation.Internal,
		"https://www.self.example/a":     navigation.Internal,
		"https://other.example/":         navigation.External,
		"https://accounts.google.com/x":  navigation.Internal, // identity provider
		"javascript:alert(1)":            navigation.Block,
		"file:///etc/passwd":             navigation.Block,
		"mailto:a@b.c":                   navigation.Block,
		"https://self.example/has space": navigation.Block,
		"":                               navigation.Block,
	}
	for in, want := range cases {
		if got := a.incomingAction(in); got != want {
			t.Errorf("incomingAction(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestHandleIncomingBeforeWindow(t *testing.T) {
	a := testApp(t, "")
	a.startURL = "https://self.example/"
	a.handleIncomingURL("https://self.example/deep/link")
	if a.startURL != "https://self.example/deep/link" {
		t.Fatalf("startURL = %q", a.startURL)
	}
}

func TestDecoratePageContextMenu(t *testing.T) {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{ID: mygo.ContextMenuOpenLink, Label: "Open Link"},
		{ID: mygo.ContextMenuOpenLinkInNewWindow, Label: "Open Link in New Window"},
		{ID: mygo.ContextMenuCopyLink, Label: "Copy Link"},
	})
	var opened []string
	open := func(u string) { opened = append(opened, u) }
	decoratePageContextMenu(menu, "https://news.ycombinator.com/item?id=1", "https://linear.app/", open)
	items := menu.Items()
	if len(items) < 1 || items[0].Label != "Open Link in Browser" {
		t.Fatalf("first item %+v", items)
	}
	items[0].Click(items[0], nil)
	if len(opened) != 1 || opened[0] != "https://news.ycombinator.com/item?id=1" {
		t.Fatalf("link click %q", opened)
	}
	it := menu.ItemByID(mygo.ContextMenuOpenLinkInNewWindow)
	if it == nil || it.Click == nil {
		t.Fatal("stock Open Link in New Window should open the browser")
	}
	it.Click(it, nil)
	if len(opened) != 2 || opened[1] != "https://news.ycombinator.com/item?id=1" {
		t.Fatalf("new window %q", opened)
	}
	var page *mygo.MenuItem
	for _, x := range menu.Items() {
		if x != nil && x.Label == "Open Page in Browser" {
			page = x
		}
	}
	if page == nil || page.Click == nil {
		t.Fatal("missing Open Page in Browser")
	}
	page.Click(page, nil)
	if len(opened) != 3 || opened[2] != "https://linear.app/" {
		t.Fatalf("page click %q", opened)
	}

	blank := mygo.NewMenu([]*mygo.MenuItem{{Label: "Reload"}})
	decoratePageContextMenu(blank, "javascript:alert(1)", "file:///etc/passwd", open)
	for _, x := range blank.Items() {
		if x != nil && (x.Label == "Open Link in Browser" || x.Label == "Open Page in Browser") {
			t.Fatalf("non-web URL added %q", x.Label)
		}
	}
}

func TestDecorateContextMenuOpenLinkLeavesApp(t *testing.T) {
	a := testApp(t, "")
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{ID: mygo.ContextMenuOpenLink, Label: "Open Link"},
	})
	e := &mygo.ContextMenuEvent{LinkURL: "https://news.ycombinator.com/", Menu: menu}
	a.decorateContextMenu(nil, e)
	it := menu.ItemByID(mygo.ContextMenuOpenLink)
	if it == nil || it.Click == nil {
		t.Fatal("Open Link to another site should leave the app")
	}
	same := mygo.NewMenu([]*mygo.MenuItem{
		{ID: mygo.ContextMenuOpenLink, Label: "Open Link"},
	})
	a.decorateContextMenu(nil, &mygo.ContextMenuEvent{LinkURL: "https://self.example/inbox", Menu: same})
	it = same.ItemByID(mygo.ContextMenuOpenLink)
	if it == nil || it.Click != nil {
		t.Fatal("Open Link on this site should keep the web view's own action")
	}
}

func TestFirstWebURL(t *testing.T) {
	args := []string{"--flag", "/tmp/file.txt", "https://self.example/x", "http://later.example/"}
	if got := firstWebURL(args); got != "https://self.example/x" {
		t.Fatalf("got %q", got)
	}
	if firstWebURL([]string{"-psn_0_123", "javascript:1", "ftp://x/y"}) != "" {
		t.Fatal("only http(s)")
	}
	if got := redactArgs([]string{"-a", "/A.app", "https://x.example/private?q=1"}, "https://x.example/private?q=1"); !reflect.DeepEqual(got, "-a /A.app <url:x.example>") {
		t.Fatalf("redact = %q", got)
	}
	a := testApp(t, "")
	a.cfg.App.Identifier = "app.mypack.com.x"
	if got := a.firstIncomingArg([]string{"-psn_0_1", "app-mypack-com-x://i/status/1"}); got != "app-mypack-com-x://i/status/1" {
		t.Fatalf("custom scheme: %q", got)
	}
}

func TestResolveAppURL(t *testing.T) {
	origin := "https://x.com/"
	hosts := []string{"x.com"}
	cases := []struct{ in, want string }{
		{"app-mypack-com-x://i/status/2121065072604962960", "https://x.com/i/status/2121065072604962960"},
		{"app-mypack-com-x:///i/status/1", "https://x.com/i/status/1"},
		{"app-mypack-com-x://x.com/i/status/1", "https://x.com/i/status/1"},
		{"app-mypack-com-x://www.x.com/home", "https://www.x.com/home"},
		{"app-mypack-com-x://search?q=hi", "https://x.com/search?q=hi"},
		{"app-mypack-com-x://evil.com/phish", "https://x.com/evil.com/phish"},
	}
	for _, c := range cases {
		got, ok := resolveAppURL(c.in, origin, hosts)
		if !ok || got != c.want {
			t.Errorf("resolveAppURL(%q) = %q %v, want %q", c.in, got, ok, c.want)
		}
	}
	if _, ok := resolveAppURL("app-x://inbox", "mypack://localhost/", hosts); ok {
		t.Fatal("non-web origins must not resolve")
	}
}

func TestHandleIncomingCustomScheme(t *testing.T) {
	a := testApp(t, "")
	a.cfg.App.Identifier = "app.mypack.com.x"
	a.home = "https://self.example/"
	a.handleIncomingURL("app-mypack-com-x://inbox?q=1")
	if a.startURL != "https://self.example/inbox?q=1" {
		t.Fatalf("startURL = %q", a.startURL)
	}
	a.handleIncomingURL("javascript:alert(1)")
	if a.startURL != "https://self.example/inbox?q=1" {
		t.Fatalf("javascript must not replace startURL: %q", a.startURL)
	}
}

func TestIncomingDebouncesDuplicateLaunch(t *testing.T) {
	a := testApp(t, "")
	a.cfg.App.Identifier = "app.mypack.com.x"
	a.home = "https://self.example/"
	a.useLaunchURL("app-mypack-com-x://inbox")
	if a.startURL != "https://self.example/inbox" {
		t.Fatalf("launch: %q", a.startURL)
	}
	a.startURL = "https://self.example/"
	a.handleIncomingURL("app-mypack-com-x://inbox")
	if a.startURL != "https://self.example/" {
		t.Fatalf("duplicate OnOpenURL replaced startURL: %q", a.startURL)
	}
}
