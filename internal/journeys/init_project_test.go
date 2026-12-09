package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// projectInitEnv is ruleEnv with the releases cache in a short folder, and
// the bare release repository and the hash its tree must have, as the book's
// maintainer states it: a first pin names the line to add, in a project made
// only to read it.
func projectInitEnv(t *testing.T) (env map[string]string, source, sum string) {
	t.Helper()
	env = ruleEnv(t)
	shortFolders(t, env)
	// a plan holds the release to its hash through the digest list, so the
	// book carries the list a publisher's release writer leaves
	source = releaseRepoOf(t, env, withDigestList(projectBook()))
	probe := projectRepo(t, "gate")
	releasePin(t, probe, source, "")
	first := run(t, probe, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	// a first pin keeps nothing, and a dry run reads the cache alone, so the
	// release is fetched again at the hash the maintainer states
	releasePin(t, probe, source, m[1])
	ends(t, "fetch --apply at the stated hash", run(t, probe, env, "fetch", "--apply"), 0, "is fetched", m[1])
	return env, source, m[1]
}

// projectInitFlags is the project form over the release at source.
func projectInitFlags(source, sum string) []string {
	return []string{"--kind", "project", "--rulebook", "example", "--from", source, "--version", "1.0.0",
		"--content-hash", sum, "--parts", "go"}
}

// maskedPlan is a screen with the run's own paths and the release's hash
// replaced, so a golden holds neither the temporary folder nor the sum.
func maskedPlan(s, source, sum string) string {
	s = strings.ReplaceAll(s, source, "<source>")
	s = strings.ReplaceAll(s, sum, "<hash>")
	return runMasked(s)
}

// treeOf is every file below dir, as slash paths, sorted, with its digest
// left out: the names alone say which files a run wrote. The repository's own
// folder is left out.
func treeOf(t *testing.T, dir string) []string {
	t.Helper()
	var all []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == ".git" || strings.HasPrefix(rel, ".git/") {
			if d.IsDir() && rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			all = append(all, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(all)
	return all
}

// TestProjectInitOverTheFixtureRelease: the built binary in an empty
// repository, over a release of a local tagged bare repository that the cache
// already holds at the stated hash. A dry run
// plans the three files and writes none; a run at another hash than the
// release's is refused and writes none; --apply writes the pin, the state file and the lock and nothing else; a
// second run ends done with nothing to do and changes no file, and a second
// run that names another version is refused as already there. Risk: a plan
// that writes, a release taken at the wrong hash, a second run that rewrites
// the lock, or a file written that no plan named.
func TestProjectInitOverTheFixtureRelease(t *testing.T) {
	t.Parallel()
	env, source, sum := projectInitEnv(t)
	dir := newFolder(t)
	args := projectInitFlags(source, sum)
	line := append([]string{"init"}, args...)

	plan := run(t, dir, env, line...)
	if plan.code != 6 {
		t.Fatalf("init, a dry run: exit %d, want 6\n%s%s", plan.code, plan.stdout, plan.stderr)
	}
	if got := treeOf(t, dir); len(got) != 0 {
		t.Fatalf("a dry run wrote %q", got)
	}
	uitest.Golden(t, "init-project-plan", maskedPlan(transcript(line, plan), source, sum))

	wrong := slices.Clone(args)
	wrong[slices.Index(wrong, sum)] = "t2:" + strings.Repeat("0", 64)
	bad := run(t, dir, env, append(append([]string{"init"}, wrong...), "--apply")...)
	if bad.code == 0 {
		t.Fatalf("init at another hash: exit 0\n%s%s", bad.stdout, bad.stderr)
	}
	if got := treeOf(t, dir); len(got) != 0 {
		t.Fatalf("init at another hash wrote %q", got)
	}

	done := run(t, dir, env, append(slices.Clone(line), "--apply")...)
	ends(t, "init --apply", done, 0, "done")
	wrote := treeOf(t, dir)
	if len(wrote) != 3 {
		t.Fatalf("init --apply wrote %q, want the pin, the state file and the lock", wrote)
	}
	before := map[string]string{}
	for _, f := range wrote {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		before[f] = string(b)
	}

	again := run(t, dir, env, append(slices.Clone(line), "--apply")...)
	ends(t, "a second init --apply", again, 0, "nothing to do")
	if got := treeOf(t, dir); !slices.Equal(got, wrote) {
		t.Fatalf("a second run left %q, want %q", got, wrote)
	}
	for _, f := range wrote {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil || string(b) != before[f] {
			t.Errorf("a second run changed %s: %q, %v; want %q", f, b, err, before[f])
		}
	}
	uitest.Golden(t, "init-project-again", maskedPlan(transcript(append(slices.Clone(line), "--apply"), again), source, sum))

	other := slices.Clone(args)
	other[slices.Index(other, "1.0.0")] = "2.0.0"
	moved := run(t, dir, env, append(append([]string{"init"}, other...), "--apply")...)
	if moved.code == 0 || !strings.Contains(flat(moved.stdout+moved.stderr), "already there") {
		t.Fatalf("init naming another version: exit %d, want a refusal as already there\n%s%s", moved.code, moved.stdout, moved.stderr)
	}
	if got := treeOf(t, dir); !slices.Equal(got, wrote) {
		t.Fatalf("a refused run left %q, want %q", got, wrote)
	}
}
