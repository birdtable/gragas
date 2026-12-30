package proof_test

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// typed is one command a record holds: its case, what it printed on its two outputs, and the keys it says other than
// its case does.
type typed struct {
	name, out, err string
	more           map[string]any
}

// with is the command with other keys over its own.
func (c typed) with(more map[string]any) typed {
	keys := maps.Clone(more)
	for k, v := range c.more {
		if _, said := keys[k]; !said {
			keys[k] = v
		}
	}
	c.more = keys
	return c
}

func (c typed) prints(out, err string) typed {
	c.out, c.err = out, err
	return c
}

func args(words ...string) map[string]any {
	return map[string]any{"args": append([]string{}, words...)}
}

func ends(code int) map[string]any { return map[string]any{"exit": code} }

// waiting is what a command says that was still there when the recorder stopped it.
func waiting() map[string]any { return map[string]any{"ended": false, "exit": nil} }

const (
	red      = "\x1b[31m"
	plain    = "\x1b[0m"
	helpPage = "Usage: shelf <command>\n\n  add     add an entry\n  list    list the entries\n"
	banner   = "  _\n | |\n |_| shelf\n"
)

// commandSide is a judge of commands with the good side of its pair.
type commandSide struct {
	judge string
	good  []typed
}

func goodCommands() []commandSide {
	lost := typed{"mistyped-command", "", "unknown command\n\n  shelf list\n", ends(2)}
	flag := typed{"mistyped-flag", "", "unknown flag\n\n  shelf list --all\n", ends(2)}
	help := typed{"help", helpPage, "", nil}
	listed := typed{"terminal", red + "1 rent" + plain + "\n", "", nil}
	synced := typed{"terminal", "|\r/\rsynced 3\r\n", "", nil}
	sized := func(n int) typed { return typed{"sized", helpPage, "", map[string]any{"width": n}} }
	return []commandSide{
		{"mistyped-next", []typed{lost, flag}},
		{"bare-help", []typed{{"bare", helpPage, "", ends(2)}, help}},
		{"banner-once", []typed{{"menu", banner + "\n> add\n", "", waiting()}, listed}},
		{"narrow-lines", []typed{sized(80), sized(60), sized(40)}},
		{"help-pointer", []typed{help.prints("See shelf help dates for more.\n", ""), {"topic", "Dates\n", "", args("help", "dates")}}},
		{"color-switches", []typed{
			{"no-color", "1 rent\n", "", nil}, {"dumb", "1 rent\n", "", nil},
			{"no-color-flag", "1 rent\n", "", nil}, {"forced-piped", "1 rent\n", "", nil},
		}},
		{"pager-fails", []typed{{"piped", "one\ntwo\n", "", nil}, {"paged-failing", "one\r\ntwo\r\n", "", nil}}},
		{"no-color-words", []typed{listed, {"no-color", "1 rent\n", "", nil}}},
		{"color-depth", []typed{listed}},
		{"line-width", []typed{
			{"columns", helpPage, "", map[string]any{"columns": 200}},
			{"sized", helpPage, "", map[string]any{"width": 40, "columns": 120}},
		}},
		{"ci-still", []typed{synced, {"ci", "synced 3\r\n", "", nil}}},
		{"piped-no-question", []typed{
			listed.prints("Remove entry 1? [y/N] ", "").with(waiting()), {"piped", "", "say --yes\n", ends(2)},
		}},
		{"stream-apart", []typed{
			{"stdout-only", red + "synced 3" + plain + "\r\n", "1 skipped\n", nil},
			{"stderr-only", "synced 3\n", red + "1 skipped" + plain + "\r\n", nil},
		}},
		{"accessible-still", []typed{synced.with(args("add")), {"accessible", "Amount?\r\nadded\r\n", "", nil}}},
		{"piped-still", []typed{synced, {"piped", "synced 3\n", "syncing\n", nil}}},
		{"error-streams", []typed{lost, {"json-failure", `{"v":1,"error":"absent"}` + "\n", "", ends(1)}}},
		{"usage-exits", []typed{lost, flag, help}},
		{"version-agrees", []typed{
			{"version", "shelf v1.2.0 (abc1234)\n", "", nil},
			{"version-json", `{"v":1,"version":"v1.2.0","commit":"abc1234def5678"}` + "\n", "", nil},
		}},
		{"drawn-line", []typed{{"piped", "id  what\n1   rent\n", "", nil}}},
		{"json-object", []typed{
			{"json", `{"v":1,"entries":[]}` + "\n", "reading\n", nil},
			{"json", `{"v":1,"version":"v1.2.0"}` + "\n", "", args("version", "--json")},
		}},
	}
}

func goodCommand(t *testing.T, name string) []typed {
	t.Helper()
	all := goodCommands()
	at := slices.IndexFunc(all, func(s commandSide) bool { return s.judge == name })
	if at < 0 {
		t.Fatalf("no good side of %s", name)
	}
	return all[at].good
}

// judgeCommands opens a run whose record holds the commands, and judges it.
func judgeCommands(t *testing.T, name string, commands []typed) proof.RecordVerdict {
	t.Helper()
	outputs, lines := map[string]string{}, []string{}
	for n, c := range commands {
		lines = append(lines, commandLine(t, c.name, n, c.more))
		outputs["c"+strconv.Itoa(n)+".out"], outputs["c"+strconv.Itoa(n)+".err"] = c.out, c.err
	}
	outputs["record.jsonl"] = strings.Replace(recordOf(len(lines), lines...), `"kind":"gate"`, `"kind":"test"`, 1)
	runs, err := opened(t, joined(runFolder(t, "cases", outputs)), nil)
	if err != nil || len(runs) != 1 || runs[0].Err != nil {
		t.Fatalf("%s: %+v and %v, want one run", name, runs, err)
	}
	v, ok := proof.JudgeRecorded(name, runs[0].Record, proof.RecordFacts{})
	if !ok {
		t.Fatalf("no judge %s", name)
	}
	return v
}

// TestARecordedCommandJudgeGoodSides finds nothing in the good side of each judge that reads commands, and names each
// of them.
func TestARecordedCommandJudgeGoodSides(t *testing.T) {
	t.Parallel()
	var tested, listed []string
	for _, s := range goodCommands() {
		tested = append(tested, s.judge)
		if v := judgeCommands(t, s.judge, s.good); v.Answer != proof.RecordNothingFound || len(v.Parts)+len(v.Own) > 0 {
			t.Errorf("%s: %+v", s.judge, v)
		}
	}
	for _, row := range proof.RecordedJudges() {
		if slices.Equal(row.Needs, []string{"command"}) {
			listed = append(listed, row.Name)
		}
	}
	slices.Sort(tested)
	slices.Sort(listed)
	if len(listed) != 20 || !slices.Equal(tested, listed) {
		t.Errorf("judges %v, tested %v", listed, tested)
	}
}

// TestARecordedCommandJudgeNeedsEachCase takes one command at a time out of each good side. Risk: a rule passes on a
// run that never tried it.
func TestARecordedCommandJudgeNeedsEachCase(t *testing.T) {
	t.Parallel()
	for _, s := range goodCommands() {
		for n, c := range s.good {
			left := slices.Delete(slices.Clone(s.good), n, n+1)
			if len(left) == 0 {
				left = []typed{{"dumb", "a\n", "", nil}}
			}
			if v := judgeCommands(t, s.judge, left); v.Answer != open || !said(v, open, "a needed item is missing") {
				t.Errorf("%s without %s: %+v", s.judge, c.name, v)
			}
		}
	}
}
