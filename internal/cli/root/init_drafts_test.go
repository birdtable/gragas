package root

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// extraAnswer is init --json of a project whose own file holds lines, none of
// which a rule explains, with names listed where listed is not "".
func extraAnswer(t *testing.T, lines, listed string) (coreapi.Result, string, *journalProcess) {
	t.Helper()
	args := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--json"}
	j, _ := releasedInit(t, presetShipped(), args...)
	j.sc.out.ShipsExtra(string(j.root), presetShipped())
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", weakerOwn: lines})
	if listed != "" {
		j.sc.out.SeedOutside("/outside/names", listed+"\n")
		j.p.Config.NamesFile = "/outside/names"
	}
	r, doc := weakerAnswer(t, j, j.p.Args...)
	return r, doc, j
}

// rowsOf are the rows among drafts, those that are an object.
func rowsOf(drafts []string) (rows []string) {
	for _, line := range drafts {
		if at := strings.TrimSpace(line); strings.HasPrefix(at, "{") {
			rows = append(rows, at)
		}
	}
	return rows
}

// TestInitDraftsAnOwnRuleForALineNoRuleExplains: init's plan offers each such
// line as a row of an own rule, names its file and line, hides a listed name
// and escapes text of the file, and writes none of it. The reader of own rules
// reads every row without a finding. Risk: the line is lost, or the row is not
// one gragas reads.
func TestInitDraftsAnOwnRuleForALineNoRuleExplains(t *testing.T) {
	t.Parallel()
	const hidden = "acmecorp"
	r, doc, j := extraAnswer(t, "ban printing\nban "+hidden+" \"x\" \u202e\n", hidden)
	rows := rowsOf(r.Drafts)
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2:\n%s", len(rows), doc)
	}
	all := strings.Join(r.Drafts, "\n")
	for _, want := range []string{weakerOwn + ":1", weakerOwn + ":2", `"id":"myproject.drafts.1"`, `"id":"myproject.drafts.2"`, "ban printing", "<name>"} {
		if !strings.Contains(all, want) {
			t.Errorf("the drafts lack %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, hidden) || strings.Contains(all, "\u202e") {
		t.Errorf("a listed name or a raw mark is shown:\n%s", all)
	}
	for _, f := range []string{"own", "myproject"} {
		if _, err := j.sc.out.Ports().Tree.Stat(j.root, f); err == nil {
			t.Errorf("init wrote %s", f)
		}
	}
	// the rows are DraftRow's, which the reader of own rules reads
	for i, set := range []string{"ban printing", "ban <name> \"x\" \u202e"} {
		if want := coreapi.DraftRow("myproject.drafts."+strconv.Itoa(i+1), "zorbquux", set); rows[i] != want {
			t.Errorf("row %d is %s, want %s", i+1, rows[i], want)
		}
	}
}

// TestInitBoundsItsDrafts: the list of drafts has a bound and says how many
// lines it left out. Risk: a long file of the project's own buries the plan.
func TestInitBoundsItsDrafts(t *testing.T) {
	t.Parallel()
	var lines strings.Builder
	for i := range 23 {
		fmt.Fprintf(&lines, "ban w%s\n", strconv.Itoa(i))
	}
	r, doc, _ := extraAnswer(t, lines.String(), "")
	if n := len(rowsOf(r.Drafts)); n != 20 || !strings.Contains(strings.Join(r.Drafts, "\n"), "3 more") {
		t.Errorf("%d rows, want 20 and the 3 left out said:\n%s", n, doc)
	}
}

// ownFiles is the project's files with those of its folder own/: one active rule
// of acme's, which asks presetNamed for ban-printing.
func ownFiles(files map[string]string) map[string]string {
	files["own/acme/errors/rules/limit.jsonl"] = `{"id":"acme.errors.1","statement":"Return an error.","strength":"must","status":"active","origin":"authored",` +
		`"bindings":[{"tool":"` + presetNamed + `","target":"source","entry":"ban-printing","severity":"error","rung":1,"run_point":"commit","pair":1}],` +
		`"pairs":[{"number":1,"target":"source"}]}` + "\n"
	files["own/pairs/acme.errors.1/1/good.txt"] = "good\n"
	files["own/pairs/acme.errors.1/1/bad.txt"] = "bad\n"
	return files
}

// TestInitOverAReplacedPinDraftsUnderItsName: init over a pin that goes, which
// names an own folder, drafts under that pin's name.
// Risk: the drafts take the stand-in's name, and the pin does not read them.
func TestInitOverAReplacedPinDraftsUnderItsName(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, presetShipped())
	j.sc.out.ReadTables(coreapi.LoadQueries())
	j.sc.out.ShipsExtra(string(j.root), presetShipped())
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"})
	old := onePin(`"name":"demo","source":"`+lineFrom+`","version":"0.8.0"`, `"part:base"`)
	j.sc.out.Seed(".", ownFiles(map[string]string{".git": "gitdir: x\n", weakerOwn: "ban printing\n", pinPath: strings.Replace(old, `{`, `{"name":"acme","own":"own",`, 1)}))
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"1.0.0", "", "y"}})
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, want the project made\n%s", code, j.told())
	}
	if told := j.told(); !strings.Contains(told, `"id":"acme.drafts.1"`) {
		t.Errorf("no draft under the pin's name:\n%s", told)
	}
}

// TestInitDraftsNothingForALineAnOwnRuleAsksFor: a line that an active own rule
// of the pin's folder asks for gets no draft, and another beside it gets one.
// Risk: init offers as new a rule the project has written already.
func TestInitDraftsNothingForALineAnOwnRuleAsksFor(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, presetShipped())
	j.sc.out.ReadTables(coreapi.LoadQueries())
	j.sc.out.ShipsExtra(string(j.root), presetShipped())
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"})
	old := onePin(`"name":"demo","source":"`+lineFrom+`","version":"0.8.0"`, `"part:base"`)
	j.sc.out.Seed(".", ownFiles(map[string]string{
		".git": "gitdir: x\n", weakerOwn: "ban-printing\nban eval\n",
		pinPath: strings.Replace(old, `{`, `{"name":"acme","own":"own",`, 1),
	}))
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"1.0.0", "", "y"}})
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, want the project made\n%s", code, j.told())
	}
	told := j.told()
	if strings.Count(told, `"id":"acme.drafts.`) != 1 || !strings.Contains(told, "Keep the zorbquux setting ban eval") {
		t.Errorf("want one draft, of the line no rule asks for:\n%s", told)
	}
}
