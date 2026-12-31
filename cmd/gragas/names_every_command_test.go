package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// The names mask over a refused or unread row: every command of the tree, run
// where a row that holds a listed name is refused by the store or does not
// read, says the name on no stream, as text or as JSON. The row stands at HEAD
// and in the working folder, at HEAD alone, in the folder alone, and at the
// merge base, each a test of its own, so no one test holds all their time. A
// command the tree gains and neither table of sayNotEach holds is red, so a new
// one cannot forget. HEAD and the folder together runs check and validate, the
// two that read both; a command that opens no rulebook runs once.
// Risk: a command prints a row's refusal as it came, and the name leaves the
// machine.

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskAtTheMergeBase(t *testing.T) {
	t.Parallel()
	p := namedProject(t)
	// A base the store refuses, under a HEAD that loads.
	p.spoil(t, refusedRows)
	p.commit()
	p.mend(t)
	commitHead(t, p.dir)
	if said := p.sayNot(t, "check"); !strings.Contains(said, "is refused") {
		t.Errorf("check over a refused base says nothing of it:\n%s", said)
	}
	p.sayNot(t, "check", "--sarif")
	// A base whose rows do not read, which no store refused.
	p.spoil(t, unreadTake)
	p.commit()
	p.mend(t)
	commitHead(t, p.dir)
	if said := p.sayNot(t, "check"); !strings.Contains(said, "only a part is taken") {
		t.Errorf("check over a base that does not read says nothing of it:\n%s", said)
	}
}

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskRefusedInHEADAndTheFolder(t *testing.T) {
	t.Parallel()
	sayNotOver(t, badPlace{bad: refusedRows, says: rulesFile, head: true, folder: true})
}

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskRefusedInHEADAlone(t *testing.T) {
	t.Parallel()
	sayNotOver(t, badPlace{bad: refusedRows, says: rulesFile, head: true, folder: false})
}

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskRefusedInTheFolderAlone(t *testing.T) {
	t.Parallel()
	sayNotOver(t, badPlace{bad: refusedRows, says: rulesFile, head: false, folder: true})
}

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskUnreadInHEADAndTheFolder(t *testing.T) {
	t.Parallel()
	sayNotOver(t, badPlace{bad: unreadTake, says: partSaid, head: true, folder: true})
}

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskUnreadInHEADAlone(t *testing.T) {
	t.Parallel()
	sayNotOver(t, badPlace{bad: unreadTake, says: partSaid, head: true, folder: false})
}

func TestNoCommandSaysARefusedRowWithoutTheNamesMaskUnreadInTheFolderAlone(t *testing.T) {
	t.Parallel()
	sayNotOver(t, badPlace{bad: unreadTake, says: partSaid, head: false, folder: true})
}

// What check says of each kind of bad row: the table it refused, or that only
// a part of one that does not read is taken.
const (
	rulesFile = "rules/general.jsonl"
	partSaid  = "only a part is taken"
)

// badPlace is one bad row and where it stands.
type badPlace struct {
	bad          badRow
	says         string
	head, folder bool
}

// sayNotOver runs every command over a project with the bad row of c.
func sayNotOver(t *testing.T, c badPlace) {
	t.Helper()
	p := namedProject(t)
	p.commit()
	if c.head {
		p.spoil(t, c.bad)
		commitHead(t, p.dir)
		p.mend(t)
	}
	if c.folder {
		p.spoil(t, c.bad)
	}
	// HEAD and the folder together runs the commands that open no rulebook,
	// once, over the refused rows, and validate; each other place runs the rest.
	switch {
	case !c.head || !c.folder:
		sayNotEach(t, p, false)
	case c.says == rulesFile:
		sayNotEach(t, p, true)
		p.sayNot(t, "validate")
	default:
		p.sayNot(t, "validate")
	}
	for _, command := range []string{"validate", "check"} {
		p.sayNot(t, command, "--sarif")
	}
	said := p.sayNot(t, "check")
	want := c.says
	if !c.folder {
		want = "HEAD's rulebook could not be read"
	}
	if !strings.Contains(said, want) {
		t.Errorf("check does not say %q:\n%s", want, said)
	}
	// check ends on validate's finding, not on an error of its own after it.
	if code, said := p.run("check"); c.says == rulesFile && c.folder && (code != 1 || strings.Contains(said, "could not be")) {
		t.Errorf("gragas check over refused tables: exit %d, want the finding\n%s", code, said)
	}
}

