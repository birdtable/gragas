package internal

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/birdtable/gragas/internal/ordered"
)

// quoteIt ends a red that is about reading the file.
const quoteIt = `write the body in double quotes, with \" for a quote in it and \\ for a backslash: body: "a word: and more"`

func changeMap(data []byte) (*ordered.Map, error) {
	v, err := ordered.ParseTextKeys(data)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	m, ok := v.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("not a mapping")
	}
	return m, nil
}

// scalarText is the text of a time as written, quoted or not, and "" for any
// other value.
func scalarText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case ordered.Timestamp:
		return string(v)
	}
	return ""
}

// unreadEntries says what is wrong with each entry of .changes/unreleased, by
// the kinds .changie.yaml lists.
func unreadEntries(repo fs.FS) ([]string, error) {
	data, err := fs.ReadFile(repo, ".changie.yaml")
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	config, err := changeMap(data)
	if err != nil {
		return nil, fmt.Errorf(".changie.yaml: %w", err)
	}
	var kinds []string
	for _, k := range config.List("kinds") {
		if m, ok := k.(*ordered.Map); ok {
			kinds = append(kinds, m.Str("label"))
		}
	}
	names, err := fs.Glob(repo, ".changes/unreleased/*")
	if err != nil {
		return nil, fmt.Errorf("glob: %w", err)
	}
	// The keys changie writes into an entry.
	keys := []string{"project", "component", "kind", "body", "time", "custom"}
	var out []string
	for _, name := range names {
		if path.Base(name) == ".gitkeep" {
			continue
		}
		bad := func(format string, args ...any) {
			out = append(out, name+": "+fmt.Sprintf(format, args...))
		}
		if path.Ext(name) != ".yaml" {
			bad("changie reads no file but a .yaml one here")
			continue
		}
		data, err := fs.ReadFile(repo, name)
		if err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		entry, err := changeMap(data)
		if err != nil {
			bad("%v; %s", err, quoteIt)
			continue
		}
		for _, key := range entry.Keys() {
			if !slices.Contains(keys, key) {
				bad("changie knows no key %q", key)
			}
		}
		for _, r := range entry.Repeats() {
			bad("the key %q is written twice", r.Key)
		}
		if kind := entry.Str("kind"); !slices.Contains(kinds, kind) {
			bad("the kind %q is none of %s", kind, strings.Join(kinds, ", "))
		}
		if strings.TrimSpace(entry.Str("body")) == "" {
			bad("the body is empty or is not text")
		}
		at, _ := entry.Get("time")
		if _, err := time.Parse(time.RFC3339, scalarText(at)); err != nil {
			bad("the time is missing or is no RFC 3339 time, as 2026-01-02T15:04:05Z")
		}
	}
	return out, nil
}

// TestEveryChangeEntryCanBeRead: an entry no parser reads is found only when
// the release notes are made.
func TestEveryChangeEntryCanBeRead(t *testing.T) {
	t.Parallel()
	found, err := unreadEntries(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Error(f)
	}

	config := &fstest.MapFile{Data: []byte("kinds:\n  - label: Fixed\n")}
	const at = "time: 2026-01-02T15:04:05.5Z\n"
	for _, plant := range []struct{ file, name, entry, want string }{
		{"made.yaml", "an unquoted colon", "kind: Fixed\nbody: a word: and more\n" + at, "double quotes"},
		{"made.yaml", "an unknown kind", "kind: Mended\nbody: words\n" + at, `the kind "Mended"`},
		{"made.yaml", "an empty body", "kind: Fixed\nbody: \"\"\n" + at, "the body is empty"},
		{"made.yaml", "an unknown key", "kind: Fixed\nbody: words\nbdoy: words\n" + at, `no key "bdoy"`},
		{"made.yaml", "a key twice", "kind: Fixed\nbody: words\nbody: more\n" + at, "written twice"},
		{"made.yaml", "no time", "kind: Fixed\nbody: words\n", "RFC 3339"},
		{"made.yaml", "a time with no clock", "kind: Fixed\nbody: words\ntime: 2026-01-02\n", "RFC 3339"},
		{"made.yml", "another extension", "kind: Fixed\nbody: words\n" + at, "no file but a .yaml one"},
	} {
		name := ".changes/unreleased/" + plant.file
		got, err := unreadEntries(fstest.MapFS{
			".changie.yaml": config,
			name:            {Data: []byte(plant.entry)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], name+": ") || !strings.Contains(got[0], plant.want) {
			t.Errorf("%s: got %q, want one red with %q", plant.name, got, plant.want)
		}
	}
}
