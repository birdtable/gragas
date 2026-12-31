package root

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// helpVerbs are the commands a help text lists, by the word after "gragas " on
// each example line, in the order printed, with a blank line kept as "".
func helpVerbs(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" && len(out) > 0 && out[len(out)-1] != "":
			out = append(out, "")
		case strings.HasPrefix(line, "gragas "):
			verb := strings.Fields(line)[1]
			if len(out) == 0 || out[len(out)-1] != verb {
				out = append(out, verb)
			}
		}
	}
	return out
}

// hasVerb is whether want is one of verbs.
func hasVerb(verbs []string, want string) bool { return slices.Contains(verbs, want) }

// projectVerbs are the commands a project's help must name.
func projectVerbs() []string {
	return []string{"init", "status", "explain", "check", "waive", "baseline", "upgrade", "switch", "preset", "leave", "fetch"}
}

// rulebookVerbs are the commands a rulebook's help must name.
func rulebookVerbs() []string {
	return []string{"prove", "release", "archive", "withdraw"}
}

// TestHelpInAProjectListsTheProjectsCommandsAndNotTheRulebooks: in a project
// the root's help names init, status, explain, check, waive, baseline, upgrade,
// switch, preset, leave and fetch, and none of prove, release, archive or withdraw.
// Risk: help that prints the whole tree where a project only needs its own.
func TestHelpInAProjectListsTheProjectsCommandsAndNotTheRulebooks(t *testing.T) {
	t.Parallel()
	got := helpVerbs(helpCommands(commands(), PlaceProject, false))
	for _, v := range projectVerbs() {
		if !hasVerb(got, v) {
			t.Errorf("project help does not name %s: %v", v, got)
		}
	}
	for _, v := range rulebookVerbs() {
		if hasVerb(got, v) {
			t.Errorf("project help names %s, a rulebook command: %v", v, got)
		}
	}
}

// TestHelpInARulebookNamesTheRulebooksCommands: in a rulebook help names rule,
// term, source, decision, bind and prove.
func TestHelpInARulebookNamesTheRulebooksCommands(t *testing.T) {
	t.Parallel()
	got := helpVerbs(helpCommands(commands(), PlaceRulebook, false))
	for _, v := range rulebookVerbs() {
		if !hasVerb(got, v) {
			t.Errorf("rulebook help does not name %s: %v", v, got)
		}
	}
	for _, v := range []string{"status", "waive", "baseline"} {
		if hasVerb(got, v) {
			t.Errorf("rulebook help names %s, a project command: %v", v, got)
		}
	}
}

// TestHelpInARepositoryThatIsBothShowsBothGroupsRulebookFirst: the rulebook's
// commands lead, a blank line ends them, and the project's follow.
func TestHelpInARepositoryThatIsBothShowsBothGroupsRulebookFirst(t *testing.T) {
	t.Parallel()
	got := helpVerbs(helpCommands(commands(), PlaceBoth, false))
	blank := -1
	for i, v := range got {
		if v == "" {
			blank = i
			break
		}
	}
	if blank < 0 {
		t.Fatalf("no break between the two groups: %v", got)
	}
	first, second := got[:blank], got[blank+1:]
	if !hasVerb(first, "prove") || !hasVerb(first, "release") {
		t.Errorf("the first group is not the rulebook's: %v", first)
	}
	if !hasVerb(second, "status") || !hasVerb(second, "waive") || hasVerb(second, "prove") {
		t.Errorf("the second group is not the project's: %v", second)
	}
}

// TestHelpInNeitherListsEveryCommand: outside a project and a rulebook help is
// the full list.
func TestHelpInNeitherListsEveryCommand(t *testing.T) {
	t.Parallel()
	got := helpVerbs(helpCommands(commands(), PlaceNeither, false))
	for _, v := range append(projectVerbs(), rulebookVerbs()...) {
		if !hasVerb(got, v) {
			t.Errorf("the full list does not name %s: %v", v, got)
		}
	}
}

