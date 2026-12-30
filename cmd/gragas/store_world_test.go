package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheWorldHoldsTheStoreAdapter: the ports main hands the engine carry a
// Store, so a command that needs one finds it; the adapter answers a load of
// no tables with the rulebook's refusal and not a nil panic.
// Planted failure: world leaves Store out, and the test reads a nil port.
func TestTheWorldHoldsTheStoreAdapter(t *testing.T) {
	t.Parallel()
	p := testWorld(t, nil, config.Config{})
	if p.Store == nil {
		t.Fatal("world: Store = nil, want the adapter")
	}
	if _, err := p.Store.Load(t.Context(), nil, nil, nil, nil); !errors.Is(err, port.ErrRulebookRefused) {
		t.Fatalf("Load of no tables: err = %v, want port.ErrRulebookRefused", err)
	}
}

// TestTheWorldsStoreFillsTheWordTable: every load of the store main
// hands the engine fills the word table.
// Risk: a command searches the words of a rulebook, and the store has none.
func TestTheWorldsStoreFillsTheWordTable(t *testing.T) {
	t.Parallel()
	tables := slices.Concat(contract.Tables(), contract.CopyTables(), contract.LineTables())
	rule := []byte(`{"rule_id":"area.a-rule","statement":"A rule is read.","strength":"must","status":"active","origin":"authored"}` + "\n")
	rb, err := testWorld(t, nil, config.Config{}).Store.Load(t.Context(), tables, nil, nil, []model.StoreFile{{Name: "rules.jsonl", Data: rule}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	got, err := rb.Select(t.Context(), "SELECT occurrences FROM words WHERE item_id = 'area.a-rule' AND word = 'rule'")
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]any{{int64(2)}}; !reflect.DeepEqual(got.Rows, want) {
		t.Errorf("the word table answers %v, want %v", got.Rows, want)
	}
}

// TestATagOfNoRuleIsRefusedByItsKey: the fill of the word table runs before the
// checks, so a row of rule_tags that names no rule, an empty id among them,
// gives it no word, and the load is refused as the rulebook's, by the key.
// Risk: validate ends as a failure of the program, and names no file or key,
// where the rulebook has a row to mend. Planted: the fill reading rule_tags
// without the rules.
func TestATagOfNoRuleIsRefusedByItsKey(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"", "area.no-rule"} {
		files := []model.StoreFile{
			{Name: "dimensions.jsonl", Data: []byte(`{"description":"d","dimension_id":"language","when_missing":"nothing"}` + "\n")},
			{Name: "tags.jsonl", Data: []byte(`{"description":"d","dimension_id":"language","tag_id":"language:go"}` + "\n")},
			{Name: "tag_terms.jsonl", Data: []byte(`{"tag_id":"language:go","term":"golang"}` + "\n")},
			{Name: "rule_tags.jsonl", Data: []byte(`{"rule_id":"` + id + `","tag_id":"language:go"}` + "\n")},
		}
		err := coreapi.ValidateRulebook(t.Context(), testWorld(t, nil, config.Config{}).Store, files)
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "rule_tags(rule_id)") {
			t.Errorf("a tag of the rule %q: err = %v, want the rulebook refused by the key rule_tags(rule_id)", id, err)
		}
	}
}

// TestTheWorldsStoreTakesTheConfiguredMounts is a Bind plant, as the store's
// own: with the temp folder on a disk mounted nosuid, the store main makes
// loads a rulebook once GRAGAS_MOUNTS, or the mounts key, names the disk.
// Risk: every command that loads a rulebook is refused there, with a fix line
// that names the setting the person already set. Planted: main handing the
// store no mounts. checkTakesAToolOnANamedDisk is its second half.
func TestTheWorldsStoreTakesTheConfiguredMounts(t *testing.T) {
	// asked before BindRun: the mount it closes is closed before the look
	configtest.NoOpenFiles(t)
	trusttest.BindRun(t, trusttest.Nosuid, func(entry, dir string) {
		checkTakesAToolOnANamedDisk(t, entry, dir)
		for _, name := range configtest.TempNames(t) {
			t.Setenv(name, dir)
		}
		tables := slices.Concat(contract.Tables(), contract.CopyTables(), contract.LineTables())
		rb, err := testWorld(t, nil, config.Config{Mounts: []string{entry}}).Store.Load(t.Context(), tables, nil, nil, nil)
		if err != nil {
			t.Fatalf("a load with the temp folder on a disk the mounts name: %v", err)
		}
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
}

// checkTakesAToolOnANamedDisk: a check whose git is a program on the disk
// mounted at entry is refused with no mount named, and says why the disk is not
// judged and then, after it, the line that names GRAGAS_MOUNTS; with entry named
// the History of a check runs that git. A whole second check is not run: it
// reads the journal too, whose walk of a named mount wants every folder above
// it to be root's, and in the namespace of this test / is not. The temp folder
// is not yet on the disk, so git is the one name there.
// Risk: a person does what the line says, and git is refused all the same.
// Planted: historyFor handing git no mounts.
func checkTakesAToolOnANamedDisk(t *testing.T, entry, dir string) {
	t.Helper()
	cfg, project, _, commit := tablesProject(t)
	commit()
	onDisk := filepath.Join(dir, "git")
	script, err := fs.ReadFile(os.DirFS("testdata"), "git-on-a-disk.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(onDisk, bytes.Replace(script, []byte("{git}"), []byte(cfg.Settings.Programs.Git), 1), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = onDisk
	_, code, said := loadsOf(t, cfg, project, "check")
	flat := strings.Join(strings.Fields(said), " ")
	why, line := strings.Index(flat, "mounted nosuid"), strings.LastIndex(flat, "GRAGAS_MOUNTS")
	if code == 0 || why < 0 || line < why {
		t.Errorf("a check with git on a nosuid disk, no mounts named: exit %d; want it refused, the disk's words and then the GRAGAS_MOUNTS line\n%s", code, said)
	}
	files := func() error {
		history, err := historyFor(cfg, func(word string) string { return word })("check")
		if err != nil {
			return err
		}
		_, err = history.Files(t.Context(), model.Root(project), "HEAD")
		return err
	}
	if err := files(); err == nil {
		t.Errorf("the history read with git on a nosuid disk, no mounts named, and want it refused")
	}
	cfg.Mounts = []string{entry}
	if err := files(); err != nil {
		t.Errorf("the history with %s named: %v", entry, err)
	}
}