// sayNotEach runs over p every command of the tree that runs once, or every
// other one.
func sayNotEach(t *testing.T, p named, onceOnly bool) {
	t.Helper()
	const name = listedName
	out := t.TempDir()
	// The arguments each command needs to get as far as it can.
	runs := map[string][]string{
		"gragas baseline": {"base.general.1"}, "gragas bind": {"base.general.1", "ruff", "E1", "--rung", "1", "--run-point", "commit"}, "gragas check": nil, "gragas coverage": nil,
		"gragas explain": {"base.general.1"}, "gragas fetch": nil, "gragas plan": nil, "gragas switch": {name, "2.0.0", "--from", out, "--content-hash", "t2:" + strings.Repeat("0", 64)}, "gragas plugin": nil, "gragas handbook": nil,
		"gragas plugin add": {out}, "gragas plugin approve": {name + "-other"}, "gragas plugin contract": nil,
		"gragas plugin list": nil, "gragas plugin record": {out}, "gragas plugin test": {out},
		"gragas plugin upgrade": {out, "x"}, "gragas preset": nil, "gragas prove": nil,
		"gragas query": {"SELECT * FROM rules"}, "gragas release": {"--releases", out}, "gragas release tag": {out}, "gragas release review": {"no-loops", "--reviewer", "me"}, "gragas rule": nil,
		"gragas rule edit":    {"base.general.1", "--statement", "Say why not."},
		"gragas rule new":     {"--concern", "base.general", "--statement", "Say why.", "--strength", "must"},
		"gragas rule retire":  {"base.general.1"},
		"gragas rule promote": {"base.general.1", "--decision", "none"},
		"gragas rule demote":  {"base.general.1", "--reason", "no source holds"},
		"gragas schema":       {"rules"},
		"gragas status":       nil, "gragas tools": nil,
		"gragas tags": nil, "gragas tags add": {"language:go"}, "gragas tags remove": {"language:go"},
		"gragas source": nil, "gragas decision": nil,
		"gragas source new":      {"--slug", "effective-go", "--source-kind", "guide", "--title", "Effective Go", "--locator", "https://go.dev/doc/effective_go"},
		"gragas decision new":    {"--slug", "wrap", "--title", "Wrap errors", "--text", "The cause is kept.", "--rejected", "return it bare: the step is lost"},
		"gragas decision govern": {"--decision", "wrap", "--setting", "review_days", "--new-value", "180"},
		"gragas upgrade":         nil, "gragas validate": nil, "gragas version": nil,
		"gragas waive":    {"base.general.1", "--reason", "later"},
		"gragas withdraw": {"v1.0.0", "--reason", "wrong"}, "gragas archive": {name},
		"gragas docs":     {"--profile", "docusaurus", "--out"}, // each run adds a folder of its own
		"gragas explorer": {"--packaging", "standalone", "--out"},
		"gragas cache":    nil, "gragas cache list": nil, "gragas cache clear": nil, "gragas contract": nil,
		"gragas contract fields": {"rule"}, "gragas journal": nil, "gragas journal list": nil,
		"gragas journal recover": nil, "gragas journal restore": {"0"}, "gragas init": {"--kind", "rulebook", "--name", "r", "--owner", "me"},
		"gragas leave": nil, "gragas raise": {"base.general.1"}, "gragas verify": nil,
	}
	// The commands that are not run, and why.
	notRun := map[string]string{
		"gragas contract fixture":  "writes the contract's own example documents and opens no rulebook",
		"gragas contract validate": "reads the one document it is given and opens no rulebook",
	}
	// The commands run once, over a bad row in HEAD and the folder, and why.
	const cacheOnly = "lists or removes what is kept beside a run and opens no rulebook"
	const journalOnly = "reads the journal of a command's writes and opens no rulebook"
	once := map[string]string{
		"gragas version":         "says what was built and opens no rulebook",
		"gragas contract":        "lists the contract's documents and opens no rulebook",
		"gragas contract fields": "lists a document's fields and opens no rulebook",
		"gragas plugin contract": "says what a plugin is held to and opens no rulebook",
		"gragas cache":           cacheOnly, "gragas cache list": cacheOnly, "gragas cache clear": cacheOnly,
		"gragas journal": journalOnly, "gragas journal list": journalOnly,
		"gragas journal recover": journalOnly, "gragas journal restore": journalOnly,
	}
	var tree struct {
		Commands []struct{ Path, State string }
	}
	data, err := os.ReadFile("../../docs/command-tree.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &tree); err != nil || len(tree.Commands) == 0 {
		t.Fatalf("the command tree: %d commands, %v", len(tree.Commands), err)
	}

	for _, c := range tree.Commands {
		args, ok := runs[c.Path]
		_, runsOnce := once[c.Path]
		if _, skipped := notRun[c.Path]; skipped || c.State != "built" || ok && runsOnce != onceOnly {
			continue
		}
		if !ok {
			t.Errorf("%s is in neither table: give its arguments here, or why it cannot run", c.Path)
			continue
		}
		if c.Path == "gragas docs" || c.Path == "gragas explorer" {
			// one shared folder would end some runs at its lock, which proves nothing
			args = append(slices.Clone(args), t.TempDir())
		}
		p.sayNot(t, append(strings.Fields(c.Path)[1:], args...)...)
	}
}

