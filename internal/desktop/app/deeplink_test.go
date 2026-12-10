package app

import (
	"path/filepath"
	"testing"

	"mypack.dev/mypack/internal/appservice"
	"mypack.dev/mypack/internal/desktop/fakesvc"
	"mypack.dev/mypack/internal/domain"
)

func TestParseDeepLink(t *testing.T) {
	cases := []struct {
		in   string
		kind deepLinkKind
		id   string
		url  string
		pane settingsPane
	}{
		{"mypack://", kindLibrary, "", "", ""},
		{"mypack://library", kindLibrary, "", "", ""},
		{"mypack://library/", kindLibrary, "", "", ""},
		{"mypack://discover", kindDiscover, "", "", ""},
		{"mypack://settings", kindSettings, "", "", ""},
		{"mypack://settings/shortcuts", kindSettings, "", "", paneShortcuts},
		{"mypack://create", kindCreate, "", "", ""},
		{"mypack://create?url=https://x.com/i/status/1", kindCreate, "", "https://x.com/i/status/1", ""},
		{"mypack://create?url=https%3A%2F%2Fx.com%2Ffoo", kindCreate, "", "https://x.com/foo", ""},
		{"mypack://project/prj_ab12cd34", kindProject, "prj_ab12cd34", "", ""},
		{"mypack://open?url=https://x.com/i/status/1", kindOpen, "", "https://x.com/i/status/1", ""},
		{"mypack://open?url=https%3A%2F%2Fx.com%2Ffoo%3Fq%3D1", kindOpen, "", "https://x.com/foo?q=1", ""},
		{"mypack://app/app.mypack.com.x", kindApp, "app.mypack.com.x", "", ""},
		{"mypack://app/app.mypack.com.x?url=https://x.com/i/status/1", kindApp, "app.mypack.com.x", "https://x.com/i/status/1", ""},
		{"https://x.com/foo", kindInput, "", "", ""},
		{"/tmp/site", kindInput, "", "", ""},
		{"mypack://unknown", kindNone, "", "", ""},
	}
	for _, c := range cases {
		got := parseDeepLink(c.in)
		if got.kind != c.kind {
			t.Errorf("%q kind = %d, want %d", c.in, got.kind, c.kind)
		}
		id := got.projectID
		if got.kind == kindApp {
			id = got.identifier
		}
		if id != c.id {
			t.Errorf("%q id = %q, want %q", c.in, id, c.id)
		}
		url := got.url
		if got.kind == kindInput {
			url = got.input
			if url != c.in {
				t.Errorf("%q input = %q", c.in, url)
			}
			continue
		}
		if url != c.url {
			t.Errorf("%q url = %q, want %q", c.in, url, c.url)
		}
		if got.pane != c.pane {
			t.Errorf("%q pane = %q, want %q", c.in, got.pane, c.pane)
		}
	}
}

func TestOpenExternalInputQueuesUntilWindow(t *testing.T) {
	a := &App{}
	a.openExternalInput("mypack://discover")
	if a.pendingInput != "mypack://discover" {
		t.Fatalf("pending = %q", a.pendingInput)
	}
	a.openExternalInput("mypack://discover")
	if a.pendingInput != "mypack://discover" {
		t.Fatal("a duplicate launch URL must be ignored")
	}
}

func TestTakeLaunchURLQueuesOpenAndSettings(t *testing.T) {
	a := &App{}
	a.takeLaunchURL([]string{"-psn_0_1", "mypack://settings/shortcuts"})
	if a.pendingInput != "mypack://settings/shortcuts" {
		t.Fatalf("pending settings = %q", a.pendingInput)
	}

	a = &App{}
	a.takeLaunchURL([]string{"mypack://open?url=https://x.com/i/status/1"})
	if a.pendingInput != "mypack://open?url=https://x.com/i/status/1" {
		t.Fatalf("pending open = %q", a.pendingInput)
	}

	a = &App{}
	a.takeLaunchURL([]string{"mypack://app/app.mypack.com.x?url=https://x.com/foo"})
	if a.pendingInput != "mypack://app/app.mypack.com.x?url=https://x.com/foo" {
		t.Fatalf("pending app = %q", a.pendingInput)
	}

	a = &App{}
	a.takeLaunchURL([]string{"mypack://discover"})
	if a.section != secDiscover || a.pendingInput != "mypack://discover" {
		t.Fatalf("section=%s pending=%q", a.section, a.pendingInput)
	}
}

func TestOnOpenAppURLOffersCreate(t *testing.T) {
	t.Setenv("MYPACK_UI_STATE", filepath.Join(t.TempDir(), "ui.json"))
	a := &App{svc: fakesvc.New(), create: createState{}}
	a.host = a.svc.HostTarget()
	a.onOpenAppURL("", "https://nobody.example/", &domain.Error{
		Code:    appservice.CodeNotFound,
		Message: "No installed app owns that site.",
	})
	if a.section != secCreate || a.create.input != "https://nobody.example/" {
		t.Fatalf("section=%s input=%q", a.section, a.create.input)
	}
}
