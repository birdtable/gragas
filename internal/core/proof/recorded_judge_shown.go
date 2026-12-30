package proof

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/digest"
)

// shownJudges is the judges of the must rules that no scan of files holds.
func shownJudges() []RecordedJudge {
	return []RecordedJudge{
		{"safe-text", []string{"hostile-name"}, judgeSafeText},
		{"separable-link", []string{"subset-build", "whole-build"}, judgeSeparableLink},
		{"surface-marks", []string{"surface", "surface-written"}, judgeSurfaceMarks},
		{"key-lifetime", []string{"redelivery-path"}, judgeKeyLifetime},
		{"quiet-import", []string{"entry-list", "entry-import", "planted-import"}, judgeQuietImport},
		{"modules-alone", []string{"module-list", "sibling-suite", "sibling-plant"}, judgeModulesAlone},
		{"observes-only", []string{"probe-kinds", "probe-state", "planted-probe"}, judgeObservesOnly},
		{"backfill-resumed", []string{"whole", "stopped", "resumed", "again", "changed-item"}, judgeBackfillResumed},
	}
}

// controls is how many characters of b steer a terminal: each control character but a line's end and a tab.
func controls(b []byte) int64 {
	var n int64
	for _, r := range string(b) {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			n++
		}
	}
	return n
}

// judgeSafeText holds a name with control sequences, CR and LF to be printed with none that steers the terminal and to
// stand in one line of the log.
func judgeSafeText(b *bench) {
	all := b.all("hostile-name")
	for _, it := range all {
		labels := labelled("case", it.Values.Text("case"))
		marker := []byte(it.Values.Text("marker"))
		input := b.record.outputs[it.Values.Text("input")]
		b.ran(it.Values.Text("printed") != it.Values.Text("logged"), it, labels,
			"one output stands for what is printed and for the log line")
		printed, logged := b.record.outputs[it.Values.Text("printed")], b.record.outputs[it.Values.Text("logged")]
		b.ran(len(marker) > 0 && bytes.Contains(input, marker) && bytes.ContainsRune(input, 0x1b) &&
			bytes.ContainsRune(input, '\r') && bytes.ContainsRune(input, '\n'), it, labels,
			"the name given lacks the marker, a control sequence, a CR or a LF")
		b.ran(bytes.Contains(printed, marker), it, labels, "what is printed does not hold the name")
		b.ran(bytes.Contains(logged, marker), it, labels, "the log line does not hold the name")
		steer := controls(printed)
		b.finds(steer > 0, it, labels, "a control character reaches the terminal", steer)
		line := bytes.TrimSuffix(logged, []byte("\n"))
		b.finds(bytes.ContainsAny(line, "\r\n"), it, labels, "a CR or a LF of the name reaches the log", 0)
	}
	b.judged(all)
}

// judgeSeparableLink holds the build that registers one part alone to link no forbidden package. A line of the list
// that the whole program's own build has nothing under would hold nothing, so it is not checked.
func judgeSeparableLink(b *bench) {
	all := b.all("subset-build")
	list := b.facts.Forbidden
	if list == nil {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the project names no list of forbidden packages", Item: "subset-build"})
		return
	}
	if whole, ok := b.one("whole-build"); ok {
		for _, line := range list.unmet(whole.Values.List("linked")) {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "no package of the whole build stands under a forbidden line",
				Item: whole.Name, Line: whole.Line, Labels: labelled("forbidden", line),
			})
		}
	}
	for _, it := range all {
		labels := labelled("part", it.Values.Text("part"))
		linked := it.Values.List("linked")
		b.ran(len(linked) > 0, it, labels, "the build links nothing")
		var forbidden int64
		for _, pkg := range linked {
			if list.Under(pkg) {
				forbidden++
			}
		}
		b.finds(forbidden > 0, it, labels, "the part's own build links a forbidden package", forbidden)
	}
	b.judged(all)
}

// surfaceMarks is the marks each export of a surface carries one of.
func surfaceMarks() []string { return []string{"stable", "experimental", "internal"} }

// judgeSurfaceMarks holds each committed surface file to what its generator writes now, and each of its lines to a mark.
func judgeSurfaceMarks(b *bench) {
	files, written := b.all("surface"), b.all("surface-written")
	paths := valuesOf(files, "path")
	for _, it := range files {
		b.cited(it)
	}
	for _, it := range written {
		path := it.Values.Text("path")
		labels := labelled("path", path)
		at := slices.Index(paths, path)
		b.ran(at >= 0, it, labels, "a surface file the run does not list")
		output := b.record.outputs[it.Values.Text("output")]
		if len(output) == 0 {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "the generator's output is empty", Item: it.Name, Line: it.Line, Labels: labels,
			})
			continue
		}
		b.finds(at >= 0 && digest.Prefixed(output) != files[max(at, 0)].Values.Text("digest"), it, labels,
			"the generator writes another surface than the committed one", 0)
		b.unmarked(it, path, string(output))
	}
	for _, path := range beyond(paths, valuesOf(written, "path")) {
		b.missing("surface-written", labelled("path", path), "")
	}
	b.judged(files)
}

func (b *bench) unmarked(it RecordItem, path, text string) {
	var n int64
	first := 0
	for i, line := range strings.Split(text, "\n") {
		marked := slices.ContainsFunc(strings.Fields(line), func(w string) bool { return slices.Contains(surfaceMarks(), w) })
		if strings.TrimSpace(line) != "" && !marked {
			if n++; first == 0 {
				first = i + 1
			}
		}
	}
	b.finds(n > 0, it, []RecordLabel{{"path", path}, {"first line", strconv.Itoa(first)}},
		"a line of the surface holds no mark", n)
}

