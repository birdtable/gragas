package answer_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/answer"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// groups is a package-level group listed first, then two file-level ones, so
// that the order the answer promises is not the order handed in.
func groups(files, pkgs int) []answer.Group {
	mk := func(id, desc string, l answer.Level, n int) answer.Group {
		g := answer.Group{ID: id, Description: desc, Level: l, Tags: []string{"go", "cmd"}}
		for i := range n {
			g.Rows = append(g.Rows, answer.Row{ID: fmt.Sprintf("%s.r%d", id, i), Text: "a rule of some length that reads like a sentence"})
		}
		return g
	}
	return []answer.Group{
		mk("cmd-package", "a command-line program", answer.Package, pkgs),
		mk("go-source", "a Go source file in a command-line program", answer.File, files),
		mk("go-test", "a Go test file in a command-line program", answer.File, 2),
	}
}

func next(offset int) string { return fmt.Sprintf("gragas query --offset %d", offset) }

func TestLimitFlagWinsThenProjectThenRulebook(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                string
		flag, project, book int
		want                int
	}{
		{"none set", 0, 0, 0, answer.DefaultLimit},
		{"rulebook alone", 0, 0, 900, 900},
		{"project over rulebook", 0, 700, 900, 700},
		{"flag over both", 500, 700, 900, 500},
		{"a value below one is unset", -3, 0, 900, 900},
	} {
		if got := answer.Limit(c.flag, c.project, c.book); got != c.want {
			t.Errorf("%s: limit %d, want %d", c.name, got, c.want)
		}
	}
	if answer.DefaultLimit != 4000 {
		t.Errorf("the default is %d, want 4000", answer.DefaultLimit)
	}
}

func TestEstimateIsCharactersOverFourRoundedUp(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, in string
		want     int
	}{
		{"nothing is no tokens", "", 0},
		{"one character is one token", "a", 1},
		{"four characters are one token", "abcd", 1},
		{"five characters are two tokens", "abcde", 2},
		// characters, not bytes: four runes of two bytes each are one token, not two
		{"four two-byte characters are one token", "éééé", 1},
		{"five two-byte characters are two tokens", "ééééé", 2},
		{"three three-byte characters are one token", "日本語", 1},
		{"nine three-byte characters are three tokens", "日本語日本語日本語", 3},
	} {
		if got := answer.Estimate(c.in); got != c.want {
			t.Errorf("%s: Estimate(%q) = %d, want %d", c.name, c.in, got, c.want)
		}
	}
}

func TestUnderTheGuardNothingIsCut(t *testing.T) {
	t.Parallel()
	gs := groups(3, 2)
	out, err := answer.Text(gs, answer.Options{Next: next})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range gs {
		for _, r := range g.Rows {
			if !strings.Contains(out, r.ID) {
				t.Errorf("row %s missing from an answer under the guard", r.ID)
			}
		}
	}
	for _, w := range []string{"next:", "rows ", "cut"} {
		if strings.Contains(out, w) {
			t.Errorf("an answer under the guard says %q:\n%s", w, out)
		}
	}
	if !strings.Contains(out, "go-source (3, per file): a Go source file in a command-line program") {
		t.Errorf("the group's count and description are missing:\n%s", out)
	}
}

