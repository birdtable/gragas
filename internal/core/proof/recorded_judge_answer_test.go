package proof_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// judgeBeside opens a run whose record holds the commands and the lines of other items, and judges it.
func judgeBeside(t *testing.T, name string, commands []typed, lines ...string) proof.RecordVerdict {
	t.Helper()
	outputs, items := map[string]string{}, slices.Clone(lines)
	for n, c := range commands {
		items = append(items, commandLine(t, c.name, n, c.more))
		outputs["c"+strconv.Itoa(n)+".out"], outputs["c"+strconv.Itoa(n)+".err"] = c.out, c.err
	}
	outputs["record.jsonl"] = strings.Replace(recordOf(len(items), items...), `"kind":"gate"`, `"kind":"test"`, 1)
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

const resultKeys = `{"item":"result-keys","word":"word","changes":"changes","next":"next","error":"error"}`

func goodResults() []typed {
	return []typed{
		{"json", `{"word":"done","changes":[{"path":"a"}],"next":"shelf list"}` + "\n", "", args("add", "--json")},
		{"json", `{"word":"done","changes":[],"next":"shelf status"}` + "\n", "", args("remove", "--json")},
		{"json-failure", `{"word":"failed","changes":[],"next":"shelf status","error":{"kind":"disk"}}` + "\n", "",
			map[string]any{"args": []string{"add", "--json"}, "exit": 1}},
	}
}

// goodAnswers is the judges that hold what a program answers, which read commands beside other items.
func goodAnswers() []string { return []string{"one-result", "unknown-not-zero"} }

// TestAJudgeOfOneResult holds two commands and a failed one to the project's four keys.
//
// Risk: a command with no document of its own answers in a shape of its own, and a script reads nothing from it.
func TestAJudgeOfOneResult(t *testing.T) {
	t.Parallel()
	if v := judgeBeside(t, "one-result", goodResults(), resultKeys); v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
		t.Errorf("the good side: %+v", v)
	}
	with := func(at int, out string) []typed {
		all := goodResults()
		all[at].out = out + "\n"
		return all
	}
	exits := func(at, code int) []typed {
		all := goodResults()
		all[at].more = map[string]any{"args": all[at].more["args"], "exit": code}
		return all
	}
	for name, c := range map[string]struct {
		commands []typed
		keys     string
		answer   proof.RecordAnswer
		why      string
	}{
		"no ending word":    {with(0, `{"changes":[],"next":"x"}`), resultKeys, proof.RecordFinding, "lacks the ending word"},
		"an empty word":     {with(1, `{"word":"","changes":[],"next":"x"}`), resultKeys, proof.RecordFinding, "lacks the ending word"},
		"changes no list":   {with(0, `{"word":"done","changes":2,"next":"x"}`), resultKeys, proof.RecordFinding, "lacks the changes"},
		"no next line":      {with(1, `{"word":"done","changes":[]}`), resultKeys, proof.RecordFinding, "lacks the next line"},
		"a failed one bare": {with(2, `{"word":"failed","changes":[],"next":"x"}`), resultKeys, proof.RecordFinding, "lacks an error with its kind"},
		"an error no kind": {with(2, `{"word":"failed","changes":[],"next":"x","error":"disk"}`), resultKeys,
			proof.RecordFinding, "lacks an error with its kind"},
		"a failed one no word": {with(2, `{"changes":[],"next":"x","error":{"kind":"disk"}}`), resultKeys,
			proof.RecordFinding, "lacks the ending word"},
		"no object":           {with(0, `[1]`), resultKeys, proof.RecordFinding, "not one JSON object"},
		"one command alone":   {slices.Delete(goodResults(), 1, 2), resultKeys, proof.RecordNotChecked, "a needed item is missing"},
		"none that failed":    {goodResults()[:2], resultKeys, proof.RecordNotChecked, "a needed item is missing"},
		"no keys":             {goodResults(), "", proof.RecordNotChecked, "a needed item is missing"},
		"a command failed":    {exits(0, 1), resultKeys, proof.RecordRefused, "the command failed"},
		"the failure exits 0": {exits(2, 0), resultKeys, proof.RecordRefused, "did not fail"},
		"one key for two": {goodResults(), strings.Replace(resultKeys, `"next":"next"`, `"next":"word"`, 1),
			proof.RecordRefused, "one key for two"},
	} {
		lines := []string{c.keys}
		if c.keys == "" {
			lines = nil
		}
		v := judgeBeside(t, "one-result", c.commands, lines...)
		if v.Answer != c.answer || !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
			return p.Answer == c.answer && strings.Contains(p.Why, c.why)
		}) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}

