package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALineOverTwoRulebooksAnswersTheSetting: a setting no plugin ranks, set
// two ways, is not ready until a line of change over the two values names one,
// and again once a value it was given for is another. The refusal writes the
// line. Risk: a person's answer is not read, or is held past the value it was
// given for.
func TestALineOverTwoRulebooksAnswersTheSetting(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Bindings = append([]model.Binding(nil), b.Rules[3].Bindings...)
		b.Rules[3].Bindings[0].Value = false
	})
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	pin, _ := w.File(root, ".gragas/pin.json")
	files := gitDir()
	for _, path := range []string{".gragas/lock.json", ".gragas/history.jsonl"} {
		files[path], _ = w.File(root, path)
	}
	check := func(line string) string {
		t.Helper()
		files[".gragas/pin.json"] = strings.Replace(strings.Replace(pin, `"part:base"`, `"part:base", "part:std"`, 1), "{", "{"+line, 1)
		w.Seed(string(root), files)
		w.SeedRepo(root, porttest.Repo{})
		w.SeedOutside("/names", "zorbquux\n")
		a := asked()
		a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
		a.Files.Lock = ".gragas/lock.json"
		a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
		if _, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a); err != nil {
			return err.Error()
		}
		return ""
	}
	want := `with rule std.errors.4, tool golangci-lint, key errorlint, value true, over [{"book": "fixture-parent", "value": true}, {"book": "second", "value": false}]`
	if said := check(""); !strings.Contains(said, want) {
		t.Errorf("with no line check = %s; want the line %s", said, want)
	}
	// explain still answers, and says the setting is not read
	explain := coreapi.ProjectAsk{}
	explain.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	explain.Files.Lock = ".gragas/lock.json"
	explain.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	got, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), ".gragas/pin.json", []string{"std.errors.4"}, explain)
	if err != nil || !strings.Contains(strings.Join(got.Changes, " "), "set two ways") {
		t.Errorf("with no line explain says %q, %v", got.Changes, err)
	}
	line := func(public string) string {
		return `"change": [{"rule": "std.errors.4", "value": false, "reason": "ours", "over": [{"book": "fixture-parent", "value": ` + public + `}, {"book": "second", "value": false}]}],`
	}
	if said := check(line("true")); strings.Contains(said, "set two ways") {
		t.Errorf("with the line check = %s", said)
	}
	if said := check(line("false")); !strings.Contains(said, "set two ways") {
		t.Errorf("with a line given over another value check = %s", said)
	}
}
