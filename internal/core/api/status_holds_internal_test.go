package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestStatusShowsNoNumberForAHoldsFileThatIsOld: the counts a check wrote are
// read back while the release, the lock and each file they were judged by are
// as they were. Planted failure: a number shown for a project that has moved.
func TestStatusShowsNoNumberForAHoldsFileThatIsOld(t *testing.T) {
	t.Parallel()
	const dir = "../../host/assets/contract/schema/v3"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(path.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		schemas[contract.SchemaDir+"/v3/"+e.Name()] = string(b)
	}
	files := ProjectNames{Holds: ".gragas/holds.json", Lock: ".gragas/lock.json", Waivers: ".gragas/waivers.jsonl", Checks: ".gragas/checks.json"}
	for name, c := range map[string]struct {
		change map[string]string
		pinned string
		want   string
	}{
		"nothing moved":            {},
		"another release":          {pinned: "1.3.0", want: holdsOtherRelease},
		"the pin changed":          {change: map[string]string{".gragas/pin.json": "{ }\n"}, want: holdsChanged},
		"the lock changed":         {change: map[string]string{".gragas/lock.json": "{ }\n"}, want: holdsChanged},
		"the checks are new":       {change: map[string]string{".gragas/checks.json": "{}\n"}, want: holdsChanged},
		"a tool's config changed":  {change: map[string]string{".linter.yml": "off\n"}, want: holdsChanged},
		"the file is not a record": {change: map[string]string{".gragas/holds.json": "{\n"}, want: holdsUnread},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedSchemas("v3/document-holds.schema.json")
			w.SeedAssets(schemas)
			before := map[string]string{".gragas/pin.json": "{}\n", ".gragas/lock.json": "{}\n", ".linter.yml": "on\n"}
			root := w.Seed("proj", before)
			p := w.Ports()
			l := project.Loaded{Root: root, PinPath: ".gragas/pin.json",
				Pin: model.Pin{Rulebook: "fixture-base", Version: "1.2.0"}}
			if got := statusHolds(p, l, files, p.Schema, model.Book{}, asIs); got.Counts != nil || got.Reason != holdsNone {
				t.Fatalf("with no file: %+v", got)
			}
			record := model.HoldsRecord{Format: 3, Rulebook: "fixture-base", Version: "1.2.0", Held: 2, Half: 1, Reader: 1,
				Open: []model.OpenRuleRecord{{Rule: "go.errors.2", Why: whyOff}}, Waivers: []model.WaivedRule{},
				LeftOut: []model.LeftOutRule{{Rule: "go.errors.3", Path: "."}}, Required: &model.RequiredHolds{CanFail: 2, NoCheck: 1}}
			read := newHeldInputs(p, l, files)
			read.note(".linter.yml")
			if err := writeHolds(p, l, files, record, read); err != nil {
				t.Fatal(err)
			}
			for file, text := range c.change {
				if err := p.Writer.Replace(root, file, []byte(text)); err != nil {
					t.Fatal(err)
				}
			}
			if c.pinned != "" {
				l.Pin.Version = c.pinned
			}
			book := model.Book{Rules: []model.Rule{{ID: "go.errors.2", Strength: model.Must}, {ID: "go.errors.3", Strength: model.Should}}}
			got := statusHolds(p, l, files, p.Schema, book, asIs)
			if got.Reason != c.want {
				t.Fatalf("reason = %q, want %q", got.Reason, c.want)
			}
			if c.want != "" {
				if got.Counts != nil {
					t.Errorf("a number for an old file: %+v", got.Counts)
				}
				return
			}
			if n := got.Counts; n == nil || n.Held != 2 || n.Half != 1 || n.Reader != 1 || len(n.Open) != 1 || n.Open[0].Rule != "go.errors.2" {
				t.Fatalf("counts = %+v", got.Counts)
			}
			if n := got.Counts; n.Required == nil || *n.Required != *record.Required || n.Open[0].Strength != model.Must || len(n.LeftOut) != 1 || n.LeftOut[0].Strength != model.Should {
				t.Errorf("required %+v, open %+v, left out %+v", n.Required, n.Open, n.LeftOut)
			}
		})
	}
}

