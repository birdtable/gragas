package proof

import (
	"slices"

	"github.com/birdtable/gragas/internal/canon"
)

// crashPoints is the four points of an atomic write at which a run has to kill it.
func crashPoints() []string {
	return []string{"temp-created", "file-flushed", "renamed", "folder-flushed"}
}

func judgeAtomicWrite(b *bench) {
	contents, had := b.one("contents")
	old, fresh := contents.Values.Text("old"), contents.Values.Text("new")
	if had {
		b.ran(old != fresh, contents, nil, "the old and the new bytes are the same")
	}
	points := map[string]bool{}
	for _, it := range b.each("crash") {
		after, target := it.Values.Text("after"), it.Values.Text("target")
		points[after] = true
		if !had {
			continue
		}
		b.finds(target != old && target != fresh, it, nil, "after "+after+": the target is neither the old nor the new bytes", 0)
		early := after == "temp-created" || after == "file-flushed"
		b.finds(early && target == fresh && old != fresh, it, nil, "after "+after+": the new bytes before the rename", 0)
		b.finds(after == "folder-flushed" && target == old && old != fresh, it, nil,
			"the old bytes after the folder was flushed", 0)
	}
	for _, p := range crashPoints() {
		if !points[p] {
			b.missing("crash", nil, "after "+p)
		}
	}
	if it, ok := b.one("failure"); ok {
		b.ran(whole(it, "made") >= 1, it, nil, "no temp file was there when the failure came")
		b.finds(had && it.Values.Text("target") != old, it, nil, "the failed write changed the target", 0)
		temps := whole(it, "temps")
		b.finds(temps > 0, it, nil, "the failed write left temp files", temps)
	}
	if it, ok := b.one("race"); ok {
		writers, names := whole(it, "writers"), whole(it, "names")
		b.ran(writers >= 2, it, nil, "fewer than two writers")
		b.ran(names <= writers, it, nil, "more temp names than writers")
		b.finds(names < writers, it, nil, "two writers used one temp name", names)
	}
}

// judgeOpenPlace holds, for each thing a program needs of a file system, a try where it must be refused against a try
// on a local one.
func judgeOpenPlace(b *bench) {
	local, away := map[string]bool{}, map[string]bool{}
	var tried []string
	for _, it := range b.each("open") {
		needs, outcome := it.Values.Text("needs"), it.Values.Text("outcome")
		b.ran(yes(it, "plain"), it, nil, needs+": an ordinary file could not be written there")
		b.ran(outcome != "failed", it, nil, needs+": the try failed with another error than a refusal")
		if it.Values.Text("on") == "local" {
			local[needs] = true
			b.ran(outcome == "opened", it, nil, needs+": not opened on a local file system")
			continue
		}
		if !away[needs] {
			tried = append(tried, needs)
		}
		away[needs] = true
		b.finds(outcome == "opened", it, nil, needs+": opened on a file system that does not hold it", 0)
	}
	if len(tried) == 0 {
		b.missing("open", nil, "on network or fuse")
	}
	for _, needs := range tried {
		if !local[needs] {
			b.missing("open", nil, needs+" on local")
		}
	}
}

func judgeCompareWrite(b *bench) {
	for _, g := range b.groups("mutation", "seeded", "fresh", "stale", "missing") {
		seeded, hasSeeded := g.items["seeded"]
		fresh, hasFresh := g.items["fresh"]
		if hasFresh {
			b.ran(fresh.Values.Text("outcome") == "applied", fresh, g.labels, "the write with the version just read did not apply")
		}
		if hasSeeded && hasFresh {
			b.ran(fresh.Values.Text("state") != seeded.Values.Text("state"), fresh, g.labels, "the fresh write changed nothing")
		}
		if stale, ok := g.items["stale"]; ok {
			b.finds(stale.Values.Text("outcome") != "conflict", stale, g.labels, "a stale write is not a conflict", 0)
			if hasFresh {
				held := fresh.Values.Text("state")
				b.ran(stale.Values.Text("would") != held, stale, g.labels,
					"the stale write could not be told from one that wrote nothing")
				b.finds(stale.Values.Text("state") != held, stale, g.labels, "a stale write changed what is stored", 0)
			}
		}
		if missing, ok := g.items["missing"]; ok {
			b.finds(missing.Values.Text("outcome") != "not-found", missing, g.labels,
				"a write on a key that is not there is not not-found", 0)
		}
	}
}

