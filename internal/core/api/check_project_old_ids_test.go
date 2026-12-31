package coreapi_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckFindsALineThatHoldsByAnOldIDAlone: a pin changed by hand names a
// rule by an old id after its release moved since the merge base. Risk: a line
// holds for a rule it was not written for, or until the old id goes, and check
// is green.
func TestCheckFindsALineThatHoldsByAnOldIDAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		moves bool // 1.2.0 gives the old id to another rule
		wants []string
	}{
		"the rule was renamed":   {wants: []string{"write second:std.errors.22 in its place"}},
		"the id went to another": {moves: true, wants: []string{"another rule than in the release of the merge base"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			release := func(version string, at int) {
				next := secondBook(t)
				next.Rules = slices.Clone(next.Rules)
				next.Rules[1].ID = "std.errors.22"
				next.Rules[at].Aliases = []model.RuleID{"std.errors.2"}
				s.releases(t, secondFrom, version, next)
				s.moved(t, "second")
			}
			// the merge base holds the release the pin moves from
			if c.moves {
				release("1.1.0", 1)
			}
			was := s.files(t)
			if c.moves {
				release("1.2.0", 3)
			} else {
				release("1.1.0", 1)
			}
			s.holds(t, "level", []map[string]string{{"for": "rule:second:std.errors.2", "is": "report"}}, nil)
			now := s.files(t)
			s.w.SeedRepo(s.root, porttest.Repo{Index: map[string]string{".gragas/pin.json": now[0], ".gragas/lock.json": now[1]},
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/pin.json": was[0], ".gragas/lock.json": was[1]}}}})
			a := severalAsk(s.w)
			a.Files.Manifest = ".gragas/manifest.json"
			a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
			a.BaseRef = "origin/main"
			got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			found := ofKind(got, model.GateUpgradeOwed)
			for _, want := range c.wants {
				if !slices.ContainsFunc(found, func(f model.GateFinding) bool { return strings.Contains(f.Msg+f.Fix, want) }) {
					t.Errorf("findings %+v lack %q; not checked %q", found, want, messages(got))
				}
			}
		})
	}
}

// ownFiles are the files of a folder of own rules holding one, acme.errors.1,
// which replaces replaced where that is named.
func ownFiles(t *testing.T, replaced string) map[string]string {
	t.Helper()
	files := ownRuleProject(t)
	delete(files, verifyPin)
	if replaced != "" {
		const file, id = "own/language/acme/rules/errors.jsonl", `"id":"acme.errors.1"`
		if n := strings.Count(files[file], id); n != 1 {
			t.Fatalf("the own rules hold theirs %d times, want 1", n)
		}
		files[file] = strings.Replace(files[file], id, id+`,"replaces":{"rule":"`+replaced+`","reason":"ours"}`, 1)
	}
	return files
}

// owns adds the folder of own rules of files to the pin.
func (s severalProject) owns(t *testing.T, files map[string]string) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	pin["own"], pin["name"] = "own", "acme"
	data, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	more := maps.Clone(files)
	more[".gragas/pin.json"] = string(data) + "\n"
	s.holds(t, "", nil, more)
	seedsBookQueries(s.w)
	s.w.ReadTables(coreapi.LoadQueries())
}

