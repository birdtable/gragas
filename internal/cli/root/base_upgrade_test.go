package root

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFolderThatIsBothSaysWhichMoves: with a rulebook.json and a project's pin
// in one folder, plan and upgrade with no subject are refused as usage, the
// refusal names both lines, and nothing is written.
// Risk: a run moves the one the person did not mean.
func TestAFolderThatIsBothSaysWhichMoves(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"plan", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			j := inFolderOf(t, map[string]string{pinPath: pinBody}, "rulebook.json", command)
			code := j.run()
			said := j.told() + sayOf(j)
			for _, want := range []string{"gragas " + command + " rulebook", "gragas " + command + " project"} {
				if code != exit.Usage || !strings.Contains(said, want) {
					t.Errorf("exit %d, want usage, naming %q\n%s", code, want, said)
				}
			}
			if j.file(pinPath) != pinBody || j.has(".gragas/lock.json") {
				t.Error("the run wrote into the folder")
			}
		})
	}
}

// TestARulebookWithNoBaseEndsDone: in a rulebook's folder with no base, plan and
// upgrade say so and end done.
// Risk: the run goes the project's way, and ends not ready for want of a pin.
func TestARulebookWithNoBaseEndsDone(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"plan", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			j := inFolderOf(t, map[string]string{"rulebook.json": `{"name":"own"}` + "\n"}, "notes.txt", command)
			code := j.run()
			if said := j.told() + sayOf(j); code != exit.Done || !strings.Contains(said, "names no base") {
				t.Errorf("exit %d, want done, saying the rulebook names no base\n%s", code, said)
			}
		})
	}
}

// TestABasesMoveRefusesAProjectsFlags: a flag that speaks of a project's pin is
// refused as usage, by its name, where a rulebook's base moves, and nothing is
// written.
// Risk: the run drops what the person asked, and moves something else.
func TestABasesMoveRefusesAProjectsFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"plan", "--rulebook", "own"},
		{"upgrade", "--rulebook", "own"},
		{"upgrade", "--prefer", "own"},
		{"upgrade", "--choose", "own:a-rule"},
		{"upgrade", "--publisher", "someone"},
		{"upgrade", "--unread", "own"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			t.Parallel()
			const book = `{"name":"own"}` + "\n"
			j := inFolderOf(t, map[string]string{"rulebook.json": book}, "notes.txt", args...)
			code := j.run()
			if said := j.told() + sayOf(j); code != exit.Usage || !strings.Contains(said, args[1]+" is for a project") {
				t.Errorf("exit %d, want usage, saying %s is for a project\n%s", code, args[1], said)
			}
			got, _ := j.sc.out.File(".", "rulebook.json")
			if _, recorded := j.sc.out.File(".", "history.jsonl"); got != book || recorded {
				t.Errorf("the refused run wrote: the rulebook holds %q, a history is there: %t", got, recorded)
			}
		})
	}
}

// TestTheSubjectIsFoundAsGragasFindsARulebookAndAPin: plan and upgrade find the
// rulebook as the move does and the pin as the project's commands do, in the
// folder, below it and above it. A rulebook with no base ends done once found.
// Risk: the base moves where a project was meant, or the other way, unasked.
func TestTheSubjectIsFoundAsGragasFindsARulebookAndAPin(t *testing.T) {
	t.Parallel()
	const none, book, both = "none", "names no base", "both a rulebook and a project"
	own := `{"name":"own"}`
	cases := map[string]struct {
		above, here map[string]string
		says        string
	}{
		"a rulebook alone":                 {here: map[string]string{"rulebook.json": own}, says: book},
		"a rulebook below":                 {here: map[string]string{"book/rulebook.json": own}, says: book},
		"a rulebook a folder up":           {above: map[string]string{"rulebook.json": own}, says: book},
		"a pin alone":                      {here: map[string]string{pinPath: pinBody}, says: none},
		"both":                             {here: map[string]string{"rulebook.json": own, pinPath: pinBody}, says: both},
		"a rulebook below, beside the pin": {here: map[string]string{"book/rulebook.json": own, pinPath: pinBody}, says: both},
		"the pin a folder up":              {above: map[string]string{pinPath: pinBody}, here: map[string]string{"rulebook.json": own}, says: both},
		"the rulebook a folder up":         {above: map[string]string{"rulebook.json": own}, here: map[string]string{pinPath: pinBody}, says: both},
	}
	for name, at := range cases {
		for _, command := range []string{"plan", "upgrade"} {
			t.Run(command+", "+name, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, nil)
				top := map[string]string{".git": gitFile}
				if at.above == nil {
					maps.Copy(top, at.here)
				}
				maps.Copy(top, at.above)
				// a named top folder, as a repository's is: "." is the start of no other's name
				j.sc.out.Seed("repo", top)
				stand := "repo"
				if at.above != nil {
					stand = "repo/sub"
					j.sc.out.Seed(stand, at.here)
				}
				if err := j.p.World.Tree.(stander).Stand(stand); err != nil {
					t.Fatal(err)
				}
				j.p.Args = []string{command}
				code := j.run()
				said := inOneLine(j.told() + sayOf(j))
				switch at.says {
				case book:
					if code != exit.Done || !strings.Contains(said, book) {
						t.Errorf("exit %d, want done, %q\n%s", code, book, said)
					}
				case both:
					if code != exit.Usage || !strings.Contains(said, both) {
						t.Errorf("exit %d, want usage, %q\n%s", code, both, said)
					}
				default:
					if strings.Contains(said, book) || strings.Contains(said, both) {
						t.Errorf("a project's folder is taken for a rulebook:\n%s", said)
					}
				}
			})
		}
	}
}

