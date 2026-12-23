package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const indexSource = "example.com/index"

const goodIndex = `format: 1
rulebooks:
  - name: go-basics
    source: https://example.com/go-basics
    kind: rulebook
    format: 3
    latest: 1.4.0
    health:
      rules-held: 0.98
      attention-size: 12
  - name: web-basics
    source: https://example.com/web-basics
    kind: rulebook
    format: 3
    latest: 0.9.2
`

// TestTheIndexIsRead: each entry is read with its health, and an entry with
// none published reads as none. Planted failure: health dropped or invented.
func TestTheIndexIsRead(t *testing.T) {
	t.Parallel()
	got, err := project.ParseRulebookIndex("index.yaml", []byte(goodIndex))
	if err != nil || len(got.Entries) != 2 {
		t.Fatalf("ParseRulebookIndex = %+v, %v; want two entries", got, err)
	}
	if e := got.Entries[0]; e.Name != "go-basics" || e.Format != 3 || e.Latest != "1.4.0" || len(e.Health) != 2 || e.Health[0].Value != 0.98 || e.Health[1].Value != 12 {
		t.Errorf("first entry = %+v; want go-basics, format 3, 1.4.0, two numbers", e)
	}
	if got.Entries[1].Health != nil {
		t.Errorf("second entry health = %v; want none published", got.Entries[1].Health)
	}
}

// TestAnIndexOutOfItsFormatIsRefusedWithItsLine: each wrong file is refused
// naming the file, with the words that tell what to write. Planted failure:
// a refusal that names no line, or a bad entry read as good.
func TestAnIndexOutOfItsFormatIsRefusedWithItsLine(t *testing.T) {
	t.Parallel()
	entry := "  - name: a\n    source: https://example.com/a\n    kind: rulebook\n    format: 1\n    latest: 1.0.0\n"
	for _, tc := range []struct{ name, doc, want string }{
		{"no format", "rulebooks: []\n", "has no format key"},
		{"no rulebooks", "format: 1\n", "has no rulebooks: write it"},
		{"unknown key", "format: 1\nmirror: x\n", "mirror is not a key of the index"},
		{"twice", "format: 1\nrulebooks:\n" + entry + entry, "name a is written twice"},
		{"upper case", strings.Replace("format: 1\nrulebooks:\n"+entry, "name: a", "name: A", 1), "is not a short name"},
		{"bad version", strings.Replace("format: 1\nrulebooks:\n"+entry, "1.0.0", "v1.0.0", 1), "not a semantic version"},
		{"format zero", strings.Replace("format: 1\nrulebooks:\n"+entry, "format: 1\n    latest", "format: 0\n    latest", 1), "whole number from 1"},
		{"health word", "format: 1\nrulebooks:\n" + entry + "    health:\n      rules-held: high\n", "must be a number"},
		{"negative health", "format: 1\nrulebooks:\n" + entry + "    health:\n      rules-held: -1\n", "0 or more"},
		{"infinite health", "format: 1\nrulebooks:\n" + entry + "    health:\n      rules-held: .inf\n", "finite number"},
		{"no source", strings.Replace("format: 1\nrulebooks:\n"+entry, "    source: https://example.com/a\n", "", 1), "has no source"},
	} {
		_, err := project.ParseRulebookIndex("index.yaml", []byte(tc.doc))
		if fe, ok := errors.AsType[*project.FileError](err); !ok || !strings.Contains(err.Error(), tc.want) || fe.Line < 1 || !strings.HasPrefix(err.Error(), "index.yaml:") {
			t.Errorf("%s: ParseRulebookIndex = %v; want a FileError naming index.yaml and %q", tc.name, err, tc.want)
		}
	}
	_, err := project.ParseRulebookIndex("index.yaml", []byte("format: 2\n"))
	if _, ok := errors.AsType[*project.NewerFile](err); !ok {
		t.Errorf("a newer format = %v; want a NewerFile, not ready", err)
	}
}

