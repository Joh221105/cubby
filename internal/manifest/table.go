package manifest

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

// table reads typed values out of one decoded TOML table and reports problems
// to its validator. Every key the validator asks about counts as known, so
// finish can report all remaining keys as unknown, with a "did you mean" fix.
type table struct {
	v      *validator
	path   string // dotted path of this table; "" for the document root
	values map[string]any
	known  []string
}

// keyPath is the dotted path of key inside t, as shown in diagnostics.
func (t *table) keyPath(key string) string {
	if t.path == "" {
		return key
	}
	return t.path + "." + key
}

// has reports whether key is present, without marking it known.
func (t *table) has(key string) bool {
	_, ok := t.values[key]
	return ok
}

// get returns the raw value of key and marks key as known.
func (t *table) get(key string) (any, bool) {
	t.known = append(t.known, key)
	value, ok := t.values[key]
	return value, ok
}

// str returns key's value if it is present and a string.
func (t *table) str(key string) (string, bool) {
	raw, ok := t.get(key)
	if !ok {
		return "", false
	}
	s, ok := raw.(string)
	if !ok {
		t.wrongType(key, "a string", raw)
	}
	return s, ok
}

// requiredStr is str, reporting key as missing when it is absent. example is
// a sample line suggested as the fix.
func (t *table) requiredStr(key, example string) (string, bool) {
	s, ok := t.str(key)
	if !ok && !t.has(key) {
		t.v.fail(t.path, fmt.Sprintf("missing `%s`", t.keyPath(key)), "add "+example)
	}
	return s, ok
}

// int returns key's value if it is present and an integer.
func (t *table) int(key string) (int, bool) {
	raw, ok := t.get(key)
	if !ok {
		return 0, false
	}
	n, ok := raw.(int64)
	if !ok {
		t.wrongType(key, "an integer", raw)
	}
	return int(n), ok
}

// strings returns key's value if it is present and an array of strings.
func (t *table) strings(key string) ([]string, bool) {
	raw, ok := t.get(key)
	if !ok {
		return nil, false
	}
	items, ok := raw.([]any)
	if !ok {
		t.wrongType(key, "an array of strings", raw)
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			t.wrongType(key, "an array of strings", raw)
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// sub returns the table at key, or nil when it is absent or not a table.
func (t *table) sub(key string) *table {
	raw, ok := t.get(key)
	if !ok {
		return nil
	}
	values, ok := raw.(map[string]any)
	if !ok {
		t.wrongType(key, "a table", raw)
		return nil
	}
	return &table{v: t.v, path: t.keyPath(key), values: values}
}

// requiredSub is sub, reporting the table as missing when it is absent.
func (t *table) requiredSub(key, fix string) *table {
	sub := t.sub(key)
	if sub == nil && !t.has(key) {
		t.v.fail(t.keyPath(key), fmt.Sprintf("missing the [%s] table", t.keyPath(key)), fix)
	}
	return sub
}

// finish reports every key in t that the validator never asked about.
func (t *table) finish() {
	for _, key := range slices.Sorted(maps.Keys(t.values)) {
		if slices.Contains(t.known, key) {
			continue
		}
		fix := "remove it; schema 1 doesn't define it"
		if guess, ok := closest(key, t.known); ok {
			fix = fmt.Sprintf("did you mean `%s`?", guess)
		}
		t.v.fail(t.keyPath(key), fmt.Sprintf("unknown key `%s`", t.keyPath(key)), fix)
	}
}

func (t *table) wrongType(key, want string, got any) {
	t.v.fail(t.keyPath(key),
		fmt.Sprintf("`%s` must be %s, got %s", t.keyPath(key), want, describeType(got)),
		"change the value to "+want)
}

// describeType names a decoded TOML value's type for error messages.
func describeType(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case int64:
		return "an integer"
	case float64:
		return "a float"
	case bool:
		return "a boolean"
	case []any:
		return "an array"
	case map[string]any:
		return "a table"
	case time.Time:
		return "a date-time"
	default:
		return "a date or time"
	}
}
