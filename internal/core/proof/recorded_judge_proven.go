package proof

// provenJudges is the judges of what proves a land, a release and a build.
func provenJudges() []RecordedJudge {
	return []RecordedJudge{
		{"proof-bound", []string{"train"}, judgeProofBound},
		{"tag-cites-run", []string{"tag", "cited"}, judgeTagCitesRun},
		{"tag-not-local", []string{"tag", "cited"}, judgeTagNotLocal},
		{"offline-build", []string{"check"}, judgeOfflineBuild},
		{"same-bytes", []string{"build"}, judgeSameBytes},
		{"stamped-build", []string{"artifact"}, judgeStampedBuild},
	}
}

// landsPastFull is how many lands main may be past its last full run when a change lands.
const landsPastFull = 3

// judgeProofBound holds a land to say how many lands main is past its last full run, and that to the bound.
func judgeProofBound(b *bench) {
	train, _ := b.held("train")
	since, said := train.Values.Whole("since_full")
	if !said {
		b.absent("train", "the land does not say how many lands main is past its last full run")
		return
	}
	b.finds(since > landsPastFull, train, nil, "main is more than 3 lands past its last full run", since)
}

// citedBy is each run of the record that the tag cites by its id. Two of one id are both held.
func (b *bench) citedBy(tag RecordItem) []RecordItem {
	var out []RecordItem
	for _, it := range b.each("cited") {
		if it.Values.Text("id") == tag.Values.Text("cites") {
			out = append(out, it)
		}
	}
	return out
}

// judgeTagCitesRun holds a tag to a run that passed on the tag's own tree.
func judgeTagCitesRun(b *bench) {
	tag, ok := b.one("tag")
	if !ok {
		return
	}
	runs := b.citedBy(tag)
	b.finds(len(runs) == 0, tag, nil, "the tag cites no run of the record", 0)
	for _, it := range runs {
		id := labelled("id", it.Values.Text("id"))
		b.finds(it.Values.Text("tree") != tag.Values.Text("tree"), it, id, "the run cited was made on another tree than the tag's", 0)
		b.finds(!passed(it), it, id, "the run cited did not pass", 0)
	}
}

// judgeTagNotLocal holds a tag to cite no run of the builder's own machine. A tag that cites none is not judged here.
func judgeTagNotLocal(b *bench) {
	tag, ok := b.one("tag")
	if !ok {
		return
	}
	runs := b.citedBy(tag)
	if len(runs) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the tag cites no run of the record", Item: tag.Name, Line: tag.Line})
	}
	for _, it := range runs {
		local := it.Values.Text("host") == "local"
		b.finds(local, it, labelled("id", it.Values.Text("id")), "the run cited was made on the builder's own machine", 0)
	}
}

// judgeOfflineBuild holds a run to a blocked network once the dependencies are there, with no check red behind it.
func judgeOfflineBuild(b *bench) {
	if b.record.Where.Text("network_after_deps") != "blocked" {
		b.say(RecordPart{Answer: RecordFinding, Why: "the network was not blocked after the dependencies were installed", Line: 1})
	}
	checks := b.all("check")
	green := false
	for _, it := range checks {
		green = green || passed(it)
		b.finds(red(it), it, checkLabel(it), "a check did not pass with the network blocked", 0)
	}
	if len(checks) > 0 && !green {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no check passed", Item: "check"})
	}
}

// judgeSameBytes holds the builds of one release to be the same bytes, made in two directories or more by the names the run gives.
func judgeSameBytes(b *bench) {
	builds := b.each("build")
	dirs := map[string]bool{}
	for _, it := range builds {
		dirs[it.Values.Text("dir")] = true
		b.finds(it.Values.Text("digest") != builds[0].Values.Text("digest"), it, nil, "a build is other bytes than the first", 0)
	}
	if len(dirs) < 2 {
		b.absent("build", "the release was not built in two directories")
	}
}

// judgeStampedBuild holds each built artifact to name its toolchain and its tree, which is the run's. An example knows
// no tree, so its artifacts are held to the first one named.
func judgeStampedBuild(b *bench) {
	builds := b.needed("artifact", "the run shows no built artifact")
	b.ofOneTree(builds, "name", "a build names no tree", "a build was made from another tree than the run's")
	for _, it := range builds {
		b.finds(it.Values.Text("toolchain") == "", it, labelled("name", it.Values.Text("name")), "a build names no toolchain", 0)
	}
}
