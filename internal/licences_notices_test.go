package internal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// noticeRule is the line that opens each entry of notices/gragas.txt.
const noticeRule = "========================================================================"

// noticeEntry is one entry of notices/gragas.txt: the "<module> <version>" line after the rule, and
// whether the line after that is a "Licence:" line that names an id.
type noticeEntry struct {
	module, version string
	licence         bool
}

// noticeEntries reads the entries of the notices file's text.
func noticeEntries(text string) []noticeEntry {
	var out []noticeEntry
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != noticeRule || i+2 >= len(lines) {
			continue
		}
		e := noticeEntry{module: strings.TrimSpace(lines[i+1])}
		if f := strings.Fields(lines[i+1]); len(f) == 2 {
			e.module, e.version = f[0], f[1]
		}
		id, ok := strings.CutPrefix(lines[i+2], "Licence: ")
		e.licence = ok && strings.TrimSpace(id) != ""
		out = append(out, e)
	}
	return out
}

// noticeProblems are the lines that tell where the notices file and the linked closure differ: a
// module of the closure with no entry, with an entry at another version than go.mod pins, with an
// entry that names no licence or with two entries, and an entry for a module the closure does not
// hold. Each names the module and says how to mend it.
func noticeProblems(closure []string, versions map[string]string, entries []noticeEntry) []string {
	var out []string
	held := map[string]bool{}
	for _, m := range closure {
		held[m] = true
		want, ok := versions[m]
		if !ok {
			out = append(out, "gate/closure.txt lists "+m+" and go.mod does not require it: take it off the closure or require it")
			continue
		}
		var have []noticeEntry
		for _, e := range entries {
			if e.module == m {
				have = append(have, e)
			}
		}
		switch {
		case len(have) == 0:
			out = append(out, "notices/gragas.txt has no entry for "+m+", which gate/closure.txt lists: add one headed \""+m+" "+want+"\", with a \"Licence: <SPDX id>\" line and the licence file of that version from the module cache")
		case len(have) > 1:
			out = append(out, "notices/gragas.txt has "+m+" more than once: keep one entry")
		case have[0].version != want:
			out = append(out, "notices/gragas.txt has "+m+" at "+have[0].version+" and go.mod pins "+want+": replace the entry with the licence file of "+want+" from the module cache")
		case !have[0].licence:
			out = append(out, "the entry of "+m+" "+want+" in notices/gragas.txt has no \"Licence: <SPDX id>\" line after its heading: add the id go-licenses reports")
		}
	}
	for _, e := range entries {
		if !held[e.module] {
			out = append(out, "notices/gragas.txt has an entry for "+e.module+", which gate/closure.txt does not list: take the entry away, or list the module there if it is linked")
		}
	}
	return out
}

// closureModules are the modules of gate/closure.txt, comment and blank lines left out.
func closureModules(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "gate", "closure.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for l := range strings.SplitSeq(string(data), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	if len(out) < 20 {
		t.Fatalf("gate/closure.txt names %d modules: it read nothing", len(out))
	}
	return out
}

// goModVersions are the versions go.mod requires, by module path.
func goModVersions(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for l := range strings.SplitSeq(string(data), "\n") {
		f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(l), "require "))
		if len(f) >= 2 && strings.HasPrefix(f[1], "v") && !strings.HasPrefix(f[0], "//") {
			out[f[0]] = f[1]
		}
	}
	return out
}

// TestTheNoticesHoldEveryModuleOfTheClosureAndNothingElse holds gragas#1516. notices/gragas.txt ships in
// the release archive and is kept by hand, so a module the binary links with no licence text in it breaks
// that licence's terms, and nothing else compared the file with what gragas links. Every module of
// gate/closure.txt has its "<module> <version>" entry, at the version go.mod pins, with a Licence: line;
// an entry for a module the closure does not hold is red too, so the file cannot go stale either way. Each
// plant is red and names its module, and the control, the committed files, is green.
func TestTheNoticesHoldEveryModuleOfTheClosureAndNothingElse(t *testing.T) {
	closure, versions := closureModules(t), goModVersions(t)
	data, err := os.ReadFile(filepath.Join(root, "notices", "gragas.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	entries := noticeEntries(text)
	if got := noticeProblems(closure, versions, entries); len(got) != 0 {
		t.Errorf("the committed notices and closure: %q, want none", got)
	}
	if len(entries) != len(closure) {
		t.Errorf("notices/gragas.txt has %d entries and gate/closure.txt %d modules, want one for each", len(entries), len(closure))
	}

	const module = "github.com/shirou/gopsutil/v4"
	version := versions[module]
	heading := module + " " + version + "\nLicence: "
	at := strings.Index(text, noticeRule+"\n"+heading)
	if version == "" || at < 0 {
		t.Fatalf("the plants need %s at the version go.mod pins, with an entry", module)
	}
	next := strings.Index(text[at+1:], noticeRule)
	if next < 0 {
		t.Fatalf("the entry of %s is the last, so the plant that cuts it has no end to find", module)
	}
	entry := text[at : at+1+next]

	plants := []struct {
		name, want string
		closure    []string
		text       string
	}{
		{"a closure module with no entry", module, closure, strings.Replace(text, entry, "", 1)},
		{"a module of the closure that go.mod does not require", "example.test/unrequired", append(slices.Clone(closure), "example.test/unrequired"), text},
		{"an entry with no module in the closure", "example.test/gone", closure, text + noticeRule + "\nexample.test/gone v1.0.0\nLicence: MIT\n" + strings.Repeat("-", 72) + "\nlicence text\n\n"},
		{"an entry at another version than go.mod", module + " at v0.0.1", closure, strings.Replace(text, heading, module+" v0.0.1\nLicence: ", 1)},
		{"an entry with no Licence: line", module, closure, strings.Replace(text, heading, module+" "+version+"\nLicence:\n", 1)},
		{"an entry written twice", module, closure, text + entry},
	}
	for _, p := range plants {
		got := noticeProblems(p.closure, versions, noticeEntries(p.text))
		if len(got) != 1 || !strings.Contains(got[0], p.want) {
			t.Errorf("%s: %q, want one problem naming %q", p.name, got, p.want)
		}
	}
}