// companyBase is where the base of companyBook comes from.
const companyBase = "https://example.test/company/rules.git"

// companyBook seeds two releases of a base, 0.9.0 and 0.10.0, and answers the
// files of a rulebook on the older one, under book/, and the fingerprint of the
// newer.
func companyBook(j *journalProcess) (files map[string]string, hash string) {
	release := func(version, statement string) map[string]string {
		b := statedBook()
		b.Identity.Name, b.Identity.Version, b.Rules[0].Statement = "company", version, statement
		return bookTables("", b)
	}
	old, next := release("0.9.0", "Wrap an error."), release("0.10.0", "Wrap every error.")
	j.sc.out.ReadTables(coreapi.LoadQueries())
	j.sc.out.SeedAnnotatedRelease(companyBase, "v0.9.0", "company", old)
	hash = j.sc.out.SeedAnnotatedRelease(companyBase, "v0.10.0", "company", next)
	j.sc.out.CommitTip(companyBase, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
	own := statedBook()
	own.Identity.Name, own.Rules = "own", nil
	files = bookTables("book/", own)
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], "{",
		`{"base":{"name":"company","version":"0.9.0","source":"`+companyBase+`","fingerprint":"`+porttest.TreeSum(old)+`"},`, 1)
	return files, hash
}

// appliedLine is the line of said that types gragas upgrade with --apply.
func appliedLine(t *testing.T, said string) []string {
	t.Helper()
	for line := range strings.Lines(said) {
		if at := strings.Index(line, "gragas upgrade "); at >= 0 && strings.Contains(line, "--apply") {
			return strings.Fields(strings.ReplaceAll(line[at:], "'", ""))[1:]
		}
	}
	t.Fatalf("no line to apply is printed:\n%s", said)
	return nil
}

// typedLine is the last line of said that types gragas upgrade, as its words
// after gragas.
func typedLine(t *testing.T, said string) []string {
	t.Helper()
	var out []string
	for line := range strings.Lines(said) {
		if words := strings.Fields(strings.ReplaceAll(line, "'", "")); len(words) > 2 && words[0] == "gragas" && words[1] == "upgrade" {
			out = words[1:]
		}
	}
	if out == nil {
		t.Fatalf("no line to type is printed:\n%s", said)
	}
	return out
}

// TestUpgradeMovesABaseThroughTheCommandLine: upgrade in a rulebook below the
// folder, without --apply, with it, and with --to.
// Risk: the command line reaches the move in no way a person types it.
func TestUpgradeMovesABaseThroughTheCommandLine(t *testing.T) {
	t.Parallel()
	for name, to := range map[string][]string{"the newest": nil, "with --to": {"--to", "0.10.0"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil)
			files, hash := companyBook(j)
			files[".git"] = gitFile
			j.sc.out.Seed(".", files)
			was := j.file("book/rulebook.json")
			args := append([]string{"upgrade", "--content-hash", hash}, to...)
			j.p.Args = args
			j.run()
			said := j.told() + sayOf(j)
			if got := j.file("book/rulebook.json"); got != was {
				t.Fatalf("without --apply the base moved:\n%s\n%s", got, said)
			}
			runs(t, j, exit.Done, append(args, "--apply")...)
			if got := j.file("book/rulebook.json"); !strings.Contains(got, `"version":"0.10.0"`) && !strings.Contains(got, `"version": "0.10.0"`) {
				t.Errorf("rulebook.json after the yes:\n%s", got)
			}
		})
	}
}