// TestStatusReadsABoundedNumberOfTheFilesARecordNames: the record is the
// project's, so one that names more files than a check writes, or a file past
// the bound, gives no number though every digest in it is right. Planted
// failure: status reads whatever the file names.
func TestStatusReadsABoundedNumberOfTheFilesARecordNames(t *testing.T) {
	t.Parallel()
	const dir = "../../host/assets/contract/schema/v3"
	schema, err := os.ReadFile(path.Join(dir, "document-holds.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	common, err := os.ReadFile(path.Join(dir, "common.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	many := make([]string, maxJudgedFiles+1)
	for i := range many {
		many[i] = fmt.Sprintf("f%05d", i)
	}
	big := strings.Repeat("x", maxJudgedBytes+1)
	for name, c := range map[string]struct {
		named []string
		sums  []model.JudgedBy
	}{
		"too many files": {named: many},
		"a file too big": {sums: []model.JudgedBy{{Path: "big", Digest: digest.Prefixed([]byte(big))}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedSchemas("v3/document-holds.schema.json")
			w.SeedAssets(map[string]string{contract.SchemaDir + "/v3/document-holds.schema.json": string(schema),
				contract.SchemaDir + "/v3/common.schema.json": string(common)})
			root := w.Seed("proj", map[string]string{".gragas/pin.json": "{}\n", "big": big})
			p := w.Ports()
			l := project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "fixture-base", Version: "1.2.0"}}
			files := ProjectNames{Holds: ".gragas/holds.json"}
			over, lock, err := judgedByFiles(p, l, files, c.named)
			if err != nil {
				t.Fatal(err)
			}
			over = append(over, c.sums...)
			slices.SortFunc(over, func(a, b model.JudgedBy) int { return strings.Compare(a.Path, b.Path) })
			data, err := contract.EncodeHolds(model.HoldsRecord{Format: 3, Rulebook: "fixture-base", Version: "1.2.0",
				MadeOver: over, LockDigest: lock, Open: []model.OpenRuleRecord{}, Waivers: []model.WaivedRule{}})
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Writer.Replace(root, files.Holds, data); err != nil {
				t.Fatal(err)
			}
			if got := statusHolds(p, l, files, p.Schema, model.Book{}, asIs); got.Counts != nil || got.Reason != holdsChanged {
				t.Errorf("status = %+v, want no number: %s", got, holdsChanged)
			}
		})
	}
}

// TestStatusTakesARecordAtEachOfItsBounds: a record of exactly as many files as
// status reads, one of them exactly at the byte bound, in a holds file of
// exactly its bound, gives its number; a holds file one byte longer gives none.
// Risk: a bound that refuses what it names as the most.
// boundary: maxHolds
// boundary: maxJudgedFiles
// boundary: maxJudgedBytes
func TestStatusTakesARecordAtEachOfItsBounds(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/document-holds.schema.json")
	schemas := map[string]string{}
	for _, n := range []string{"document-holds.schema.json", "common.schema.json"} {
		b, err := os.ReadFile(path.Join("../../host/assets/contract/schema/v3", n))
		if err != nil {
			t.Fatal(err)
		}
		schemas[contract.SchemaDir+"/v3/"+n] = string(b)
	}
	w.SeedAssets(schemas)
	root := w.Seed("proj", map[string]string{".gragas/pin.json": "{}\n", "big": strings.Repeat("x", maxJudgedBytes)})
	p := w.Ports()
	l := project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "fixture-base", Version: "1.2.0"}}
	files := ProjectNames{Holds: ".gragas/holds.json"}
	fixed, _, err := judgedByFiles(p, l, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	read := newHeldInputs(p, l, files)
	read.note("big")
	for i := range maxJudgedFiles - len(fixed) - 1 {
		read.note(fmt.Sprintf("f%05d", i))
	}
	record := model.HoldsRecord{Format: 3, Rulebook: "fixture-base", Version: "1.2.0", Open: []model.OpenRuleRecord{}, Waivers: []model.WaivedRule{}}
	if err := writeHolds(p, l, files, record, read); err != nil {
		t.Fatalf("a record at the bounds is not written: %v", err)
	}
	data, err := p.Tree.Read(root, files.Holds)
	if err != nil {
		t.Fatal(err)
	}
	for size, taken := range map[int]bool{maxHolds: true, maxHolds + 1: false} {
		padded := append(slices.Clone(data), strings.Repeat(" ", size-len(data))...)
		if err := p.Writer.Replace(root, files.Holds, padded); err != nil {
			t.Fatal(err)
		}
		if got := statusHolds(p, l, files, p.Schema, model.Book{}, asIs); (got.Counts != nil) != taken {
			t.Errorf("a holds file of %d bytes: status = %+v, want a number: %v", size, got, taken)
		}
	}
}

