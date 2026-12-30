package proof

import "slices"

// landedJudges is the judges of what a land stands on: its plan, its builds, its reviews and its tests.
func landedJudges() []RecordedJudge {
	return []RecordedJudge{
		{"plan-current", []string{"base", "plan"}, judgePlanCurrent},
		{"clean-build", []string{"artifact"}, judgeCleanBuild},
		{"rebase-kept", []string{"rebased"}, judgeRebaseKept},
		{"edit-caught", []string{"managed-edit"}, judgeEditCaught},
		{"protected-reviewed", []string{"protected", "review"}, judgeProtectedReviewed},
		{"conflict-sent", []string{"conflict"}, judgeConflictSent},
		{"artifact-scanned", []string{"artifact", "scan"}, judgeArtifactScanned},
		{"browser-at-land", []string{"touched", "check"}, judgeBrowserAtLand},
		{"real-server", []string{"served"}, judgeRealServer},
		{"named-check-ran", []string{"named-check"}, judgeNamedCheckRan},
		{"purpose-given", []string{"purpose"}, judgePurposeGiven},
	}
}

// judgePlanCurrent holds a land's plan to the tip of main it was made at, which the ref stands on, and to the commit
// that lands.
func judgePlanCurrent(b *bench) {
	for _, it := range b.needed("base", "the land names no base") {
		tip, ref := it.Values.Text("tip"), labelled("ref", it.Values.Text("ref"))
		from := it.Values.Text("merge_base")
		b.finds(it.Values.Text("planned") != tip, it, ref, "the plan was not made at the tip of its base", 0)
		b.finds(from == "" || from != tip, it, ref, "the change does not stand on the tip of its base", 0)
	}
	for _, it := range b.needed("plan", "the land carries no plan") {
		b.finds(it.Values.Text("head") != b.record.Commit, it, nil, "the plan is of another commit than the one that lands", 0)
	}
}

// ofOneTree holds each item to name a tree, which is the run's. An example knows no tree, so its items are held to the
// first one named.
func (b *bench) ofOneTree(items []RecordItem, key, none, other string) {
	tree := b.facts.Tree
	for _, it := range items {
		var label []RecordLabel
		if key != "" {
			label = labelled(key, it.Values.Text(key))
		}
		from := it.Values.Text("tree")
		if tree == "" {
			tree = from
		}
		b.finds(from == "", it, label, none, 0)
		b.finds(from != "" && from != tree, it, label, other, 0)
	}
}

// judgeCleanBuild holds each built artifact a check ran on to the run's tree with nothing changed in it. A run that
// built nothing is not judged.
func judgeCleanBuild(b *bench) {
	builds := b.all("artifact")
	b.ofOneTree(builds, "name", "a build names no tree", "a build was made from another tree than the run's")
	for _, it := range builds {
		b.finds(!told(it, "dirty", false), it, labelled("name", it.Values.Text("name")), "a build is not shown to be made from a clean tree", 0)
	}
}

// judgeRebaseKept holds a verdict to its patch: a rebase that keeps the patch keeps the verdict, and another patch needs
// its own.
func judgeRebaseKept(b *bench) {
	for _, it := range b.all("rebased") {
		change := labelled("change", it.Values.Text("change"))
		same, again := it.Values.Text("patch") == it.Values.Text("judged"), yes(it, "again")
		b.finds(same && again, it, change, "a patch the rebase did not change was judged again", 0)
		b.finds(!same && !again, it, change, "a verdict was kept for another patch than the one judged", 0)
	}
}

// judgeEditCaught holds a hand edit of a managed file to a check that fails with it, names the file, and passes before
// it and once the file is put back.
func judgeEditCaught(b *bench) {
	for _, it := range b.needed("managed-edit", "no managed file was edited") {
		name := it.Values.Text("file")
		file := labelled("file", name)
		b.finds(it.Values.Text("before") != "pass", it, file, "the check did not pass before the edit", 0)
		b.finds(it.Values.Text("edited") != "fail", it, file, "the check did not fail with a managed file edited", 0)
		b.finds(it.Values.Text("restored") != "pass", it, file, "the check did not pass once the file was restored", 0)
		b.finds(!slices.Contains(it.Values.List("named"), name), it, file, "the check does not name the file that was edited", 0)
	}
}

// judgeProtectedReviewed holds each protected path to a reviewer somebody named, and to a review of this very commit
// that passed. Only a run that calls itself passed gets here: one that failed held the change back.
func judgeProtectedReviewed(b *bench) {
	reviews := slices.DeleteFunc(b.each("review"), func(it RecordItem) bool {
		return it.Values.Text("head") != b.record.Commit || it.Values.Text("word") != "pass"
	})
	held := valuesIn(reviews, "paths")
	for _, it := range b.all("protected") {
		path := it.Values.Text("what")
		b.finds(whole(it, "reviewers") == 0, it, labelled("what", path), "a protected path names no reviewer", 0)
		b.finds(!slices.Contains(held, path), it, labelled("what", path), "a protected path has no passing review of this commit", 0)
	}
}

