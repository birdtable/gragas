package proof

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// The judge of a planted word: a secret or a tool's own text, made up for the run, that may stand in some outputs and
// not in others. gragas looks for it itself while the run is opened, and the judge gets the names of the outputs that
// hold it and never the word, so nothing it says can show one.

const (
	plantedWordItem = "planted-word"
	wordOutputItem  = "word-output"
)

const (
	// leastWord is the shortest planted word. A project's runs hold 64 MiB at most, 2^26 places, so 16 hex digits made
	// up at random are found in one by chance once in 2^38 runs.
	leastWord = 16
	mostWord  = 256
	// leastKinds is how many different characters a planted word holds: any table holds a ruler of one or two.
	leastKinds = 6
	// maxWords is the most words of a run, since each is looked for in every output.
	maxWords = 16
)

func wordItems() []itemRow {
	return []itemRow{
		{plantedWordItem, true, "word", "test", map[string]recordKey{"word": labelKey(), "held": textKey()}},
		{wordOutputItem, true, "word output", "test", map[string]recordKey{
			"word": labelKey(), "output": textKey(), "may": flagKey(),
		}},
	}
}

func wordJudges() []RecordedJudge {
	return []RecordedJudge{{"planted-word", []string{plantedWordItem, wordOutputItem}, judgePlantedWord}}
}

// plantedWord is one word while its run is opened, in small letters. No record, verdict or refusal holds one.
type plantedWord struct {
	label, held string
	text        []byte
	at          spot
}

// wordsHeld is, for each planted word by its label, the names of the outputs that hold it, whatever the case of its
// letters. described is run.json. A word that stands where a message could quote it is refused here, for every judge of
// the run.
func (p spot) wordsHeld(run *RecordedRun, r *Record, described []byte) (map[string][]string, error) {
	folder := p.name
	// Settled before anything here refuses, so that no refusal can show a word by the folder's name.
	p.name = sayableName(folder, r, run.outputs)
	words, err := p.plantedWords(r, run.outputs)
	if err != nil || len(words) == 0 {
		return nil, err
	}
	if err := p.unquoted(words, folder, run, described); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, w := range words {
		out[w.label] = []string{}
	}
	for name, content := range run.outputs {
		content = bytes.ToLower(content)
		for _, w := range words {
			if name != w.held && bytes.Contains(content, w.text) {
				out[w.label] = append(out[w.label], name)
			}
		}
	}
	for _, names := range out {
		slices.Sort(names)
	}
	return out, nil
}