// TestHelpWithAllInAProjectNamesTheRulebooksCommandsToo: the root flag --all,
// run through the program in a folder that holds a pin.
func TestHelpWithAllInAProjectNamesTheRulebooksCommandsToo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		rule bool
	}{
		{"without all", []string{"--help"}, false},
		{"with all", []string{"--help", "--all"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, out := process(t, world(t), tc.args...)
			p, sc := attach(t, p)
			sc.out.Seed(".", map[string]string{".gragas/pin.json": "x"})
			if code := Execute(t.Context(), p); code != exit.Done {
				t.Fatalf("exit %d, want done", code)
			}
			got := helpVerbs(out.String())
			if !hasVerb(got, "status") {
				t.Errorf("help does not name status: %v", got)
			}
			if hasVerb(got, "prove") != tc.rule {
				t.Errorf("help names prove = %v, want %v: %v", hasVerb(got, "prove"), tc.rule, got)
			}
		})
	}
}

// TestFlagsWithNoCommandAreTheRootsHelpToo: gragas --plain, with nobody to
// ask, prints the root's help, so it is narrowed to the place as a bare gragas
// is; a command after the flags is not the root's help.
// Risk: help for flags alone that lists every command in a project.
func TestFlagsWithNoCommandAreTheRootsHelpToo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		args  []string
		asked bool
	}{
		{"no args", nil, true},
		{"a flag alone", []string{"--plain"}, true},
		{"a flag with a value alone", []string{"--config", "x.yaml"}, true},
		{"help flag", []string{"--help"}, true},
		{"the help command", []string{"help"}, true},
		{"a command", []string{"status"}, false},
		{"a flag then a command", []string{"--plain", "status"}, false},
		{"a flag value is no command", []string{"--config", "x.yaml", "status"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, asked := rootHelpAsked(t.Context(), tc.args, outputFlags); asked != tc.asked {
				t.Errorf("rootHelpAsked(%v) = %v, want %v", tc.args, asked, tc.asked)
			}
		})
	}
	p, out := process(t, world(t), "--plain")
	p, sc := attach(t, p)
	sc.out.Seed(".", map[string]string{".gragas/pin.json": "x"})
	Execute(t.Context(), p)
	if got := helpVerbs(out.String()); !hasVerb(got, "status") || hasVerb(got, "prove") {
		t.Errorf("gragas --plain in a project lists %v, want the project's commands only", got)
	}
}

// TestHelpAsJSONListsTheCommandsOfThePlace: under --json the root's commands
// are those that run here, and every command with --all.
func TestHelpAsJSONListsTheCommandsOfThePlace(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		rule bool
	}{
		{"project", []string{"--help", "--json"}, false},
		{"project with all", []string{"--help", "--all", "--json"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, out := process(t, world(t), tc.args...)
			p, sc := attach(t, p)
			sc.out.Seed(".", map[string]string{".gragas/pin.json": "x"})
			Execute(t.Context(), p)
			var doc struct {
				Commands []struct{ Name string } `json:"commands"`
			}
			if err := json.Unmarshal([]byte(out.String()), &doc); err != nil {
				t.Fatalf("the answer is no JSON: %v\n%s", err, out.String())
			}
			var names []string
			for _, c := range doc.Commands {
				names = append(names, c.Name)
			}
			if hasVerb(names, "prove") != tc.rule || !hasVerb(names, "status") {
				t.Errorf("commands = %v, want rule listed = %v and status listed", names, tc.rule)
			}
		})
	}
}

// noLocate is a tree that cannot look above the working folder.
type noLocate struct{ port.Tree }

func (noLocate) Locate(string, string) (model.Root, error) {
	return "", errors.New("the folder above cannot be read")
}

// offered is a terminal that keeps the values of the menu it was handed.
type offered struct {
	port.Terminal
	values *[]string
}

func (o offered) Pick(_ string, choices []model.Choice, _ string) (string, model.PickOutcome) {
	for _, c := range choices {
		*o.values = append(*o.values, c.Value)
	}
	return "", model.PickBackedOut
}

