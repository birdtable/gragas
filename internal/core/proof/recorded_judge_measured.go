package proof

import "slices"

// leastRuns is the fewest runs of each side that a time limit is judged on.
const leastRuns = 3

func measuredJudges() []RecordedJudge {
	return []RecordedJudge{
		{"linked-temp", []string{"linked-run"}, judgeLinkedTemp},
		{"median-limit", []string{"time-limits", "time-limit", "timed-run"}, judgeMedianLimit},
		{"test-size", []string{"sized-tests", "sized-test", "size-plant"}, judgeTestSize},
	}
}

// judgeLinkedTemp: the suite passes with its temp folder reached through a link.
func judgeLinkedTemp(b *bench) {
	it, ok := b.one("linked-run")
	if !ok {
		return
	}
	b.ran(yes(it, "linked"), it, nil, "the temp folder of the run is not reached through a link")
	b.ran(whole(it, "tests") > 0, it, nil, "the run ran no test")
	b.finds(yes(it, "linked") && whole(it, "exit") != 0, it, nil, "the suite fails behind a linked temp folder", whole(it, "exit"))
}

// judgeMedianLimit: each limit is judged on the medians of at least three runs of each side, all on one machine in one
// window, and the verdict the run gave follows them.
func judgeMedianLimit(b *bench) {
	list, listed := b.one("time-limits")
	if !listed {
		return
	}
	names := list.Values.List("limits")
	if len(names) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the run names no limit", Item: list.Name, Line: list.Line})
		return
	}
	limits, runs := b.each("time-limit"), b.each("timed-run")
	for _, it := range slices.Concat(limits, runs) {
		label := it.Values.Text("limit")
		b.ran(slices.Contains(names, label), it, labelled("limit", label), "a limit the list does not name")
	}
	for _, name := range names {
		labels := labelled("limit", name)
		other := func(it RecordItem) bool { return it.Values.Text("limit") != name }
		limit := slices.DeleteFunc(slices.Clone(limits), other)
		if len(limit) == 0 {
			b.missing("time-limit", labels, "")
		}
		of := slices.DeleteFunc(slices.Clone(runs), other)
		if len(of) == 0 {
			b.missing("timed-run", labels, "")
		}
		if len(limit) > 0 && len(of) > 0 {
			b.holdLimit(limit[0], of, labels)
		}
	}
}

func (b *bench) holdLimit(limit RecordItem, runs []RecordItem, labels []RecordLabel) {
	sides := map[string][]int64{}
	timed := true
	for _, r := range runs {
		ms := whole(r, "ms")
		b.ran(ms > 0, r, labels, "a run that took no time")
		timed = timed && ms > 0
		side := r.Values.Text("side")
		sides[side] = append(sides[side], ms)
		for _, key := range []string{"machine", "window"} {
			b.finds(r.Values.Text(key) != runs[0].Values.Text(key), r, labels, "the runs of one limit name two of: "+key, 0)
		}
	}
	base, head := sides["base"], sides["head"]
	fewest := min(len(base), len(head))
	b.finds(fewest < leastRuns, limit, labels, "a side has under 3 runs", int64(fewest))
	if fewest < leastRuns || !timed {
		return
	}
	said := "within"
	if overLimit(limit, twiceMedian(base), twiceMedian(head)) {
		said = "over"
	}
	b.finds(limit.Values.Text("verdict") != said, limit, labels, "the verdict does not follow the medians", 0)
}

// twiceMedian is twice the median, which is whole where the count is even too.
func twiceMedian(of []int64) int64 {
	sorted := slices.Sorted(slices.Values(of))
	return sorted[(len(sorted)-1)/2] + sorted[len(sorted)/2]
}

// overLimit is whether the head is past the limit; a head at the limit is within it. A percent is of the base's median,
// and seconds are written as milliseconds.
func overLimit(limit RecordItem, base, head int64) bool {
	measured := head
	if limit.Values.Text("of") == "increase" {
		measured = head - base
	}
	// A product is exact as a floating number up to 2^53 and rounded past it, where no run time or limit comes.
	value := float64(whole(limit, "value"))
	if limit.Values.Text("kind") == "percent" {
		return float64(measured)*100 > value*float64(base)
	}
	return float64(measured) > value*2
}

// judgeTestSize: each test has a size class, a small one touched neither the network, the disk outside temp nor the
// clock, and the tracer saw a planted test do all three.
func judgeTestSize(b *bench) {
	sized, listed := b.one("sized-tests")
	plant, planted := b.one("size-plant")
	tests := b.each("sized-test")
	touched := []string{"network", "disk", "clock"}
	if listed {
		count := whole(sized, "tests")
		b.ran(count > 0, sized, nil, "the run names no test")
		b.ran(int64(len(tests)) <= count, sized, nil, "more tests are written than the run counts")
		if int64(len(tests)) < count {
			b.missing("sized-test", nil, "")
		}
	}
	if planted {
		for _, what := range touched {
			if whole(plant, what) == 0 {
				b.say(RecordPart{
					Answer: RecordNotChecked, Why: "the tracer cannot see the planted test's " + what,
					Item: plant.Name, Line: plant.Line,
				})
			}
		}
	}
	for _, t := range tests {
		labels := labelled("test", t.Values.Text("test"))
		class := t.Values.Text("class")
		b.finds(class == "none", t, labels, "a test with no size class", 0)
		if class != "small" {
			continue
		}
		for _, what := range touched {
			b.finds(whole(t, what) > 0, t, labels, "a small test touches the "+what, whole(t, what))
		}
	}
}