func unreadLine(source, values, reason string) string {
	return fmt.Sprintf(`{"item":"source-answer","source":%q,"values":[%s],"reason":%q,"readable":"%s.read",`+
		`"unreadable":"%s.gone"}`, source, values, reason, source, source)
}

// judgeSource opens a run that holds the answer with the source read and not, and judges it.
func judgeSource(t *testing.T, line, read, gone string) proof.RecordVerdict {
	t.Helper()
	outputs := map[string]string{"disk.read": read, "disk.gone": gone}
	outputs["record.jsonl"] = strings.Replace(recordOf(1, line), `"kind":"gate"`, `"kind":"test"`, 1)
	runs, err := opened(t, joined(runFolder(t, "cases", outputs)), nil)
	if err != nil || len(runs) != 1 || runs[0].Err != nil {
		t.Fatalf("%+v and %v, want one run", runs, err)
	}
	v, _ := proof.JudgeRecorded("unknown-not-zero", runs[0].Record, proof.RecordFacts{})
	return v
}

// TestAJudgeOfAnUnreadSource holds an answer with a source it cannot read to say so, and not to make a value up.
//
// Risk: a value nobody read is answered as 0, false or a default, and reads as good news.
func TestAJudgeOfAnUnreadSource(t *testing.T) {
	t.Parallel()
	line := unreadLine("disk", `"disk.free","disk.healthy"`, "disk.why")
	read := `{"disk":{"free":12,"healthy":true}}`
	gone := `{"disk":{"free":null,"healthy":"unknown","why":"permission denied"}}`
	if v := judgeSource(t, line, read, gone); v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
		t.Errorf("the good side: %+v", v)
	}
	with := func(free string) string { return strings.Replace(gone, "null", free, 1) }
	for name, c := range map[string]struct {
		read, gone string
		answer     proof.RecordAnswer
		why        string
	}{
		"a nought":           {read, with("0"), proof.RecordFinding, "answers a value of it"},
		"a false":            {read, with("false"), proof.RecordFinding, "answers a value of it"},
		"the old value":      {read, with("12"), proof.RecordFinding, "answers a value of it"},
		"gone":               {read, `{"disk":{"healthy":null,"why":"x"}}`, proof.RecordFinding, "leaves a value of it out"},
		"no reason":          {read, `{"disk":{"free":null,"healthy":null}}`, proof.RecordFinding, "gives no reason"},
		"an empty reason":    {read, `{"disk":{"free":null,"healthy":null,"why":""}}`, proof.RecordFinding, "gives no reason"},
		"not an object":      {read, `no disk`, proof.RecordFinding, "not one JSON object"},
		"not known readable": {gone, gone, proof.RecordRefused, "is not known with the source readable"},
		"no object readable": {"x", gone, proof.RecordRefused, "is no JSON object"},
		"too much printed":   {read, strings.Repeat(" ", 1<<20+1), proof.RecordRefused, "more than 1 MiB"},
	} {
		v := judgeSource(t, line, c.read, c.gone)
		if v.Answer != c.answer || !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
			return p.Answer == c.answer && strings.Contains(p.Why, c.why)
		}) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
	if v := judge(t, side{judge: "unknown-not-zero"}, "test", "pass", []string{filler}); !said(v, proof.RecordNotChecked, "a needed item is missing") {
		t.Errorf("no source: %+v", v)
	}
	if v := judge(t, side{judge: "unknown-not-zero"}, "test", "pass", []string{line}); !said(v, proof.RecordNotChecked, "was not read") {
		t.Errorf("with no outputs: %+v", v)
	}
}
