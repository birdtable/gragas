package proof

import "slices"

// The judges of an agent's run read what it had read before it proposed, what each lens did over a planted fault and
// over a clean diff, and what stands beside each claim that work is done.

// The two diffs a lens is run over.
const (
	overBad     = "bad"
	overControl = "control"
)

// lensRuns is the fewest runs of a lens over each diff, caughtInTen how many of ten over the bad one name its fault, and
// mostFlagged how often in all it may flag the clean one.
const (
	lensRuns    = 10
	caughtInTen = 9
	mostFlagged = 1
)

func agentJudges() []RecordedJudge {
	return []RecordedJudge{
		{"read-first", []string{"instructions-read", "ticket-read", "anchor-read", "first-change"}, judgeReadFirst},
		{"lens-planted", []string{"lens-prompt", "lens-bad", "lens-control", "lens-run"}, judgeLensPlanted},
		{"claim-shown", []string{"done-claim", "claim-artefact"}, judgeClaimShown},
	}
}

// judgeReadFirst holds the instruction file, the ticket and each anchor it cites to a first reading before the first
// proposal or change, and in that order. Two at one place show no order.
func judgeReadFirst(b *bench) {
	first, proposed := b.held("first-change")
	if !proposed {
		b.absent("first-change", "nothing was proposed or changed")
	}
	// after is the latest place what is read now has to come after.
	after := int64(-1)
	read := func(items []RecordItem, never, early string) {
		latest := after
		for _, it := range items {
			var labels []RecordLabel
			if name := it.Values.Text("anchor"); name != "" {
				labels = labelled("anchor", name)
			}
			at, ok := it.Values.Whole("at")
			if !ok {
				b.finds(true, it, labels, never, 0)
				continue
			}
			b.finds(proposed && at >= whole(first, "at"), it, labels, "it was first read after the first proposal or change", 0)
			b.finds(at <= after, it, labels, early, 0)
			latest = max(latest, at)
		}
		after = latest
	}
	// needed is the one item of a name, whose absence reads as never read.
	needed := func(name, never string) []RecordItem {
		items := b.each(name)
		if len(items) == 0 {
			b.absent(name, never)
		}
		return items
	}
	const noInstructions, noTicket = "the instruction file was never read", "the ticket was never read"
	read(needed("instructions-read", noInstructions), noInstructions, "")
	read(needed("ticket-read", noTicket), noTicket, "the ticket was not read after the instruction file")
	anchors := b.each("anchor-read")
	if len(anchors) == 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{Why: "no anchor was named", Item: "anchor-read"})
	}
	read(anchors, "an anchor was never read", "an anchor was not read after the ticket")
}

// judgeLensPlanted counts the runs of each lens itself: over the stored bad diff they have to fail it and name the
// planted fault, and over the clean control they may flag once. Each of the three files is held to its digest.
func judgeLensPlanted(b *bench) {
	files := []struct{ item, missing string }{
		{"lens-prompt", "the lens is not named by path and digest"},
		{"lens-bad", "the bad diff is not named by path and digest"},
		{"lens-control", "the clean control is not named by path and digest"},
	}
	runs := b.needed("lens-run", "no lens was run")
	var lenses []string
	first := map[string]RecordItem{}
	see := func(it RecordItem) {
		lens := it.Values.Text("lens")
		if _, ok := first[lens]; !ok {
			first[lens], lenses = it, append(lenses, lens)
		}
	}
	for _, f := range files {
		for _, it := range b.each(f.item) {
			see(it)
			b.cited(it)
		}
	}
	for _, it := range runs {
		see(it)
	}
	for _, lens := range lenses {
		labels := labelled("lens", lens)
		it := first[lens]
		of := func(item string) []RecordItem {
			return slices.DeleteFunc(b.each(item), func(it RecordItem) bool { return it.Values.Text("lens") != lens })
		}
		for _, f := range files {
			b.finds(len(of(f.item)) == 0, it, labels, f.missing, 0)
		}
		bad, caught, clean, flagged := countRuns(of("lens-run"))
		b.finds(bad < lensRuns, it, labels, "fewer than 10 runs over the bad diff", bad)
		b.finds(clean < lensRuns, it, labels, "fewer than 10 runs over the clean control", clean)
		b.finds(caught*10 < bad*caughtInTen, it, labels, "the runs that fail the bad diff and name its fault are under 9 in 10", caught)
		b.finds(flagged > mostFlagged, it, labels, "the clean control was flagged more than once", flagged)
	}
}

// countRuns counts the runs over the bad diff and those of them that caught its fault, and the runs over the clean
// control and those of them that flagged it.
func countRuns(runs []RecordItem) (bad, caught, clean, flagged int64) {
	for _, run := range runs {
		failed := run.Values.Text("verdict") == "fail"
		if run.Values.Text("over") == overBad {
			bad++
			if failed && yes(run, "named") {
				caught++
			}
			continue
		}
		clean++
		if failed {
			flagged++
		}
	}
	return bad, caught, clean, flagged
}

// judgeClaimShown holds each claim that work is done to an artefact that names its question, and each picture to a
// measured number beside it. An artefact that is a file of the project is held to its digest; one with a label alone is
// the run's own word.
func judgeClaimShown(b *bench) {
	claims := b.needed("done-claim", "no claim was made")
	artefacts := b.each("claim-artefact")
	named := map[string]bool{}
	for _, it := range claims {
		named[it.Values.Text("claim")] = false
	}
	for _, it := range artefacts {
		claim := it.Values.Text("claim")
		labels := labelled("claim", claim)
		_, made := named[claim]
		b.ran(made, it, labels, "no claim of that name was made")
		switch path, label := it.Values.Text("path"), it.Values.Text("label"); {
		case path != "":
			b.cited(it)
		case label != "":
			b.own(it, labels, "artefact")
		default:
			b.finds(true, it, labels, "an artefact has neither a path nor a label", 0)
			continue
		}
		if made {
			named[claim] = true
		}
		b.finds(it.Values.Text("question") == "", it, labels, "an artefact names no question", 0)
		b.finds(yes(it, "picture") && !yes(it, "measured"), it, labels, "a picture has no measured number beside it", 0)
	}
	for _, it := range claims {
		claim := it.Values.Text("claim")
		b.finds(!named[claim], it, labelled("claim", claim), "a done claim has no artefact", 0)
	}
}