// TestAHealthKeysRefusalSaysNoLogin: a health key is any text until it is
// held to a name, and both refusals that quote it hide a login in it. Risk: a
// credential written as a key is printed.
func TestAHealthKeysRefusalSaysNoLogin(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]string{"not a number": "high", "not a name": "1"} {
		doc := strings.Replace(goodIndex, "rules-held: 0.98", "\"https://bob:zq@example.com/x\": "+v, 1)
		if _, err := project.ParseRulebookIndex("index.yaml", []byte(doc)); err == nil || strings.Contains(err.Error(), "bob:zq") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAShortNameResolvesAndAMissOffersTheNearest: the whole name resolves; a
// miss names the nearest ones, closest first, and a tie is refused. Planted
// failure: a prefix resolving, or a tie picking the first.
func TestAShortNameResolvesAndAMissOffersTheNearest(t *testing.T) {
	t.Parallel()
	x, err := project.ParseRulebookIndex("index.yaml", []byte(goodIndex))
	if err != nil {
		t.Fatal(err)
	}
	if e, err := x.Resolve("web-basics"); err != nil || e.Source != "https://example.com/web-basics" {
		t.Errorf("Resolve(web-basics) = %+v, %v; want its source", e, err)
	}
	_, err = x.Resolve("go-basic")
	un, ok := errors.AsType[*project.UnknownName](err)
	if !ok || !slices.Equal(un.Near, []string{"go-basics"}) || !strings.Contains(err.Error(), "go-basics") {
		t.Errorf("Resolve(go-basic) = %v; want UnknownName near go-basics", err)
	}
	_, err = x.Resolve("zzzzzzzz")
	if un, ok := errors.AsType[*project.UnknownName](err); !ok || len(un.Near) != 0 {
		t.Errorf("Resolve(zzzzzzzz) = %v; want UnknownName with no near name", err)
	}
	tied := project.RulebookIndex{Entries: []project.RulebookEntry{{Name: "a"}, {Name: "a"}}}
	if _, err := tied.Resolve("a"); !errors.As(err, new(*project.TiedName)) {
		t.Errorf("Resolve of a tied name = %v; want a TiedName", err)
	}
}

// TestTheIndexIsReadFromItsSourceAndItsKeptTip: live it is read with its
// commit, offline it is the kept copy marked cached, and with no copy it ends
// not ready naming the source. Planted failure: Cached dropped, or the source
// left out of the words.
func TestTheIndexIsReadFromItsSourceAndItsKeptTip(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.CommitTip(indexSource, project.RulebookIndexPath, goodIndex)
	live, err := project.ReadRulebookIndex(t.Context(), w.Ports().Remote, indexSource)
	if err != nil || live.Cached || live.Commit == "" || len(live.RulebookIndex.Entries) != 2 {
		t.Fatalf("ReadRulebookIndex = %+v, %v; want two entries, live", live, err)
	}
	w.Unreachable(indexSource)
	got, err := project.ReadRulebookIndex(t.Context(), w.Ports().Remote, indexSource)
	if err != nil || !got.Cached || got.Commit != live.Commit {
		t.Errorf("ReadRulebookIndex offline = %+v, %v; want the kept tip, cached", got, err)
	}

	cold := porttest.NewWorld(t)
	cold.CommitTip(indexSource, project.RulebookIndexPath, goodIndex)
	cold.Unreachable(indexSource)
	_, err = project.ReadRulebookIndex(t.Context(), cold.Ports().Remote, indexSource)
	if _, ok := errors.AsType[*project.RulebookIndexUnready](err); !ok || !errors.Is(err, port.ErrNotFetched) || !strings.Contains(err.Error(), indexSource) {
		t.Errorf("ReadRulebookIndex with a cold cache = %v; want not ready naming %s", err, indexSource)
	}
}

// FuzzRulebookIndex holds ParseRulebookIndex to its format on any bytes: a
// refusal is a FileError or NewerFile with no entries, and an accepted index
// resolves each of its names to itself.
func FuzzRulebookIndex(f *testing.F) {
	for _, doc := range []string{goodIndex, "", "- a\n", "format: 1\n", "format: 2\n", "format: 0\n", "format: 1\nrulebooks: 1\n",
		"format: 1\nrulebooks:\n  - name: a\n"} {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		x, err := project.ParseRulebookIndex("index.yaml", data)
		if err != nil {
			_, fe := errors.AsType[*project.FileError](err)
			_, nf := errors.AsType[*project.NewerFile](err)
			if !fe && !nf || len(x.Entries) != 0 {
				t.Fatalf("parse of %q = %+v, %v; a refusal is a FileError or NewerFile with no entries", data, x, err)
			}
			return
		}
		for _, e := range x.Entries {
			if got, err := x.Resolve(e.Name); err != nil || got.Name != e.Name {
				t.Fatalf("parse of %q accepted %q, and Resolve gives %+v, %v", data, e.Name, got, err)
			}
		}
	})
}

