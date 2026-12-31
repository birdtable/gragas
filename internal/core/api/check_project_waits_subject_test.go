package coreapi_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestASkipBySubjectStillLeavesOutTheMergeBasesRelease: a line of skip names a
// subject, the merge base's release has a rule under it and the next release
// takes the subject off. The rule was left out at the merge base, so the row
// upgrade writes, which holds nothing, is the one check asks for, and one by
// hand that holds it off is a finding. Risk: check refuses the lock upgrade
// wrote, or takes a must rule switched off.
func TestASkipBySubjectStillLeavesOutTheMergeBasesRelease(t *testing.T) {
	t.Parallel()
	skip := []any{map[string]any{"subject": "wraps", "reason": "not now"}}
	off := func(t *testing.T, lock model.LockRecord, rule model.RuleID) model.LockRecord {
		t.Helper()
		lock.Waits = slices.Clone(lock.Waits)
		i := slices.IndexFunc(lock.Waits, func(w model.LockWait) bool { return w.Rule == rule })
		if i < 0 {
			t.Fatalf("no row of %s: %+v", rule, lock.Waits)
		}
		lock.Waits[i].Held = &model.LockSetting{Severity: model.SeverityOff}
		return lock
	}
	// the move of a shared rule splits it, so one of the two has a new id
	for name, shared := range map[string]bool{"two rulebooks": false, "two rulebooks that share the rule": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rule := followedBook(t).Rules[2].ID
			s := boundSeveral(t, func(i int, tree map[string]string) {
				if i == 0 || shared {
					underSubject(t, rule, "wraps")(tree)
				}
			})
			s.holds(t, "skip", skip, nil)
			was := s.movedTo(t, 0, "1.1.0", otherWords(2))
			s.waitsChecked(t, was)
			s.writeLock(t, off(t, s.lock(t), rule))
			if found, unchecked := s.checked(t, was); !foundOn(found, rule) {
				t.Errorf("held off by hand: findings %+v; not checked: %+v", found, unchecked)
			}
		})
	}
	t.Run("one rulebook", func(t *testing.T) {
		t.Parallel()
		const rule = model.RuleID("std.errors.3")
		u, to := upgradeThatWaits(t, func(r map[string]any) {
			if r["id"] != string(rule) {
				return
			}
			// 1.3.0 binds it at 10, and it alone has the subject
			if r["bindings"].([]any)[0].(map[string]any)["value"] == 10 {
				r["tags"] = []any{map[string]any{"dimension": "subject", "tag": "subject.wraps"}}
			} else {
				delete(r, "tags")
			}
		})
		var pin map[string]any
		if err := json.Unmarshal([]byte(u.files[pinFile]), &pin); err != nil {
			t.Fatal(err)
		}
		delete(pin["rulebooks"].([]any)[0].(map[string]any), "take")
		pin["skip"] = skip
		text, err := json.Marshal(pin)
		if err != nil {
			t.Fatal(err)
		}
		u.files[pinFile] = string(text)
		u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			joins(w, rootOf(t, w))
			approvesShipped(w, to)
		}
		w := upWorld(t, u)
		// check asks for the part the std rules stand in
		w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
			book, ok := bookIn(data)
			if ok {
				book.Structure.Layers = append(book.Structure.Layers, model.Layer{Slug: "std", Parts: []model.Part{{Slug: "std"}}})
			}
			return book, ok
		})
		w.ReadTables(coreapi.LoadQueries())
		w.SeedSchemas("v3/identity.schema.json")
		if done := planned(t, w, u).Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
		}
		upgraded := upFiles(w)
		maps.DeleteFunc(upgraded, func(_, text string) bool { return text == "" })
		upgraded[".git"] = "gitdir: elsewhere\n"
		check := func(files map[string]string) []string {
			w.Seed(upRepo, files)
			w.SeedRepo(upRepo, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{pinFile: u.files[pinFile], upLock: u.files[upLock]}}}})
			ask := u.asked(w)
			ask.BaseRef = "origin/main"
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			var found []string
			for _, f := range ofKind(got, model.GateLockChanged) {
				if strings.Contains(f.Msg, " wait, ") {
					found = append(found, f.Msg)
				}
			}
			return found
		}
		if found := check(upgraded); len(found) > 0 {
			t.Errorf("as upgrade wrote it: %q", found)
		}
		lock, err := project.ReadLockRecord(upLock, []byte(upgraded[upLock]))
		if err != nil {
			t.Fatal(err)
		}
		held, err := project.WriteLockRecord(off(t, lock, rule))
		if err != nil {
			t.Fatal(err)
		}
		files := maps.Clone(upgraded)
		files[upLock] = string(held)
		if found := check(files); len(found) == 0 {
			t.Error("held off by hand: no finding")
		}
	})
}
