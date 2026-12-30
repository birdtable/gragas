package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// TestAJudgeOfStepsTurned turns one thing of a good side at a time, and names the answer.
//
// Risk: a fault that a judge reads past, and a run that shows nothing and passes.
func TestAJudgeOfStepsTurned(t *testing.T) {
	t.Parallel()
	was := listing("notes/a.md=1", "notes/b.md=2")
	for name, c := range map[string]struct {
		judge  string
		at     int
		to     stepRan
		answer proof.RecordAnswer
		why    string
	}{
		"a dry run that writes":            {"dry-run", 3, listing("notes/a.md=9", "notes/b.md=2"), finding, "command 2 changed files"},
		"a dry run that adds":              {"dry-run", 3, listing("notes/a.md=1", "notes/b.md=2", "x=1"), finding, "command 2 changed files"},
		"a dry run that fails":             {"dry-run", 2, shelf(1, "write --apply\n", ""), refusal, "command 2 did not exit 0"},
		"a dry run without its footer":     {"dry-run", 2, shelf(0, "2 notes to index\n", ""), finding, "does not name --apply"},
		"a footer too far up":              {"dry-run", 2, shelf(0, "--apply\na\nb\nc\n", ""), finding, "does not name --apply"},
		"a footer of another flag":         {"dry-run", 2, shelf(0, "write --apply-all\n", ""), finding, "does not name --apply"},
		"a footer in color":                {"dry-run", 2, shelf(0, "write \x1b[1m--apply\x1b[0m\n", ""), green, ""},
		"an apply that changes nothing":    {"dry-run", 5, was, refusal, "command 4 changed no file"},
		"an apply that fails":              {"dry-run", 4, shelf(1, "", "", "--apply"), refusal, "command 4 did not exit 0"},
		"a listing that fails":             {"dry-run", 1, stepRan{was.words, 1, was.out, ""}, refusal, "command 1 did not exit 0"},
		"a listing with another line":      {"dry-run", 1, stepRan{was.words, 0, was.out + "a line\n", ""}, refusal, "no digest and path"},
		"a listing with an escaped name":   {"dry-run", 1, stepRan{was.words, 0, `\` + was.out, ""}, refusal, "no digest and path"},
		"a listing that leaves the folder": {"dry-run", 1, listing("../a.md=1"), refusal, "no digest and path"},
		"a listing from the disk's root":   {"names-changes", 5, listing("/notes/a.md=1"), refusal, "no digest and path"},
		"a listing of no clean path":       {"dry-run", 1, listing("notes//a.md=1"), refusal, "no digest and path"},
		"a listing with one file twice":    {"dry-run", 1, stepRan{was.words, 0, was.out + was.out, ""}, refusal, "lists one file twice"},
		"a second apply that writes":       {"apply-twice", 7, listing("notes/a.md=1", "notes/b.md=5", "notes/c.md=4"), finding, "command 6 changed files again"},
		"a second apply that deletes":      {"apply-twice", 7, listing("notes/a.md=1", "notes/b.md=3"), finding, "command 6 changed files again"},
		"a second apply that fails":        {"apply-twice", 6, shelf(1, "", "", "--apply"), refusal, "command 6 did not exit 0"},
		"a first apply that does nothing":  {"apply-twice", 5, was, refusal, "command 4 changed no file"},
		"a file outside the folder":        {"one-folder", 5, listing("notes/a.md=1", "notes/b.md=3", "notesx/c.md=1"), finding, "outside the folder"},
		"a file taken outside the folder":  {"one-folder", 3, listing("notes/a.md=1", "notes/b.md=2", "x=1"), finding, "outside the folder"},
		"a second apply out of the folder": {"one-folder", 7, listing("notes/a.md=1", "notes/b.md=3", "notes/c.md=4", "x=1"), finding, "command 6 changed files outside the folder"},
		"a second apply in the folder":     {"one-folder", 7, listing("notes/a.md=1", "notes/b.md=5", "notes/c.md=4"), green, ""},
		"a last listing that fails":        {"one-folder", 7, stepRan{was.words, 1, was.out, ""}, refusal, "command 7 did not exit 0"},
		"a second change not named":        {"names-changes", 7, listing("notes/a.md=1", "notes/b.md=5", "notes/c.md=4"), finding, "command 6 changed files that it does not name"},
		"too long a second text":           {"names-changes", 6, shelf(0, strings.Repeat("a\n", 1<<15+1), "", "--apply"), refusal, "command 6 printed more than 64 KiB"},
		"no footer":                        {"one-footer", 2, shelf(0, "2 notes\n", ""), finding, "on one line and no more"},
		"two footers":                      {"one-footer", 2, shelf(0, "--apply\n--apply\n", ""), finding, "on one line and no more"},
		"a footer of a failed run":         {"one-footer", 2, shelf(1, "--apply\n", ""), refusal, "command 2 did not exit 0"},
		"a footer of nothing to do":        {"one-footer", 5, was, refusal, "command 4 changed no file"},
		"a change by its folder":           {"names-changes", 4, shelf(0, "changed notes/\n", "", "--apply"), green, ""},
		"a change at a line's end":         {"names-changes", 4, shelf(0, "changed notes/b.md.\n", "", "--apply"), green, ""},
		"a change not named":               {"names-changes", 4, shelf(0, "changed 1 file\n", "", "--apply"), finding, "that it does not name"},
		"a change in another name":         {"names-changes", 4, shelf(0, "changed notes/b.mdx, xnotes/b.md and x/notes/b.md\n", "", "--apply"), finding, "that it does not name"},
		"a folder by a file of it":         {"names-changes", 4, shelf(0, "changed notes/c.md\n", "", "--apply"), finding, "that it does not name"},
		"a change from the disk's root":    {"names-changes", 4, shelf(0, "wrote /work/try/notes/b.md\n", "", "--apply"), refusal, "paths from the disk's root"},
		"a file further from the root":     {"names-changes", 4, shelf(0, "wrote /work/try/b/notes/b.md\n", "", "--apply"), refusal, "paths from the disk's root"},
		"a quoted path from the root":      {"names-changes", 4, shelf(0, "wrote \"/work/try/notes/b.md\".\n", "", "--apply"), refusal, "paths from the disk's root"},
		"a folder from the disk's root":    {"names-changes", 4, shelf(0, "wrote /work/try/notes/\n", "", "--apply"), refusal, "paths from the disk's root"},
		"another file from the root":       {"names-changes", 4, shelf(0, "wrote /work/try/notes/c.md\n", "", "--apply"), finding, "that it does not name"},
		"another name from the root":       {"names-changes", 4, shelf(0, "wrote /work/try/xnotes/b.md\n", "", "--apply"), finding, "that it does not name"},
		"a page on the web":                {"names-changes", 4, shelf(0, "see https://example.com/notes/b.md\n", "", "--apply"), finding, "that it does not name"},
		"a change named beside its root":   {"names-changes", 4, shelf(0, "wrote /work/try/notes/b.md (notes/b.md)\n", "", "--apply"), green, ""},
		"too long a text to look through":  {"names-changes", 4, shelf(0, strings.Repeat("a\n", 1<<15+1), "", "--apply"), refusal, "more than 64 KiB"},
		"--yes alone that removes":         {"confirm-by-name", 3, listing(), finding, "changed files with --yes alone"},
		"--yes alone that passes":          {"confirm-by-name", 2, shelf(0, "", "--confirm\n", "--apply", "--yes"), finding, "exited 0 with --yes alone"},
		"--yes alone with no name asked":   {"confirm-by-name", 2, shelf(2, "", "no\n", "--apply", "--yes"), finding, "does not name --confirm"},
		"a name that removes nothing":      {"confirm-by-name", 5, listing("notes/a.md=1"), refusal, "command 4 changed no file"},
		"a second removal that fails":      {"done-twice", 2, shelf(1, "", "", "--apply"), finding, "nothing left to do"},
		"a first removal that fails":       {"done-twice", 1, shelf(1, "", "", "--apply"), refusal, "command 1 did not exit 0"},
		"an explanation that writes":       {"explain-only", 3, listing("notes/a.md=2"), finding, "changed files under --explain"},
		"an explanation with no source":    {"explain-only", 2, shelf(0, "https://\n", "", "--explain", "--apply"), finding, "names no https source"},
		"an explanation that fails":        {"explain-only", 2, shelf(1, "", "", "--explain", "--apply"), refusal, "command 2 did not exit 0"},
		"a key taken":                      {"unknown-key", 2, shelf(0, "", "planted_unknown\n"), finding, "a key it does not know"},
		"a key not named":                  {"unknown-key", 2, shelf(2, "", "a key is wrong\n"), finding, "does not name the key"},
		"a key in a comment":               {"unknown-key", 1, stepRan{[]string{"cat", "conf/shelf.toml"}, 0, "# planted_unknown = 1\n", ""}, refusal, "no config file with the key"},
		"a key in a value":                 {"unknown-key", 1, stepRan{[]string{"cat", "conf/shelf.toml"}, 0, "a = \"planted_unknown = 1\"\n", ""}, refusal, "no config file with the key"},
		"a key in a long text":             {"unknown-key", 1, stepRan{[]string{"cat", "conf/shelf.toml"}, 0, "a = \"\"\"\nplanted_unknown = 1\n\"\"\"\n", ""}, refusal, "no config file with the key"},
		"a key of an object":               {"unknown-key", 1, stepRan{[]string{"cat", "conf/shelf.toml"}, 0, `{"planted_unknown": 1}`, ""}, green, ""},
		"no config needed":                 {"unread-config", 2, shelf(2, "", ""), finding, "with no config file there"},
		"a folder read as a config":        {"unread-config", 4, shelf(0, "", "shelf.toml\n"), finding, "it could not read"},
		"a folder not named":               {"unread-config", 4, shelf(2, "", "cannot read it\n"), finding, "does not name the config file"},
		"a config there from the start":    {"unread-config", 1, stat("%F", 0, "regular file conf/shelf.toml\n"), refusal, "that there is no file"},
		"a file and no folder":             {"unread-config", 3, stat("%F", 0, "regular file conf/shelf.toml\n"), refusal, "a folder of that name"},
		"a mode with one bit more":         {"writable-config", 1, stat("%a", 0, "2755 conf/shelf.toml\n"), green, ""},
		"a mode others write by":           {"writable-config", 3, stat("%a", 0, "646 conf/shelf.toml\n"), green, ""},
		"a mode of four digits":            {"writable-config", 3, stat("%a", 0, "4775 conf/shelf.toml\n"), green, ""},
		"a writable config taken":          {"writable-config", 4, shelf(0, "", ""), finding, "exited 0 with a config file that others may write"},
		"a mode in letters":                {"writable-config", 1, stat("%a", 0, "-rw-r--r-- conf/shelf.toml\n"), refusal, "no octal number"},
		"a mode of a digit too high":       {"writable-config", 3, stat("%a", 0, "668 conf/shelf.toml\n"), refusal, "no octal number"},
		"a mode past four digits":          {"writable-config", 3, stat("%a", 0, "10664 conf/shelf.toml\n"), refusal, "no octal number"},
		"a mode and no name":               {"writable-config", 3, stat("%a", 0, "664\n"), refusal, "the file's mode and its name"},
		"a mode that was not printed":      {"writable-config", 1, stat("%a", 1, "644 conf/shelf.toml\n"), refusal, "the file's mode and its name"},
		"a config writable from the start": {"writable-config", 1, stat("%a", 0, "646 conf/shelf.toml\n"), refusal, "shows a file that others may write"},
		"a config nobody else may write":   {"writable-config", 3, stat("%a", 0, "600 conf/shelf.toml\n"), refusal, "shows a file that others may not write"},
		"a config that was no good before": {"writable-config", 2, shelf(2, "", ""), refusal, "command 2 did not exit 0"},
		"no question asked":                {"asks-for-yes", 1, shelf(0, "", "--yes\n", "--apply"), finding, "exited 0 without --yes"},
		"a question with no flag":          {"asks-for-yes", 1, shelf(2, "", "answer it\n", "--apply"), finding, "does not name --yes"},
		"an answer asked again":            {"asks-for-yes", 2, shelf(2, "", "--yes\n", "--apply", "--yes"), finding, "asks for --yes again"},
		"an answer and another fault":      {"asks-for-yes", 2, shelf(2, "", "no disk\n", "--apply", "--yes"), refusal, "command 2 did not exit 0"},
		"a program that printed too much":  {"done-twice", 2, shelf(0, strings.Repeat("a", 1<<20+1), "", "--apply"), refusal, "more than 1 MiB"},
	} {
		s := goodStepsOf(t, c.judge)
		s.good[c.at-1] = c.to
		if v := judgeSteps(t, s); v.Answer != c.answer || c.answer != green && !said(v, c.answer, c.why) {
			t.Errorf("%s: %+v, want %v %q", name, v, c.answer, c.why)
		}
	}
}

// TestAJudgeOfStepsCountsNoFaultByABrokenListing: a side whose program took a config that others may write is no fault
// where the listing does not print the mode, so a pair does not count it as its bad side.
func TestAJudgeOfStepsCountsNoFaultByABrokenListing(t *testing.T) {
	t.Parallel()
	s := goodStepsOf(t, "writable-config")
	s.good[3] = shelf(0, "", "")
	if v := judgeSteps(t, s); v.Answer != finding {
		t.Errorf("the fault alone: %+v", v)
	}
	s.good[2] = stat("%a", 0, "-rw-rw-r-- conf/shelf.toml\n")
	if v := judgeSteps(t, s); v.Answer != refusal || !said(v, refusal, "no octal number") {
		t.Errorf("beside a mode in letters: %+v", v)
	}
}

// TestAJudgeOfSevenStepsWantsEachToPass fails each command of the project's in the run that five judges share, and then
// one, or the last listing, beside a fault: the fault stays the answer.
//
// Risk: a run whose program failed passes, or its failing hides what it did.
func TestAJudgeOfSevenStepsWantsEachToPass(t *testing.T) {
	t.Parallel()
	for _, judge := range []string{"dry-run", "apply-twice", "one-folder", "one-footer", "names-changes"} {
		for _, n := range []int{2, 4, 6} {
			s := goodStepsOf(t, judge)
			s.good[n-1].exit = 1
			if v := judgeSteps(t, s); v.Answer != refusal || !said(v, refusal, fmt.Sprintf("command %d did not exit 0", n)) {
				t.Errorf("%s, command %d fails: %+v", judge, n, v)
			}
		}
	}
	now := []string{"notes/a.md=1", "notes/b.md=3", "notes/c.md=4"}
	for name, c := range map[string]struct {
		judge     string
		fails, at int
		files     []string
		why       string
	}{
		"a dry run that writes":            {"dry-run", 2, 3, []string{"notes/a.md=9", "notes/b.md=2"}, "command 2 changed files"},
		"a second apply that writes":       {"apply-twice", 6, 7, []string{"notes/a.md=1"}, "command 6 changed files again"},
		"a second apply outside":           {"one-folder", 6, 7, append(slices.Clone(now), "x=1"), "command 6 changed files outside"},
		"a second change not named":        {"names-changes", 6, 7, []string{"notes/a.md=1", "notes/b.md=5"}, "command 6 changed files that it does not name"},
		"a first apply outside, then none": {"one-folder", 6, 5, append(slices.Clone(now), "x=1"), "command 4 changed files outside"},
		"a first apply outside, unlisted":  {"one-folder", 7, 5, append(slices.Clone(now), "x=1"), "command 4 changed files outside"},
	} {
		s := goodStepsOf(t, c.judge)
		s.good[c.fails-1].exit, s.good[c.at-1] = 1, listing(c.files...)
		if v := judgeSteps(t, s); v.Answer != finding || !said(v, finding, c.why) {
			t.Errorf("%s: %+v, want a finding %q", name, v, c.why)
		}
	}
	s := goodStepsOf(t, "names-changes")
	s.good[5].out, s.good[6] = "changed notes/b.md\n", listing("notes/a.md=1", "notes/b.md=5", "notes/c.md=4")
	if v := judgeSteps(t, s); v.Answer != green {
		t.Errorf("a second change that is named: %+v", v)
	}
}

// TestAJudgeOfStepsChosenName: the name a run chooses is one name through the whole run, and no flag.
func TestAJudgeOfStepsChosenName(t *testing.T) {
	t.Parallel()
	for name, turn := range map[string]func(s *stepsSide){
		"another file later": func(s *stepsSide) { s.good[2].words = []string{"stat", "-c", "%F %n", "other.toml"} },
		"a flag": func(s *stepsSide) {
			s.good[0].words = []string{"stat", "-c", "%F %n", "--help"}
			s.good[2].words = s.good[0].words
		},
	} {
		s := goodStepsOf(t, "unread-config")
		turn(&s)
		if v := judgeSteps(t, s); !said(v, refusal, "not the ones this rule is shown by") {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestAJudgeOfOneFolderWithNoFolder is not checked.
func TestAJudgeOfOneFolderWithNoFolder(t *testing.T) {
	t.Parallel()
	s := goodStepsOf(t, "one-folder")
	s.folder = ""
	if v := judgeSteps(t, s); v.Answer != open || !said(v, open, "names no folder") {
		t.Errorf("got %+v", v)
	}
}

// TestAJudgeOfNamedChangesLooksForSoMany: past its bounds a run is refused and never read as clean.
// A changed file is looked for by its path and by each folder above it.
//
// boundary: maxChanged
// boundary: maxSought
func TestAJudgeOfNamedChangesLooksForSoMany(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files, deep, last int // last is how much deeper the last file lies
		why               string
	}{
		"1001 files":             {1001, 0, 0, "more than 1000 files"},
		"1000 files, no more":    {1000, 0, 0, ""},
		"4001 paths to look for": {1000, 2, 1, "more folders than are looked for"},
		"4000 paths, no more":    {1000, 2, 0, ""},
	} {
		var was, now []string
		for i := range c.files {
			deep := c.deep
			if i+1 == c.files {
				deep += c.last
			}
			p := fmt.Sprintf("%04d/%s", i, strings.Repeat(fmt.Sprintf("d%04d/", i), deep))
			was, now = append(was, p+"a=1"), append(now, p+"a=2")
		}
		s := goodStepsOf(t, "names-changes")
		s.good[0], s.good[2], s.good[4], s.good[6] = listing(was...), listing(was...), listing(now...), listing(now...)
		v := judgeSteps(t, s)
		if want := refusal; c.why != "" && (v.Answer != want || !said(v, want, c.why)) || c.why == "" && v.Answer != finding {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestAJudgeOfNamedChangesTellsAPathFromAWord: a word that may be no path, and a path from outside the folder, name no
// file and are no fault; a changed file that nothing names is said first.
func TestAJudgeOfNamedChangesTellsAPathFromAWord(t *testing.T) {
	t.Parallel()
	const bare, root = "only by a word that may be no path", "paths from the disk's root or the home folder"
	for name, c := range map[string]struct {
		files, out string
		answer     proof.RecordAnswer
		why        string
	}{
		"a folder's word":                 {"notes/b.md", "2 notes indexed", refusal, bare},
		"a folder's word at the end":      {"data/b.md", "wrote data", refusal, bare},
		"a folder with a dot":             {".notes/b.md", "wrote .notes", refusal, bare},
		"a folder with a slash":           {"notes/b.md", "changed notes/", green, ""},
		"a folder from here":              {"notes/b.md", "changed ./notes", green, ""},
		"a folder in a folder":            {"a/b/c.md", "changed a/b", green, ""},
		"a file of one word":              {"index", "wrote the index", refusal, bare},
		"a file of one word from here":    {"index", "wrote ./index", green, ""},
		"a file with a dot":               {"a.md", "wrote a.md", green, ""},
		"no word of it":                   {"notes/b.md", "changed 1 file", finding, "that it does not name"},
		"a word beside the file":          {"notes/b.md", "2 notes indexed\nwrote notes/b.md", green, ""},
		"a word and a file not named":     {"docs/a.md notes/b.md", "2 notes indexed", finding, "that it does not name"},
		"a word beside its root":          {"notes/b.md", "2 notes indexed\nwrote /work/try/notes/b.md", refusal, root},
		"a word, and another from root":   {"a.md notes/b.md", "2 notes indexed\nwrote /work/try/a.md", refusal, root + "; run it so that it prints them from the folder; and"},
		"from the root, then not named":   {"a.md b.md", "wrote /work/try/a.md", finding, "that it does not name"},
		"not named, then from the root":   {"a.md b.md", "wrote /work/try/b.md", finding, "that it does not name"},
		"from the home folder":            {"notes/b.md", "wrote ~/try/notes/b.md", refusal, root},
		"another file by its first dot":   {"a.md", "wrote .a.md", finding, "that it does not name"},
		"a folder above, from the root":   {"a.md", "wrote /work/try/../a.md", refusal, root},
		"a folder whose name ends with ~": {"notes/b.md", "wrote x~/notes/b.md", finding, "that it does not name"},
	} {
		var was, now []string
		for f := range strings.FieldsSeq(c.files) {
			was, now = append(was, f+"=1"), append(now, f+"=2")
		}
		s := goodStepsOf(t, "names-changes")
		s.good[0], s.good[2], s.good[4], s.good[6] = listing(was...), listing(was...), listing(now...), listing(now...)
		s.good[3] = shelf(0, c.out+"\n", "", "--apply")
		if v := judgeSteps(t, s); v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestHowARunFitsARow: a judge of steps takes its whole sequence, a part of it, or nothing of a run, and any other
// judge takes the project's command.
func TestHowARunFitsARow(t *testing.T) {
	t.Parallel()
	yes, twice := goodStepsOf(t, "asks-for-yes"), goodStepsOf(t, "done-twice")
	for name, c := range map[string]struct {
		judge string
		steps []stepRan
		words []string
		want  proof.RunFit
	}{
		"whole":                    {"asks-for-yes", yes.good, indexes(), proof.RunFitsWhole},
		"a part":                   {"done-twice", yes.good, indexes(), proof.RunFitsPart},
		"none":                     {"explain-only", yes.good, indexes(), proof.RunFitsNot},
		"another command":          {"asks-for-yes", yes.good, []string{"shelf"}, proof.RunFitsNot},
		"a shut word":              {"done-twice", twice.good, append(indexes(), "--apply"), proof.RunFitsPart},
		"a judge of records":       {"schema", twice.good, append(indexes(), "--apply"), proof.RunFitsPart},
		"a judge of records, none": {"schema", twice.good, indexes(), proof.RunFitsNot},
		"an unknown judge":         {"later", twice.good, append(indexes(), "--apply"), proof.RunFitsPart},
	} {
		if got := proof.FitOf(c.judge, openedSteps(t, stepsFolder(t, c.steps, nil)).Run, c.words, runSystems(t)); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
