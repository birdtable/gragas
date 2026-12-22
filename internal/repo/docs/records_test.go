package docs

import (
	_ "embed"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	recordsDir = "docs/reasons/"
	weighed    = "## What was weighed instead"
)

// recordsOwed is the records written before this check that name no rejected
// option, one id a line. It only shrinks: a line whose record names one is a
// problem, and the count below is the list's own.
//
//go:embed testdata/records-owed.txt
var recordsOwed string

const owedCount = 78

var (
	saysReplaces = regexp.MustCompile("supersedes[^.\n]*?`([a-z0-9-]+)`")
	// an option may be set in bold, its stop inside the marks.
	optionAndWhy = regexp.MustCompile(`^- .+?\.\**\s+\S`)
)

type record struct {
	meta map[string]string
	body string
}

func records(w docWorld) map[string]record {
	out := map[string]record{}
	for _, name := range w.names() {
		if !strings.HasPrefix(name, recordsDir) {
			continue
		}
		meta, body, _ := front(w.docs[name])
		out[strings.TrimSuffix(path.Base(name), ".md")] = record{meta, body}
	}
	return out
}

// unweighed is whether a record has no section of rejected options.
func (r record) unweighed() bool { return !strings.Contains(r.body, "\n"+weighed+"\n") }

// decisionRecords holds docs/reasons/ to being the log of decisions: each
// record has its id, a status, who ruled it by role, the options it rejected
// with a reason each, and its links to what replaces it, both ways.
func decisionRecords(w docWorld, owed string) []string {
	all := records(w)
	spared, out := owedRecords(all, owed)
	for _, id := range slices.Sorted(maps.Keys(all)) {
		r, at := all[id], recordsDir+id+".md: "
		if r.meta["id"] != id {
			out = append(out, at+"its id is not its file's name")
		}
		if r.meta["status"] != "current" && r.meta["status"] != "superseded" {
			out = append(out, at+"status is current or superseded")
		}
		if by := r.meta["ruled-by"]; by != "the owner" && by != "the maintainers" {
			out = append(out, at+"ruled-by is a role: the owner or the maintainers")
		}
		if r.unweighed() && !spared[id] {
			out = append(out, at+"a record has its rejected options")
		}
		for _, p := range append(rejected(r.body), replacements(all, id)...) {
			out = append(out, at+p)
		}
	}
	return out
}

// owedRecords reads the list, and reports each line that no longer spares a
// record and a count that is not the pinned one.
func owedRecords(all map[string]record, owed string) (spared map[string]bool, out []string) {
	spared = map[string]bool{}
	n := 0
	for l := range strings.Lines(owed) {
		id := strings.TrimSpace(l)
		if id == "" || strings.HasPrefix(id, "#") {
			continue
		}
		if r, ok := all[id]; !ok || spared[id] || !r.unweighed() {
			out = append(out, "records-owed.txt: "+id+": no record lacks its options here, so the line goes")
		}
		spared[id] = true
		n++
	}
	if n != owedCount {
		out = append(out, fmt.Sprintf("records-owed.txt: %d lines, pinned at %d", n, owedCount))
	}
	return spared, out
}

// rejected holds each bullet of the weighed options to an option and, in a
// further sentence, its reason.
func rejected(body string) []string {
	if !strings.Contains(body, "\n"+weighed+"\n") {
		return nil
	}
	var out []string
	n := 0
	for l := range strings.SplitSeq(section(body, weighed), "\n") {
		if !strings.HasPrefix(l, "- ") {
			continue
		}
		n++
		if !optionAndWhy.MatchString(l) {
			out = append(out, "a rejected option with no reason: "+l)
		}
	}
	if n == 0 {
		out = append(out, "no rejected option under "+weighed)
	}
	return out
}

func replacements(all map[string]record, id string) []string {
	var out []string
	r := all[id]
	for _, k := range [][2]string{{"supersedes", "superseded-by"}, {"superseded-by", "supersedes"}} {
		other := r.meta[k[0]]
		if other == "" {
			continue
		}
		if o, ok := all[other]; !ok || o.meta[k[1]] != id {
			out = append(out, k[0]+" "+other+", which does not say "+k[1]+" "+id)
		}
	}
	if r.meta["status"] == "superseded" && r.meta["superseded-by"] == "" {
		out = append(out, "superseded with no superseded-by")
	}
	for _, m := range saysReplaces.FindAllStringSubmatch(r.body, -1) {
		if _, ok := all[m[1]]; ok && r.meta["supersedes"] != m[1] {
			out = append(out, "says it supersedes "+m[1]+" and its front matter does not")
		}
	}
	return out
}

func TestTheDecisionRecordsAreWhole(t *testing.T) {
	t.Parallel() // readDocWorld reads a world of this test's own
	w := readDocWorld(t)
	if len(records(w)) == 0 {
		t.Fatal("no record under " + recordsDir)
	}
	for _, p := range decisionRecords(w, recordsOwed) {
		t.Error(p)
	}
}

// TestTheRecordsCheckFiresOnEachFault: one new record with one fault each,
// and one fault of the list each.
func TestTheRecordsCheckFiresOnEachFault(t *testing.T) {
	t.Parallel() // readDocWorld reads a world of this test's own, and each plant clones the map it changes
	w := readDocWorld(t)
	const whole = "---\nid: x\ntype: reason\nstatus: current\nas-of: 2026-01-02\nruled-by: the owner\n---\n\n# x\n\n" + weighed + "\n\n- Another way. It costs more.\n"
	with := func(old, repl string) docWorld {
		return w.planted(recordsDir+"x.md", strings.Replace(whole, old, repl, 1))
	}
	if got := decisionRecords(with("", ""), recordsOwed); len(got) != 0 {
		t.Fatalf("a whole record: %q", got)
	}
	tests := []struct {
		name  string
		world docWorld
		owed  string
		says  string
	}{
		{"a record with no id", with("id: x\n", ""), recordsOwed, "its id is not"},
		{"a record with another's id", with("id: x", "id: y"), recordsOwed, "its id is not"},
		{"a status that is none of the two", with("status: current", "status: maybe"), recordsOwed, "status is"},
		{"a new record that says nobody ruled it", with("ruled-by: the owner\n", ""), recordsOwed, "ruled-by is a role"},
		{"a ruler that is no role", with("the owner", "someone"), recordsOwed, "ruled-by is a role"},
		{"a new record with no rejected option", with(weighed, "## Other"), recordsOwed, "a record has its rejected options"},
		{"a section with no option in it", with("- Another way. It costs more.\n", ""), recordsOwed, "no rejected option"},
		{"an option with no reason", with(" It costs more.", ""), recordsOwed, "with no reason"},
		{"a replacement the older does not say", with("status: current", "status: current\nsupersedes: cli-scope"), recordsOwed, "which does not say superseded-by x"},
		{"a replaced record the newer does not say", with("status: current", "status: current\nsuperseded-by: cli-scope"), recordsOwed, "which does not say supersedes x"},
		{"a superseded record with no successor", with("status: current", "status: superseded"), recordsOwed, "no superseded-by"},
		{"prose that replaces with no front matter", with("# x\n", "# x\n\nIt supersedes `cli-scope`.\n"), recordsOwed, "front matter does not"},
		{"a listed record that has the field", with("", ""), recordsOwed + "x\n", "so the line goes"},
		{"a list that grows", with(weighed, "## Other"), recordsOwed + "x\n", "79 lines, pinned at 78"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := decisionRecords(tc.world, tc.owed)
			if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, tc.says) }) {
				t.Errorf("said %q, want a problem saying %q", got, tc.says)
			}
		})
	}
}
