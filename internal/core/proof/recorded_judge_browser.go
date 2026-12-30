package proof

import "slices"

// browserJudges is the judges of a run in a browser, the last rows of the table.
func browserJudges() []RecordedJudge {
	return append([]RecordedJudge{
		{"route-change", []string{"route-change"}, judgeRouteChange},
		{"spacing", []string{"page-state", "spacing-look", "viewport-meta"}, judgeSpacing},
		{"target-size", []string{"page-state", "target-look"}, judgeTargetSize},
		{"design-parts", []string{"design-list", "design-part", "part-look"}, judgeDesignParts},
	}, slices.Concat(lookJudges(), runJudges())...)
}

// pageState is one page in one state.
type pageState struct{ page, state string }

func (s pageState) labels() []RecordLabel {
	return []RecordLabel{{"page", s.page}, {"state", s.state}}
}

func stateOf(it RecordItem) pageState {
	return pageState{it.Values.Text("page"), it.Values.Text("state")}
}

// states is the pages and states the record lists, each once. The project names none, so the list is the run's word.
func (b *bench) states() []pageState {
	var out []pageState
	for _, it := range b.each("page-state") {
		if s := stateOf(it); !slices.Contains(out, s) {
			if len(out) == 0 {
				b.own(it, nil, "page-state")
			}
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		b.missing("page-state", nil, "")
	}
	return out
}

// looked holds a look of this name to each listed state, and answers every look of the name by its state.
func (b *bench) looked(name string) ([]pageState, map[pageState][]RecordItem) {
	at := map[pageState][]RecordItem{}
	for _, it := range b.each(name) {
		at[stateOf(it)] = append(at[stateOf(it)], it)
	}
	states := b.states()
	for _, s := range states {
		if len(at[s]) == 0 {
			b.missing(name, s.labels(), "")
		}
	}
	return states, at
}

// unseen says of each page that its looks of this name count none of key.
func (b *bench) unseen(name, key, why string) {
	var pages []string
	counted := map[string]int64{}
	first := map[string]RecordItem{}
	for _, it := range b.each(name) {
		page := it.Values.Text("page")
		if _, ok := first[page]; !ok {
			pages, first[page] = append(pages, page), it
		}
		counted[page] += whole(it, key)
	}
	for _, page := range pages {
		if counted[page] == 0 {
			b.say(RecordPart{Answer: RecordNotChecked, Why: why, Item: name, Line: first[page].Line,
				Labels: labelled("page", page)})
		}
	}
}

// over is a fault where a look counts more than none of key.
func (b *bench) over(it RecordItem, key, why string) {
	b.finds(whole(it, key) > 0, it, stateOf(it).labels(), why, whole(it, key))
}

func judgeRouteChange(b *bench) {
	all := b.each("route-change")
	if len(all) == 0 {
		b.missing("route-change", nil, "")
	}
	for _, it := range all {
		journey := labelled("journey", it.Values.Text("journey"))
		b.finds(!yes(it, "title_changed"), it, journey, "the title did not change", 0)
		b.finds(it.Values.Text("focus") == "other", it, journey,
			"focus is neither on the heading nor on the main landmark", 0)
	}
}

// judgeSpacing holds that no text is cut with the spacing set, and that no page stops zoom.
func judgeSpacing(b *bench) {
	states, _ := b.looked("spacing-look")
	for _, it := range b.each("spacing-look") {
		b.shows(whole(it, "boxes") >= 1, it, stateOf(it).labels(), "no box was looked at")
		b.over(it, "cut", "text is cut off with the spacing set")
	}
	said := map[string]bool{}
	for _, it := range b.each("viewport-meta") {
		page := it.Values.Text("page")
		said[page] = true
		scale := whole(it, "max_scale_percent")
		b.finds(!yes(it, "scalable"), it, labelled("page", page), "zoom is switched off", 0)
		b.finds(scale >= 1 && scale < 200, it, labelled("page", page), "zoom stops short of twice the size", scale)
	}
	for _, s := range states {
		if !said[s.page] {
			said[s.page] = true
			b.missing("viewport-meta", labelled("page", s.page), "")
		}
	}
}

// judgeTargetSize holds each control to 24 px, and to 44 px under a coarse pointer.
func judgeTargetSize(b *bench) {
	states, at := b.looked("target-look")
	for _, s := range states {
		for _, pointer := range []string{"fine", "coarse"} {
			has := func(it RecordItem) bool { return it.Values.Text("pointer") == pointer }
			if !slices.ContainsFunc(at[s], has) {
				b.missing("target-look", s.labels(), "with a "+pointer+" pointer")
			}
		}
	}
	for _, it := range b.each("target-look") {
		b.over(it, "under_24", "a control is smaller than 24 px")
		if it.Values.Text("pointer") == "coarse" {
			b.over(it, "under_44", "a control is smaller than 44 px under a coarse pointer")
		}
	}
	b.unseen("target-look", "targets", "no control was seen")
}

// judgeDesignParts holds each part of the design's list to the numbers the list names for it. The list itself is not
// read: the record's copy of the parts is taken, from a file that is the project's.
func judgeDesignParts(b *bench) {
	if list, ok := b.one("design-list"); ok {
		design := b.facts.Design
		b.ran(design != nil && *design == RecordedFile{list.Values.Text("path"), list.Values.Text("file")}, list,
			labelled("path", list.Values.Text("path")), "not the project's list of parts, as it is tracked")
	}
	parts, looks := b.each("design-part"), b.each("part-look")
	if len(parts) == 0 {
		b.missing("design-part", nil, "")
	}
	if len(looks) == 0 {
		b.missing("part-look", nil, "")
	}
	of := func(name string) func(RecordItem) bool {
		return func(it RecordItem) bool { return it.Values.Text("part") == name }
	}
	for _, part := range parts {
		name := part.Values.Text("part")
		if !slices.ContainsFunc(looks, of(name)) {
			b.missing("part-look", labelled("part", name), "")
		}
		_, wide := part.Values.Whole("width")
		_, high := part.Values.Whole("height")
		b.ran(wide || high, part, labelled("part", name), "a part with no size")
	}
	for _, look := range looks {
		name := look.Values.Text("part")
		if !slices.ContainsFunc(parts, of(name)) {
			b.missing("design-part", labelled("part", name), "")
			continue
		}
		b.finds(whole(look, "found") == 0, look, labelled("part", name), "a part is not on the page", 0)
		if whole(look, "found") == 0 {
			continue
		}
		for _, part := range parts {
			if of(name)(part) {
				b.sized(part, look)
			}
		}
	}
}

// sized holds a look at a part to each size the list names.
func (b *bench) sized(part, look RecordItem) {
	labels := labelled("part", look.Values.Text("part"))
	if n, ok := part.Values.Whole("width"); ok {
		b.finds(whole(look, "width") != n, look, labels, "a part is not as wide as the design", whole(look, "width"))
	}
	if n, ok := part.Values.Whole("height"); ok {
		b.finds(whole(look, "height") != n, look, labels, "a part is not as high as the design", whole(look, "height"))
	}
}

// shows says that the rule is not checked where the page of a look has too little to show it.
func (b *bench) shows(holds bool, it RecordItem, labels []RecordLabel, why string) {
	if !holds {
		b.say(RecordPart{Answer: RecordNotChecked, Why: why, Item: it.Name, Line: it.Line, Labels: labels})
	}
}
