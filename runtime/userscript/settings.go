package userscript

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const settingsFile = "settings.json"

// ReadOptions loads the options schema for an installed script: the
// mypack-options @resource when present, else // @mypack-options inline JSON.
// ok is false when the script declares none (not an error).
func (s Store) ReadOptions(id string) (schema OptionsSchema, ok bool, err error) {
	if id == "" || stringsContainsDotDot(id) {
		return OptionsSchema{}, false, errors.New("bad script id")
	}
	m, err := s.ReadMeta(id)
	if err != nil {
		return OptionsSchema{}, false, err
	}
	ix, err := s.Read()
	if err != nil {
		return OptionsSchema{}, false, err
	}
	var e *Entry
	for i := range ix.Scripts {
		if ix.Scripts[i].ID == id {
			e = &ix.Scripts[i]
			break
		}
	}
	if e == nil {
		return OptionsSchema{}, false, fmt.Errorf("script %s is not installed", id)
	}
	resName := OptionsResourceName
	if m.OptionsResource != "" {
		resName = m.OptionsResource
	}
	for _, r := range e.Resources {
		if r.Name != resName {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, id, r.File))
		if err != nil {
			return OptionsSchema{}, false, err
		}
		schema, err := ParseOptionsJSON(b)
		if err != nil {
			return OptionsSchema{}, false, err
		}
		return schema, true, nil
	}
	if m.OptionsInline != "" {
		schema, err := ParseOptionsJSON([]byte(m.OptionsInline))
		if err != nil {
			return OptionsSchema{}, false, err
		}
		return schema, true, nil
	}
	return OptionsSchema{}, false, nil
}

func stringsContainsDotDot(id string) bool {
	return id == ".." || id == "." || filepath.Base(id) != id
}

// ReadSettings returns the shared option values for a script (Chrome-like,
// across apps). Missing file → empty map.
func (s Store) ReadSettings(id string) (map[string]json.RawMessage, error) {
	if id == "" || stringsContainsDotDot(id) {
		return nil, errors.New("bad script id")
	}
	b, err := os.ReadFile(filepath.Join(s.Dir, id, settingsFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]json.RawMessage{}, nil
		}
		return nil, err
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("settings of %s: %w", id, err)
	}
	if v == nil {
		v = map[string]json.RawMessage{}
	}
	return v, nil
}

// WriteSettings replaces the shared option values for a script.
func (s Store) WriteSettings(id string, vals map[string]json.RawMessage) error {
	if id == "" || stringsContainsDotDot(id) {
		return errors.New("bad script id")
	}
	if vals == nil {
		vals = map[string]json.RawMessage{}
	}
	dir := filepath.Join(s.Dir, id)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("script %s is not installed", id)
	}
	b, err := json.MarshalIndent(vals, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, settingsFile), append(b, '\n'))
}

// SetSetting writes one option value after coercing it against the schema.
func (s Store) SetSetting(id, key string, raw json.RawMessage) error {
	schema, ok, err := s.ReadOptions(id)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("this extension has no options")
	}
	var def *OptionDef
	for i := range schema.Options {
		if schema.Options[i].Key == key {
			def = &schema.Options[i]
			break
		}
	}
	if def == nil {
		return fmt.Errorf("unknown option %q", key)
	}
	coerced, err := CoerceSetting(*def, raw)
	if err != nil {
		return err
	}
	vals, err := s.ReadSettings(id)
	if err != nil {
		return err
	}
	vals[key] = coerced
	return s.WriteSettings(id, vals)
}

// EffectiveSettings is schema defaults overlaid with settings.json.
func (s Store) EffectiveSettings(id string) (map[string]json.RawMessage, OptionsSchema, bool, error) {
	schema, ok, err := s.ReadOptions(id)
	if err != nil || !ok {
		return nil, schema, ok, err
	}
	out := schema.Defaults()
	saved, err := s.ReadSettings(id)
	if err != nil {
		return nil, schema, true, err
	}
	for _, o := range schema.Options {
		if v, has := saved[o.Key]; has {
			if c, err := CoerceSetting(o, v); err == nil {
				out[o.Key] = c
			}
		}
	}
	return out, schema, true, nil
}