// listedName is the name on the list of the names test.
const listedName = "zorbquux"

// badRow writes a row that holds listedName into the rulebook at dir.
type badRow func(t *testing.T, dir string)

// refusedRows breaks a check of the tables, whose finding says the row's id:
// the store's words for a line it could not load say nothing of what it holds.
func refusedRows(t *testing.T, dir string) {
	t.Helper()
	writeIn(t, dir, "rules.jsonl", strings.Replace(readIn(t, dir, "rules.jsonl"), "base.general.1", listedName+".general.x", 1))
}

func unreadTake(t *testing.T, dir string) {
	t.Helper()
	edit(t, dir, "rulebook.json", "{", `{"imports":[{"other_rulebook":"web","version":"1.0.0","content_hash":"t2:`+strings.Repeat("b", 64)+`","takes":["layer:`+listedName+`.general"]}],`)
}

// named is a project of tables whose names list holds listedName.
type named struct {
	cfg    config.Config
	dir    string
	run    func(...string) (int, string)
	commit func()
	rules  string
	// identity is the rulebook.json an import is added to
	identity string
}

func namedProject(t *testing.T) named {
	t.Helper()
	cfg, dir, _, commit := tablesProject(t)
	cfg.NamesFile = filepath.Join(t.TempDir(), "names")
	writeIn(t, filepath.Dir(cfg.NamesFile), "names", listedName+"\n")
	// One store for every command of this project: a command that reads the
	// rows the one before it read gets that load, or its refusal, again, and
	// the load is most of a run's time. A changed byte is another load.
	store := hoststore.Once(hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...))
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	run := func(args ...string) (int, string) {
		t.Helper()
		return ranOver(t.Context(), t, cfg, dir, store, args...)
	}
	return named{cfg: cfg, dir: dir, run: run, commit: commit, rules: readIn(t, dir, "rules.jsonl"), identity: readIn(t, dir, "rulebook.json")}
}

func (p named) spoil(t *testing.T, bad badRow) {
	t.Helper()
	p.mend(t)
	bad(t, p.dir)
}

// mend puts the working folder's rows back, without a commit.
func (p named) mend(t *testing.T) {
	t.Helper()
	writeIn(t, p.dir, "rules.jsonl", p.rules)
	writeIn(t, p.dir, "rulebook.json", p.identity)
}

// sayNot runs one command as text and as JSON and fails where either says the
// listed name.
func (p named) sayNot(t *testing.T, args ...string) string {
	t.Helper()
	var all string
	for _, form := range [][]string{args, append(slices.Clip(args), "--json")} {
		_, said := p.run(form...)
		if strings.Contains(said, listedName+".general") {
			t.Errorf("gragas %v says the listed name:\n%s", form, said)
		}
		all += said
	}
	return all
}