func judgeCrashRestart(b *bench) {
	workload, had := b.one("workload")
	if had {
		file := RecordedFile{workload.Values.Text("path"), workload.Values.Text("file")}
		path := labelled("path", file.Path)
		if named := b.facts.Workload; named != nil {
			b.ran(*named == file, workload, path, "not the project's workload file")
		} else {
			b.ran(false, workload, path, "the project names no workload file")
		}
	}
	kills, points := b.each("kill"), map[int64]bool{}
	for _, it := range kills {
		at := whole(it, "at")
		points[at] = true
		if had {
			b.ran(at >= 1 && at <= whole(workload, "operations"), it, nil, "a kill outside the workload")
		}
		b.ran(!yes(it, "restarted") || whole(it, "asserted") >= 1, it, nil, "nothing was asserted after the restart")
		b.finds(!yes(it, "restarted"), it, nil, "the program did not restart", 0)
		broken := whole(it, "broken")
		b.finds(broken > 0, it, nil, "invariants did not hold after the restart", broken)
	}
	switch {
	case len(kills) < 2:
		b.missing("kill", nil, "")
	case len(points) < 2:
		b.ran(false, kills[1], nil, "every kill came at one operation")
	}
	if it, ok := b.one("planted-fault"); ok {
		b.ran(whole(it, "broken") >= 1, it, nil, "the assertions did not see a planted fault")
	}
}

// unrecorded says each store the project names a minimum for and the record holds nothing of.
func (b *bench) unrecorded(stores []group) {
	for _, name := range canon.SortedKeys(b.facts.Minimums) {
		if !slices.ContainsFunc(stores, func(g group) bool { return g.labels[0].Text == name }) {
			b.missing("source", labelled("store", name), "")
		}
	}
}

func (b *bench) underMinimum(restored RecordItem, labels []RecordLabel, minimum int64) {
	rows := whole(restored, "rows")
	b.finds(rows < minimum, restored, labels, "fewer rows restored than the least the store holds", rows)
}

func judgeRestore(b *bench) {
	stores := b.groups("store", "source", "restored")
	b.unrecorded(stores)
	for _, g := range stores {
		source, hasSource := g.items["source"]
		restored, hasRestored := g.items["restored"]
		if hasRestored {
			integrity := restored.Values.Text("integrity")
			b.ran(integrity != "not-run", restored, g.labels, "the integrity check did not run")
			b.finds(integrity == "faults", restored, g.labels, "the restored store has faults", 0)
		}
		if !hasSource {
			// The project's own minimum holds without the source; the run's word for one is the source's.
			if minimum, named := b.facts.Minimums[g.labels[0].Text]; named && hasRestored {
				b.underMinimum(restored, g.labels, minimum)
			}
			continue
		}
		minimum := b.bound(b.facts.Minimums, source, g.labels, "minimum")
		b.ran(minimum >= 1, source, g.labels, "a drill over an empty store shows nothing")
		if !hasRestored {
			continue
		}
		b.underMinimum(restored, g.labels, minimum)
		rows := whole(restored, "rows")
		switch before := whole(source, "before"); {
		case before != whole(source, "after"):
			b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
				Why: "counts not compared: the source moved", Item: "source", Line: source.Line, Labels: g.labels,
			})
		default:
			b.finds(rows != before, restored, g.labels, "not the count of the source", rows)
		}
	}
}
