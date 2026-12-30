package ordered_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestATaskfileIsMergedAsGoTaskMergesIt: a merge key brings a member in, a key
// written in the mapping wins wherever it stands, and of a list the first
// wins. What each row wants is what go-task 3.54.0 runs.
func TestATaskfileIsMergedAsGoTaskMergesIt(t *testing.T) {
	t.Parallel()
	const head = "x-a: &a\n  desc: from-a\nx-b: &b\n  desc: from-b\n  dir: from-b\ntasks:\n  t:\n"
	for _, c := range []struct{ name, task, desc, dir string }{
		{"a member brought in", "    <<: *a\n", "from-a", ""},
		{"a key of its own after the merge", "    <<: *a\n    desc: own\n", "own", ""},
		{"a key of its own before the merge", "    desc: own\n    <<: *a\n", "own", ""},
		{"two merges in a list", "    <<: [*a, *b]\n", "from-a", "from-b"},
		{"a merge of a merge", "    <<: {<<: *b, desc: mid}\n", "mid", "from-b"},
		{"a key of its own with no value", "    <<: *a\n    desc:\n", "", ""},
		{"a name in quotes that reads <<", "    \"<<\": *a\n    desc: own\n", "own", ""},
	} {
		v, err := ordered.ParseTaskfile([]byte(head + c.task))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		got := v.(*ordered.Map).Sub("tasks").Sub("t")
		if got.Str("desc") != c.desc || got.Str("dir") != c.dir {
			t.Errorf("%s: desc %q dir %q, want %q and %q", c.name, got.Str("desc"), got.Str("dir"), c.desc, c.dir)
		}
	}
}

// TestAMergeGoTaskDoesNotTakeNamesItsLine: under tasks, includes, vars and env
// go-task reads << as a name, so the file is refused with the line and what to
// write. A task or an include may itself be named vars, and a map below a value
// of vars may merge. What each row wants is what go-task 3.54.0 does.
func TestAMergeGoTaskDoesNotTakeNamesItsLine(t *testing.T) {
	t.Parallel()
	const head = "x: &x\n  k: v\n"
	for name, c := range map[string]struct{ text, says string }{
		"tasks":              {"tasks:\n  <<: *x\n", "line 4: go-task does not merge << under tasks"},
		"includes":           {"includes:\n  <<: *x\n", "line 4: go-task does not merge << under includes"},
		"the file's vars":    {"vars:\n  <<: *x\n", "line 4: go-task does not merge << under vars"},
		"a task's env":       {"tasks:\n  t:\n    env:\n      <<: *x\n", "line 6: go-task does not merge << under env"},
		"vars by an alias":   {"y: &y\n  <<: *x\nvars: *y\n", "line 4: go-task does not merge << under vars"},
		"a matrix":           {"tasks:\n  t:\n    cmds:\n      - for: {matrix: {<<: *x}}\n", "line 6: go-task does not merge << under matrix"},
		"a call's vars":      {"tasks:\n  t:\n    cmds: [{task: u, vars: {<<: *x}}]\n", "line 5: go-task does not merge << under vars"},
		"a value of vars":    {"vars:\n  V:\n    <<: *x\n", "line 4: go-task does not take << in a value of vars"},
		"a value's last key": {"env:\n  V:\n    sh: echo v\n    <<: *x\n", "line 4: go-task does not take << in a value of env"},
		"a value in quotes":  {"vars:\n  V:\n    \"<<\": *x\n", "line 4: go-task does not take << in a value of vars"},
		"an aliased value":   {"y: &y {<<: *x}\nvars:\n  V: *y\n", "line 5: go-task does not take << in a value of vars"},
		"a list by an alias": {"l: &l [*x]\ntasks:\n  t:\n    <<: *l\n", "line 6: go-task does not merge an alias of a list"},
		"written twice":      {"tasks:\n  t:\n    <<: *x\n    <<: *x\n", "line 6: the key << is written again"},
		"a merge of itself":  {"tasks:\n  t: &t\n    <<: *t\n", "line "},
		"no mapping":         {"tasks:\n  t:\n    <<: 3\n", "line 5: << takes a mapping or a list of mappings"},
	} {
		if _, err := ordered.ParseTaskfile([]byte(head + c.text)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	for name, text := range map[string]string{
		"a list of aliases":     "tasks:\n  t:\n    <<: [*x]\n",
		"a task named vars":     "tasks:\n  vars:\n    <<: *x\n",
		"an include named vars": "includes:\n  vars:\n    <<: *x\n",
		"a map that is a value": "vars:\n  V:\n    map:\n      <<: *x\n",
	} {
		if _, err := ordered.ParseTaskfile([]byte(head + text)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAMergeIsJudgedByTheKeyItIsUsedUnder: a mapping written below a name and
// brought by an alias to a place go-task gives a meaning is judged there. Risk:
// gragas merges what go-task reads as a name, and judges a pre-push no run
// starts. Planted: the alias looked at for its own keys alone.
func TestAMergeIsJudgedByTheKeyItIsUsedUnder(t *testing.T) {
	t.Parallel()
	const head = "x: &x\n  k: v\n"
	below := func(key string) string {
		return "y:\n  " + key + ": &m\n    tasks:\n      <<: *x\n<<: *m\n"
	}
	const vars = "includes:\n  i: &i\n    vars:\n      <<: *x\n"
	const inc = "includes: &i\n  vars:\n    <<: *x\ntasks:\n"
	for name, c := range map[string]struct{ text, says string }{
		"tasks below matrix":           {below("matrix"), "line 6: go-task does not merge << under tasks"},
		"tasks below tasks":            {below("tasks"), "line 6: go-task does not merge << under tasks"},
		"tasks below includes":         {below("includes"), "line 6: go-task does not merge << under tasks"},
		"an include named tasks":       {"includes: &i\n  tasks:\n    <<: *x\n<<: *i\n", "line 5: go-task does not merge << under tasks"},
		"an include's own vars":        {vars, "line 6: go-task does not merge << under vars"},
		"a task that is the alias":     {inc + "  t: *i\n", "line 5: go-task does not merge << under vars"},
		"a task that merges it":        {inc + "  t: {<<: *i}\n", "line 5: go-task does not merge << under vars"},
		"a task that merges a list":    {inc + "  t: {<<: [*x, *i]}\n", "line 5: go-task does not merge << under vars"},
		"an alias in an aliased node":  {inc + "  t: &t {<<: *i}\n  u: *t\n", "line 5: go-task does not merge << under vars"},
		"walked first where it merges": {"y:\n  tasks: &m {vars: {<<: *x}}\n  z: *m\n", "line 4: go-task does not merge << under vars"},
		"an anchor inside itself":      {"tasks: &t\n  t: *t\n", "line "},
	} {
		if _, err := ordered.ParseTaskfile([]byte(head + c.text)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}

// TestAliasesOfAliasesAreWalkedOnceForEachKey (boundary: nine levels of ten
// aliases): the walk ends at once, and the parser refuses the file by its
// budget. Planted: no pair is held as seen, and the test does not end.
func TestAliasesOfAliasesAreWalkedOnceForEachKey(t *testing.T) {
	t.Parallel()
	text, last := "l0: &l0 {k: v}\n", "l0"
	for _, n := range []string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9"} {
		text += n + ": &" + n + " [" + strings.Repeat("*"+last+",", 9) + "*" + last + "]\n"
		last = n
	}
	if _, err := ordered.ParseTaskfile([]byte(text)); err == nil {
		t.Error("the file is read, want it refused by the budget of aliases")
	}
}