// judgeConflictSent holds a land with a conflict in a file written by hand to send all of it to the builder, and one in
// generated files alone to make them again and check them again.
func judgeConflictSent(b *bench) {
	conflicts := b.all("conflict")
	hand := slices.ContainsFunc(conflicts, func(it RecordItem) bool { return it.Values.Text("owner") == "hand" })
	for _, it := range conflicts {
		path, by := labelled("path", it.Values.Text("path")), it.Values.Text("by")
		b.finds(hand && by != "builder", it, path, "a conflict was not sent to the builder", 0)
		b.finds(!hand && by != "regenerated", it, path, "a generated file in conflict was not made again by its generator", 0)
		b.finds(!hand && !yes(it, "rechecked"), it, path, "a generated file made again was not checked again", 0)
	}
}

// judgeArtifactScanned holds each artifact to a scan whose text was read and names nothing. A scan names no digest, so
// it can't say which of two artifacts of one name it read. A run that ships none is not judged.
func judgeArtifactScanned(b *bench) {
	artifacts, scans := b.all("artifact"), b.each("scan")
	names := valuesOf(scans, "artifact")
	for _, it := range artifacts {
		name := it.Values.Text("name")
		b.finds(!yes(it, "scanned"), it, labelled("name", name), "an artifact was not scanned", 0)
		b.finds(!slices.Contains(names, name), it, labelled("name", name), "the run shows no scan of an artifact", 0)
		twin := slices.ContainsFunc(artifacts, func(o RecordItem) bool {
			return o.Values.Text("name") == name && o.Values.Text("digest") != it.Values.Text("digest")
		})
		b.finds(twin, it, labelled("name", name), "another artifact has the same name with another digest", 0)
	}
	for _, it := range scans {
		of := labelled("artifact", it.Values.Text("artifact"))
		b.finds(!yes(it, "read"), it, of, "the text of a scan was not read", 0)
		b.finds(whole(it, "named") > 0, it, of, "a scan names findings", whole(it, "named"))
	}
}

// judgeBrowserAtLand holds a land that touches a web path to a check in a browser that passed over one input or
// more.
func judgeBrowserAtLand(b *bench) {
	green := slices.ContainsFunc(b.each("check"), func(it RecordItem) bool {
		return yes(it, "browser") && passed(it) && whole(it, "inputs") > 0
	})
	for _, it := range b.needed("touched", "the land does not say which web paths it touches") {
		web := int64(len(it.Values.List("web")))
		b.finds(web > 0 && !green, it, nil, "a land touches web paths and no browser check passed", web)
	}
}

// judgeRealServer holds the journeys of a land to the server that was built from its tree.
func judgeRealServer(b *bench) {
	servers := b.needed("served", "the land shows no server its journeys ran on")
	b.ofOneTree(servers, "", "a server names no tree", "a server was built from another tree than the run's")
	for _, it := range servers {
		built, build := it.Values.Text("built"), it.Values.Text("build")
		unnamed := built == "" || build == ""
		b.finds(unnamed, it, nil, "a server names no build", 0)
		b.finds(!unnamed && built != build, it, nil, "another build answered than the one that was made", 0)
		b.finds(whole(it, "journeys") == 0, it, nil, "no journey ran on the server", 0)
	}
}

// judgeNamedCheckRan holds each check a ticket names to have run a test and to be kept.
func judgeNamedCheckRan(b *bench) {
	for _, it := range b.needed("named-check", "the land names no check of its ticket") {
		check := labelled("check", it.Values.Text("check"))
		b.finds(whole(it, "tests") == 0, it, check, "a named check ran no test", 0)
		b.finds(!yes(it, "kept"), it, check, "a named check was not kept", 0)
	}
}

// judgePurposeGiven holds a review to a purpose that says more than the title, to the changed tests first, and to a
// verdict of the tree that lands.
func judgePurposeGiven(b *bench) {
	given := b.needed("purpose", "the land shows no purpose given to its reviewer")
	b.ofOneTree(given, "", "a purpose names no tree", "a purpose is of another tree than the run's")
	for _, it := range given {
		b.finds(!yes(it, "given"), it, nil, "the reviewer had no purpose", 0)
		b.finds(yes(it, "is_title"), it, nil, "the purpose is only the title", 0)
		b.finds(it.Values.Text("verdict_tree") != it.Values.Text("tree") || it.Values.Text("verdict_tree") == "", it, nil,
			"the verdict is of another tree than the change", 0)
		b.finds(!yes(it, "tests_first"), it, nil, "the changed tests were not listed first", 0)
	}
}
