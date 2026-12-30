package proof

import (
	"strings"
	"unicode"
)

// The judges of a planted fault read runs of a command that a project's own test made with something planted. A run
// that must be refused stands beside one without the fault, which shows that the fault and nothing else is what stopped
// the command. Where a judge holds that something did not happen, a run beside shows that the same read can see it.

const (
	faultItem = "fault-run"
	cleanItem = "clean-run"
	goalItem  = "goal-run"
	// unplantedItem is the run of a goal's command with nothing planted.
	unplantedItem = "unplanted-run"
)

func faultItems() []itemRow {
	return []itemRow{
		{faultItem, true, "fault", "test", map[string]recordKey{
			"fault": labelKey(), "exit": wholeKey(), "changed": listKey(), "stdout": textKey(), "stderr": textKey(),
			"words": manyKey(1, notAWord),
		}},
		{cleanItem, true, "fault", "test", map[string]recordKey{"fault": labelKey(), "exit": wholeKey(), "changed": listKey()}},
		{goalItem, true, "fault", "test", map[string]recordKey{
			"fault": labelKey(), "held": flagKey(), "exit": wholeKey(), "step_exit": wholeKey(),
			"stdout": textKey(), "stderr": textKey(),
		}},
		{unplantedItem, true, "fault", "test", map[string]recordKey{"fault": labelKey(), "held": flagKey(), "exit": wholeKey()}},
	}
}

func faultJudges() []RecordedJudge {
	return []RecordedJudge{
		{"fault-refused", []string{faultItem, cleanItem}, judgeFaultRefused},
		{"goal-read-back", []string{goalItem, unplantedItem}, judgeGoalReadBack},
	}
}

// notAWord is why s is not a word that output must hold.
func notAWord(s string) string {
	if s == "" || len(s) > 256 || strings.ContainsAny(s, "\r\n") {
		return "not a word of 1 to 256 bytes on one line"
	}
	return ""
}

// judgeFaultRefused: a command with a planted fault does not exit 0, changes no file and names what it must. Beside
// the answer it says how many of the runs without their fault changed no file either: a refusal that has nothing to
// write is one, and so is a watcher that sees nothing.
func judgeFaultRefused(b *bench) {
	var judged []RecordItem
	unseen := int64(0)
	for _, g := range b.groups("fault", faultItem, cleanItem) {
		with, planted := g.items[faultItem]
		without, clean := g.items[cleanItem]
		if !planted || !clean {
			continue
		}
		if whole(without, "exit") != 0 {
			b.ran(false, without, g.labels, "the run without the fault did not exit 0")
			continue
		}
		out, errs, read := b.printed(with, g.labels)
		if !read {
			continue
		}
		judged = append(judged, with)
		if len(without.Values.List("changed")) == 0 {
			unseen++
		}
		b.finds(whole(with, "exit") == 0, with, g.labels, "exited 0 with the fault", 0)
		changed := int64(len(with.Values.List("changed")))
		b.finds(changed > 0, with, g.labels, "changed files with the fault", changed)
		left := int64(0)
		for _, word := range with.Values.List("words") {
			if !says(out, word) && !says(errs, word) {
				left++
			}
		}
		// The words are the run's own, so their count is said and none of them.
		b.finds(left > 0, with, g.labels, "leaves out a word it must name", left)
	}
	if unseen > 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why:  "a run without the fault changed no file, so it does not show that a changed file would be seen",
			Item: cleanItem, Count: unseen,
		})
	}
	b.judged(judged)
}

// printed is what the command of an item printed on each stream, its styles left out.
func (b *bench) printed(it RecordItem, labels []RecordLabel) (out, errs string, read bool) {
	out, errs, read = b.outputsOf(it, labels, "stdout", "stderr")
	return plainText(out), plainText(errs), read
}

// outputsOf is the two outputs an item names by these keys, and false where they can't be judged, which it says.
func (b *bench) outputsOf(it RecordItem, labels []RecordLabel, one, two string) (first, second string, read bool) {
	a, ok := b.record.outputs[it.Values.Text(one)]
	c, too := b.record.outputs[it.Values.Text(two)]
	switch {
	case !ok || !too:
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "an output of the command was not read",
			Item: it.Name, Line: it.Line, Labels: labels,
		})
	case max(len(a), len(c)) > maxPrinted:
		b.ran(false, it, labels, "more than 1 MiB")
	default:
		return string(a), string(c), true
	}
	return "", "", false
}

// judgeGoalReadBack: a step that exits 0 and leaves the goal not holding was planted, and the command neither exits 0
// nor says that it is done. Without the plant the same command exits 0 and its goal holds.
func judgeGoalReadBack(b *bench) {
	var judged []RecordItem
	for _, g := range b.groups("fault", goalItem, unplantedItem) {
		it, planted := g.items[goalItem]
		unplanted, ran := g.items[unplantedItem]
		if !planted || !ran {
			continue
		}
		if whole(unplanted, "exit") != 0 || !yes(unplanted, "held") {
			b.ran(false, unplanted, g.labels, "the run without the plant did not exit 0 with its goal holding")
			continue
		}
		if whole(it, "step_exit") != 0 {
			b.ran(false, it, g.labels, "the planted step did not exit 0")
			continue
		}
		if yes(it, "held") {
			b.ran(false, it, g.labels, "the goal holds, so the planted step left nothing wrong")
			continue
		}
		out, errs, read := b.printed(it, g.labels)
		if !read {
			continue
		}
		judged = append(judged, it)
		b.finds(whole(it, "exit") == 0, it, g.labels, "exited 0 though the goal does not hold", 0)
		b.finds(endsDone(out) || endsDone(errs), it, g.labels, "says done though the goal does not hold", 0)
	}
	b.judged(judged)
}

// endsDone is whether a text ends on the closing word done: one of its last three lines begins with it, a mark before
// it left out. The line to type next stands under the closing word, so it is not always the last.
func endsDone(text string) bool {
	seen := 0
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0 && seen < 3; i-- {
		line := strings.TrimLeftFunc(lines[i], func(r rune) bool { return !unicode.IsLetter(r) })
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		seen++
		if after, ok := strings.CutPrefix(line, "done"); ok && ends(after) {
			return true
		}
	}
	return false
}
