package answer_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/answer"
)

// fileRule is one row of the standard query, in the order the store gives
// its columns: path, rule, scope, level, scope description, tags.
func fileRule(path, rule, scope string, l answer.Level, desc string, tags ...string) answer.FileRule {
	return answer.FileRule{Path: path, Rule: rule, Text: "the line of " + rule, Scope: scope, Level: l, Description: desc, Tags: tags}
}

const (
	srcDesc = "a Go source file in a command-line program"
	cmdDesc = "a command-line program"
	tstDesc = "a Go test file"
)

// cliRows is two files of one command-line package: root.go held by the
// file-level go-source scope and the package-level cmd scope, root_test.go by
// go-test and cmd. go.errors.1 applies by two scopes. The rows are out of
// order, as a store may give them.
func cliRows() []answer.FileRule {
	return []answer.FileRule{
		fileRule("cmd/tool/root.go", "cli.exit.1", "cmd", answer.Package, cmdDesc, "kind:cli"),
		fileRule("cmd/tool/root.go", "go.errors.1", "go-source", answer.File, srcDesc, "lang:go", "kind:cli"),
		fileRule("cmd/tool/root.go", "go.errors.1", "cmd", answer.Package, cmdDesc, "kind:cli"),
		fileRule("cmd/tool/root.go", "code.size.1", "go-source", answer.File, srcDesc, "kind:cli", "lang:go"),
		fileRule("cmd/tool/root_test.go", "tests.flakes.2", "go-test", answer.File, tstDesc, "lang:go"),
		fileRule("cmd/tool/root_test.go", "cli.exit.1", "cmd", answer.Package, cmdDesc, "kind:cli"),
	}
}

func cliPaths() []string { return []string{"cmd/tool/root.go", "cmd/tool/root_test.go"} }

