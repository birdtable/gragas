package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/ordered"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// asJSON is doc in the form the tables ship in, so that a case can be written
// in the shorter one. A doc that no YAML reader takes is seeded as written.
func asJSON(doc string) string {
	v, err := ordered.ParseStrict([]byte(doc))
	if err != nil {
		return doc
	}
	return ordered.JSON(v, -1)
}

func readersFrom(t *testing.T, doc string) coreapi.Readers {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedAssets(map[string]string{coreapi.ReadersFile: asJSON(doc)})
	return coreapi.LoadReaders(w.Ports().Assets)
}

// TestTheReadersFileIsLoadedInItsOrder: one row per tool, files and kind as
// written, the order the rows are in.
func TestTheReadersFileIsLoadedInItsOrder(t *testing.T) {
	t.Parallel()
	r := readersFrom(t, "readers:\n  - {tool: b, files: [b.yml, b.yaml], kind: k1}\n  - {tool: a, files: [a.toml], kind: k2}\n")
	want := []coreapi.Reader{{Tool: "b", Files: []string{"b.yml", "b.yaml"}, Kind: "k1"}, {Tool: "a", Files: []string{"a.toml"}, Kind: "k2"}}
	if r.Refused != "" || !slices.EqualFunc(r.Rows, want, func(x, y coreapi.Reader) bool {
		return x.Tool == y.Tool && x.Kind == y.Kind && slices.Equal(x.Files, y.Files)
	}) {
		t.Errorf("Readers = %+v, want %+v", r, want)
	}
}

// TestAToolOfTwoWholeRepositoryKindsHasARowForEach: a tool may have one
// os-files row and one os-boundary row, each with its slots and slot kind as
// written, and the audit routes each binding to the row of its key alone.
// Planted failure: the second row is refused as the tool named twice, its
// slots are dropped, or an os-files source takes the os-boundary binding.
func TestAToolOfTwoWholeRepositoryKindsHasARowForEach(t *testing.T) {
	t.Parallel()
	r := readersFrom(t, "readers:\n"+
		"  - {tool: g, files: [c.yml], kind: os-files, host: h, slots: [h, n], slot_kind: platform-library}\n"+
		"  - {tool: g, files: [c.yml], kind: os-boundary, host: h, slots: [h, n], slot_kind: platform-library}\n")
	if r.Refused != "" || len(r.Rows) != 2 {
		t.Fatalf("Readers = %+v, want two rows", r)
	}
	for _, row := range r.Rows {
		if !slices.Equal(row.Slots, []string{"h", "n"}) || row.SlotKind != "platform-library" {
			t.Errorf("the %s row's slots are %v of %q, want [h n] of platform-library", row.Kind, row.Slots, row.SlotKind)
		}
	}
	files := audit.Source{Tool: "g", Kind: audit.KindOSFiles}
	boundary := audit.Source{Tool: "g", Kind: audit.KindOSBoundary}
	entries := audit.Source{Tool: "g", Kind: audit.KindEntries}
	b := audit.Binding{Tool: "g", Key: audit.KindOSBoundary}
	if files.Takes(b) || !boundary.Takes(b) || !entries.Takes(b) {
		t.Errorf("the os-boundary binding is taken by os-files %v, os-boundary %v, entries %v; want false, true, true", files.Takes(b), boundary.Takes(b), entries.Takes(b))
	}
}

// TestAReadersFileThatIsNotWholeRefusesEveryTool: a row with a path for a
// file, a missing field, a repeated tool or no row at all is refused as a
// whole, so the tool configs are never half checked.
func TestAReadersFileThatIsNotWholeRefusesEveryTool(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ doc, want string }{
		"a path for a file":  {"readers:\n  - {tool: a, files: [../x.yml], kind: k}\n", "not a name at the root"},
		"no files":           {"readers:\n  - {tool: a, kind: k}\n", "needs a tool, a kind"},
		"no kind":            {"readers:\n  - {tool: a, files: [a.yml]}\n", "needs a tool, a kind"},
		"a tool twice":       {"readers:\n  - {tool: a, files: [a.yml], kind: k}\n  - {tool: a, files: [b.yml], kind: k}\n", "named twice"},
		"two kinds of one":   {"readers:\n  - {tool: a, files: [a.yml], kind: k1}\n  - {tool: a, files: [b.yml], kind: k2}\n", "named twice"},
		"os-files twice":     {"readers:\n  - {tool: a, files: [a.yml], kind: os-files}\n  - {tool: a, files: [a.yml], kind: os-files}\n", "named twice"},
		"os-files and other": {"readers:\n  - {tool: a, files: [a.yml], kind: os-files}\n  - {tool: a, files: [a.yml], kind: entries}\n", "named twice"},
		"slots alone":        {"readers:\n  - {tool: a, files: [a.yml], kind: os-files, slots: [h]}\n", "together, or neither"},
		"a slot kind alone":  {"readers:\n  - {tool: a, files: [a.yml], kind: os-files, slot_kind: k}\n", "together, or neither"},
		"slots elsewhere":    {"readers:\n  - {tool: a, files: [a.yml], kind: entries, slots: [h], slot_kind: k}\n", "has no slots"},
		"a slot not a key":   {"readers:\n  - {tool: a, files: [a.yml], kind: os-files, slots: [3], slot_kind: k}\n", "not a key"},
		"files of no config": {"readers:\n  - {tool: a, files: [a.yml], kind: no-config}\n", "names no file"},
		"a no-config host":   {"readers:\n  - {tool: a, kind: no-config, host: h}\n", "names no file"},
		"no rows":            {"readers: []\n", "holds no readers"},
		"not a mapping":      {"- a\n", "no mapping"},
		"project elsewhere":  {"readers:\n  - {tool: a, files: [a.yml], kind: k, project: true}\n", "project is for the kind entries"},
		"project no bool":    {"readers:\n  - {tool: a, files: [a.yml], kind: entries, project: yes please}\n", "true or false"},
		"a path beside":      {"readers:\n  - {tool: a, files: [a.yml], kind: entries, beside: [../b]}\n", "not a name at the root"},
		"beside no name":     {"readers:\n  - {tool: a, files: [a.yml], kind: entries, beside: [3]}\n", "beside is not a name"},
		"a file that is not": {"readers:\n  - {tool: a, files: [3], kind: k}\n", "is not a name"},
	} {
		r := readersFrom(t, tc.doc)
		if len(r.Rows) != 0 || !strings.Contains(r.Refused, tc.want) {
			t.Errorf("%s: Readers = %+v, want no rows and a reason with %q", name, r, tc.want)
		}
	}
}

// TestAnAssetsPortWithoutTheFileGivesNoReadersAndNoRefusal is the subset
// build's case: the tool configs are not read, and nothing is wrong.
func TestAnAssetsPortWithoutTheFileGivesNoReadersAndNoRefusal(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	if r := coreapi.LoadReaders(w.Ports().Assets); len(r.Rows) != 0 {
		t.Errorf("Readers = %+v, want none", r)
	}
}
