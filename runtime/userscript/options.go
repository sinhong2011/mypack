package userscript

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Options schema (Chrome-like options without a separate HTML page).
// Authors declare it with // @mypack-options {…} or a @resource named
// mypack-options (usually options.json next to the script). MyPack's
// Extensions details sheet renders native controls; values live in
// <userscripts>/<id>/settings.json and feed GM_getValue for those keys.

const (
	OptionsResourceName = "mypack-options"
	maxOptions          = 32
	maxOptionKeyLen     = 64
	maxOptionLabelLen   = 80
	maxOptionDescLen    = 200
	maxOptionChoices    = 24
	maxOptionStringLen  = 2000
)

// OptionsSchema is the JSON shape of @mypack-options / mypack-options.
type OptionsSchema struct {
	SchemaVersion int         `json:"schemaVersion"`
	Options       []OptionDef `json:"options"`
}

// OptionDef is one setting the Extensions details sheet can show.
type OptionDef struct {
	Key         string         `json:"key"`
	Type        string         `json:"type"` // boolean | string | number | select
	Label       string         `json:"label"`
	Description string         `json:"description,omitempty"`
	Default     any            `json:"default,omitempty"`
	Choices     []OptionChoice `json:"choices,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
}

// OptionChoice is one value in a select.
type OptionChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var optionKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// ParseOptionsJSON reads and validates an options schema.
func ParseOptionsJSON(raw []byte) (OptionsSchema, error) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) == 0 {
		return OptionsSchema{}, errors.New("options schema is empty")
	}
	var s OptionsSchema
	if err := json.Unmarshal(raw, &s); err != nil {
		return OptionsSchema{}, fmt.Errorf("options schema: %w", err)
	}
	if err := ValidateOptionsSchema(s); err != nil {
		return OptionsSchema{}, err
	}
	return s, nil
}

// ValidateOptionsSchema checks limits and types.
func ValidateOptionsSchema(s OptionsSchema) error {
	if s.SchemaVersion != 1 {
		return fmt.Errorf("options schemaVersion must be 1 (got %d)", s.SchemaVersion)
	}
	if len(s.Options) == 0 {
		return errors.New("options schema has no options")
	}
	if len(s.Options) > maxOptions {
		return fmt.Errorf("options schema has more than %d options", maxOptions)
	}
	seen := map[string]bool{}
	for i, o := range s.Options {
		if err := validateOptionDef(o); err != nil {
			return fmt.Errorf("options[%d]: %w", i, err)
		}
		if seen[o.Key] {
			return fmt.Errorf("options: duplicate key %q", o.Key)
		}
		seen[o.Key] = true
	}
	return nil
}

func validateOptionDef(o OptionDef) error {
	if !optionKeyRe.MatchString(o.Key) || utf8.RuneCountInString(o.Key) > maxOptionKeyLen {
		return fmt.Errorf("key %q must be 1–%d letters/digits/underscore, starting with a letter", o.Key, maxOptionKeyLen)
	}
	if strings.TrimSpace(o.Label) == "" || utf8.RuneCountInString(o.Label) > maxOptionLabelLen {
		return fmt.Errorf("label is required, %d characters at most", maxOptionLabelLen)
	}
	if utf8.RuneCountInString(o.Description) > maxOptionDescLen {
		return fmt.Errorf("description is %d characters at most", maxOptionDescLen)
	}
	switch o.Type {
	case "boolean":
		if o.Default != nil {
			if _, ok := o.Default.(bool); !ok {
				return errors.New("boolean default must be true or false")
			}
		}
		if len(o.Choices) > 0 {
			return errors.New("boolean options cannot have choices")
		}
	case "string":
		if o.Default != nil {
			s, ok := o.Default.(string)
			if !ok {
				return errors.New("string default must be a string")
			}
			if utf8.RuneCountInString(s) > maxOptionStringLen {
				return fmt.Errorf("string default is %d characters at most", maxOptionStringLen)
			}
		}
		if len(o.Choices) > 0 {
			return errors.New("string options cannot have choices (use select)")
		}
	case "number":
		if o.Default != nil {
			switch o.Default.(type) {
			case float64, json.Number:
			default:
				return errors.New("number default must be a number")
			}
		}
		if len(o.Choices) > 0 {
			return errors.New("number options cannot have choices (use select)")
		}
	case "select":
		if len(o.Choices) < 2 {
			return errors.New("select needs at least two choices")
		}
		if len(o.Choices) > maxOptionChoices {
			return fmt.Errorf("select has more than %d choices", maxOptionChoices)
		}
		vals := map[string]bool{}
		for _, c := range o.Choices {
			if c.Value == "" || utf8.RuneCountInString(c.Value) > maxOptionKeyLen {
				return errors.New("each choice needs a short value")
			}
			if strings.TrimSpace(c.Label) == "" || utf8.RuneCountInString(c.Label) > maxOptionLabelLen {
				return fmt.Errorf("each choice needs a label, %d characters at most", maxOptionLabelLen)
			}
			if vals[c.Value] {
				return fmt.Errorf("duplicate choice value %q", c.Value)
			}
			vals[c.Value] = true
		}
		if o.Default != nil {
			s, ok := o.Default.(string)
			if !ok || !vals[s] {
				return errors.New("select default must be one of the choice values")
			}
		}
	default:
		return fmt.Errorf("type %q is not boolean, string, number or select", o.Type)
	}
	return nil
}

// Defaults returns JSON values for each option's default (missing → type zero).
func (s OptionsSchema) Defaults() map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, o := range s.Options {
		out[o.Key] = defaultJSON(o)
	}
	return out
}

func defaultJSON(o OptionDef) json.RawMessage {
	if o.Default != nil {
		b, err := json.Marshal(o.Default)
		if err == nil {
			return b
		}
	}
	switch o.Type {
	case "boolean":
		return json.RawMessage("false")
	case "number":
		return json.RawMessage("0")
	case "select":
		if len(o.Choices) > 0 {
			b, _ := json.Marshal(o.Choices[0].Value)
			return b
		}
		return json.RawMessage(`""`)
	default:
		return json.RawMessage(`""`)
	}
}

// OptionKeys is the set of declared keys.
func (s OptionsSchema) OptionKeys() map[string]bool {
	out := map[string]bool{}
	for _, o := range s.Options {
		out[o.Key] = true
	}
	return out
}

// CoerceSetting checks a stored JSON value against one option definition.
func CoerceSetting(o OptionDef, raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || !json.Valid(raw) {
		return defaultJSON(o), nil
	}
	switch o.Type {
	case "boolean":
		var v bool
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s: not a boolean", o.Key)
		}
		b, _ := json.Marshal(v)
		return b, nil
	case "number":
		var v float64
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s: not a number", o.Key)
		}
		b, _ := json.Marshal(v)
		return b, nil
	case "string":
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s: not a string", o.Key)
		}
		if utf8.RuneCountInString(v) > maxOptionStringLen {
			return nil, fmt.Errorf("%s: longer than %d characters", o.Key, maxOptionStringLen)
		}
		b, _ := json.Marshal(v)
		return b, nil
	case "select":
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s: not a string", o.Key)
		}
		ok := false
		for _, c := range o.Choices {
			if c.Value == v {
				ok = true
				break
			}
		}
		if !ok {
			return nil, fmt.Errorf("%s: %q is not a choice", o.Key, v)
		}
		b, _ := json.Marshal(v)
		return b, nil
	}
	return nil, fmt.Errorf("%s: unknown type", o.Key)
}
