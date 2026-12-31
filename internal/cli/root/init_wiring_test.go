package root

import (
	"bytes"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/go-shell/shell"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// unsaidIgnore is a tree whose every file is empty, so the .gitignore of the
// state file is there and names nothing: init prints both ignore lines.
type unsaidIgnore struct{ port.Tree }

func (unsaidIgnore) Read(model.Root, string) ([]byte, error) { return nil, nil }

func (unsaidIgnore) FS(model.Root) (fs.FS, error) { return fstest.MapFS{".gitignore": {}}, nil }

func (unsaidIgnore) Locate(string, string) (model.Root, error) { return "", fs.ErrNotExist }

// wiringOfTheGolden is the wiring of a project that names one tool. The tool's
// two lines are built here; gragas's own lines are the ones init prints, from
// ProjectWiringOf, every command made by the one line maker, as a POSIX shell
// takes it.
func wiringOfTheGolden(t *testing.T) model.ProjectWiring {
	t.Helper()
	line := func(argv []string) (string, error) { return pasteLine(shell.POSIX, argv) }
	install, err := line([]string{"npm", "install", "--save-dev", "stylist@latest"})
	if err != nil {
		t.Fatal(err)
	}
	// a form that names no tool opens no plugin, so it asks the tree alone; the
	// first line of a new hook is in the shipped words
	own, err := coreapi.ProjectWiringOf(t.Context(), port.Ports{Tree: unsaidIgnore{}}, coreapi.ProjectWiringAsk{Ignore: ".gragas/state.json", Line: line, Words: shippedReaders(t).Words,
		Env: (&session{p: Process{}}).envLine, OpenHistory: func() (port.History, error) { return mergesInto{ref: "origin/main"}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	own.Lines = append([]model.WiringLine{
		{Kind: model.WiringImport, Tool: "stylist", Text: "presets/stylist.json", Where: "the config of stylist at /extends, as a list"},
		{Kind: model.WiringSetting, Tool: "vet", Text: ".gragas/presets/vet/vet.conf", Where: "the config of vet at /files, as a list"},
		{Kind: model.WiringInstall, Tool: "stylist", Text: install, Where: "a shell, run once, to get stylist"},
		{Kind: model.WiringRun, Tool: "vet", Text: "$(go tool vet) run", Where: "a shell in the project, to run vet yourself"},
	}, own.Lines...)
	own.Remove = []model.WiringRemoved{{File: ".githooks/pre-commit", Line: 12, Command: "gragas guard staged"}}
	own.Files = append(own.Files, model.WiringFile{File: ".github/workflows/gragas.yml", Text: "name: gragas\n", Instead: true})
	own.Plain = []model.WiringPlain{{File: ".github/workflows/test.yml", Line: 9}}
	own.Unjudged = []string{".github/workflows/old.yml cannot be read as a mapping"}
	return own
}

// TestTheWiringBlockOfAProjectInitIsAGolden: the block init prints names every
// line a check of the project reads: the import and the install line of a
// tool, the hook per tier, the CI step, the pointer and the ignore lines.
// Planted failure: a line left out, or a command that is not the line maker's.
func TestTheWiringBlockOfAProjectInitIsAGolden(t *testing.T) {
	t.Parallel()
	got := strings.Join(wiringBlock(wiringOfTheGolden(t)), "\n") + "\n"
	configtest.Golden(t, "init-wiring.golden", []byte(got))
}

// TestTheWiringBlockNamesTheStepThatSpoilsTheCILine: where a CI file has the line after a step that spoils it, the
// block says once which step to change. Planted failure: the words left out.
func TestTheWiringBlockNamesTheStepThatSpoilsTheCILine(t *testing.T) {
	t.Parallel()
	const step = "in .github/workflows/gragas.yml, change step 1 of the job a"
	got := strings.Join(wiringBlock(model.ProjectWiring{Spoiled: step}), "\n")
	if strings.Count(got, "  "+step) != 1 {
		t.Errorf("the block doesn't name the step once:\n%s", got)
	}
	if got := strings.Join(wiringBlock(model.ProjectWiring{}), "\n"); strings.Contains(got, "CI") {
		t.Errorf("a block with no such step speaks of the CI:\n%s", got)
	}
}

// TestTheWiringBlockSaysWhyNoWorkflowAndToLookBeforeApproving: the text says
// in one line why no whole file is given, and beside a file that approves
// plugins it says to look at them first, outside the file.
// Risk: a reason --json alone says, or an approval saved with no look.
func TestTheWiringBlockSaysWhyNoWorkflowAndToLookBeforeApproving(t *testing.T) {
	t.Parallel()
	const why = "no whole workflow: the line of a cannot be written into one"
	got := wiringBlock(model.ProjectWiring{Files: []model.WiringFile{{File: coreapi.OwnWorkflow, Unknown: why}}})
	if !slices.Contains(got, why) {
		t.Errorf("no line says why:\n%s", strings.Join(got, "\n"))
	}
	for approves, want := range map[bool]int{true: 1, false: 0} {
		got := strings.Join(wiringBlock(model.ProjectWiring{Files: []model.WiringFile{{File: "w.yml", Text: "name: gragas\n", Approves: approves}}}), "\n")
		if n := strings.Count(got, "gragas plugin approve --from-lock shows what they may do: look there first."); n != want {
			t.Errorf("approves %v: the look is said %d times:\n%s", approves, n, got)
		}
	}
}

// TestEveryKindAndTierOfTheWiringIsInTheGolden: the block's lines cover each
// kind and each tier the model names, so a kind added without a line breaks
// here and not in a check that reads it.
func TestEveryKindAndTierOfTheWiringIsInTheGolden(t *testing.T) {
	t.Parallel()
	w := wiringOfTheGolden(t)
	kinds, tiers := map[model.WiringKind]bool{}, map[string]bool{}
	for _, l := range w.Lines {
		kinds[l.Kind], tiers[l.Tier] = true, true
	}
	for _, k := range model.WiringKinds() {
		if !kinds[k] {
			t.Errorf("no line of kind %s", k)
		}
	}
	for _, tier := range model.WiringTiers() {
		if !tiers[tier] {
			t.Errorf("no hook of tier %s", tier)
		}
	}
}

// TestAWholeFileNoLineIsAPartOfIsNoChoice: a file a line above goes into may be
// saved whole in the line's place, and one that no line goes into is saved
// beside them. Risk: "Or save" reads as one workflow or the other, and a
// project loses its check. Planted failure: the two said in the same words.
func TestAWholeFileNoLineIsAPartOfIsNoChoice(t *testing.T) {
	t.Parallel()
	got := wiringBlock(model.ProjectWiring{
		Lines: []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci", Where: "a step", Place: model.WiringPlace{File: "a.yml"}}},
		Files: []model.WiringFile{{File: "a.yml", Text: "a: 1\n"}, {File: "b.yml", Text: "b: 1\n"}},
	})
	want := []string{"Or save a.yml whole:", "  | a: 1", "Save b.yml whole too:", "  | b: 1"}
	if at := slices.Index(got, want[0]); at < 0 || len(got) < at+len(want) || !slices.Equal(got[at:at+len(want)], want) {
		t.Errorf("the block is %q, want it to hold %q", got, want)
	}
}

// TestAWiringLineTheMaskWouldChangeIsNotGiven: a line to add that holds a
// listed name keeps its label and place, and says in the text's place when it
// comes whole, on the screen and in --json.
//
// Risk: a line with <name> in it is added to a project and does nothing.
func TestAWiringLineTheMaskWouldChangeIsNotGiven(t *testing.T) {
	t.Parallel()
	const list = "/work/private/list.txt"
	for _, more := range [][]string{nil, {"--json"}} {
		args := append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"}, more...)
		j, _ := releasedInit(t, nil, args...)
		j.sc.out.SeedOutside(list, "\\bcheck\\b\n")
		j.p.Config.NamesFile = list
		var out bytes.Buffer
		if more != nil {
			j.p.Stdout = &out
		}
		j.run()
		told := j.told() + out.String()
		for _, want := range []string{"hook", "comes whole when the command runs without that list"} {
			if !strings.Contains(told, want) {
				t.Errorf("%v: no %q in:\n%s", more, want, told)
			}
		}
		if strings.Contains(told, "gragas <name>") || strings.Contains(told, `gragas \u003cname\u003e`) {
			t.Errorf("%v: a changed line is given:\n%s", more, told)
		}
	}
}

// listAfter is an owner's files where the names list is the first of lists at
// its first read, the next at the next, and the last from then on.
type listAfter struct {
	port.Owned
	lists []string
	reads *int
}

func (l listAfter) ReadOwned(string) ([]byte, error) {
	*l.reads++
	return []byte(l.lists[min(*l.reads, len(l.lists))-1]), nil
}

// TestTheWiringIsHeldAndSaidByOneReadOfTheNamesList: the lines to add are held
// back by the list they are then said under, also where the list changes while
// the command runs.
//
// Risk: a line passes the list as it was and is said with <name> in it, which a
// person adds to a project and which does nothing.
func TestTheWiringIsHeldAndSaidByOneReadOfTheNamesList(t *testing.T) {
	t.Parallel()
	const held = "comes whole when the command runs without that list"
	for what, c := range map[string]struct {
		lists []string
		holds bool
	}{
		"a name listed after the first read":    {[]string{"elsewhere\n", "\\bcheck\\b\n"}, false},
		"a name taken out after the first read": {[]string{"\\bcheck\\b\n", "elsewhere\n"}, true},
	} {
		j := newJournal(t, nil, "check")
		reads := 0
		j.p.World.Owned = listAfter{j.p.World.Owned, c.lists, &reads}
		j.p.Config.NamesFile = namesAt()
		s := &session{p: j.p}
		s.holdBelow(func() model.ProjectWiring { return wiringOfTheGolden(t) })
		s.sayBelow()
		said := j.sc.output()
		if reads != 1 || strings.Contains(said, held) != c.holds || strings.Contains(said, "gragas <name>") || !strings.Contains(said, "Add these to the project") || !strings.Contains(said, "names any step still to add") {
			t.Errorf("%s: %d reads:\n%s", what, reads, said)
		}
	}
}

// TestInitHoldsBackALineWithALogin: a line to add that holds a login is not given,
// on the screen and in the document of --json, with a names list and with none,
// and the lines beside it are. Risk: init prints a password a release's plugin
// ships.
func TestInitHoldsBackALineWithALogin(t *testing.T) {
	t.Parallel()
	for _, list := range []string{"", namesAt()} {
		j := newJournal(t, nil, "check")
		reads := 0
		j.p.World.Owned = listAfter{j.p.World.Owned, []string{"elsewhere\n"}, &reads}
		j.p.Config.NamesFile = list
		s := &session{p: j.p}
		s.holdBelow(func() model.ProjectWiring {
			w := wiringOfTheGolden(t)
			w.Lines = append(w.Lines, model.WiringLine{Kind: model.WiringRun, Tool: "vet", Text: "vet --from https://me:zq12pw@host.example/x", Where: "a shell"})
			return w
		})
		s.sayBelow()
		for what, said := range map[string]string{"the screen": j.sc.output(), "the document": fmt.Sprintf("%+v", s.data)} {
			if strings.Contains(said, "zq12pw") || strings.Count(said, "it may hold a login") != 1 || !strings.Contains(said, "$(go tool vet) run") {
				t.Errorf("list %q, %s: want the one line held back and no other:\n%s", list, what, said)
			}
		}
	}
}

// TestInitPrintsNoLineOfAnUnapprovedPlugin: a plugin installed in the project
// and not approved on this machine gives init no line: its tool, which the
// release ships no adapter for, is named as one without, and the run ends as
// it does without the plugin. Planted failure: a line read from the installed
// plugin, or a run that ends on its missing approval.
func TestInitPrintsNoLineOfAnUnapprovedPlugin(t *testing.T) {
	t.Parallel()
	// the tool is named in a row of the plan, which --apply does not print, and
	// in the wiring document, with --apply too
	for name, c := range map[string]struct {
		more  []string
		code  int
		named bool
	}{
		"the plan": {code: exit.Declined, named: true}, "--apply": {more: []string{"--apply"}, code: exit.Done},
		"--apply --json": {more: []string{"--apply", "--json"}, code: exit.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--tools", "unsure"}, c.more...)...)
			p := porttest.NewStandinPlugin()
			p.Facts.Name, p.Facts.Tool, p.OpenErr = "unsure", "unsure", port.ErrNotApproved
			j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: "unsure", Version: "1.0.0"}, p)
			var doc strings.Builder
			if slices.Contains(c.more, "--json") {
				j.p.Stdout = &doc
			}
			if got := j.run(); got != c.code {
				t.Fatalf("exit %d, want %d\n%s", got, c.code, j.told())
			}
			told := j.told() + sayOf(j)
			if strings.Contains(told, "no adapter for unsure") != c.named || strings.Contains(told, "install unsure") || strings.Contains(told, "run unsure") {
				t.Errorf("want no line of unsure, and the tool named as without in the plan:\n%s", told)
			}
			if slices.Contains(c.more, "--json") && !strings.Contains(strings.Join(strings.Fields(doc.String()), ""), `"without":["unsure"]`) {
				t.Errorf("the document does not name unsure as without:\n%s", doc.String())
			}
		})
	}
}

// TestInitNamesTheToolsItsListLeavesOut: with --tools, one line names every
// tool that rules of the parts use and the list does not hold; without the flag,
// or with each of them in it, there is no such line.
//
// Risk: a project wires the tools it named and learns only at its first check
// that a rule needs one more.
func TestInitNamesTheToolsItsListLeavesOut(t *testing.T) {
	t.Parallel()
	// the tool the stand-in's rules use, as its book names it
	_, rest, _ := strings.Cut(demoBundle(t), `"tool": "`)
	used, _, _ := strings.Cut(rest, `"`)
	if used == "" {
		t.Fatal("the stand-in's book names no tool")
	}
	said := "--tools leaves out what rules of these parts use, so no line is printed for: " + used
	for name, c := range map[string]struct {
		tools []string
		times int
	}{
		"another tool alone": {tools: []string{"--tools", "unsure"}, times: 1},
		"the tool named":     {tools: []string{"--tools", used}},
		"no list":            {},
	} {
		j, _ := releasedInit(t, nil, append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:std"}, c.tools...)...)
		j.run()
		if told := j.told() + sayOf(j); strings.Count(told, said) != c.times || strings.Count(told, "--tools leaves out") != c.times {
			t.Errorf("%s: want the line %d times:\n%s", name, c.times, told)
		}
	}
}