// sinceBase is the check of the project whose merge base holds the pin and the
// lock was.
func (s severalProject) sinceBase(t *testing.T, was [2]string) model.ProjectCheck {
	t.Helper()
	now := s.files(t)
	s.w.SeedRepo(s.root, porttest.Repo{Index: map[string]string{".gragas/pin.json": now[0], ".gragas/lock.json": now[1]},
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/pin.json": was[0], ".gragas/lock.json": was[1]}}}})
	a := severalAsk(s.w)
	a.Files.Manifest = ".gragas/manifest.json"
	a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
	a.BaseRef = "origin/main"
	got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestCheckHoldsAnIDAsTheReleaseMovedToReadsIt: the release moved since the
// merge base, and an id the project writes is a finding only where it reads as
// another rule than the one it was written for. Risk: check is red over a line
// that is right, or green over one that holds for another rule.
func TestCheckHoldsAnIDAsTheReleaseMovedToReadsIt(t *testing.T) {
	t.Parallel()
	const exempted = `{"exemptions":[{"rule":"%s","reason":"r","owner":"o","expires":"2027-01-31"}]}` + "\n"
	exempt := func(id string) map[string]string {
		return map[string]string{project.ExemptionsFile: fmt.Sprintf(exempted, id)}
	}
	renamed := func(b *model.Book) {
		b.Rules[1].ID, b.Rules[1].Aliases = "std.errors.22", []model.RuleID{"std.errors.2"}
	}
	for name, c := range map[string]struct {
		first func(*model.Book) // the release the merge base holds, 1.0.0 where nil
		next  func(*model.Book)
		// the first rulebook moves in place of the second
		ofFirst bool
		// the first rulebook is switched to next, under the name third
		switched bool
		// the project goes back to 1.0.0 in place of moving on
		back bool
		// the second rulebook stands on the first, at release 1.1.0
		onFirst bool
		hand    func(*testing.T, severalProject)
		wants   string // "" for no finding
	}{
		"a skip of a rule the release adds": {
			next: func(b *model.Book) {
				added := b.Rules[1]
				added.ID = "std.errors.50"
				b.Rules = append(b.Rules, added)
			},
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.skips(t, "second:std.errors.50")
			},
		},
		"an id of an own rule": {
			next: renamed, ofFirst: true,
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				files := ownFiles(t, "")
				maps.Copy(files, exempt("acme.errors.1"))
				s.owns(t, files)
			},
		},
		"an own rule replaces an id gone to another rule": {
			first: func(b *model.Book) { b.Rules[1].Aliases = []model.RuleID{"std.errors.9"} },
			next:  func(b *model.Book) { b.Rules[3].Aliases = []model.RuleID{"std.errors.9"} },
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.owns(t, ownFiles(t, "second:std.errors.9"))
			},
			wants: "the replaces of acme.errors.1",
		},
		"the release went back to before the rename": {
			first: renamed, back: true,
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.holds(t, "", nil, exempt("second:std.errors.2"))
			},
		},
		"the release went back while a rulebook on it at the later one stayed": {
			first: renamed, back: true, ofFirst: true, onFirst: true,
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.holds(t, "", nil, exempt("std.errors.2"))
			},
		},
		"the take of the second rulebook's entry names an id gone to another rule": {
			first: func(b *model.Book) { b.Rules[1].Aliases = []model.RuleID{"std.errors.9"} },
			next:  func(b *model.Book) { b.Rules[3].Aliases = []model.RuleID{"std.errors.9"} },
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.takesOfSecond(t, "std.errors.9")
			},
			wants: "the take on line",
		},
		"an old id of the rulebook switched to": {
			switched: true,
			next: func(b *model.Book) {
				b.Rules[1].ID = "std.errors.22"
				b.Rules[3].Aliases = []model.RuleID{"std.errors.2"}
			},
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.holds(t, "", nil, exempt("std.errors.2"))
			},
			wants: "names std.errors.2,",
		},
		"a current id of the rulebook switched to": {
			switched: true,
			next:     renamed,
			hand: func(t *testing.T, s severalProject) {
				t.Helper()
				s.holds(t, "", nil, exempt("std.errors.22"))
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveralOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
				if c.onFirst {
					b.Identity.Base = &model.Base{Name: followedBook(t).Identity.Name, Version: "1.1.0"}
				}
			})
			release := func(version string, edit func(*model.Book)) {
				from, next := secondFrom, secondBook(t)
				if c.ofFirst {
					from, next = bookFrom, followedBook(t)
				}
				next.Rules = slices.Clone(next.Rules)
				edit(&next)
				s.releases(t, from, version, next)
				s.moved(t, next.Identity.Name)
			}
			start := s.files(t)
			if c.first != nil {
				release("1.1.0", c.first)
			}
			was := s.files(t)
			switch {
			case c.back:
				s.holds(t, "", nil, map[string]string{".gragas/pin.json": start[0], ".gragas/lock.json": start[1]})
			case c.switched:
				next := followedBook(t)
				next.Identity.Name = "third"
				next.Rules = slices.Clone(next.Rules)
				c.next(&next)
				ch, r := s.switched(t, followedBook(t).Identity.Name, next, nil)
				if r != nil {
					t.Fatalf("switch refused: %s", said(r))
				}
				if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
					t.Fatalf("switch ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
				}
			default:
				release("1.2.0", c.next)
			}
			c.hand(t, s)
			got := s.sinceBase(t, was)
			found := ofKind(got, model.GateUpgradeOwed)
			if slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "names another rule") }) {
				t.Fatalf("not checked: %q", messages(got))
			}
			switch {
			case c.wants == "" && len(found) > 0:
				t.Errorf("findings %+v, want none", found)
			case c.wants != "" && (len(found) != 1 || !strings.Contains(found[0].Msg, c.wants)):
				t.Errorf("findings %+v, want one naming %q; not checked %q", found, c.wants, messages(got))
			}
		})
	}
}

// TestCheckSaysTheIDsWereNotHeldWhereTheBasesReleaseCannotBeRead: the lock of
// the merge base names a release that is not to be had, and the project writes
// an id to compare with it. Risk: check is green with nothing held and nothing
// said.
func TestCheckSaysTheIDsWereNotHeldWhereTheBasesReleaseCannotBeRead(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	was := s.files(t)
	next := secondBook(t)
	s.releases(t, secondFrom, "1.1.0", next)
	s.moved(t, "second")
	s.holds(t, "", nil, map[string]string{project.ExemptionsFile: `{"exemptions":[{"rule":"second:std.errors.2","reason":"r","owner":"o","expires":"2027-01-31"}]}` + "\n"})
	const held = `"version":"1.0.0"`
	if !strings.Contains(was[1], held) {
		t.Fatalf("the lock of the merge base is %s", was[1])
	}
	was[1] = strings.ReplaceAll(was[1], held, `"version":"0.0.9"`)
	got := s.sinceBase(t, was)
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
		return strings.HasPrefix(n.Msg, "whether an id the project writes names another rule")
	}) {
		t.Errorf("findings %+v; not checked: %q", got.Findings, messages(got))
	}
}