// TestAPrintedLineOfAFolderThatIsBothCarriesTheSubject: each line a rulebook's
// move prints in a folder that is both says which moves, and runs as printed.
// Risk: the line a person is told to type is refused as usage.
func TestAPrintedLineOfAFolderThatIsBothCarriesTheSubject(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args   []string
		hash   bool
		prints string
	}{
		"upgrade, no fingerprint": {args: []string{"upgrade", "rulebook"}, prints: "gragas upgrade rulebook --to 0.10.0 --content-hash"},
		"upgrade":                 {args: []string{"upgrade", "rulebook"}, hash: true, prints: "gragas upgrade rulebook"},
		"plan":                    {args: []string{"plan", "rulebook"}, prints: "gragas upgrade rulebook --to 0.10.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil)
			files, hash := companyBook(j)
			files[".git"], files[pinPath] = gitFile, pinBody
			j.sc.out.Seed(".", files)
			args := c.args
			if c.hash {
				args = append(args, "--content-hash", hash)
			}
			j.p.Args = args
			j.run()
			said := j.told() + sayOf(j)
			if !strings.Contains(inOneLine(said), c.prints) {
				t.Fatalf("want %q printed:\n%s", c.prints, said)
			}
			if c.hash {
				line := appliedLine(t, said)
				if len(line) < 2 || line[1] != "rulebook" {
					t.Fatalf("the line to apply is %q:\n%s", line, said)
				}
				runs(t, j, exit.Done, line...)
				return
			}
			// the line that names no --apply runs as printed, and is not usage
			line := typedLine(t, said)
			j.p.Args = line
			if code := j.run(); code == exit.Usage {
				t.Errorf("%q is usage:\n%s", line, j.told()+sayOf(j))
			}
		})
	}
}

// TestAPrintedLineOfAProjectsUpgradeCarriesTheSubject is the project's side of
// the folder that is both.
func TestAPrintedLineOfAProjectsUpgradeCarriesTheSubject(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:std", "--apply")
	runs(t, j, exit.Done, j.p.Args...)
	next := strings.Replace(demoBundle(t), `"version": "0.9.0"`, `"version": "1.1.0"`, 1)
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: releaseFile(next)})
	// Seed replaces the folder, so the project's files are read first
	both := map[string]string{".git": gitFile, "book/rulebook.json": `{"name":"own"}`}
	for _, p := range []string{pinPath, ".gragas/lock.json", ".gragas/history.jsonl", ".gragas/.gitignore", ".gragas/.gitattributes"} {
		if data, ok := j.sc.out.File(j.root, p); ok {
			both[p] = data
		}
	}
	j.sc.out.Seed(string(j.root), both)
	// no commit to compare with: the plan is of the release named
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Bases: map[[2]string]string{{"HEAD", "HEAD"}: ""}})
	planned := runs(t, j, exit.Done, "plan", "project", "--to", "1.1.0")
	if shown := typedLine(t, planned); shown[1] != "project" {
		t.Errorf("plan's line is %q:\n%s", shown, planned)
	}
	said := runs(t, j, exit.Declined, "upgrade", "project")
	line := appliedLine(t, said)
	if len(line) < 2 || line[1] != "project" {
		t.Fatalf("the line to apply is %q:\n%s", line, said)
	}
	runs(t, j, exit.Done, line...)
}

// TestAnInstalledRulebookIsNotTheOneAProjectMoves: a project with a rulebook a
// package manager placed, one or two of them, and none of its own moves as a
// project.
// Risk: the installed package makes the folder a rulebook too.
func TestAnInstalledRulebookIsNotTheOneAProjectMoves(t *testing.T) {
	t.Parallel()
	for name, installed := range map[string][]string{
		"one": {"node_modules/@example/rulebook/rulebook.json"},
		"two": {"node_modules/@example/rulebook/rulebook.json", "node_modules/@example/other/rulebook.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:std", "--apply")
			runs(t, j, exit.Done, j.p.Args...)
			next := strings.Replace(demoBundle(t), `"version": "0.9.0"`, `"version": "1.1.0"`, 1)
			j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: releaseFile(next)})
			files := map[string]string{".git": gitFile}
			for _, p := range []string{pinPath, ".gragas/lock.json", ".gragas/history.jsonl", ".gragas/.gitignore", ".gragas/.gitattributes"} {
				if data, ok := j.sc.out.File(j.root, p); ok {
					files[p] = data
				}
			}
			for _, p := range installed {
				files[p] = `{"name":"installed"}`
			}
			j.sc.out.Seed(string(j.root), files)
			said := runs(t, j, exit.Declined, "upgrade")
			runs(t, j, exit.Done, appliedLine(t, said)...)
			if lock := j.file(".gragas/lock.json"); !strings.Contains(lock, `"version":"1.1.0"`) {
				t.Errorf("the project did not move:\n%s", lock)
			}
		})
	}
}