// TestNoHoldsFileIsWrittenThatStatusCannotTake: a record judged by more files
// than status reads, or by one past the byte bound, is not written. Planted
// failure: a record status calls changed for good, or one written without the
// large file, which stands after that file changed.
func TestNoHoldsFileIsWrittenThatStatusCannotTake(t *testing.T) {
	t.Parallel()
	many := make([]string, maxJudgedFiles+1)
	for i := range many {
		many[i] = fmt.Sprintf("f%05d", i)
	}
	for name, noted := range map[string][]string{"too many files": many, "a file too big": {"big"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("proj", map[string]string{".gragas/pin.json": "{}\n", "big": strings.Repeat("x", maxJudgedBytes+1)})
			p := w.Ports()
			l := project.Loaded{Root: root, PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "fixture-base", Version: "1.2.0"}}
			files := ProjectNames{Holds: ".gragas/holds.json"}
			read := newHeldInputs(p, l, files)
			for _, n := range noted {
				read.note(n)
			}
			record := model.HoldsRecord{Format: 3, Rulebook: "fixture-base", Version: "1.2.0", Open: []model.OpenRuleRecord{}, Waivers: []model.WaivedRule{}}
			if err := writeHolds(p, l, files, record, read); err == nil {
				t.Error("the record was written")
			}
			if _, err := p.Tree.Read(root, files.Holds); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("holds file: %v, want none", err)
			}
		})
	}
}

// TestTheHoldsFileSaysTheUnjudgedRulebooks: the file holds one row a rulebook,
// with no number where it is not known, and the list itself where it is empty.
// Planted failure: a file that leaves the member out, which its schema refuses,
// or one that gives a number to a release that is not at hand.
func TestTheHoldsFileSaysTheUnjudgedRulebooks(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/document-holds.schema.json")
	// the reader reads the schema beside the check of it
	schemas := map[string]string{}
	for _, n := range []string{"document-holds.schema.json", "common.schema.json"} {
		b, err := os.ReadFile(path.Join("../../host/assets/contract/schema/v3", n))
		if err != nil {
			t.Fatal(err)
		}
		schemas[contract.SchemaDir+"/v3/"+n] = string(b)
	}
	w.SeedAssets(schemas)
	p := w.Ports()
	for name, others := range map[string][]model.UnjudgedRulebook{
		"none": {},
		"two": {{Rulebook: "root", As: model.UnjudgedParent, Rules: 2},
			{Rulebook: "gone", As: model.UnjudgedImport}},
	} {
		data, err := contract.EncodeHolds(model.HoldsRecord{Format: 3, Rulebook: "fixture-base", Version: "1.2.0", Unjudged: others})
		if err != nil {
			t.Fatal(name, err)
		}
		got, err := contract.ReadHolds(data, contract.Schemas{Check: p.Schema, Files: p.Assets})
		if err != nil {
			t.Fatal(name, err)
		}
		if !slices.Equal(got.Unjudged, others) {
			t.Errorf("%s: read %+v, want %+v", name, got.Unjudged, others)
		}
	}
}
