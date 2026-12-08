package ordered_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestParseAliasedReadsAnAnchorAndItsAliasWhereTheyStand: a project's
// Taskfile shares a vars block between tasks with an anchor, and the reader
// gives each task the block's value. Risk: a project that go-task runs ends
// "not ready" for a form go-task reads.
func TestParseAliasedReadsAnAnchorAndItsAliasWhereTheyStand(t *testing.T) {
	t.Parallel()
	src := "x-tools: &tools\n  GO: go\ntasks:\n  a:\n    vars: *tools\n  b:\n    vars: *tools\n"
	v, err := ordered.ParseAliased([]byte(src))
	if err != nil {
		t.Fatalf("ParseAliased: %v", err)
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		t.Fatalf("got %T, want a mapping", v)
	}
	for _, task := range []string{"a", "b"} {
		vars := doc.Sub("tasks").Sub(task).Sub("vars")
		if vars == nil || vars.Str("GO") != "go" {
			t.Errorf("task %s: vars = %v, want GO: go", task, vars)
		}
	}
	if _, err := ordered.ParseStrict([]byte(src)); !errors.Is(err, ordered.ErrSyntax) {
		t.Errorf("ParseStrict kept its refusal of the anchor: err = %v", err)
	}
}

// TestParseAliasedStillRefusesWhatParseStrictRefusesBesidesTheAlias: a merge
// key, a tag and a key written twice stay refused, each with its line.
// Risk: the allowance for anchors lets a second reading of one key through.
func TestParseAliasedStillRefusesWhatParseStrictRefusesBesidesTheAlias(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ src, want string }{
		"merge key":                       {"a: &a {k: v}\nb:\n  <<: *a\n", "merge keys"},
		"tag":                             {"a: !custom v\n", "the tag"},
		"key twice":                       {"a: 1\na: 2\n", "the key a is written again, first at line 1"},
		"key twice, in an anchored block": {"a: &a\n  k: 1\n  k: 2\nb: *a\n", "the key k is written again, first at line 2"},
	} {
		_, err := ordered.ParseAliased([]byte(c.src))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, c.want)
		}
	}
}

// TestParseAliasedBoundsWhatAnAliasExpandsTo: a document of aliases of
// aliases ends in an error that names the alias's line, as ParseYAML's does,
// and not in a parse that grows with each level. Risk: the strict reader's
// guard against an alias bomb is dropped with its refusal of the alias.
func TestParseAliasedBoundsWhatAnAliasExpandsTo(t *testing.T) {
	t.Parallel()
	_, err := ordered.ParseAliased([]byte(laughs(12)))
	if !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), "aliases expand to more than") {
		t.Fatalf("err = %v, want a refusal that the aliases expand past the budget", err)
	}
}
