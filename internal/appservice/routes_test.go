package appservice

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"mypack.dev/mypack/runtime/routing"
)

func routesFile(e *env) string { return filepath.Join(e.dir, "db", "routes.json") }

func waitRoutes(t *testing.T, e *env, want func([]routing.Entry) bool) []routing.Entry {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		es, _ := routing.Read(routesFile(e))
		if want(es) {
			return es
		}
		if time.Now().After(deadline) {
			t.Fatalf("routes never matched; last: %+v", es)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRoutesFollowInstallations(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.project(t)
	job := buildAndWait(t, e, p)

	// Service start writes an (empty) table.
	waitRoutes(t, e, func(es []routing.Entry) bool { return len(es) == 0 })

	inst, err := e.svc.InstallAndOpen(ctx, InstallRequest{ArtifactID: job.Artifacts[0].ID, Actor: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	es := waitRoutes(t, e, func(es []routing.Entry) bool { return len(es) == 1 })
	got := es[0]
	if got.Identifier != p.Config.App.Identifier || got.BundlePath != inst.Path || got.SourceHost != "github.com" {
		t.Fatalf("entry = %+v", got)
	}
	var hasGH bool
	for _, h := range got.Hosts {
		hasGH = hasGH || h == "github.com"
	}
	if !hasGH {
		t.Fatalf("hosts = %v", got.Hosts)
	}

	if err := e.svc.Uninstall(ctx, inst.ID, false, "gui"); err != nil {
		t.Fatal(err)
	}
	waitRoutes(t, e, func(es []routing.Entry) bool { return len(es) == 0 })
}

func TestRoutesOptOutAndDisabled(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.project(t)
	off := false
	c := p.Config.Clone()
	c.Native.LinkRouting = &off
	if _, err := e.svc.UpdateProject(ctx, UpdateRequest{ID: p.ID, ExpectedRevision: p.Revision, Config: c}); err != nil {
		t.Fatal(err)
	}
	job := buildAndWait(t, e, p)
	if _, err := e.svc.InstallAndOpen(ctx, InstallRequest{ArtifactID: job.Artifacts[0].ID}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SyncRoutes(ctx); err != nil {
		t.Fatal(err)
	}
	if es, _ := routing.Read(routesFile(e)); len(es) != 0 {
		t.Fatalf("an app with linkRouting=false must not be a target: %+v", es)
	}

	e2 := newEnv(t, func(o *Options) { o.RoutesFile = "-" })
	if e2.svc.routesPath() != "" || e2.svc.SyncRoutes(ctx) != nil {
		t.Fatal("RoutesFile \"-\" must disable writing")
	}
}

func TestOpenAppURL(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.project(t)
	job := buildAndWait(t, e, p)
	inst, err := e.svc.InstallAndOpen(ctx, InstallRequest{ArtifactID: job.Artifacts[0].ID, Actor: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" {
		// darwin uses `open -a <bundle>`. Windows needs a .exe; Linux an
		// executable file. routing.Start is stubbed, so the contents never run.
		name := "app"
		body := []byte("#!/bin/sh\n")
		if runtime.GOOS == "windows" {
			name = filepath.Base(inst.Path) + ".exe"
			body = []byte("MZ")
		}
		if err := os.WriteFile(filepath.Join(inst.Path, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	got := make(chan []string, 1)
	old := routing.Start
	routing.Start = func(name string, args ...string) error {
		got <- append([]string{name}, args...)
		return nil
	}
	t.Cleanup(func() { routing.Start = old })

	target := "https://github.com/egoist/mygo"
	if err := e.svc.OpenAppURL(ctx, "", target); err != nil {
		t.Fatal(err)
	}
	select {
	case cmd := <-got:
		if cmd[len(cmd)-1] != target {
			t.Fatalf("open by host: %v", cmd)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("open by host did not launch")
	}

	if err := e.svc.OpenAppURL(ctx, "", "https://nobody.example/"); code(err) != CodeNotFound {
		t.Fatalf("unknown host: %v", err)
	}

	launched := len(e.ins.launched)
	if err := e.svc.OpenAppURL(ctx, p.Config.App.Identifier, "https://evil.example/phish"); err != nil {
		t.Fatal(err)
	}
	select {
	case cmd := <-got:
		t.Fatalf("a URL the app does not own must not be handed over: %v", cmd)
	default:
	}
	if len(e.ins.launched) != launched+1 {
		t.Fatalf("expected Launch of the app without the foreign URL, launched=%d", len(e.ins.launched))
	}

	if err := e.svc.OpenAppURL(ctx, p.Config.App.Identifier, target); err != nil {
		t.Fatal(err)
	}
	select {
	case cmd := <-got:
		if cmd[len(cmd)-1] != target {
			t.Fatalf("open by id: %v", cmd)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("open by id did not launch")
	}

	if err := e.svc.OpenAppURL(ctx, "app.mypack.missing.app", ""); code(err) != "APP_MISSING" {
		t.Fatalf("unknown identifier: %v", err)
	}
	if err := e.svc.OpenAppURL(ctx, "", "javascript:alert(1)"); code(err) != CodeInvalidInput {
		t.Fatalf("javascript: %v", err)
	}
}