// sayableName is the name of the run's folder, or none where it holds a piece of an output that a planted word is read
// from. The pieces are what stands between the characters no such name holds, so a text refused for its form, as a word
// in quotes or before a full stop, is asked too. An empty output has none.
func sayableName(folder string, r *Record, read map[string][]byte) string {
	held := map[string]bool{}
	for _, it := range r.Items {
		if it.Name == plantedWordItem {
			held[it.Values.Text("held")] = true
		}
	}
	unnamed := func(c rune) bool { return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789-", c) }
	for name := range held {
		for piece := range bytes.FieldsFuncSeq(bytes.ToLower(read[name]), unnamed) {
			if strings.Contains(folder, string(piece)) {
				return ""
			}
		}
	}
	return folder
}

// plantedWords is each word of the record, read from the output that holds it and nothing else.
func (p spot) plantedWords(r *Record, read map[string][]byte) ([]plantedWord, error) {
	var out []plantedWord
	for _, it := range r.Items {
		if it.Name != plantedWordItem {
			continue
		}
		at := p
		at.line = it.Line
		at = at.in("held")
		held := it.Values.Text("held")
		text := bytes.TrimSuffix(bytes.TrimSuffix(read[held], []byte("\n")), []byte("\r"))
		if why := notPlantable(string(text)); why != "" {
			return nil, at.refuse(why)
		}
		if len(out) == maxWords {
			return nil, at.refuse("over " + strconv.Itoa(maxWords) + " planted words")
		}
		w := plantedWord{it.Values.Text("word"), held, bytes.ToLower(text), at}
		if slices.ContainsFunc(out, func(o plantedWord) bool {
			return bytes.Contains(o.text, w.text) || bytes.Contains(w.text, o.text)
		}) {
			return nil, at.refuse("the word stands in another planted word, or holds one")
		}
		out = append(out, w)
	}
	return out, nil
}

// notPlantable is why s is not a word to plant: one short enough to be found by chance, or one that JSON, an address
// or a shell would write in another way.
func notPlantable(s string) string {
	kinds := map[rune]bool{}
	for _, c := range strings.ToLower(s) {
		kinds[c] = true
	}
	switch {
	case len(s) < leastWord || len(s) > mostWord:
		return "the output holds no planted word of " + strconv.Itoa(leastWord) + " to " + strconv.Itoa(mostWord) + " characters alone"
	case strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.") != "":
		return "a planted word holds letters, digits, - _ and . alone"
	case len(kinds) < leastKinds:
		return "a planted word holds " + strconv.Itoa(leastKinds) + " different characters or more"
	}
	return ""
}

// unquoted refuses a word that stands in the record, in run.json or in the name of the run's folder, since each of
// them is said to a person. Both files are read as their values: an escape in one would hide the word.
func (p spot) unquoted(words []plantedWord, folder string, run *RecordedRun, described []byte) error {
	record, err := p.plainValues(bytes.Split(run.outputs[recordFile], []byte("\n")))
	if err != nil {
		return err
	}
	commands, err := p.plainValues([][]byte{described})
	if err != nil {
		return err
	}
	for _, w := range words {
		switch {
		case strings.Contains(folder, string(w.text)):
			return w.at.refuse("the word stands in the name of the run's folder")
		case bytes.Contains(record, w.text):
			return w.at.refuse("the word stands in " + recordFile)
		case bytes.Contains(commands, w.text):
			return w.at.refuse("the word stands in " + runFile)
		}
	}
	return nil
}

// plainValues is JSON documents with no escape of a letter, a digit or a mark, in small letters. An empty one is left
// out.
func (p spot) plainValues(documents [][]byte) ([]byte, error) {
	var out []byte
	for _, b := range documents {
		if len(bytes.TrimSpace(b)) == 0 {
			continue
		}
		v, err := canon.Decode(b)
		if err != nil {
			return nil, p.refuse("not read")
		}
		plain, err := canon.Encode(v, canon.Line)
		if err != nil {
			return nil, p.refuse("not read")
		}
		out = append(out, bytes.ToLower(plain)...)
	}
	return out, nil
}

// judgePlantedWord: each planted word stands in an output where it may, which shows that the run can see it, and in
// none where it may not.
func judgePlantedWord(b *bench) {
	words, outputs := b.all(plantedWordItem), b.all(wordOutputItem)
	if len(words) == 0 || len(outputs) == 0 {
		return
	}
	labels, held := valuesOf(words, "word"), valuesOf(words, "held")
	var judged []RecordItem
	for _, it := range outputs {
		word, output := it.Values.Text("word"), it.Values.Text("output")
		said := append(labelled("word", word), labelled("output", output)...)
		planted, own := slices.Contains(labels, word), slices.Contains(held, output)
		b.ran(planted, it, said, "a word nobody planted")
		b.ran(!own, it, said, "the output is the one that holds a planted word")
		if planted && !own {
			judged = append(judged, it)
		}
	}
	for _, it := range words {
		b.wordStands(it, judged)
	}
	b.judged(judged)
}

// wordStands holds one word to the outputs marked for it.
func (b *bench) wordStands(it RecordItem, outputs []RecordItem) {
	word := it.Values.Text("word")
	labels := labelled("word", word)
	holders, looked := b.record.wordsIn[word]
	if !looked {
		b.shows(false, it, labels, "the outputs of the run were not read")
		return
	}
	may, mayNot, seen := 0, 0, false
	var marked []string
	for _, out := range outputs {
		if out.Values.Text("word") != word {
			continue
		}
		name := out.Values.Text("output")
		stands := slices.Contains(holders, name)
		marked = append(marked, name)
		if yes(out, "may") {
			may++
			seen = seen || stands
			continue
		}
		mayNot++
		said := append(labelled("word", word), labelled("output", name)...)
		b.finds(stands, out, said, "the planted word stands in an output where it may not", 0)
		b.shows(len(b.record.outputs[name]) > 0, out, said, "an output where the word may not stand is empty")
	}
	b.shows(may > 0, it, labels, "no output is named where the word may stand")
	b.shows(mayNot > 0, it, labels, "no output is named where the word may not stand")
	b.ran(may == 0 || seen, it, labels, "the word stands in no output where it may, so the run could not have seen it")
	for _, name := range beyond(holders, marked) {
		b.shows(false, it, append(labelled("word", word), labelled("output", name)...),
			"an output that holds the word is not marked")
	}
}
