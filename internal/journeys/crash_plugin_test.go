package journeys

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The roots of the plugin family's workloads. A bundle is read from a folder of
// the root, so the source its lock entry names is the same in every root and
// the ends of two runs are the same bytes.

// crashBundles is the folder of the root the workloads of plugin add and plugin
// upgrade read their bundles from, each at <name>/<version>.
const crashBundles = "bundles"

// bundlesIn writes the lint-a bundle at each of versions into dir's bundles.
func bundlesIn(t *testing.T, dir string, versions ...string) {
	t.Helper()
	files := map[string]string{}
	for _, v := range versions {
		for p, body := range bundleOf(t, "lint-a", v) {
			files[crashBundles+"/lint-a/"+v+"/"+p] = body
		}
	}
	put(t, dir, files)
}

// seedPlugin brings root to the plugin seed of w, and does nothing for any
// other seed: the bundles plugin add and plugin upgrade read, for the upgrade
// the older one installed, and for plugin record the stand-in installed and
// approved from the author's folder with a file its tool judges. What is
// installed is installed in the crash child, so each root holds the same
// history.
func (r *commandRoot) seedPlugin(t *testing.T, w workload) {
	t.Helper()
	switch w.Seed {
	case "bundled":
		bundlesIn(t, r.dir, "1.0.0")
	case "installed":
		bundlesIn(t, r.dir, "1.0.0", "1.1.0")
		if res := r.runTo(t, nil, "plugin", "add", crashBundles+"/lint-a/1.0.0", "--apply"); res.code != 0 {
			t.Fatalf("plugin add: exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
	case "recorded":
		put(t, r.dir, map[string]string{"src/a.txt": "BAD\n"})
		by := proofBy{prog: "internal/host/tool/testdata/standin/prog", members: `"config_loads_code": false, `}
		installStandin(t, r.dir, r.env["GRAGAS_CONFIG"], by, func(args ...string) result { return r.runTo(t, nil, args...) })
		r.folder = authorFolder
	}
}

// whole is r without its folder, and inFolder the folder as a root of its own.
func (r *commandRoot) whole() *commandRoot {
	out := *r
	out.folder = ""
	return &out
}

func (r *commandRoot) inFolder() *commandRoot {
	out := r.whole()
	out.dir = filepath.Join(r.dir, filepath.FromSlash(r.folder))
	return out
}

// holding is the root a person reads and recovers in after a kill: the one
// whose journal holds the open run, r where neither does. A journal is its
// root's own (architecture 5.2), so the run of a recording's files is the
// author's folder's, and the run of its steps the rulebook's.
func (r *commandRoot) holding(t *testing.T) *commandRoot {
	t.Helper()
	if r.folder != "" && len(openOf(r.inFolder().runs(t))) > 0 {
		return r.inFolder()
	}
	return r.whole()
}

// TestTheCrashCheckerFindsTheRunOfTheFolderACommandWrites: the checker over a
// root with a folder that is written as a root of its own, as plugin record
// writes the author's. A command killed in the folder leaves its run in the
// folder's journal: the checker, told of the folder, reads and recovers there
// and passes the root. Told of none, it finds no run and is red. Risk: a
// recording whose killed run the checker looks for in the rulebook's journal
// alone, and so never judges.
func TestTheCrashCheckerFindsTheRunOfTheFolderACommandWrites(t *testing.T) {
	t.Parallel()
	w := workload{Name: "folder", Command: "init", Seed: "bundled"}
	line := append(append([]string{"init"}, initFlags()...), "--part", "go", "--apply")
	seed := func() *commandRoot {
		r := seeded(t, w)
		put(t, r.dir, map[string]string{authorFolder + "/a.txt": "a\n"})
		r.folder = authorFolder
		return r
	}
	done := seed()
	ends := whole{before: done.snapshot(t)}
	res := done.inFolder().runTo(t, nil, line...)
	if res.code != 0 {
		t.Fatalf("init in the folder: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	ends.after, ends.stages = done.snapshot(t), boundariesOf(t, res)
	at := slices.Index(ends.stages, "between-files")
	if at < 0 || sameFiles(ends.before, ends.after) {
		t.Fatalf("the whole run numbered %v and changed the root %t", ends.stages, !sameFiles(ends.before, ends.after))
	}
	for _, told := range []bool{true, false} {
		r := seed()
		r.inFolder().killAt(t, at, ends.stages[at], "", line...)
		if !told {
			r.folder = ""
		}
		bad := recovered(t, r, ends, ends.stages[at])
		if told && (len(bad) > 0 || !r.judged) {
			t.Errorf("told of the folder, judged %t:\n%s", r.judged, strings.Join(bad, "\n"))
		}
		if !told && !slices.ContainsFunc(bad, func(b string) bool { return strings.Contains(b, "no run to judge") }) {
			t.Errorf("told of no folder the checker said %q, want no run to judge", bad)
		}
	}
}

// named gives each workload the name its subtest and its golden carry: its
// family's, and where the family has more than one, the command's own words.
func named(rows []workload) []workload {
	of := map[string]int{}
	for _, w := range rows {
		of[w.Command]++
	}
	out := slices.Clone(rows)
	for i, w := range out {
		out[i].Name = w.Command
		if of[w.Command] > 1 {
			out[i].Name = w.Command + "-" + w.Args[1]
		}
	}
	return out
}
