package proof

import "slices"

// lookJudges is the judges that count what a look at a page in a state saw.
func lookJudges() []RecordedJudge {
	row := func(name, look string, judge func(*bench)) RecordedJudge {
		return RecordedJudge{name, []string{"page-state", look}, judge}
	}
	return []RecordedJudge{
		row("handler", "handler-look", judgeHandler),
		row("contrast", "contrast-look", judgeContrast),
		row("outline", "outline-look", judgeOutline),
		row("status-words", "status-look", judgeStatusWords),
		row("field", "field-look", judgeField),
		row("scroll", "scroll-look", judgeScroll),
		row("long-text", "long-text-look", judgeLongText),
		row("layout-shift", "shift-look", judgeLayoutShift),
		{"press", []string{"page-state", "control-count", "press-look"}, judgePress},
	}
}

// countFault is a count of a look that is a fault above none.
type countFault struct{ key, why string }

func (b *bench) counted(name string, faults ...countFault) {
	for _, it := range b.each(name) {
		for _, f := range faults {
			b.over(it, f.key, f.why)
		}
	}
}

// none says that no look of this name, in any state, counts any of key.
func (b *bench) none(name, key, why string) {
	all := b.each(name)
	some := func(it RecordItem) bool { return whole(it, key) > 0 }
	if len(all) > 0 && !slices.ContainsFunc(all, some) {
		b.say(RecordPart{Answer: RecordNotChecked, Why: why, Item: name, Line: all[0].Line})
	}
}

// viewWanted is a view each listed state is looked at in; which is the form's words for it.
type viewWanted struct {
	which string
	holds func(RecordItem) bool
}

// viewed holds each listed state to a look of this name in each of the views.
func (b *bench) viewed(name string, views ...viewWanted) {
	states, at := b.looked(name)
	for _, s := range states {
		if len(at[s]) == 0 {
			continue
		}
		for _, v := range views {
			if !slices.ContainsFunc(at[s], v.holds) {
				b.missing(name, s.labels(), v.which)
			}
		}
	}
}

func inView(which string, width int64, theme string) viewWanted {
	return viewWanted{which, func(it RecordItem) bool {
		return (width == 0 || whole(it, "width") == width) && (theme == "" || it.Values.Text("theme") == theme)
	}}
}

func judgeHandler(b *bench) {
	b.looked("handler-look")
	b.none("handler-look", "handlers", "no handler was seen")
	b.counted("handler-look",
		countFault{"unfocusable", "a click handler is on what takes no focus"},
		countFault{"keyless", "a click handler has no key handler beside it"})
}

func judgeContrast(b *bench) {
	b.viewed("contrast-look", inView("in the light theme", 0, "light"), inView("in the dark theme", 0, "dark"))
	for _, it := range b.each("contrast-look") {
		saw := whole(it, "passed") > 0 || whole(it, "failed") > 0 || whole(it, "unsure") > 0
		b.shows(saw, it, stateOf(it).labels(), "no text was looked at")
	}
	b.counted("contrast-look",
		countFault{"failed", "a text has too little contrast"},
		countFault{"unsure", "a text's contrast could not be told"})
}

func judgeOutline(b *bench) {
	b.looked("outline-look")
	b.counted("outline-look", countFault{"skipped", "a heading level is skipped"})
	b.unseen("outline-look", "headings", "no heading was seen")
}

func judgeStatusWords(b *bench) {
	b.looked("status-look")
	b.none("status-look", "statuses", "no status was seen")
	b.counted("status-look", countFault{"wordless", "a status has no words"})
}

func judgeField(b *bench) {
	b.looked("field-look")
	b.none("field-look", "fields", "no field was seen")
	b.none("field-look", "invalid", "no refused submit was seen")
	b.counted("field-look",
		countFault{"unlabelled", "a field has no visible label"},
		countFault{"wrong_type", "a field has the wrong input type"},
		countFault{"unlinked_hint", "a hint is not linked to its field"},
		countFault{"no_message", "an invalid field links no message"},
		countFault{"no_summary", "a refused submit shows no summary"},
		countFault{"value_lost", "a refused submit loses what was typed"})
}

func judgeScroll(b *bench) {
	b.viewed("scroll-look",
		inView("at 320 in the light theme", 320, "light"), inView("at 320 in the dark theme", 320, "dark"),
		inView("at 390 in the light theme", 390, "light"), inView("at 390 in the dark theme", 390, "dark"))
	b.counted("scroll-look",
		countFault{"over_px", "the page scrolls sideways"},
		countFault{"past_box", "a box reaches past what holds it"},
		countFault{"bare_scroller", "a scrolling box has no name"},
		countFault{"uncounted_table", "a wide table says no count of its rows"})
}

func judgeLongText(b *bench) {
	b.viewed("long-text-look", inView("at 320", 320, ""))
	b.none("long-text-look", "slots", "no place for long text was listed")
	for _, it := range b.each("long-text-look") {
		b.finds(whole(it, "lengthened") < whole(it, "slots"), it, stateOf(it).labels(),
			"a place for long text was not given it", whole(it, "lengthened"))
	}
}

func judgeLayoutShift(b *bench) {
	b.looked("shift-look")
	for _, it := range b.each("shift-look") {
		moved, score := whole(it, "moved_px"), whole(it, "score_thousandths")
		b.finds(moved > 8, it, stateOf(it).labels(), "a box moved more than 8 px", moved)
		b.finds(score > 100, it, stateOf(it).labels(), "the shift score is over 0.1", score)
	}
}

// judgePress holds that a press neither moves nor scales what is pressed.
func judgePress(b *bench) {
	controls := map[pageState]int64{}
	listed := map[pageState]bool{}
	for _, it := range b.each("control-count") {
		controls[stateOf(it)] += whole(it, "controls")
		listed[stateOf(it)] = true
	}
	for _, s := range b.states() {
		if !listed[s] {
			b.missing("control-count", s.labels(), "")
			continue
		}
		if controls[s] == 0 {
			continue
		}
		for _, pointer := range []string{"fine", "coarse"} {
			has := func(it RecordItem) bool { return stateOf(it) == s && it.Values.Text("pointer") == pointer }
			if !slices.ContainsFunc(b.each("press-look"), has) {
				b.missing("press-look", s.labels(), "with a "+pointer+" pointer")
			}
		}
	}
	b.unseen("control-count", "controls", "no control was listed")
	for _, it := range b.each("press-look") {
		labels := append(stateOf(it).labels(), RecordLabel{"control", it.Values.Text("control")})
		moved, resized := whole(it, "moved_px"), whole(it, "resized_px")
		b.finds(moved > 0, it, labels, "a press moves what is pressed", moved)
		b.finds(resized > 0, it, labels, "a press scales what is pressed", resized)
	}
}
