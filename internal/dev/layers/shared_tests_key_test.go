package layers_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// sparing is the registry with the lock row's test files spared.
func sparing() string {
	return strings.Replace(registry, "      - call: syscall.Flock\n",
		"      - call: syscall.Flock\n    tests:\n      spared: \"the tests lock until the move\"\n      until: \"the tests take the module lock\"\n", 1)
}

// TestARowSparesTestFilesUntilAnIssue: a row's tests key renders one exclusion
// for every _test.go file with the owner's text, the lint file held to it
// refuses one without it, and a ban in a test file is refused without the key
// (the lint file rendered from the registry with no key holds no such
// exclusion). Risk: a reprieve read and not rendered, or rendered for a row
// that did not ask.
func TestARowSparesTestFilesUntilAnIssue(t *testing.T) {
	t.Parallel()
	if sparing() == registry {
		t.Fatal("the reprieve changed nothing")
	}
	s := shared(t, sparing())
	if c := s.Rows[0].Tests; c == nil || c.Until != "the tests take the module lock" || c.Why == "" {
		t.Fatalf("the lock row's reprieve reads as %+v", c)
	}
	lint := joined(t, s)
	want := "- path: '" + layers.TestFiles + "'\n        linters: [forbidigo]\n        text: \"arch\\\\.shared\\\\.8: lock belongs to \"\n"
	if !strings.Contains(lint, want) {
		t.Errorf("the lint file lacks the test exclusion %q:\n%s", want, lint)
	}
	if got := s.HeldBy([]byte(lint)); len(got) != 0 {
		t.Errorf("the rendered lint file does not hold the registry: %q", got)
	}
	plain := shared(t, registry)
	bare := joined(t, plain)
	if strings.Contains(bare, layers.TestFiles) {
		t.Errorf("a row with no reprieve rendered a test exclusion:\n%s", bare)
	}
	if got := s.HeldBy([]byte(bare)); len(got) == 0 {
		t.Error("a lint file with no test exclusion was held to a registry that spares test files")
	}
	if got := plain.HeldBy([]byte(lint)); len(got) == 0 {
		t.Error("a test exclusion no row spares was let through")
	}
	if !strings.Contains(s.Page(), "test files may make lock's calls until the tests take the module lock: the tests lock until the move") {
		t.Errorf("the shared page does not name the reprieve:\n%s", s.Page())
	}
}

// TestAReprieveOutOfFormIsRefused: a reprieve with no why, with no end, or
// with an end that names an issue by its number is refused. Risk: a stop-gap
// with no end, or one that points at a number the public tree cannot read.
func TestAReprieveOutOfFormIsRefused(t *testing.T) {
	t.Parallel()
	until := "\"the tests take the module lock\""
	for name, bad := range map[string]string{
		"no why":              strings.Replace(sparing(), "the tests lock until the move", "", 1),
		"no end":              strings.Replace(sparing(), until, "\"\"", 1),
		"an issue number":     strings.Replace(sparing(), until, "\"#1751\"", 1),
		"words with an issue": strings.Replace(sparing(), until, "\"go-files#374 lands\"", 1),
	} {
		if _, err := layers.ParseShared(asJSON(t, bad), noProblems); err == nil {
			t.Errorf("%s: read with no error", name)
		}
	}
}

// TestARowSparesTestFilesOneCallForGood: a row that names a call for its test
// files renders an exclusion whose text matches the report of that call and of
// no other call of the row, and is read only with a decision, with no until and
// with a call the row has. Risk: an exclusion by the row's name alone, which
// would spare every call of the row.
func TestARowSparesTestFilesOneCallForGood(t *testing.T) {
	t.Parallel()
	const calls = "      calls: [\"syscall.Flock\"]\n      decision: \"tests-lock\"\n"
	one := strings.Replace(sparing(), "      until: \"the tests take the module lock\"\n", calls, 1)
	s := shared(t, one)
	lint := joined(t, s)
	want := "- path: '" + layers.TestFiles + "'\n        linters: [forbidigo]\n        text: \"\\\\.Flock` .*arch\\\\.shared\\\\.8: lock belongs to \"\n"
	if !strings.Contains(lint, want) {
		t.Errorf("the lint file lacks the exclusion of the one call %q:\n%s", want, lint)
	}
	if got := s.HeldBy([]byte(lint)); len(got) != 0 {
		t.Errorf("the rendered lint file does not hold the registry: %q", got)
	}
	for name, bad := range map[string]string{
		"an until too":       strings.Replace(one, calls, calls+"      until: \"the tests take the module lock\"\n", 1),
		"no decision":        strings.Replace(one, "      decision: \"tests-lock\"\n", "", 1),
		"a call of no row":   strings.Replace(one, "[\"syscall.Flock\"]", "[\"syscall.Open\"]", 1),
		"a call named twice": strings.Replace(one, "[\"syscall.Flock\"]", "[\"syscall.Flock\", \"syscall.Flock\"]", 1),
	} {
		if bad == one {
			t.Fatalf("%s: the plant changed nothing", name)
		}
		if _, err := layers.ParseShared(asJSON(t, bad), noProblems); err == nil {
			t.Errorf("%s: read with no error", name)
		}
	}
}

// TestARowSparesTestFilesByName: a row that names its test files renders one
// exclusion for each, of that path alone, and none for every test file, and is
// read only with a decision, a why for each file and a path of a test file,
// once. Risk: a list that spares a file it does not name.
func TestARowSparesTestFilesByName(t *testing.T) {
	t.Parallel()
	const files = "      files: [{file: \"internal/a/a_test.go\", why: \"it reads a mode\"}]\n      decision: \"tests-lock\"\n"
	named := strings.Replace(sparing(), "      until: \"the tests take the module lock\"\n", files, 1)
	s := shared(t, named)
	if s.Rows[0].Tests.Spares("syscall.Flock") {
		t.Error("a row that names its test files spares any test file")
	}
	lint := joined(t, s)
	want := "- path: '^internal/a/a_test\\.go$'\n        linters: [forbidigo]\n        text: \"arch\\\\.shared\\\\.8: lock belongs to \"\n"
	if !strings.Contains(lint, want) || strings.Contains(lint, "- path: '"+layers.TestFiles+"'") {
		t.Errorf("the lint file holds no exclusion of the one file %q, or one of every test file:\n%s", want, lint)
	}
	if got := s.HeldBy([]byte(lint)); len(got) != 0 {
		t.Errorf("the rendered lint file does not hold the registry: %q", got)
	}
	for name, bad := range map[string]string{
		"an until too":     strings.Replace(named, files, files+"      until: \"the tests take the module lock\"\n", 1),
		"no decision":      strings.Replace(named, "      decision: \"tests-lock\"\n", "", 1),
		"no why":           strings.Replace(named, "it reads a mode", "", 1),
		"not a test file":  strings.Replace(named, "a_test.go", "a.go", 1),
		"not a clean path": strings.Replace(named, "internal/a/", "./internal/a/", 1),
		"a file twice":     strings.Replace(named, "}]", "}, {file: \"internal/a/a_test.go\", why: \"again\"}]", 1),
	} {
		if bad == named {
			t.Fatalf("%s: the plant changed nothing", name)
		}
		if _, err := layers.ParseShared(asJSON(t, bad), noProblems); err == nil {
			t.Errorf("%s: read with no error", name)
		}
	}
}
