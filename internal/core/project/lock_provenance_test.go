package project_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// switchedLock is a lock whose last move was a switch from acme 1.2.0, by the
// map acme publishes.
func switchedLock() model.LockRecord {
	l := aLock()
	l.Head().Provenance = &model.LockProvenance{
		From: model.LockRelease{Release: "acme", Version: "1.2.0"}, To: model.LockRelease{Release: l.First().Release, Version: l.First().Version},
		On: "2026-12-30", Map: "acme",
	}
	return l
}

// TestALockKeepsItsProvenance: the last move is read and written back to the
// same bytes, for a switch by either side's map or by none and for an upgrade,
// and a lock with none names no provenance. Risk: a lock of today refused, or
// one whose record of the move is lost when it is written again.
func TestALockKeepsItsProvenance(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(p *model.LockProvenance){
		"the map of the rulebook left":       func(*model.LockProvenance) {},
		"the map of the rulebook arrived at": func(p *model.LockProvenance) { p.Map = "house" },
		"no map":                             func(p *model.LockProvenance) { p.Map = project.PresetDiff },
		"an upgrade":                         func(p *model.LockProvenance) { p.From.Release, p.Map = "house", "" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := switchedLock()
			change(l.First().Provenance)
			data, err := project.WriteLockRecord(l)
			if err != nil {
				t.Fatal(err)
			}
			got, err := project.ReadLockRecord(project.LockPath, data)
			if err != nil || !reflect.DeepEqual(got, l) {
				t.Fatalf("read %+v, %v, want %+v", got, err, l)
			}
			if again, err := project.WriteLockRecord(got); err != nil || !bytes.Equal(again, data) {
				t.Errorf("written again %s, %v, was %s", again, err, data)
			}
		})
	}
	data, err := project.WriteLockRecord(aLock())
	if err != nil || strings.Contains(string(data), "provenance") {
		t.Errorf("a lock with no move is written %s, %v: want no provenance named", data, err)
	}
}

// TestALockWithAWrongProvenanceIsRefused: one that is not of the release the
// lock holds, is no move, names a release or a day that is none, or a map the
// move cannot have read, is refused when read and when written; so is a member
// it does not name, one missing, and null. Risk: a lock that tells of a move
// that did not make it.
func TestALockWithAWrongProvenanceIsRefused(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(switchedLock())
	if err != nil {
		t.Fatal(err)
	}
	const from, to = `"from":{"release":"acme","version":"1.2.0"}`, `"to":{"release":"house","version":"1.4.0"}`
	for name, c := range map[string]struct{ was, is, says string }{
		"to another version":         {to, `"to":{"release":"house","version":"1.5.0"}`, "to is house 1.5.0, and the lock holds house 1.4.0"},
		"to another rulebook":        {to, `"to":{"release":"other","version":"1.4.0"}`, "to is other 1.4.0"},
		"no move":                    {from, `"from":{"release":"house","version":"1.4.0"}`, "which is no move"},
		"from no rulebook":           {from, `"from":{"release":"","version":"1.2.0"}`, "from names no rulebook"},
		"from no version":            {from, `"from":{"release":"acme","version":"v1.2"}`, `from has the version "v1.2"`},
		"no day":                     {`"on":"2026-12-30"`, `"on":"2026-02-30"`, `on is "2026-02-30"`},
		"a map of a third side":      {`"map":"acme"`, `"map":"other"`, `map is "other"`},
		"a switch that names no map": {`"map":"acme"`, `"map":""`, `map is ""`},
		"an upgrade with a map":      {from, `"from":{"release":"house","version":"1.2.0"}`, "an upgrade reads none"},
		"a member it has not":        {`"map":"acme"`, `"map":"acme","mark":"same"`, ""},
		"a member missing":           {`"map":"acme",`, ``, ""},
		"null":                       {string(good[bytes.Index(good, []byte(`"provenance":`)):bytes.Index(good, []byte(`,"release":"house","version"`))]), `"provenance":null`, "missing or null"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := strings.Replace(string(good), c.was, c.is, 1)
			if in == string(good) {
				t.Fatalf("the case leaves the lock as it was: %s", good)
			}
			if fe := lockRefused(t, []byte(in)); !strings.Contains(fe.Msg, c.says) {
				t.Errorf("refused as %q, want it to say %q", fe.Msg, c.says)
			}
		})
	}
	l := switchedLock()
	l.First().Provenance.To.Version = "1.5.0"
	if data, err := project.WriteLockRecord(l); err == nil {
		t.Errorf("a provenance of another release is written: %s", data)
	}
}
