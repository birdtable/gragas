package coreapi

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: "private" is taken out of a pin after texts were written,
// and check says nothing of the files that keep them.
func TestAFileThatStillHoldsAPrivateTextIsNamed(t *testing.T) {
	t.Parallel()
	text := "Return the error you were given, wrapped once."
	repo := fstest.MapFS{}
	for _, at := range []string{"sub/.gragas/pin.json", "sub/.gragas/lock.json", "sub/.gragas/presets/a/a.conf", "sub/rules.md", "sub/own.md"} {
		repo[at] = &fstest.MapFile{Data: []byte("x " + text + " x\n")}
	}
	lock := &model.LockRecord{Written: []model.WrittenFile{{Path: "rules.md"}, {Path: "gone.md"}}}
	l := project.Loaded{Folder: "sub", PinPath: "sub/.gragas/pin.json", Records: project.Records{Lock: lock}}
	same := func(s string) string { return s }
	got := writtenStill(repo, l, map[model.RuleID][]string{"a.b.1": {text}, "a.b.2": {"short"}}, same)
	var named []string
	for _, row := range got {
		at, rest, _ := strings.Cut(row.Msg, " holds texts of private rules ")
		named = append(named, at)
		if !strings.Contains(rest, ": a.b.1;") || strings.Contains(row.Msg, text) {
			t.Errorf("row %q: want the rule by number, and no text", row.Msg)
		}
	}
	// a file gragas did not write is the project's own, and left alone
	want := "sub/.gragas/pin.json sub/.gragas/lock.json sub/rules.md sub/.gragas/presets/a/a.conf"
	if said := strings.Join(named, " "); said != want {
		t.Errorf("named %q, want %q", said, want)
	}
	if got := writtenStill(repo, l, nil, same); len(got) != 0 {
		t.Errorf("nothing held back: %v", got)
	}
}

// Planted failure: a text with a quote or an angle bracket stands escaped in a
// JSON file, or in the record of weaker lines, and check names neither.
func TestAnEscapedPrivateTextIsFoundAndSoIsTheWeakerRecord(t *testing.T) {
	t.Parallel()
	text := `Return the "given" error, <wrapped> once.`
	repo := fstest.MapFS{
		"sub/.gragas/pin.json":       {Data: []byte(`{"x":"Return the \"given\" error, \u003cwrapped\u003e once."}`)},
		"sub/.gragas/lock.json":      {Data: []byte(`{"x":"Return the \"given\" error, <wrapped> once."}`)},
		"sub/.gragas/baseline.jsonl": {Data: []byte(`{"text":"` + text + `"}`)},
	}
	l := project.Loaded{Folder: "sub", PinPath: "sub/.gragas/pin.json", Records: project.Records{Lock: &model.LockRecord{}}}
	var named []string
	for _, row := range writtenStill(repo, l, map[model.RuleID][]string{"a.b.1": {text}}, func(s string) string { return s }) {
		at, _, _ := strings.Cut(row.Msg, " holds texts of private rules ")
		named = append(named, at)
	}
	want := "sub/.gragas/pin.json sub/.gragas/lock.json sub/.gragas/baseline.jsonl"
	if said := strings.Join(named, " "); said != want {
		t.Errorf("named %q, want %q", said, want)
	}
}