// TestARulebookMovesItsOwnBaseBesideAnInstalledOne: the rulebook's own lies
// deeper than the installed one, and is the one read and written.
// Risk: the move writes a package the package manager placed.
func TestARulebookMovesItsOwnBaseBesideAnInstalledOne(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil)
	book, hash := companyBook(j)
	// the installed one is less deep than the rulebook's own
	const installed = "node_modules/x/rulebook.json"
	moved := map[string]string{".git": gitFile, installed: book["book/rulebook.json"]}
	for name, data := range book {
		moved["a/b/c/"+strings.TrimPrefix(name, "book/")] = data
	}
	j.sc.out.Seed(".", moved)
	runs(t, j, exit.Done, "upgrade", "--content-hash", hash, "--apply")
	if got := j.file("a/b/c/rulebook.json"); !strings.Contains(got, "0.10.0") {
		t.Errorf("the rulebook's own did not move:\n%s", got)
	}
	if got := j.file(installed); got != moved[installed] {
		t.Errorf("the installed rulebook changed:\n%s", got)
	}
}

// TestCheckDoesNotPassOnARulebookUnderVendor: a repository whose only rulebook
// lies under vendor holds none.
// Risk: check ends done over a book that is another's.
func TestCheckDoesNotPassOnARulebookUnderVendor(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil)
	j.sc.out.ReadTables(coreapi.LoadQueries())
	files := provedFiles("vendor/x/", "")
	files[".git"] = gitFile
	j.sc.out.Seed(".", files)
	// a merge base that holds the same, so that nothing but the book is amiss
	const at = "1111111111111111111111111111111111111111"
	delete(files, ".git")
	j.sc.out.SeedRepo(j.root, porttest.Repo{
		Who:   &model.Identity{Name: "A Person", Email: "a@example.test"},
		Heads: map[string]porttest.Rev{"origin/main": {Commit: at, Files: files}, "HEAD": {Commit: at, Files: files}},
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: at, {"HEAD", "HEAD"}: at},
		Index: files,
	})
	j.p.Config.BaseRef = "origin/main"
	j.p.Args = []string{"check"}
	code := j.run()
	if code == exit.Done {
		t.Errorf("check ended done:\n%s%s", j.told(), sayOf(j))
	}
}

// TestARulebookMovesFromAFolderBelowIts: run in a folder below the rulebook's,
// the move writes the rulebook above.
// Risk: the move writes a new file where the person stands.
func TestARulebookMovesFromAFolderBelowIts(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil)
	book, hash := companyBook(j)
	top := map[string]string{".git": gitFile}
	for name, data := range book {
		top[strings.TrimPrefix(name, "book/")] = data
	}
	j.sc.out.Seed("repo", top)
	j.sc.out.Seed("repo/sub", map[string]string{"notes.txt": "x\n"})
	if err := j.p.World.Tree.(stander).Stand("repo/sub"); err != nil {
		t.Fatal(err)
	}
	runs(t, j, exit.Done, "upgrade", "--content-hash", hash, "--apply")
	if got, _ := j.sc.out.File("repo", "rulebook.json"); !strings.Contains(got, "0.10.0") {
		t.Errorf("the rulebook above did not move:\n%s", got)
	}
	if got, ok := j.sc.out.File("repo", "history.jsonl"); !ok || !strings.Contains(got, `"kind":"upgrade"`) {
		t.Errorf("the history beside it has no line:\n%s", got)
	}
	if _, ok := j.sc.out.File("repo/sub", "rulebook.json"); ok {
		t.Error("a rulebook.json was written where the run stands")
	}
}

// TestAMoveKeepsALineOnARetiredRule: the yes goes through over a skip of a rule
// the new release retires, and the line is as it was.
// Risk: the move is stopped, or takes a person's line out.
func TestAMoveKeepsALineOnARetiredRule(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil)
	files, _ := companyBook(j)
	retired := statedBook()
	retired.Identity.Name, retired.Identity.Version, retired.Rules[0].Status = "company", "0.11.0", model.Retired
	hash := j.sc.out.SeedAnnotatedRelease(companyBase, "v0.11.0", "company", bookTables("", retired))
	line := `"skip":[{"rule":"` + string(retired.Rules[0].ID) + `","reason":"ours differs"}]`
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], "{", "{"+line+",", 1)
	files[".git"] = gitFile
	j.sc.out.Seed(".", files)
	shown := runs(t, j, exit.Declined, "upgrade", "--content-hash", hash)
	said := runs(t, j, exit.Done, "upgrade", "--content-hash", hash, "--apply")
	if !strings.Contains(inOneLine(shown), "its rule is retired in 0.11.0") {
		t.Errorf("the line is not named:\n%s\n%s", shown, said)
	}
	if got := j.file("book/rulebook.json"); !strings.Contains(got, line) || !strings.Contains(got, "0.11.0") {
		t.Errorf("rulebook.json after the yes:\n%s", got)
	}
}
