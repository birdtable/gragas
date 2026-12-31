package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALockWithAnotherFingerprintAtOneVersionIsAFinding: the lock is held to
// the merge base's. Risk: one edit of the lock takes another tree under the
// release's own version, and check stays green.
func TestALockWithAnotherFingerprintAtOneVersionIsAFinding(t *testing.T) {
	t.Parallel()
	was := model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "example",
			Version:     "1.0.0",
			Commit:      strings.Repeat("ab", 20),
			Fingerprint: "t2:" + strings.Repeat("a", 64),
			Files:       []model.LockFile{},
			Plugins:     []model.LockPlugin{},
		}, {
			Release:     "second",
			Version:     "1.0.0",
			Fingerprint: "t2:" + strings.Repeat("c", 64),
			Files:       []model.LockFile{},
			Plugins:     []model.LockPlugin{},
		}},
		Tools: []model.LockFile{},
	}
	other := "t2:" + strings.Repeat("b", 64)
	for name, c := range map[string]struct {
		version, sum string
		findings     int
		// atBase is the lock's text at the merge base where it is not the one
		// that was, link says it is a symbolic link there, and noRef that no
		// base ref is named; unchecked is what the row then says.
		atBase      string
		link, noRef bool
		unchecked   string
		// ofSecond moves the second rulebook's release, and not the first's.
		ofSecond bool
	}{
		"the same":                           {version: "1.0.0", sum: was.First().Fingerprint},
		"another sum":                        {version: "1.0.0", sum: other, findings: 1},
		"another version":                    {version: "1.2.0", sum: other},
		"another sum of the second rulebook": {version: "1.0.0", sum: other, findings: 1, ofSecond: true},
		"no base ref":                        {version: "1.0.0", sum: other, noRef: true, unchecked: "no base ref is named"},
		"a link at base":                     {version: "1.0.0", sum: other, link: true, unchecked: project.LockPath + " is a symbolic link at the merge base"},
		"unreadable":                         {version: "1.0.0", sum: other, atBase: "{", unchecked: project.LockPath + " at the merge base could not be read"},
		"the form before":                    {version: "1.0.0", sum: other, atBase: `{"format":4,"release":"example"}` + "\n", unchecked: "written by another gragas than this one (the lock is of format 4, and this gragas reads format 5 alone), so this run cannot compare with it: the rules that wait and the files gragas wrote were not held to it either"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base, err := project.WriteLockRecord(was)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"a.go": "package p\n"}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "record-store-mutation-1")), files, "go")
			now := was
			now.Rulebooks = slices.Clone(was.Rulebooks)
			at := 0
			if c.ofSecond {
				at = 1
			}
			now.Rulebooks[at].Version, now.Rulebooks[at].Fingerprint = c.version, c.sum
			l.Records.Lock = &now
			rev := porttest.Rev{Commit: "c0", Files: map[string]string{project.LockPath: string(base)}}
			if c.atBase != "" {
				rev.Files[project.LockPath] = c.atBase
			}
			if c.link {
				rev.Files, rev.Links = nil, map[string]string{project.LockPath: "elsewhere.json"}
			}
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": rev}})
			a := asked()
			if !c.noRef {
				a.BaseRef = "origin/main"
			}
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			found := ofKind(got, model.GateLockChanged)
			if len(found) != c.findings {
				t.Errorf("got %d findings %+v, want %d; not checked: %+v", len(found), found, c.findings, got.NotChecked)
			}
			for _, f := range found {
				if f.File != project.LockPath || !strings.Contains(f.Msg, "another fingerprint than at the merge base") {
					t.Errorf("finding %+v, want it at %s, saying the fingerprint moved", f, project.LockPath)
				}
			}
			said := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return strings.HasPrefix(n.Msg, "whether the lock's fingerprint or gragas row changed") && strings.Contains(n.Msg, c.unchecked)
			})
			if said != (c.unchecked != "") {
				t.Errorf("not checked: %+v, want a row on the lock's fingerprint: %t, saying %q", got.NotChecked, c.unchecked != "", c.unchecked)
			}
		})
	}
}

// TestALockWhoseGragasRowNoRunWritesIsAFinding: the row is held to the merge
// base's, also where the rulebook's release moved. Risk: an edit of the lock
// makes CI take another archive under a release's own number, or empties the
// row so that a second change brings other sums.
func TestALockWhoseGragasRowNoRunWritesIsAFinding(t *testing.T) {
	t.Parallel()
	row := func(version, c string) model.LockGragas {
		s := strings.Repeat(c, 64)
		return model.LockGragas{Version: version, Sums: model.GragasSums{DarwinArm64: s, LinuxAmd64: s, LinuxArm64: s, WindowsAmd64: s}}
	}
	was := model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "example",
			Version:     "1.0.0",
			Commit:      strings.Repeat("ab", 20),
			Fingerprint: "t2:" + strings.Repeat("a", 64),
			Files:       []model.LockFile{},
			Plugins:     []model.LockPlugin{},
		}},
		Tools:  []model.LockFile{},
		Gragas: row("0.9.0", "a"),
	}
	for name, c := range map[string]struct {
		release, version string
		now              model.LockGragas
		says             string
	}{
		"the same row":                   {"example", "1.0.0", was.Gragas, ""},
		"a newer gragas":                 {"example", "1.0.0", row("0.10.0", "b"), ""},
		"other sums":                     {"example", "1.0.0", row("0.9.0", "b"), "to other sums"},
		"other sums in an upgrade":       {"example", "1.2.0", row("0.9.0", "b"), "to other sums"},
		"other sums of another rulebook": {"other", "1.0.0", row("0.9.0", "b"), "to other sums"},
		"emptied":                        {"example", "1.0.0", model.LockGragas{}, "names no gragas release"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base, err := project.WriteLockRecord(was)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"a.go": "package p\n"}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "record-store-mutation-1")), files, "go")
			now := was
			now.Rulebooks = slices.Clone(was.Rulebooks)
			now.Head().Release, now.Head().Version, now.Gragas = c.release, c.version, c.now
			l.Records.Lock = &now
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{project.LockPath: string(base)}}}})
			a := asked()
			a.BaseRef = "origin/main"
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			found := ofKind(got, model.GateLockChanged)
			switch {
			case c.says == "" && len(found) != 0:
				t.Errorf("findings %+v, want none", found)
			case c.says != "" && (len(found) != 1 || !strings.Contains(found[0].Msg, c.says)):
				t.Errorf("findings %+v, want one that says %q; not checked: %+v", found, c.says, got.NotChecked)
			}
		})
	}
}