// TestAnIndexIsHeldToItsByteBound: an index of exactly MaxRulebookIndex bytes
// is read, and one byte more is refused naming the bound. The bytes are the
// entry's source, so the index at the bound is one a maintainer could write.
// Planted failure: the bound taken out, or > made >=.
// boundary: MaxRulebookIndex
func TestAnIndexIsHeldToItsByteBound(t *testing.T) {
	t.Parallel()
	of := func(size int) []byte {
		const before, after = "format: 1\nrulebooks:\n  - name: a\n    kind: rulebook\n    format: 1\n    latest: 1.0.0\n    source: https://", "\n"
		return []byte(before + strings.Repeat("x", size-len(before)-len(after)) + after)
	}
	at := of(project.MaxRulebookIndex)
	if len(at) != project.MaxRulebookIndex {
		t.Fatalf("the index at the bound is %d bytes; want %d", len(at), project.MaxRulebookIndex)
	}
	if x, err := project.ParseRulebookIndex("index.yaml", at); err != nil || len(x.Entries) != 1 {
		t.Fatalf("ParseRulebookIndex of %d bytes = %+v, %v; want its one entry read", project.MaxRulebookIndex, x, err)
	}
	_, err := project.ParseRulebookIndex("index.yaml", of(project.MaxRulebookIndex+1))
	if _, ok := errors.AsType[*project.FileError](err); !ok || !strings.Contains(err.Error(), "an index may") {
		t.Errorf("ParseRulebookIndex of one byte over = %v; want a refusal naming the bound", err)
	}
}

// TestAnEntrySourceIsHeldToAPinsForm: the source is another repository's text
// and init pins it, so one a pin refuses is refused at its line, and the
// refusal never prints a secret. Planted failure: the source judged only as a
// non-empty string.
func TestAnEntrySourceIsHeldToAPinsForm(t *testing.T) {
	t.Parallel()
	of := func(source string) []byte {
		return []byte("format: 1\nrulebooks:\n  - name: a\n    kind: rulebook\n    format: 1\n    latest: 1.0.0\n    source: " + source + "\n")
	}
	for _, source := range []string{`"https://example.com/a"`, `"ssh://git@example.com/a"`, `"/rulebooks/a"`} {
		if x, err := project.ParseRulebookIndex("index.yaml", of(source)); err != nil || len(x.Entries) != 1 {
			t.Errorf("source %s = %+v, %v; want it read", source, x, err)
		}
	}
	for _, tc := range []struct{ name, source, leak string }{
		{"a bare host", `example.com/a`, ""},
		{"a relative path", `rulebooks/a`, ""},
		{"a control character", `"https://example.com/\u001b[2Ja"`, "\x1b"},
		{"a helper", `"ext::sh -c x"`, ""},
		{"a user in https", `"https://tok@example.com/a"`, "tok"},
		{"a password", `"ssh://u:hunter2@example.com/a"`, "hunter2"},
		{"a query", `"https://example.com/a?token=hunter2"`, "hunter2"},
		{"an @ past a slash", `"https://u:hun/ter2@example.com/a"`, "ter2"},
		{"a user and no scheme", `"hunter2@example.com:org/a"`, "hunter2"},
		{"no host", `"https:///a"`, ""},
		{"an unclean path", `"/rulebooks/../a"`, ""},
	} {
		_, err := project.ParseRulebookIndex("index.yaml", of(tc.source))
		if fe, ok := errors.AsType[*project.FileError](err); !ok || fe.Line != 7 || !strings.Contains(err.Error(), "source") || tc.leak != "" && strings.Contains(err.Error(), tc.leak) {
			t.Errorf("%s: ParseRulebookIndex = %v; want a FileError at line 7 naming the source, with no secret in it", tc.name, err)
		}
	}
}
