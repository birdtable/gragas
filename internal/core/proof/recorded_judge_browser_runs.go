package proof

import "slices"

// runJudges is the judges of what a journey did and saw.
func runJudges() []RecordedJudge {
	return []RecordedJudge{
		{"notice", []string{"notice-seen"}, judgeNotice},
		{"overlay", []string{"overlay-list", "overlay-probe"}, judgeOverlay},
		{"refused-submit", []string{"form-list", "refused-submit"}, judgeRefusedSubmit},
		{"destructive-action", []string{"action-list", "destructive-action"}, judgeDestructive},
		{"copy-and-link", []string{"page-state", "link-look"}, judgeCopyAndLink},
	}
}

// listed holds each name of the record's list to an item of this name, and answers the names. The list is the run's
// own word, which is said.
func (b *bench) listed(list, listKey, name, key, none string) []string {
	it, ok := b.one(list)
	if !ok {
		return nil
	}
	b.own(it, nil, list)
	names := it.Values.List(listKey)
	if len(names) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: none, Item: list, Line: it.Line})
	}
	for _, n := range names {
		has := func(it RecordItem) bool { return it.Values.Text(key) == n }
		if !slices.ContainsFunc(b.each(name), has) {
			b.missing(name, labelled(key, n), "")
		}
	}
	return names
}

func judgeNotice(b *bench) {
	// Whether a notice that left focus where it was is seen, of kind status and of the two that stay.
	var status, stays bool
	for _, it := range b.each("notice-seen") {
		labels := labelled("case", it.Values.Text("case"))
		kept := !yes(it, "moved_focus")
		if it.Values.Text("kind") == "status" {
			status = status || kept
		} else {
			stays = stays || kept
			b.ran(whole(it, "advanced_millis") > 0, it, labels, "the test's clock did not go on")
			b.finds(yes(it, "left_by_itself"), it, labels, "an error or an action leaves by itself", 0)
		}
		b.finds(kept && !yes(it, "announced"), it, labels, "a change that leaves focus is not announced", 0)
	}
	if !status {
		b.missing("notice-seen", nil, "of kind status that leaves focus")
	}
	if !stays {
		b.missing("notice-seen", nil, "of kind error or action that leaves focus")
	}
}

func judgeOverlay(b *bench) {
	b.listed("overlay-list", "overlays", "overlay-probe", "overlay", "no overlay was listed")
	for _, it := range b.each("overlay-probe") {
		labels := labelled("overlay", it.Values.Text("overlay"))
		b.finds(!yes(it, "modal"), it, labels, "an overlay is not modal", 0)
		b.finds(!yes(it, "focus_in"), it, labels, "focus does not go into an overlay", 0)
		b.finds(!yes(it, "tab_stayed"), it, labels, "Tab leaves an overlay", 0)
		b.finds(!yes(it, "escape_closed"), it, labels, "Escape does not close an overlay", 0)
		b.finds(!yes(it, "focus_back"), it, labels, "focus does not come back from an overlay", 0)
	}
}

func judgeRefusedSubmit(b *bench) {
	forms := b.listed("form-list", "forms", "refused-submit", "form", "no form was listed")
	for _, it := range b.each("refused-submit") {
		form := it.Values.Text("form")
		if slices.Contains(forms, form) {
			b.ran(whole(it, "invalid") > 0, it, labelled("form", form), "a refused submit counted no invalid field")
		}
		b.finds(it.Values.Text("focus") == "other", it, labelled("form", form),
			"focus is neither on the first invalid field nor on the summary", 0)
	}
}

func judgeDestructive(b *bench) {
	b.listed("action-list", "actions", "destructive-action", "action", "no destructive action was listed")
	for _, it := range b.each("destructive-action") {
		labels := labelled("action", it.Values.Text("action"))
		reversible, asked := yes(it, "reversible"), yes(it, "asked")
		b.finds(!reversible && !asked, it, labels, "what cannot be undone is not asked about", 0)
		b.finds(asked && it.Values.Text("focus") == "other", it, labels,
			"the question does not put focus on the safe choice", 0)
		b.finds(reversible && !yes(it, "undo"), it, labels, "what can be undone offers no undo", 0)
	}
}

// judgeCopyAndLink holds what a copy control says, both ways, and the words of links.
func judgeCopyAndLink(b *bench) {
	b.looked("link-look")
	b.none("link-look", "links", "no link was seen")
	b.counted("link-look",
		countFault{"unsaid_elsewhere", "a link opens elsewhere without saying so"},
		countFault{"here", "a link is labelled here"})
	b.copies()
}

// copies holds each copy control to both clipboards. The project lists no controls, so where none was pressed that
// is said.
func (b *bench) copies() {
	if len(b.each("copy-press")) == 0 {
		none := RecordPart{Why: "no copy-press was recorded", Item: "copy-press"}
		b.verdict.Own = append(b.verdict.Own, none)
	}
	var controls []string
	pressed := map[[2]string]bool{}
	for _, it := range b.each("copy-press") {
		control, clipboard := it.Values.Text("control"), it.Values.Text("clipboard")
		if !slices.Contains(controls, control) {
			controls = append(controls, control)
		}
		pressed[[2]string{control, clipboard}] = true
		said := it.Values.Text("said")
		b.finds(clipboard == "works" && said != "copied", it, labelled("control", control),
			"a copy does not say it copied", 0)
		b.finds(clipboard == "refused" && said != "failed", it, labelled("control", control),
			"a refused copy does not say it failed", 0)
	}
	for _, control := range controls {
		if !pressed[[2]string{control, "works"}] {
			b.missing("copy-press", labelled("control", control), "with a clipboard that takes the text")
		}
		if !pressed[[2]string{control, "refused"}] {
			b.missing("copy-press", labelled("control", control), "with a clipboard that refuses it")
		}
	}
}
