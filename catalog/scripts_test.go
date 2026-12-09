package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestBundledScripts(t *testing.T) {
	s := BundledScripts()
	if len(s.Scripts) == 0 {
		t.Fatal("the hub ships empty")
	}
	raw, _ := ParseScripts(bundledScripts)
	if len(raw.Scripts) != len(s.Scripts) {
		t.Fatal("a bundled hub entry was dropped by CheckScript")
	}
}

// The bundled list is a copy of the one the extensions repository
// publishes: every entry is a file of that repository at one commit.
func TestBundledScriptsPinned(t *testing.T) {
	prefix := "https://raw.githubusercontent.com/sinhong2011/mypack-extensions/"
	if !strings.HasPrefix(ScriptsRemoteURL, prefix) || !strings.HasPrefix(HubRepo, "https://github.com/sinhong2011/mypack-extensions") {
		t.Fatal("the hub list and its repository disagree")
	}
	commit := regexp.MustCompile(`^[0-9a-f]{40}/extensions/[a-z0-9-]+/[a-z0-9-]+\.user\.js$`)
	for _, sc := range BundledScripts().Scripts {
		if !strings.HasPrefix(sc.URL, prefix) || !commit.MatchString(strings.TrimPrefix(sc.URL, prefix)) {
			t.Errorf("%s: %s is not a file of the extensions repository at a commit", sc.Name, sc.URL)
		}
	}
}

func TestCheckScript(t *testing.T) {
	good := Script{Name: "A", Sites: []string{"x.com"}, URL: "https://e.com/a.user.js", SHA256: strings.Repeat("a", 64)}
	if err := CheckScript(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Script{
		{Name: "A", Sites: []string{"x.com"}, URL: "http://e.com/a.js", SHA256: good.SHA256},
		{Name: "A", Sites: []string{"x.com"}, URL: good.URL, SHA256: "abc"},
		{Name: "A", Sites: []string{"https://x.com/"}, URL: good.URL, SHA256: good.SHA256},
		{Name: "A", URL: good.URL, SHA256: good.SHA256},
	} {
		if CheckScript(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestLatestScriptsFetchesEvenWhenCacheFresh(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "") // so Linux uses $HOME/.cache
	cachePath := scriptsCachePath()
	if cachePath == "" {
		t.Fatal("no scripts cache path")
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	old := Scripts{
		Version: 1,
		Scripts: []Script{{
			Name: "Old Only", Sites: []string{"x.com"},
			URL: "https://example.com/old.user.js", SHA256: strings.Repeat("a", 64),
		}},
	}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	fresh := Scripts{
		Version: 1,
		Scripts: []Script{{
			Name: "Fresh Hub", Sites: []string{"x.com"},
			URL: "https://example.com/fresh.user.js", SHA256: strings.Repeat("b", 64),
		}},
	}
	body, _ := json.Marshal(fresh)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	prev := ScriptsRemoteURL
	ScriptsRemoteURL = srv.URL
	t.Cleanup(func() { ScriptsRemoteURL = prev })

	got := LatestScripts(context.Background())
	if len(got.Scripts) != 1 || got.Scripts[0].Name != "Fresh Hub" {
		t.Fatalf("wanted Fresh Hub from fetch, got %+v", got.Scripts)
	}
}

func TestLatestScriptsFallsBackToCacheWhenOffline(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	cachePath := scriptsCachePath()
	if cachePath == "" {
		t.Fatal("no scripts cache path")
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	cached := Scripts{
		Version: 1,
		Scripts: []Script{{
			Name: "Cached Hub", Sites: []string{"x.com"},
			URL: "https://example.com/cached.user.js", SHA256: strings.Repeat("c", 64),
		}},
	}
	raw, _ := json.Marshal(cached)
	if err := os.WriteFile(cachePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	prev := ScriptsRemoteURL
	ScriptsRemoteURL = "http://127.0.0.1:1" // nothing listening
	t.Cleanup(func() { ScriptsRemoteURL = prev })

	got := LatestScripts(context.Background())
	if len(got.Scripts) != 1 || got.Scripts[0].Name != "Cached Hub" {
		t.Fatalf("wanted Cached Hub fallback, got %+v", got.Scripts)
	}
}
