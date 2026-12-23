package project

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// reprRefusals is each refusal that writes a whole value of a file, as it is
// made of v.
func reprRefusals(v any) map[string]func() error {
	row := func(read func(*fields)) func() error {
		return func() error {
			m := ordered.NewMap(1)
			for _, k := range []string{"k", "health"} {
				m.Set(k, v, 1)
			}
			f := reader{file: "f", name: "the file"}.fields(m, "")
			read(f)
			return f.err
		}
	}
	out := map[string]func() error{
		"a string":       row(func(f *fields) { f.str("k", true) }),
		"a whole number": row(func(f *fields) { f.count("k", true) }),
		"health":         row(func(f *fields) { rulebookHealth(f) }),
	}
	// a list is what rows reads, so it is shown a mapping that holds v
	out["a list"] = func() error {
		m := ordered.NewMap(1)
		m.Set("k", reprMap("a", v), 1)
		f := reader{file: "f", name: "the file"}.fields(m, "")
		f.rows("k", nil, nil)
		return f.err
	}
	out["an item"] = func() error {
		m := ordered.NewMap(1)
		m.Set("k", []any{v}, 1)
		f := reader{file: "f", name: "the file"}.fields(m, "")
		f.rows("k", nil, nil)
		return f.err
	}
	out["a health number"] = func() error {
		h, m := ordered.NewMap(1), ordered.NewMap(1)
		h.Set("docs", v, 1)
		m.Set("health", h, 1)
		f := reader{file: "f", name: "the file"}.fields(m, "")
		rulebookHealth(f)
		return f.err
	}
	return out
}

func reprMap(k string, v any) *ordered.Map {
	m := ordered.NewMap(1)
	m.Set(k, v, 1)
	return m
}

// saidOf is what err says once mask has been over its words.
func saidOf(t *testing.T, err error, mask func(string) string) string {
	t.Helper()
	var fe *FileError
	if !errors.As(err, &fe) {
		t.Fatalf("refused as %v, want a *FileError", err)
	}
	fe.Mask(mask)
	return fe.Msg
}

// TestAWholeValueSaysNoLoginAndNoListedName: a value written whole is judged
// for a secret as it was read, keys and values, however deep, and masked
// before it is escaped. Risk: the written form is one text no list reads.
func TestAWholeValueSaysNoLoginAndNoListedName(t *testing.T) {
	t.Parallel()
	const login, name = "https://bob:zq@example.com/x", "zorb\tquux"
	mask := func(s string) string { return strings.ReplaceAll(s, name, "<name>") }
	// none is a string or a mapping of numbers, so each refusal takes each
	for held, v := range map[string]any{
		"in a list":  []any{[]any{login}},
		"as a key":   []any{reprMap(login, int64(1))},
		"as a value": []any{reprMap("a", []any{login})},
		"in strings": []any{[]string{login}},
		"a name":     []any{reprMap(name, []any{name})},
		"a new type": []any{struct{}{}},
	} {
		for site, refuse := range reprRefusals(v) {
			got := saidOf(t, refuse(), mask)
			if strings.Contains(got, "bob:zq") || strings.Contains(got, "zorb") || strings.Contains(got, "?") {
				t.Errorf("%s, %s: %q", held, site, got)
			}
		}
	}
}

// TestAWholeValueWithNothingToHideIsSaidUnchanged.
func TestAWholeValueWithNothingToHideIsSaidUnchanged(t *testing.T) {
	t.Parallel()
	v := []any{reprMap("a", []any{"it's", int64(2), 1.5, true, nil, []string{"b"}, ordered.Timestamp("2026-01-01")})}
	for site, refuse := range reprRefusals(v) {
		want := ordered.Repr(v)
		if site == "a list" {
			want = ordered.Repr(reprMap("a", v))
		}
		if got := saidOf(t, refuse(), func(s string) string { return s }); !strings.HasSuffix(got, "it is "+want) {
			t.Errorf("%s: %q, want it to end %q", site, got, want)
		}
	}
}

// TestAPlainMappingIsMaskedInItsKeysAndValues: each word of a plain mapping is
// masked, however deep, in a mapping of its own; the one given stays.
func TestAPlainMappingIsMaskedInItsKeysAndValues(t *testing.T) {
	t.Parallel()
	of := func(word string) any {
		return []any{map[string]any{word: "a", "b": map[string]any{"c": []any{word, 1.5, nil, true}}}}
	}
	given := of("zorbquux")
	got := MaskedWhole(given, func(s string) string { return strings.ReplaceAll(s, "zorbquux", "<name>") })
	if !reflect.DeepEqual(got, of("<name>")) {
		t.Errorf("masked as %v, want %v", got, of("<name>"))
	}
	if !reflect.DeepEqual(given, of("zorbquux")) {
		t.Errorf("the mapping given is now %v", given)
	}
}