// judgeKeyLifetime holds a processing key to live as long as a message can take to come back, on each path.
func judgeKeyLifetime(b *bench) {
	all := b.all("redelivery-path")
	for _, it := range all {
		labels := []RecordLabel{{"consumer", it.Values.Text("consumer")}, {"path", it.Values.Text("path")}}
		key, back := whole(it, "key_seconds"), whole(it, "return_seconds")
		b.ran(back > 0, it, labels, "a path that brings no message back")
		b.finds(key < back, it, labels, "the key is gone before the message can come back", back)
	}
	b.judged(all)
}

// judgeQuietImport holds each exported entry, imported alone, to read nothing and start nothing.
func judgeQuietImport(b *bench) {
	list, ok := b.one("entry-list")
	imports := b.all("entry-import")
	if plant, there := b.one("planted-import"); there {
		for _, k := range importEffects() {
			b.shows(whole(plant, k) > 0, plant, labelled("effect", k), "the hook did not see a planted import")
		}
	}
	for _, it := range imports {
		labels := labelled("entry", it.Values.Text("entry"))
		b.ran(yes(it, "fresh"), it, labels, "the entry was not imported in a fresh process")
		b.ran(yes(it, "loaded"), it, labels, "the entry did not load")
		for _, k := range importEffects() {
			b.finds(whole(it, k) > 0, it, append(slices.Clone(labels), RecordLabel{"effect", k}),
				"an import reads or starts something", whole(it, k))
		}
	}
	b.judged(imports)
	if !ok {
		return
	}
	b.ran(strings.TrimSpace(list.Values.Text("loader_told")) != "", list, nil,
		"the record does not say how the loader's own reads are told apart")
	b.enumerated(list, "entries", "entry", imports)
}

// enumerated holds each item to name one of what the list holds, and each of what it holds to have an item.
func (b *bench) enumerated(list RecordItem, key, of string, items []RecordItem) []string {
	names := list.Values.List(key)
	if len(names) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list is empty", Item: list.Name, Line: list.Line})
	}
	for _, it := range items {
		name := it.Values.Text(of)
		b.ran(slices.Contains(names, name), it, labelled(of, name), "a name the list does not hold")
	}
	if len(items) > 0 {
		for _, name := range beyond(names, valuesOf(items, of)) {
			b.missing(items[0].Name, labelled(of, name), "")
		}
	}
	return names
}

// judgeModulesAlone holds each module's suite to pass with each sibling it does not declare unresolvable.
func judgeModulesAlone(b *bench) {
	list, ok := b.one("module-list")
	suites, plants := b.all("sibling-suite"), b.each("sibling-plant")
	for _, it := range suites {
		b.finds(it.Values.Text("result") == "fail", it, labelled("module", it.Values.Text("module")),
			"the suite fails with its undeclared siblings unresolvable", 0)
	}
	for _, it := range plants {
		b.finds(!yes(it, "failed"), it, labelled("module", it.Values.Text("module")),
			"an import of a sibling that is not declared resolves", 0)
	}
	b.judged(suites)
	if !ok {
		return
	}
	modules := b.enumerated(list, "modules", "module", suites)
	for _, it := range plants {
		name := it.Values.Text("module")
		b.ran(slices.Contains(modules, name), it, labelled("module", name), "a name the list does not hold")
	}
	planted := valuesOf(plants, "module")
	for _, it := range suites {
		name := it.Values.Text("module")
		labels := labelled("module", name)
		siblings := beyond(modules, append(slices.Clone(it.Values.List("declared")), name))
		b.ran(len(beyond(siblings, it.Values.List("blocked"))) == 0, it, labels,
			"a sibling that is not declared was left resolvable")
		if len(siblings) > 0 && !slices.Contains(planted, name) {
			b.missing("sibling-plant", labels, "")
		}
	}
}

// judgeObservesOnly holds each kind of probe to leave its target as it was, and a kind off the list to be refused.
func judgeObservesOnly(b *bench) {
	list, ok := b.one("probe-kinds")
	states := b.all("probe-state")
	if plant, there := b.one("planted-probe"); there {
		b.finds(!yes(plant, "refused"), plant, nil, "a planted kind of probe is not refused", 0)
	}
	for _, it := range states {
		b.finds(it.Values.Text("before") != it.Values.Text("after"), it, labelled("kind", it.Values.Text("kind")),
			"a probe changes its target's state", 0)
	}
	b.judged(states)
	if ok {
		b.enumerated(list, "kinds", "kind", states)
	}
}

// judgeBackfillResumed holds a backfill that was stopped to end as one nobody stopped, without beginning anew, and to
// leave the items as they are when it is run again.
func judgeBackfillResumed(b *bench) {
	all, ok1 := b.one("whole")
	stopped, ok2 := b.one("stopped")
	resumed, ok3 := b.one("resumed")
	again, ok4 := b.one("again")
	plant, ok5 := b.one("changed-item")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return
	}
	of := func(it RecordItem) string { return it.Values.Text("digest") }
	items, done := whole(all, "items"), whole(stopped, "done")
	b.ran(items > 0, all, nil, "the table holds no item")
	b.ran(of(all) != all.Values.Text("before"), all, nil, "the run changes no item")
	b.ran(done > 0 && done < items, stopped, nil, "the run was not stopped between the first item and the last")
	b.ran(of(stopped) != of(all), stopped, nil, "the items were already as after a whole run")
	b.ran(of(plant) != of(all), plant, nil, "an item changed by hand does not change the digest")
	b.finds(of(resumed) != of(all), resumed, nil, "the resumed run ends otherwise than a whole one", 0)
	b.finds(items > 0 && whole(resumed, "wrote") >= items, resumed, nil, "the resumed run began anew", whole(resumed, "wrote"))
	b.finds(of(again) != of(resumed), again, nil, "a second run changes the items", 0)
}
