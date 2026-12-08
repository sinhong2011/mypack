package userscript

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseOptionsJSON(t *testing.T) {
	raw := []byte(`{
  "schemaVersion": 1,
  "options": [
    {
      "key": "defaultSnap",
      "type": "select",
      "label": "Default drawer height",
      "description": "Height when a thread drawer opens.",
      "default": "half",
      "choices": [
        {"value": "half", "label": "Half"},
        {"value": "full", "label": "Nearly full"}
      ]
    },
    {
      "key": "showOverlay",
      "type": "boolean",
      "label": "Dim the page",
      "default": true
    }
  ]
}`)
	s, err := ParseOptionsJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Options) != 2 || s.Options[0].Key != "defaultSnap" {
		t.Fatalf("%+v", s)
	}
	defs := s.Defaults()
	if string(defs["defaultSnap"]) != `"half"` || string(defs["showOverlay"]) != "true" {
		t.Fatalf("defaults = %v", defs)
	}
	if !s.OptionKeys()["showOverlay"] {
		t.Fatal("keys")
	}
}

func TestParseOptionsJSONRejects(t *testing.T) {
	cases := []string{
		`{"schemaVersion":2,"options":[{"key":"a","type":"boolean","label":"A"}]}`,
		`{"schemaVersion":1,"options":[]}`,
		`{"schemaVersion":1,"options":[{"key":"1bad","type":"boolean","label":"A"}]}`,
		`{"schemaVersion":1,"options":[{"key":"a","type":"select","label":"A","choices":[{"value":"x","label":"X"}]}]}`,
		`{"schemaVersion":1,"options":[{"key":"a","type":"select","label":"A","default":"nope","choices":[{"value":"x","label":"X"},{"value":"y","label":"Y"}]}]}`,
		`{"schemaVersion":1,"options":[{"key":"a","type":"boolean","label":"A","default":"yes"}]}`,
	}
	for _, c := range cases {
		if _, err := ParseOptionsJSON([]byte(c)); err == nil {
			t.Errorf("accepted %s", c)
		}
	}
}

func TestCoerceSetting(t *testing.T) {
	o := OptionDef{Key: "defaultSnap", Type: "select", Label: "H",
		Choices: []OptionChoice{{Value: "half", Label: "Half"}, {Value: "full", Label: "Full"}}}
	got, err := CoerceSetting(o, json.RawMessage(`"full"`))
	if err != nil || string(got) != `"full"` {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := CoerceSetting(o, json.RawMessage(`"nope"`)); err == nil {
		t.Fatal("bad choice")
	}
	b, err := CoerceSetting(OptionDef{Key: "on", Type: "boolean", Label: "On"}, nil)
	if err != nil || string(b) != "false" {
		t.Fatalf("%s %v", b, err)
	}
}

func TestParseMypackOptionsHeader(t *testing.T) {
	src := `// ==UserScript==
// @name Opt Demo
// @namespace https://mypack.dev/userscripts
// @version 1.0.0
// @description d
// @match https://example.com/*
// @grant GM_getValue
// @mypack-options {"schemaVersion":1,"options":[{"key":"n","type":"number","label":"N","default":3}]}
// ==/UserScript==
1;
`
	m, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.OptionsInline, `"key":"n"`) {
		t.Fatalf("OptionsInline=%q", m.OptionsInline)
	}
}
