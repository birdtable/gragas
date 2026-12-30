package proof

// corpusJudges is the judge of the corpus of planted defects; its two items are rows of browserMoreItems.
func corpusJudges() []RecordedJudge {
	return []RecordedJudge{{"planted-corpus", []string{"plant-corpus", "corpus-plant"}, judgePlantedCorpus}}
}

// judgePlantedCorpus: each plant of the corpus is caught, or its rule is listed as an instruction. Which corpus it was
// is the run's own word.
func judgePlantedCorpus(b *bench) {
	corpus, listed := b.one("plant-corpus")
	plants := b.each("corpus-plant")
	written := map[string]bool{}
	for _, it := range plants {
		name := it.Values.Text("plant")
		labels := labelled("plant", name)
		b.ran(!written[name], it, labels, "a plant is written twice")
		written[name] = true
		b.finds(!yes(it, "caught") && !yes(it, "instruction"), it, labels,
			"a plant that nothing caught, of a rule that is no instruction", 0)
	}
	if !listed {
		return
	}
	count := whole(corpus, "plants")
	b.ran(count > 0, corpus, nil, "the corpus holds no plant")
	b.ran(int64(len(plants)) <= count, corpus, nil, "more plants are written than the corpus counts")
	if int64(len(plants)) < count {
		b.missing("corpus-plant", nil, "")
	}
}
