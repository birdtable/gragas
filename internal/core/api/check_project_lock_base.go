package coreapi

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// lockBaseChecks finds a lock that holds the release and version it held at
// the merge base to another fingerprint. The pin states none, so a lock edited
// by hand agrees with everything else the project keeps. A lock of the same
// rulebook that lost its package's place since is a row (placeLost). The gragas
// row is compared whatever the release did (gragasMoved).
func lockBaseChecks(ctx context.Context, l project.Loaded, list NameList, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	now := l.Records.Lock
	if now.ReleaseVersion() == "" {
		return out
	}
	unchecked := func(why string) model.ProjectCheck {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether the lock's fingerprint or gragas row changed since the merge base was not checked: " + maskName(list, why)})
		return out
	}
	file := path.Join(l.Folder, project.LockPath)
	data, why, _, linked := fileAtBase(ctx, l, file, ask)
	switch {
	case linked != "":
		return unchecked(linked + " is a symbolic link at the merge base")
	case why != "":
		return unchecked(why)
	case data == nil:
		return out
	}
	if why := project.OtherLockForm(data); why != "" {
		return unchecked(file + " at the merge base was written by another gragas than this one (" + why + "), so this run cannot compare with it: the rules that wait and the files gragas wrote were not held to it either. Read what changed in " + file + " before you merge")
	}
	was, err := project.ReadLockRecord(file, data)
	if err != nil {
		return unchecked(file + " at the merge base could not be read")
	}
	if why := gragasMoved(was.Gragas, now.Gragas); why != "" {
		out.Findings = append(out.Findings, gateFinding(model.GateLockChanged, "gragas "+was.Gragas.Version, file, 0,
			file+" "+why,
			"put the gragas row of "+file+" back as it is at the merge base"))
	}
	out.Findings = append(out.Findings, firstMoved(list, file, was, *now)...)
	// each release of the lock is held to the one the base's lock has by name
	// added are the entries whose release the base's lock does not hold, by
	// the name their rows are booked under, "" for the first
	added := map[string]bool{"": was.First().Release != now.First().Release || was.ReleaseVersion() != now.ReleaseVersion()}
	var moved []model.GateFinding
	for n, at := range now.Rulebooks {
		i := slices.IndexFunc(was.Rulebooks, func(r model.LockRulebook) bool { return r.Release == at.Release })
		if n > 0 {
			added[at.Release] = i < 0 || was.Rulebooks[i].Version != at.Version
		}
		if i < 0 {
			continue
		}
		before := was.Rulebooks[i]
		out.NotChecked = append(out.NotChecked, placeLost(list, file, before.Package, at.Package)...)
		if before.Version != at.Version {
			continue
		}
		if before.Fingerprint == at.Fingerprint {
			continue
		}
		release := "release " + at.Version
		if len(now.Rulebooks) > 1 {
			release += " of " + maskName(list, at.Release)
		}
		moved = append(moved, gateFinding(model.GateLockChanged, release, file, 0,
			file+" holds "+release+" to another fingerprint than at the merge base, and one release has one fingerprint",
			"put "+file+" back as it is at the merge base, or ask the rulebook's maintainer which fingerprint the release has"))
	}
	// where a release moved, the rows of the base's rulebooks are waitsSince's,
	// which reads the base's releases
	rows := now.Waits
	if lockMoved(was, *now) {
		rows = slices.DeleteFunc(slices.Clone(rows), func(w model.LockWait) bool { return ofBase(was, w) })
	}
	out.Findings = append(out.Findings, waitsAtBase(file, was.Waits, rows, added)...)
	out.Findings = append(out.Findings, moved...)
	return out
}

// lockMoved is whether a rulebook of was, the merge base's lock, has another
// release or version in now, or is in it no more, or another one is first.
func lockMoved(was, now model.LockRecord) bool {
	if was.ReleaseVersion() == "" {
		return false
	}
	if was.First().Release != now.First().Release {
		return true
	}
	return slices.ContainsFunc(was.Rulebooks, func(b model.LockRulebook) bool {
		return !slices.ContainsFunc(now.Rulebooks, func(r model.LockRulebook) bool { return r.Release == b.Release && r.Version == b.Version })
	})
}