func ids(rows []answer.Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func TestByScopeGivesOneGroupPerScopeWithItsReason(t *testing.T) {
	t.Parallel()
	type want struct {
		desc  string
		level answer.Level
		tags  []string
		rules []string
	}
	for _, c := range []struct {
		name  string
		rows  []answer.FileRule
		asked []string
		want  map[string]want
	}{
		{
			name: "two files of a command-line package", rows: cliRows(), asked: cliPaths(),
			want: map[string]want{
				"cmd":       {cmdDesc, answer.Package, []string{"kind:cli"}, []string{"cli.exit.1", "go.errors.1"}},
				"go-source": {srcDesc, answer.File, []string{"kind:cli", "lang:go"}, []string{"code.size.1", "go.errors.1"}},
				"go-test":   {tstDesc, answer.File, []string{"lang:go"}, []string{"tests.flakes.2"}},
			},
		},
		{
			name: "a rule by two scopes is in both groups", rows: cliRows()[1:3], asked: cliPaths()[:1],
			want: map[string]want{
				"cmd":       {cmdDesc, answer.Package, []string{"kind:cli"}, []string{"go.errors.1"}},
				"go-source": {srcDesc, answer.File, []string{"kind:cli", "lang:go"}, []string{"go.errors.1"}},
			},
		},
		{
			name: "one scope of two files lists its rule once", rows: []answer.FileRule{cliRows()[0], cliRows()[5]}, asked: cliPaths(),
			want: map[string]want{"cmd": {cmdDesc, answer.Package, []string{"kind:cli"}, []string{"cli.exit.1"}}},
		},
	} {
		got, err := answer.ByScope(c.rows, c.asked, c.asked)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var order []string
		for _, g := range got.Groups {
			order = append(order, g.ID)
			w, ok := c.want[g.ID]
			if !ok {
				t.Errorf("%s: a group %q nobody asked for", c.name, g.ID)
				continue
			}
			if g.Description != w.desc || g.Level != w.level || !slices.Equal(g.Tags, w.tags) || !slices.Equal(ids(g.Rows), w.rules) {
				t.Errorf("%s: group %q is (%q, %s, %v, %v), want (%q, %s, %v, %v)", c.name, g.ID, g.Description, g.Level, g.Tags, ids(g.Rows), w.desc, w.level, w.tags, w.rules)
			}
		}
		if len(order) != len(c.want) || !slices.IsSorted(order) {
			t.Errorf("%s: groups %v, want the %d named, sorted by id", c.name, order, len(c.want))
		}
		if got.Asked != len(c.asked) || len(got.Unknown) != 0 {
			t.Errorf("%s: asked %d, unknown %v; want %d and none", c.name, got.Asked, got.Unknown, len(c.asked))
		}
	}
}

func TestByScopeIgnoresTheOrderTheStoreGaveTheRows(t *testing.T) {
	t.Parallel()
	rows := cliRows()
	a, err := answer.ByScope(rows, cliPaths(), cliPaths())
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(rows)
	b, err := answer.ByScope(rows, cliPaths(), cliPaths())
	if err != nil {
		t.Fatal(err)
	}
	ta, _ := a.Text(answer.Options{})
	tb, _ := b.Text(answer.Options{})
	if ta != tb {
		t.Errorf("reversed rows changed the answer:\n%s\n----\n%s", ta, tb)
	}
}

var (
	headLine = regexp.MustCompile(`^(\S+) \((\d+), per (file|package)\): (.*)$`)
	ruleLine = regexp.MustCompile(`^  (\S+)  (.*)$`)
	colLine  = regexp.MustCompile(`^    ([^:]+): (.*)$`)
	moreLine = regexp.MustCompile(`^      (.*)$`)
)

// fromText reads an uncut text answer back into the shape of the JSON one.
func fromText(t *testing.T, s string) map[string]any {
	t.Helper()
	groups := map[string]any{}
	doc := map[string]any{"groups": groups}
	var g map[string]any
	var row map[string]any
	var col string
	for l := range strings.SplitSeq(strings.TrimSuffix(s, "\n"), "\n") {
		switch m := headLine.FindStringSubmatch(l); {
		case l == "":
		case m != nil:
			n, _ := strconv.Atoi(m[2])
			g = map[string]any{"level": m[3], "description": m[4], "tags": []any{}, "count": float64(n), "rules": []any{}}
			groups[m[1]] = g
		case strings.HasPrefix(l, "  needs: "):
			for tag := range strings.SplitSeq(strings.TrimPrefix(l, "  needs: "), ", ") {
				g["tags"] = append(g["tags"].([]any), tag)
			}
		case strings.HasPrefix(l, "nothing applies: "):
			doc["nothing_applies"] = true
		case strings.HasPrefix(l, "not understood, so not judged (not in the project's tree): "):
			for p := range strings.SplitSeq(strings.TrimPrefix(l, "not understood, so not judged (not in the project's tree): "), ", ") {
				nu, _ := doc["not_understood"].([]any)
				doc["not_understood"] = append(nu, p)
			}
		case col != "" && moreLine.MatchString(l):
			row[col] = row[col].(string) + "\n" + moreLine.FindStringSubmatch(l)[1]
		case colLine.MatchString(l):
			c := colLine.FindStringSubmatch(l)
			row[c[1]], col = c[2], c[1]
		case ruleLine.MatchString(l):
			r := ruleLine.FindStringSubmatch(l)
			row, col = map[string]any{"id": r[1], "text": r[2]}, ""
			g["rules"] = append(g["rules"].([]any), row)
		default:
			t.Fatalf("a text line the JSON has no key for: %q", l)
		}
	}
	return doc
}

func TestTextAndJSONAgree(t *testing.T) {
	t.Parallel()
	withColumn := cliRows()
	for i := range withColumn {
		if withColumn[i].Rule == "go.errors.1" {
			withColumn[i].Extra = []answer.Column{{Name: "reasoning", Value: "an error is wrapped once\nso the chain reads once"}}
		}
	}
	for _, c := range []struct {
		name         string
		rows         []answer.FileRule
		asked, known []string
	}{
		{"grouped rules", cliRows(), cliPaths(), cliPaths()},
		{"a named column", withColumn, cliPaths(), cliPaths()},
		{"nothing applies", nil, cliPaths(), cliPaths()},
		{"not understood", nil, []string{"nope.go"}, nil},
		{"rules and a path not understood", cliRows()[:4], []string{"cmd/tool/root.go", "nope.go"}, []string{"cmd/tool/root.go"}},
	} {
		g, err := answer.ByScope(c.rows, c.asked, c.known)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		text, err := g.Text(answer.Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		raw, err := g.JSON(answer.Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var fromJSON map[string]any
		if err := json.Unmarshal(raw, &fromJSON); err != nil {
			t.Fatalf("%s: the JSON does not parse: %v\n%s", c.name, err, raw)
		}
		a, _ := json.Marshal(fromText(t, text))
		b, _ := json.Marshal(fromJSON)
		if string(a) != string(b) {
			t.Errorf("%s: text and JSON differ:\ntext %s\njson %s\n%s", c.name, a, b, text)
		}
	}
}

func TestOverTheGuardEveryGroupKeepsItsReasonAndCount(t *testing.T) {
	t.Parallel()
	var rows []answer.FileRule
	for i := range 60 {
		rows = append(rows, fileRule("cmd/tool/root.go", fmt.Sprintf("go.style.%02d", i), "go-source", answer.File, srcDesc, "lang:go"))
		rows = append(rows, fileRule("cmd/tool/root.go", fmt.Sprintf("cli.flags.%02d", i), "cmd", answer.Package, cmdDesc, "kind:cli"))
	}
	asked := []string{"cmd/tool/root.go", "gone.go"}
	g, err := answer.ByScope(rows, asked, asked[:1])
	if err != nil {
		t.Fatal(err)
	}
	o := answer.Options{Limit: 300, Next: next}
	text, err := g.Text(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"120 rules in 2 groups:",
		"- go-source (60, per file): " + srcDesc,
		"- cmd (60, per package): " + cmdDesc,
		"next: gragas query --offset ",
		"over the 300-token limit",
		"not understood, so not judged (not in the project's tree): gone.go",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the cut text lacks %q:\n%s", want, text)
		}
	}
	if answer.Estimate(text) > o.Limit {
		t.Errorf("the cut text is %d tokens, over the %d-token guard with its closing lines", answer.Estimate(text), o.Limit)
	}
	raw, err := g.JSON(o)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Groups map[string]struct {
			Description string `json:"description"`
			Count       int    `json:"count"`
		} `json:"groups"`
		Cut           struct{ Of, Limit int }
		NotUnderstood []string `json:"not_understood"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	if doc.Groups["go-source"].Description != srcDesc || doc.Groups["go-source"].Count != 60 ||
		doc.Groups["cmd"].Description != cmdDesc || doc.Groups["cmd"].Count != 60 || doc.Cut.Of != 120 || doc.Cut.Limit != 300 ||
		!slices.Equal(doc.NotUnderstood, []string{"gone.go"}) {
		t.Errorf("the cut JSON lost a group's reason or count, or its limit as given: %s", raw)
	}
	if answer.Estimate(string(raw)) > o.Limit {
		t.Errorf("the cut JSON is %d tokens, over the %d-token guard", answer.Estimate(string(raw)), o.Limit)
	}
}

func TestAnEmptyAnswerSaysWhy(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		asked, known []string
		want, never  string
		hidden       int
	}{
		{"understood, and no scope held", []string{"README"}, []string{"README"}, "nothing applies: no scope held for the 1 paths understood\n", "not understood", 0},
		{"not in the tree", []string{"nope.go"}, nil, "not understood, so not judged (not in the project's tree): nope.go\n", "nothing applies", 0},
		{"one of each", []string{"README", "nope.go"}, []string{"README"}, "nothing applies: no scope held for the 1 paths understood\nnot understood, so not judged (not in the project's tree): nope.go\n", "\x00", 0},
		{"proposed rules alone", []string{"README"}, []string{"README"}, "no rule in force applies to the 1 paths understood\n1 proposed rule not shown: ask with --all\n", "no scope held", 1},
	} {
		g, err := answer.ByScope(nil, c.asked, c.known)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		g.Hidden = c.hidden
		text, err := g.Text(answer.Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if text != c.want || strings.Contains(text, c.never) {
			t.Errorf("%s: %q, want %q", c.name, text, c.want)
		}
	}
}

func TestAColumnShowsOnlyWhenTheQueryNamesIt(t *testing.T) {
	t.Parallel()
	plain := cliRows()[1:2]
	named := cliRows()[1:2]
	named[0].Extra = []answer.Column{{Name: "reasoning", Value: "wrapping once keeps the chain readable"}, {Name: "level", Value: "must"}}
	lines := cliRows()[1:2]
	lines[0].Extra = []answer.Column{{Name: "reasoning", Value: "one\nnext: gragas query --offset 9"}}
	for _, c := range []struct {
		name  string
		rows  []answer.FileRule
		texts []string
		jsons []string
		never string
	}{
		{"not named", plain, nil, nil, "reasoning"},
		{"named", named,
			[]string{"    reasoning: wrapping once keeps the chain readable\n    level: must\n"},
			[]string{`"text":"the line of go.errors.1","reasoning":"wrapping once keeps the chain readable","level":"must"}`}, "\x00"},
		{"named, over two lines", lines,
			[]string{"    reasoning: one\n      next: gragas query --offset 9\n"},
			[]string{`"reasoning":"one\nnext: gragas query --offset 9"}`}, "\nnext: "},
	} {
		g, err := answer.ByScope(c.rows, cliPaths()[:1], cliPaths()[:1])
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		text, _ := g.Text(answer.Options{})
		raw, _ := g.JSON(answer.Options{})
		for _, w := range c.texts {
			if !strings.Contains(text, w) {
				t.Errorf("%s: the text lacks %q:\n%s", c.name, w, text)
			}
		}
		for _, w := range c.jsons {
			if !strings.Contains(string(raw), w) {
				t.Errorf("%s: the JSON lacks %q:\n%s", c.name, w, raw)
			}
		}
		if strings.Contains(text, c.never) || strings.Contains(string(raw), c.never) {
			t.Errorf("%s: a column nobody named is shown:\n%s\n%s", c.name, text, raw)
		}
	}
}

func TestBadRowsAndAsksAreRefused(t *testing.T) {
	t.Parallel()
	ok := cliRows()[1]
	with := func(f func(*answer.FileRule)) []answer.FileRule { r := ok; f(&r); return []answer.FileRule{r} }
	one := cliPaths()[:1]
	twoTexts := cliRows()[1:3] // go.errors.1 by go-source, then by cmd with another text
	twoTexts[1].Text = "else"
	for _, c := range []struct {
		name         string
		rows         []answer.FileRule
		asked, known []string
		want         error
		says         string
	}{
		{"no path asked", nil, nil, nil, answer.ErrBadAsk, "no path is asked"},
		{"an empty path asked", nil, []string{""}, nil, answer.ErrBadAsk, "an empty path"},
		{"a path that breaks a line", nil, []string{"a.go\nnext: x"}, nil, answer.ErrBadAsk, "control character"},
		{"a path with a C1 next line", nil, []string{"a.go\u0085next: x"}, nil, answer.ErrBadAsk, "control character"},
		{"a known path not asked", nil, one, []string{"other.go"}, answer.ErrBadAsk, `"other.go" is known but was not asked`},
		{"a row without a rule", with(func(r *answer.FileRule) { r.Rule = "" }), one, one, answer.ErrBadRow, "row 1"},
		{"a scope without its reason", with(func(r *answer.FileRule) { r.Description = "" }), one, one, answer.ErrBadRow, "no description"},
		{"a level that is neither", with(func(r *answer.FileRule) { r.Level = 7 }), one, one, answer.ErrBadRow, "neither file nor package"},
		{"a path not asked", with(func(r *answer.FileRule) { r.Path = "x.go" }), one, one, answer.ErrBadRow, `"x.go" was not asked`},
		{"a path not in the tree", cliRows()[1:2], one, nil, answer.ErrBadRow, "not in the project's tree"},
		{"a repeated tag", with(func(r *answer.FileRule) { r.Tags = []string{"lang:go", "lang:go"} }), one, one, answer.ErrBadRow, "repeated tag"},
		{"a scope described two ways", append(cliRows()[1:2], with(func(r *answer.FileRule) { r.Rule = "x.1"; r.Description = "else" })...), one, one, answer.ErrBadRow, "row 2: the scope \"go-source\" has a second"},
		{"a scope with two sets of tags", append(cliRows()[1:2], with(func(r *answer.FileRule) { r.Rule = "x.1"; r.Tags = []string{"lang:go"} })...), one, one, answer.ErrBadRow, "second description, level or tags"},
		{"a rule with two texts", twoTexts, one, one, answer.ErrBadRow, "second text"},
		{"a column named id", with(func(r *answer.FileRule) { r.Extra = []answer.Column{{Name: "id"}} }), one, one, answer.ErrBadColumn, `column "id"`},
		{"a column name that breaks a line", with(func(r *answer.FileRule) { r.Extra = []answer.Column{{Name: "why\nnext"}} }), one, one, answer.ErrBadColumn, "control character"},
		{"a column value with a carriage return", with(func(r *answer.FileRule) { r.Extra = []answer.Column{{Name: "why", Value: "a\rb"}} }), one, one, answer.ErrBadColumn, "control character"},
		{"a column value with a C1 next line", with(func(r *answer.FileRule) { r.Extra = []answer.Column{{Name: "why", Value: "a\u0085next: x"}} }), one, one, answer.ErrBadColumn, "control character"},
		{"a column name with a C1 escape", with(func(r *answer.FileRule) { r.Extra = []answer.Column{{Name: "why\u009b31m"}} }), one, one, answer.ErrBadColumn, "control character"},
		{"a column named twice", with(func(r *answer.FileRule) { r.Extra = []answer.Column{{Name: "why"}, {Name: "why"}} }), one, one, answer.ErrBadColumn, `column "why"`},
	} {
		_, err := answer.ByScope(c.rows, c.asked, c.known)
		if !errors.Is(err, c.want) || !strings.Contains(fmt.Sprint(err), c.says) {
			t.Errorf("%s: %v, want %v saying %q", c.name, err, c.want, c.says)
		}
	}
	// the leaf's own printers refuse a bad column too, so no caller can get past it
	for _, name := range []string{"", "text", "id"} {
		g := []answer.Group{{ID: "s", Description: "d", Rows: []answer.Row{{ID: "r", Extra: []answer.Column{{Name: name}}}}}}
		if _, err := answer.Text(g, answer.Options{}); !errors.Is(err, answer.ErrBadColumn) {
			t.Errorf("Text with a column named %q: %v, want ErrBadColumn", name, err)
		}
		if _, err := answer.JSON(g, answer.Options{}); !errors.Is(err, answer.ErrBadColumn) {
			t.Errorf("JSON with a column named %q: %v, want ErrBadColumn", name, err)
		}
	}
}

// TestProposedRulesAreMarkedAndTheHiddenOnesCounted: a proposed rule's row is
// in a group of its own that says so, beside the scope's group of rules in
// force; an answer that leaves proposed rules out says how many.
func TestProposedRulesAreMarkedAndTheHiddenOnesCounted(t *testing.T) {
	t.Parallel()
	held := fileRule("a.go", "go.errors.1", "go-source", answer.File, "Go source", "lang:go")
	held.Text = "wrap once"
	proposed := fileRule("a.go", "go.errors.2", "go-source", answer.File, "Go source", "lang:go")
	proposed.Text, proposed.Proposed = "not yet", true
	all, err := answer.ByScope([]answer.FileRule{proposed, held}, []string{"a.go"}, []string{"a.go"})
	if err != nil {
		t.Fatalf("ByScope: %v", err)
	}
	var got []string
	for _, g := range all.Groups {
		got = append(got, g.ID+"|"+g.Description+"|"+strings.Join(ids(g.Rows), ","))
	}
	want := []string{"go-source|Go source|go.errors.1", "proposed:go-source|proposed, not in force: Go source|go.errors.2"}
	if !slices.Equal(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}

	for n, line := range map[int]string{0: "", 1: "1 proposed rule not shown: ask with --all\n", 3: "3 proposed rules not shown: ask with --all\n"} {
		g, err := answer.ByScope([]answer.FileRule{held}, []string{"a.go"}, []string{"a.go"})
		if err != nil {
			t.Fatalf("ByScope: %v", err)
		}
		g.Hidden = n
		text, err := g.Text(answer.Options{})
		if err != nil {
			t.Fatalf("Text: %v", err)
		}
		if line == "" && strings.Contains(text, "proposed") || !strings.HasSuffix(text, line) {
			t.Errorf("%d hidden: %q, want it to end %q", n, text, line)
		}
		doc, err := g.JSON(answer.Options{})
		if err != nil {
			t.Fatalf("JSON: %v", err)
		}
		var keys map[string]any
		if err := json.Unmarshal(doc, &keys); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		held, counted := keys["proposed_not_shown"]
		if counted != (n > 0) || counted && held != float64(n) {
			t.Errorf("%d hidden: the document holds %v, %v", n, held, counted)
		}
	}
}