// TestAPinAboveTheFolderCountsForHelpAndTheMenu: in a subfolder of a project
// the place is the project's, as check finds that pin, and beside a rulebook it
// is both. A pin above the repository is another project's, and one that cannot
// be looked for counts as none.
// Risk: help in a project's subfolder that lists every command, where check
// reads the project.
func TestAPinAboveTheFolderCountsForHelpAndTheMenu(t *testing.T) {
	t.Parallel()
	top := map[string]string{".git": gitFile, pinPath: pinBody}
	for _, tc := range []struct {
		name  string
		roots map[string]map[string]string
		blind bool
		want  Place
	}{
		{"a pin above", map[string]map[string]string{"/w/repo": top, "/w/repo/sub": nil}, false, PlaceProject},
		{"a pin above a rulebook", map[string]map[string]string{"/w/repo": top, "/w/repo/sub": {"rulebook.jsonl": "x"}}, false, PlaceBoth},
		{"a pin above the repository", map[string]map[string]string{"/w/repo": {pinPath: pinBody}, "/w/repo/sub": {".git": gitFile}}, false, PlaceNeither},
		{"no pin", map[string]map[string]string{"/w/repo": {".git": gitFile}, "/w/repo/sub": nil}, false, PlaceNeither},
		{"a pin that cannot be looked for", map[string]map[string]string{"/w/repo": top, "/w/repo/sub": nil}, true, PlaceNeither},
		{"a pin that cannot be looked for, above a rulebook", map[string]map[string]string{"/w/repo": top, "/w/repo/sub": {"rulebook.jsonl": "x"}}, true, PlaceRulebook},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := joined(t, "/w/repo/sub", tc.roots).s
			if tc.blind {
				s.p.World.Tree = noLocate{s.p.World.Tree}
			}
			if got := s.place(t.Context()); got != tc.want {
				t.Errorf("place = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestHelpAndTheMenuBelowAPinAreTheProjects: help, help as JSON and the menu,
// each run in a subfolder of a project, offer the project's commands.
// Risk: one of the three still reads the folder alone.
func TestHelpAndTheMenuBelowAPinAreTheProjects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, with, without string
		args                []string
		asking              bool
	}{
		{name: "help", args: []string{"--help"}, with: "gragas status", without: "gragas prove"},
		{name: "help as JSON", args: []string{"--help", "--json"}, with: `"name":"status"`, without: `"name":"prove"`},
		{name: "the menu", args: []string{}, asking: true, with: "check", without: "prove"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, out := process(t, world(t), tc.args...)
			p, sc := attach(t, p)
			sc.out.SeedTerminal(porttest.Term{Asking: tc.asking})
			sc.out.Seed("/w/repo", map[string]string{".git": gitFile, pinPath: pinBody})
			sc.out.Seed("/w/repo/sub", nil)
			var menu []string
			p.World.Tree = inFolder{p.World.Tree, "/w/repo/sub"}
			p.World.Terminal = offered{p.World.Terminal, &menu}
			if code := Execute(t.Context(), p); code != exit.Done {
				t.Fatalf("exit %d, want done", code)
			}
			got := strings.ReplaceAll(out.String(), `": "`, `":"`) + strings.Join(menu, " ")
			if !strings.Contains(got, tc.with) || strings.Contains(got, tc.without) {
				t.Errorf("want %q and not %q in\n%s", tc.with, tc.without, got)
			}
		})
	}
}

// TestTheCommandTreeCarriesEveryCommandsContext: each command of the tree
// file has a context, one of the four words, and the word is the registry's.
func TestTheCommandTreeCarriesEveryCommandsContext(t *testing.T) {
	t.Parallel()
	data, err := treeFile(commands(), tree(t))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Commands []struct{ Path, Context string }
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Commands) == 0 {
		t.Fatal("the tree file has no commands")
	}
	want := map[string]string{"gragas status": "project", "gragas prove": "rulebook", "gragas explain": "both", "gragas init": "anywhere"}
	for _, c := range doc.Commands {
		switch c.Context {
		case "rulebook", "project", "both", "anywhere":
		default:
			t.Errorf("%s has context %q", c.Path, c.Context)
		}
		if w, ok := want[c.Path]; ok && w != c.Context {
			t.Errorf("%s has context %q, want %q", c.Path, c.Context, w)
		}
		delete(want, c.Path)
	}
	for path := range want {
		t.Errorf("%s is not in the tree file", path)
	}
}
