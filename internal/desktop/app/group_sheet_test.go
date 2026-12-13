package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"mypack.dev/mypack/internal/desktop/fakesvc"
	"mypack.dev/mypack/internal/i18n"
)

// TestNewGroupClickOpensSheet is the Library header's New Group… button:
// a click must open the sheet. The sheet is mounted with the window, which
// starts closed, so the click has to flip it open afterwards.
func TestNewGroupClickOpensSheet(t *testing.T) {
	i18n.SetLocale("en")
	svc := fakesvc.New()
	ctx := context.Background()
	a := &App{svc: svc, host: svc.HostTarget(), rev: ui.NewSignal(uint64(1))}
	a.projects, _ = svc.ListProjects(ctx)
	a.installs, _ = svc.ListInstallations(ctx)
	a.jobs, _ = svc.ListJobs(ctx, "", 200)
	a.settings, _ = svc.Settings(ctx)
	a.loaded = true

	tt := ui.NewTester(func() {
		a.dialogs()
		ui.Dynamic(func() {
			a.rev.Get()
			a.libraryView()
		})
	}, 1100, 820)
	settle := func() { tt.Frame(); tt.Frame() }
	settle()

	if err := tt.Click("New Group…"); err != nil {
		t.Fatalf("click New Group: %v", err)
	}
	settle()
	if _, ok := tt.Find("New Group"); !ok {
		t.Fatalf("New Group sheet did not open; showing %v", tt.Texts())
	}
	if _, ok := tt.Find("Nothing yet. Add sites from below; they show in the rail in this order."); !ok {
		t.Fatalf("sheet opened without its empty group; showing %v", tt.Texts())
	}

	// Adding a Library app has to show up in the group, not only in state.
	if err := tt.Click("Linear"); err != nil {
		t.Fatalf("click Linear: %v", err)
	}
	settle()
	if _, ok := tt.Find("1 of 12"); !ok {
		t.Fatalf("adding Linear did not update the sheet; showing %v", tt.Texts())
	}
	if _, ok := tt.Find("Nothing yet. Add sites from below; they show in the rail in this order."); ok {
		t.Fatal("empty state stayed after a site was added")
	}

	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	settle()
	if _, ok := tt.Find("New Group"); ok {
		t.Fatal("Cancel left the New Group sheet open")
	}
}
