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

// TestCheckHoldsTheRowsThatWaitToTheReleaseAndTheBase: the rows an upgrade
// wrote are green against the base before it and against itself, and so is one
// a raise took away; a row written by hand is a finding. Risk: a line in the
// lock switches a must rule off or weaker, and check stays green.
func TestCheckHoldsTheRowsThatWaitToTheReleaseAndTheBase(t *testing.T) {
	t.Parallel()
	u, to := upgradeThatWaits(t)
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w))
		approvesShipped(w, to)
	}
	w := upWorld(t, u)
	// the stand-in's structure lacks the part its std rules stand in, which
	// check asks for and upgrade does not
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
	const another = "another value in force than the lock at the merge base"
	const older = "another value in force than the release of the merge base has"
	for name, c := range map[string]struct {
		change func(l *model.LockRecord)
		// before is true where the merge base is before the upgrade
		before bool
		// noBase is true where the merge base has no lock
		noBase bool
		says   string
	}{
		"as upgrade wrote it":                {},
		"as upgrade wrote it, since before":  {before: true},
		"no lock at the merge base":          {noBase: true},
		"a row raised":                       {change: func(l *model.LockRecord) { l.Waits = l.Waits[1:] }},
		"a row raised, since before":         {change: func(l *model.LockRecord) { l.Waits = l.Waits[1:] }, before: true},
		"held off":                           {change: func(l *model.LockRecord) { l.Waits[0].Held = &model.LockSetting{Severity: model.SeverityOff} }, says: another},
		"held off, since before":             {change: func(l *model.LockRecord) { l.Waits[0].Held = &model.LockSetting{Severity: model.SeverityOff} }, before: true, says: older},
		"held weaker":                        {change: func(l *model.LockRecord) { l.Waits[0].Held.Value = 100 }, says: another},
		"held weaker, since before":          {change: func(l *model.LockRecord) { l.Waits[0].Held.Value = 100 }, before: true, says: older},
		"a new rule held, since before":      {change: func(l *model.LockRecord) { l.Waits[1].Held = &model.LockSetting{Severity: model.SeverityOff} }, before: true, says: older},
		"a value the release does not have":  {change: func(l *model.LockRecord) { l.Waits[0].Waiting.Value = 100 }, says: "for a value that is not the release's"},
		"an entry the release does not have": {change: func(l *model.LockRecord) { l.Waits[0].Key = "max-other" }, says: "the release has no such entry"},
	} {
		var lock model.LockRecord
		if err := json.Unmarshal([]byte(upgraded[upLock]), &lock); err != nil {
			t.Fatal(err)
		}
		if c.change != nil {
			c.change(&lock)
		}
		text, err := project.WriteLockRecord(lock)
		if err != nil {
			t.Fatal(err)
		}
		files := maps.Clone(upgraded)
		files[upLock] = string(text)
		base := upgraded[upLock]
		if c.before {
			base = u.files[upLock]
		}
		atBase := map[string]string{upLock: base}
		if c.noBase {
			atBase = map[string]string{pinFile: files[pinFile]}
		}
		w.Seed(upRepo, files)
		w.SeedRepo(upRepo, porttest.Repo{Index: files,
			Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
			Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: atBase}}})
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
		if said := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "not held to the merge base") }); said != c.noBase {
			t.Errorf("%s: not checked: %+v", name, got.NotChecked)
		}
		switch {
		case c.says == "" && len(found) != 0:
			t.Errorf("%s: findings %q, want none", name, found)
		case c.says != "" && !slices.ContainsFunc(found, func(f string) bool { return strings.Contains(f, c.says) }):
			t.Errorf("%s: findings %q, want one that says %q; not checked: %+v", name, found, c.says, got.NotChecked)
		}
	}
}
