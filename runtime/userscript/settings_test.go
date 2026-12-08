package userscript

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := Store{Dir: dir}
	src := []byte(`// ==UserScript==
// @name Opt Demo
// @namespace https://mypack.dev/userscripts
// @version 1.0.0
// @description d
// @match https://example.com/*
// @grant GM_getValue
// @mypack-options {"schemaVersion":1,"options":[{"key":"defaultSnap","type":"select","label":"Height","default":"half","choices":[{"value":"half","label":"Half"},{"value":"full","label":"Full"}]},{"key":"showOverlay","type":"boolean","label":"Dim","default":true}]}
// ==/UserScript==
1;
`)
	e, _, err := st.Install(context.Background(), src, InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	schema, ok, err := st.ReadOptions(e.ID)
	if err != nil || !ok || len(schema.Options) != 2 {
		t.Fatalf("schema=%+v ok=%v err=%v", schema, ok, err)
	}
	if err := st.SetSetting(e.ID, "defaultSnap", json.RawMessage(`"full"`)); err != nil {
		t.Fatal(err)
	}
	eff, _, _, err := st.EffectiveSettings(e.ID)
	if err != nil || string(eff["defaultSnap"]) != `"full"` || string(eff["showOverlay"]) != "true" {
		t.Fatalf("eff=%v err=%v", eff, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, e.ID, "settings.json"))
	if err != nil || !json.Valid(b) {
		t.Fatal(err, string(b))
	}
}

func TestReadOptionsFromResource(t *testing.T) {
	dir := t.TempDir()
	st := Store{Dir: dir}
	opt := []byte(`{"schemaVersion":1,"options":[{"key":"n","type":"number","label":"N","default":2}]}`)
	src := []byte(`// ==UserScript==
// @name Res Opt
// @namespace https://mypack.dev/userscripts
// @version 1.0.0
// @description d
// @match https://example.com/*
// @grant GM_getValue
// @resource mypack-options options.json
// ==/UserScript==
1;
`)
	e, _, err := st.Install(context.Background(), src, InstallOptions{
		Fetch: func(ctx context.Context, rawURL string) ([]byte, string, error) {
			if rawURL == "options.json" {
				return opt, "application/json", nil
			}
			return nil, "", context.Canceled
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	schema, ok, err := st.ReadOptions(e.ID)
	if err != nil || !ok || schema.Options[0].Key != "n" {
		t.Fatalf("%+v %v %v", schema, ok, err)
	}
}
