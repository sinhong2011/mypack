//go:build !mypack_lite

package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/pkg/config"
)

func testGroup(t *testing.T, urls ...string) *group {
	t.Helper()
	cfg := config.New("G", config.Source{Type: config.SourceURL, Value: urls[0]}, config.Target{OS: "darwin", Arch: "arm64"})
	cfg.App.Group = &config.GroupConfig{}
	for i, u := range urls {
		cfg.App.Group.Members = append(cfg.App.Group.Members, config.GroupMember{ID: string(rune('a' + i)), Name: u, URL: u})
	}
	a, _ := New(cfg, t.TempDir())
	a.state = OpenStore(t.TempDir())
	g, err := a.newGroup()
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGroupMenuItemsUsesRemappedAcc(t *testing.T) {
	g := testGroup(t, "https://a.example", "https://b.example")
	g.a.group = g
	g.a.cfg.Native.Shortcuts = map[string]string{"nextSite": "Alt+Tab", "split": "", "splitStack": "Alt+\\"}
	items := g.a.groupMenuItems()
	var next, split, rotate string
	var sawSide, sawStack, sawSwap, sawClose bool
	for _, it := range items {
		if it == nil {
			continue
		}
		switch it.Label {
		case "Next Site":
			next = it.Accelerator
		case "Toggle Split View":
			split = it.Accelerator
		case "Rotate Split":
			rotate = it.Accelerator
		case "Split Side by Side":
			sawSide = true
		case "Split Top and Bottom":
			sawStack = true
		case "Swap Sides":
			sawSwap = true
		case "Close Split View":
			sawClose = true
		}
	}
	if next != "Alt+Tab" {
		t.Fatalf("next %q", next)
	}
	if split != "" {
		t.Fatalf("split off got %q", split)
	}
	if rotate != "Alt+\\" {
		t.Fatalf("rotate %q", rotate)
	}
	if !sawSide || !sawStack || !sawSwap || !sawClose {
		t.Fatal("missing split menu items")
	}
}

// The same site more than once is several accounts of it: a link to it
// stays in the account it was clicked in, and a link from elsewhere goes
// to the account shown, else the first.
func TestGroupOwnerOfAccounts(t *testing.T) {
	g := testGroup(t, "https://chatgpt.com", "https://chatgpt.com", "https://chatgpt.com", "https://linear.app")
	work, home, third, linear := g.members[0], g.members[1], g.members[2], g.members[3]
	if got := g.ownerOf("https://chatgpt.com/c/1", home); got != nil {
		t.Fatalf("a link in an account left it for %s", got.cfg.ID)
	}
	if got := g.ownerOf("https://chatgpt.com/c/1", linear); got != work {
		t.Fatalf("from another site: got %v, want the first account", got)
	}
	g.active = third.index
	if got := g.ownerOf("https://chatgpt.com/c/1", nil); got != third {
		t.Fatalf("handed to the app: got %v, want the shown account", got)
	}
	if got := g.ownerOf("https://auth.chatgpt.com/x", linear); got != third {
		t.Fatalf("same domain, accounts of one site: got %v, want the shown account", got)
	}
}

func TestGroupOwnerOf(t *testing.T) {
	g := testGroup(t, "https://app.slack.com", "https://mail.google.com", "https://calendar.google.com", "https://linear.app")
	slack, gmail, cal, linear := g.members[0], g.members[1], g.members[2], g.members[3]
	for _, tc := range []struct {
		raw  string
		from *groupMember
		want *groupMember
	}{
		{"https://linear.app/team/issue/1", slack, linear}, // another member's site
		{"https://mail.google.com/mail/u/0", slack, gmail}, // exact host
		{"https://calendar.google.com/r", gmail, cal},      // same domain, other member's exact host
		{"https://docs.google.com/x", slack, nil},          // google.com is ambiguous (two members)
		{"https://accounts.google.com/signin", gmail, nil}, // its own domain: stays (sign-in)
		{"https://files.slack.com/f", slack, nil},          // its own site
		{"https://example.com", slack, nil},                // nobody's
		{"mailto:x@y.z", slack, nil},                       // not web
		{"https://linear.app/x", nil, linear},              // a link handed to the app
	} {
		if got := g.ownerOf(tc.raw, tc.from); got != tc.want {
			name := func(m *groupMember) string {
				if m == nil {
					return "nil"
				}
				return m.cfg.URL
			}
			t.Errorf("ownerOf(%s from %s) = %s, want %s", tc.raw, name(tc.from), name(got), name(tc.want))
		}
	}
	if d := g.safeDomains(); len(d) != 4 || d[0] != "slack.com" || d[1] != "google.com" {
		t.Fatalf("safe domains = %v", d)
	}
}

func TestGroupSwitchAndSplit(t *testing.T) {
	g := testGroup(t, "https://a.example", "https://b.example", "https://c.example")
	g.show(1, false)
	if g.active != 1 || g.prev != 0 {
		t.Fatalf("show: active=%d prev=%d", g.active, g.prev)
	}
	g.toggleSplit() // beside the one shown before
	if g.split != 0 {
		t.Fatalf("split = %d", g.split)
	}
	g.show(0, false) // picking the split one swaps sides
	if g.active != 0 || g.split != 1 {
		t.Fatalf("swap: active=%d split=%d", g.active, g.split)
	}
	g.splitWith(2, false)
	g.toggleSplit()
	if g.split != -1 {
		t.Fatal("toggle closes the split")
	}
	g.step(-1)
	if g.active != 2 {
		t.Fatalf("step back wraps: %d", g.active)
	}
	if g.splitPct != 50 {
		t.Fatalf("split starts even: %v", g.splitPct)
	}
}

func TestGroupSplitOrientationAndSwap(t *testing.T) {
	g := testGroup(t, "https://a.example", "https://b.example", "https://c.example")
	g.show(0, false)
	g.setSplitVert(true)
	if g.split != 1 || !g.splitVert {
		t.Fatalf("stacked open: split=%d vert=%v", g.split, g.splitVert)
	}
	g.rotateSplit()
	if g.splitVert {
		t.Fatal("rotate returns to side by side")
	}
	g.swapSplit()
	if g.active != 1 || g.split != 0 {
		t.Fatalf("swap: active=%d split=%d", g.active, g.split)
	}
	g.toggleSplit()
	if g.split != -1 {
		t.Fatal("close")
	}
	g.rotateSplit()
	if g.split < 0 || !g.splitVert {
		t.Fatalf("rotate opens stacked: split=%d vert=%v", g.split, g.splitVert)
	}
	g.splitWith(2, false)
	if g.split != 2 || g.splitVert {
		t.Fatalf("split to the right: split=%d vert=%v", g.split, g.splitVert)
	}
}

func TestBadgeSum(t *testing.T) {
	var got string
	c := newBadgeController(true, func(l string) { got = l })
	c.sum, c.minGap = true, 0
	p1, p2 := new(mygo.Page), new(mygo.Page)
	c.setTitle(p1, "(3) Inbox")
	c.setTitle(p2, "Chat (4)")
	if got != "7" || c.pageLabel(p1) != "3" || c.pageLabel(p2) != "4" {
		t.Fatalf("sum = %q, labels %q %q", got, c.pageLabel(p1), c.pageLabel(p2))
	}
}

func TestGroupLocalMembers(t *testing.T) {
	dir := t.TempDir()
	docs := filepath.Join(dir, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(docs, "index.html"), []byte("<title>Docs</title>docs home"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "board.html"), []byte("board page"), 0o644)
	cfg := config.New("G", config.Source{Type: config.SourceURL, Value: "https://a.example"}, config.Target{OS: "darwin", Arch: "arm64"})
	cfg.App.Group = &config.GroupConfig{Members: []config.GroupMember{
		{ID: "web", Name: "Web", URL: "https://a.example"},
		{ID: "docs", Name: "Docs", Local: docs},
		{ID: "board", Name: "Board", Local: "board.html"}, // relative to the config dir
	}}
	a, _ := New(cfg, dir)
	a.state = OpenStore(t.TempDir())
	t.Setenv("MYPACK_SITE_MODE", "protocol")
	g, err := a.newGroup()
	if err != nil {
		t.Fatal(err)
	}
	if g.members[1].home != "mypack://docs/" || g.members[2].home != "mypack://board/board.html" {
		t.Fatalf("homes: %q %q", g.members[1].home, g.members[2].home)
	}
	if len(g.localSchemes) != 1 || g.localSchemes[0] != siteScheme {
		t.Fatalf("schemes: %v", g.localSchemes)
	}
	// Each host serves its own member's files.
	for _, tc := range []struct{ host, path, want string }{
		{"docs", "/", "docs home"}, {"board", "/board.html", "board page"},
	} {
		siteHosts.Lock()
		h := siteHosts.m[tc.host]
		siteHosts.Unlock()
		if h == nil {
			t.Fatalf("no site for %s", tc.host)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "mypack://"+tc.host+tc.path, nil))
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s%s = %d %q", tc.host, tc.path, rec.Code, rec.Body.String())
		}
	}
	// Local members are never link-routing targets.
	if g.ownerOf("mypack://docs/x", g.members[0]) != nil {
		t.Fatal("a local member claimed a link")
	}
	// Loopback mode (Linux): a server per member, its origin internal.
	t.Setenv("MYPACK_SITE_MODE", "http")
	g2, err := a.newGroup()
	if err != nil {
		t.Fatal(err)
	}
	if len(g2.localOrigins) != 2 || !strings.HasPrefix(g2.members[1].home, "http://127.0.0.1:") {
		t.Fatalf("loopback: %v %q", g2.localOrigins, g2.members[1].home)
	}
	cfg.App.Group.Members[1].Local = filepath.Join(dir, "gone")
	if _, err := a.newGroup(); err == nil {
		t.Fatal("a missing folder must fail")
	}
}

func TestGroupViewReactive(t *testing.T) {
	g := testGroup(t, "https://a.example", "https://b.example")
	tt := ui.NewTester(g.viewFn, 960, 640)
	t.Cleanup(func() {
		if got := tt.Untracked(); len(got) > 0 {
			t.Errorf("untracked reads: %v", got)
		}
		if got := tt.StaticEffects(); len(got) > 0 {
			t.Errorf("static effects: %v", got)
		}
		if got := tt.OwnedWrites(); len(got) > 0 {
			t.Errorf("owned writes: %v", got)
		}
	})
	if _, ok := tt.AccessByRole(ui.RoleButton, "https://a.example"); !ok {
		t.Fatal("missing first member button")
	}
	if _, ok := tt.AccessNamed("Split View"); !ok {
		t.Fatal("missing Split View button")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Settings"); !ok {
		t.Fatal("missing Settings button")
	}
	g.show(1, false)
	g.toggleSplit()
	g.rotateSplit()
	tt.Frame()
}