func TestOverTheGuardListsEveryGroupThenTheRowsThatFitThenTheNextCommand(t *testing.T) {
	t.Parallel()
	gs := groups(60, 50)
	out, err := answer.Text(gs, answer.Options{Limit: 400, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	if got := answer.Estimate(out); got > 400 {
		t.Errorf("the answer is %d tokens, over its 400", got)
	}
	idx := func(s string) int { return strings.Index(out, s) }
	// every group, with its description and count, before any row
	for _, w := range []string{
		"112 rules in 3 groups:",
		"- go-source (60, per file): a Go source file in a command-line program",
		"- go-test (2, per file): a Go test file in a command-line program",
		"- cmd-package (50, per package): a command-line program",
	} {
		if idx(w) < 0 {
			t.Fatalf("missing %q:\n%s", w, out)
		}
	}
	if idx("- go-source") >= idx("- go-test") || idx("- go-test") >= idx("- cmd-package") {
		t.Errorf("file-level groups are not first:\n%s", out)
	}
	if idx("  go-source.r0  ") < idx("rows 1 to") || idx("  go-source.r0  ") < 0 || idx("  cmd-package.r0  ") >= 0 {
		t.Errorf("the rows that fit are the first rows of the first group, after the index:\n%s", out)
	}
	m := strings.Count(out, ".r")
	var size int
	if _, err := fmt.Sscanf(out[strings.Index(out, "cut: the answer is about "):], "cut: the answer is about %d tokens", &size); err != nil || size <= 400 {
		t.Errorf("the cut does not say about how many tokens the answer is (%d, %v):\n%s", size, err, out)
	}
	if want := fmt.Sprintf("rows 1 to %d of 112; the rest are cut: the answer is about %d tokens, over the 400-token limit", m, size); !strings.Contains(out, want) {
		t.Errorf("missing %q for %d shown rows:\n%s", want, m, out)
	}
	if want := fmt.Sprintf("next: gragas query --offset %d", m); !strings.HasSuffix(strings.TrimSpace(out), want) {
		t.Errorf("the answer does not end on %q:\n%s", want, out)
	}
}

func TestContinuationsCoverEveryRowOnceAndEndWithoutANextCommand(t *testing.T) {
	t.Parallel()
	gs := groups(60, 50)
	seen := map[string]int{}
	offset, pages := 0, 0
	for {
		out, err := answer.Text(gs, answer.Options{Limit: 500, Offset: offset, Next: next})
		if err != nil {
			t.Fatal(err)
		}
		if got := answer.Estimate(out); got > 500 {
			t.Fatalf("page at %d is %d tokens, over 500", offset, got)
		}
		for _, g := range gs {
			for _, r := range g.Rows {
				if strings.Contains(out, "  "+r.ID+"  ") {
					seen[r.ID]++
				}
			}
		}
		pages++
		if !strings.Contains(out, "next: ") {
			break
		}
		var n int
		line := out[strings.LastIndex(out, "next: ")+len("next: "):]
		if _, err := fmt.Sscanf(strings.TrimSpace(line), "gragas query --offset %d", &n); err != nil || n <= offset {
			t.Fatalf("the next command %q does not move on from %d", line, offset)
		}
		offset = n
		if pages > 200 {
			t.Fatal("the pages do not end")
		}
	}
	if len(seen) != 112 {
		t.Errorf("%d rows seen over %d pages, want 112", len(seen), pages)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("row %s shown %d times", id, n)
		}
	}
}

func TestACutWithoutANextCommandIsRefused(t *testing.T) {
	t.Parallel()
	if _, err := answer.Text(groups(60, 50), answer.Options{Limit: 400}); !errors.Is(err, answer.ErrNoNext) {
		t.Errorf("text: %v, want ErrNoNext", err)
	}
	if _, err := answer.JSON(groups(60, 50), answer.Options{Limit: 400}); !errors.Is(err, answer.ErrNoNext) {
		t.Errorf("json: %v, want ErrNoNext", err)
	}
	if _, err := answer.Text(groups(1, 1), answer.Options{}); err != nil {
		t.Errorf("an answer under the guard needs no next command: %v", err)
	}
}

func TestAnAnswerAlwaysShowsAtLeastOneRow(t *testing.T) {
	t.Parallel()
	out, err := answer.Text(groups(5, 5), answer.Options{Limit: 1, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "go-source.r0") || strings.Contains(out, "go-source.r1") || !strings.Contains(out, "next: gragas query --offset 1") {
		t.Errorf("one row and the way on, got:\n%s", out)
	}
}

func TestBadAsksAreRefused(t *testing.T) {
	t.Parallel()
	dup := append(groups(1, 1), groups(1, 1)[0])
	if _, err := answer.Text(dup, answer.Options{}); err == nil {
		t.Error("a group listed twice is accepted")
	}
	for _, off := range []int{-1, 999} {
		if _, err := answer.Text(groups(1, 1), answer.Options{Offset: off, Next: next}); err == nil {
			t.Errorf("offset %d is accepted", off)
		}
	}
	if out, err := answer.Text(nil, answer.Options{}); err != nil || out != "" {
		t.Errorf("no groups: %q, %v", out, err)
	}
}

type jsonAnswer struct {
	Groups map[string]struct {
		Level       string
		Description string
		Tags        []string
		Count       int
		Rules       []struct{ ID, Text string }
	}
	Cut *struct {
		From, To, Of, Limit int
		Reason, Next        string
	}
}

func TestJSONIsAMapKeyedByScope(t *testing.T) {
	t.Parallel()
	raw, err := answer.JSON(groups(3, 2), answer.Options{Next: next})
	if err != nil {
		t.Fatal(err)
	}
	var a jsonAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("%v:\n%s", err, raw)
	}
	if len(a.Groups) != 3 || a.Cut != nil {
		t.Fatalf("groups %d, cut %v:\n%s", len(a.Groups), a.Cut, raw)
	}
	g := a.Groups["go-source"]
	if g.Level != "file" || g.Count != 3 || len(g.Rules) != 3 || g.Description == "" || len(g.Tags) != 2 {
		t.Errorf("go-source: %+v", g)
	}
	if a.Groups["cmd-package"].Level != "package" {
		t.Errorf("cmd-package: %+v", a.Groups["cmd-package"])
	}
	s := string(raw)
	if strings.Index(s, `"go-source"`) >= strings.Index(s, `"go-test"`) || strings.Index(s, `"go-test"`) >= strings.Index(s, `"cmd-package"`) {
		t.Errorf("file-level groups are not first:\n%s", s)
	}
}

func TestJSONOverTheGuardKeepsEveryGroupAndItsCount(t *testing.T) {
	t.Parallel()
	raw, err := answer.JSON(groups(60, 50), answer.Options{Limit: 600, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	if got := answer.Estimate(string(raw)); got > 600 {
		t.Errorf("the document is %d tokens, over 600", got)
	}
	var a jsonAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("%v:\n%s", err, raw)
	}
	counts := map[string]int{"go-source": 60, "go-test": 2, "cmd-package": 50}
	shown := 0
	for id, want := range counts {
		g, ok := a.Groups[id]
		if !ok || g.Count != want || g.Description == "" {
			t.Errorf("group %s: %+v", id, g)
		}
		shown += len(g.Rules)
	}
	if a.Cut == nil || a.Cut.From != 1 || a.Cut.To != shown || a.Cut.Of != 112 || a.Cut.Limit != 600 ||
		a.Cut.Next != fmt.Sprintf("gragas query --offset %d", shown) || a.Cut.Reason == "" {
		t.Errorf("cut: %+v with %d shown", a.Cut, shown)
	}
}

func TestJSONDoesNotEscapeTheTextItCarries(t *testing.T) {
	t.Parallel()
	g := []answer.Group{{ID: "s", Description: "a <b> & c", Rows: []answer.Row{{ID: "r", Text: "x<y"}}}}
	raw, err := answer.JSON(g, answer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"a <b> & c"`) || !strings.Contains(string(raw), `"x<y"`) {
		t.Errorf("escaped:\n%s", raw)
	}
}

// reasoned is one group of rules whose text is a long reasoning, each ending
// in a marker, so that a cut inside a row cannot go unseen.
func reasoned(n int) []answer.Group {
	g := answer.Group{ID: "go-source", Description: "a Go source file", Level: answer.File}
	for i := range n {
		id := fmt.Sprintf("go.r%d", i)
		g.Rows = append(g.Rows, answer.Row{ID: id, Text: strings.Repeat("because it reads better and breaks less, ", 12) + "END-" + id})
	}
	return []answer.Group{g}
}

func TestALongColumnIsKeptWholeAndACutDropsWholeRowsAndSaysSo(t *testing.T) {
	t.Parallel()
	gs := reasoned(20)
	whole := func(out, label string) (shown int) {
		t.Helper()
		for _, r := range gs[0].Rows {
			switch {
			case strings.Contains(out, r.Text):
				shown++
			case strings.Contains(out, r.ID) && !strings.Contains(out, "next:"):
				t.Errorf("%s: row %s is partly there", label, r.ID)
			case strings.Contains(out, strings.TrimSuffix(r.Text, "END-"+r.ID)[:100]) || strings.Contains(out, "END-"+r.ID):
				t.Errorf("%s: row %s is cut inside its text", label, r.ID)
			}
		}
		return shown
	}

	// under the guard every reasoning is whole
	under, err := answer.Text(gs, answer.Options{Limit: 100000, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	if got := whole(under, "text under"); got != 20 || strings.Contains(under, "cut") {
		t.Errorf("under the guard: %d whole rows, want 20:\n%s", got, under)
	}

	// over it, whole rows go and the answer says so
	out, err := answer.Text(gs, answer.Options{Limit: 600, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	n := whole(out, "text cut")
	if n < 1 || n >= 20 {
		t.Fatalf("%d whole rows in a cut answer:\n%s", n, out)
	}
	if want := fmt.Sprintf("rows 1 to %d of 20; the rest are cut", n); !strings.Contains(out, want) {
		t.Errorf("a cut answer does not say %q:\n%s", want, out)
	}
	if want := fmt.Sprintf("next: gragas query --offset %d", n); !strings.Contains(out, want) {
		t.Errorf("missing %q:\n%s", want, out)
	}
	if strings.Contains(out, "...") || strings.Contains(out, "…") {
		t.Errorf("a long column is shortened:\n%s", out)
	}

	// the same in JSON
	raw, err := answer.JSON(gs, answer.Options{Limit: 600, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	var a jsonAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	rules := a.Groups["go-source"].Rules
	if len(rules) < 1 || len(rules) >= 20 || a.Groups["go-source"].Count != 20 {
		t.Fatalf("%d rules shown, count %d:\n%s", len(rules), a.Groups["go-source"].Count, raw)
	}
	for i, r := range rules {
		if r.Text != gs[0].Rows[i].Text {
			t.Errorf("rule %s is not whole:\n%s", r.ID, r.Text)
		}
	}
	if a.Cut == nil || a.Cut.To != len(rules) || a.Cut.Of != 20 || a.Cut.Reason == "" {
		t.Errorf("cut: %+v", a.Cut)
	}

	// a row longer than the guard is still given whole, and the way on
	one, err := answer.Text(gs, answer.Options{Limit: 1, Next: next})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(one, gs[0].Rows[0].Text) || strings.Contains(one, "go.r1 ") || !strings.Contains(one, "next: gragas query --offset 1") {
		t.Errorf("one whole row and the way on, got:\n%s", one)
	}
}