// ofBase is whether w is a row of a rulebook that was holds, or of the first,
// whose rows are written with no rulebook's name.
func ofBase(was model.LockRecord, w model.LockWait) bool {
	book, _, later := w.Rule.Booked()
	return !later || slices.ContainsFunc(was.Rulebooks, func(r model.LockRulebook) bool { return r.Release == book })
}

// firstMoved finds a lock whose first rulebook is another than at the merge
// base where one of the two is in both: the first rulebook's rules are written
// with no rulebook's name, so what a project wrote before then means another's.
func firstMoved(list NameList, file string, was, now model.LockRecord) []model.GateFinding {
	before, at := was.First().Release, now.First().Release
	holds := func(l model.LockRecord, release string) bool {
		return slices.ContainsFunc(l.Rulebooks, func(r model.LockRulebook) bool { return r.Release == release })
	}
	if before == at || (!holds(now, before) && !holds(was, at)) {
		return nil
	}
	return []model.GateFinding{gateFinding(model.GateLockChanged, "rulebook "+maskName(list, at), file, 0,
		file+" has "+maskName(list, at)+" as its first rulebook, and at the merge base it has "+maskName(list, before)+
			": a rule written with no rulebook's name, in a line of skip, a comment or the record of old findings, then means another rulebook's rule",
		"put the rulebooks of the pin and of "+file+" back in the order of the merge base")}
}

// gragasMoved is what a change of the lock's gragas row since was does that no
// run of gragas does, "" for none: init and upgrade never give a release other
// sums, and a development build never empties a filled row.
func gragasMoved(was, now model.LockGragas) string {
	switch {
	case was.Version == "":
		return ""
	case now.Version == "":
		return "names no gragas release, and at the merge base it holds gragas " + was.Version + ", so the printed CI lines have nothing to fetch"
	case now.Version == was.Version && now.Sums != was.Sums:
		return "holds gragas " + was.Version + " to other sums than at the merge base, and one release has one set of sums"
	}
	return ""
}

// unmovedAtBase holds, where the releases of the merge base cannot be read,
// each of rows whose rulebook did not move since it to the rows of was, the
// merge base's lock, which needs no release. A shared rule may stand there
// under another rulebook's name, so a rule's id is compared without it. A row
// the base does not have whose held setting differs from today's in its options
// alone is passed over: a list another rulebook adds a member to has an upgrade
// write one.
func unmovedAtBase(file string, was, now model.LockRecord, rows []model.LockWait, today map[project.WaitEntry]model.LockSetting) (out []model.GateFinding) {
	bare := func(w model.LockWait) project.WaitEntry {
		if _, id, later := w.Rule.Booked(); later {
			w.Rule = id
		}
		return waitEntryOf(w)
	}
	base := map[project.WaitEntry][]model.LockWait{}
	for _, w := range was.Waits {
		base[bare(w)] = append(base[bare(w)], w)
	}
	unmoved := func(w model.LockWait) bool {
		book, _, later := w.Rule.Booked()
		if !later {
			return now.First().Release == was.First().Release && now.First().Version == was.First().Version
		}
		return slices.ContainsFunc(was.Rulebooks[1:], func(b model.LockRulebook) bool {
			return b.Release == book && slices.ContainsFunc(now.Rulebooks, func(r model.LockRulebook) bool { return r.Release == book && r.Version == b.Version })
		})
	}
	for _, w := range rows {
		if len(base[bare(w)]) == 0 && optionsAlone(w.Held, today[waitEntryOf(w)]) {
			continue
		}
		if unmoved(w) && !slices.ContainsFunc(base[bare(w)], func(old model.LockWait) bool { return sameHeld(old.Held, w.Held) && w.Since <= old.Since }) {
			out = append(out, waitFinding(file, w, "and the lock at the merge base, whose releases cannot be read, has no such row"))
		}
	}
	return out
}

// optionsAlone is whether held, a setting in force, is today's in all but its
// options. The zero today, of an entry with no setting, has no severity held
// could have.
func optionsAlone(held *model.LockSetting, today model.LockSetting) bool {
	return held != nil && held.Severity != model.SeverityOff && held.Severity == today.Severity &&
		project.SameValue(held.Value, today.Value) && (held.Options != nil || today.Options != nil)
}
