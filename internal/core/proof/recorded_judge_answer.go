package proof

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// The judges of an answer read what a program printed for a machine or a person, beside what a project's own test says
// to look for in it.

const (
	resultKeysItem = "result-keys"
	sourceItem     = "source-answer"
)

func answerItems() []itemRow {
	return []itemRow{
		{resultKeysItem, true, "", "test", map[string]recordKey{
			"word": labelKey(), "changes": labelKey(), "next": labelKey(), "error": labelKey(),
		}},
		{sourceItem, true, "source", "test", map[string]recordKey{
			"source": labelKey(), "values": manyKey(1, notALabel), "reason": labelKey(),
			"readable": textKey(), "unreadable": textKey(),
		}},
	}
}

func answerJudges() []RecordedJudge {
	return []RecordedJudge{
		{"one-result", []string{commandItem, resultKeysItem}, judgeOneResult},
		{"unknown-not-zero", []string{sourceItem}, judgeUnknownNotZero},
	}
}

// judgeUnknownNotZero: a value of a source that can't be read is answered as null or unknown, with a reason.
func judgeUnknownNotZero(b *bench) {
	var judged []RecordItem
	for _, it := range b.all(sourceItem) {
		labels := labelled("source", it.Values.Text("source"))
		read, gone, ok := b.outputsOf(it, labels, "readable", "unreadable")
		if !ok {
			continue
		}
		was, is, _ := jsonObject(read)
		if !is {
			b.ran(false, it, labels, "the answer with the source readable is no JSON object")
			continue
		}
		judged = append(judged, it)
		now, is, known := jsonObject(gone)
		b.ran(known, it, labels, "the answer with the source unreadable is JSON that is not read here")
		b.finds(known && !is, it, labels, "the answer with the source unreadable is not one JSON object", 0)
		if !is {
			continue
		}
		reason, _ := valueAt(now, it.Values.Text("reason"))
		b.finds(!saidText(reason), it, labels, "gives no reason for a source it could not read", 0)
		for _, path := range it.Values.List("values") {
			at := append(labelled("source", it.Values.Text("source")), labelled("value", path)...)
			before, there := valueAt(was, path)
			b.ran(there && !unknown(before), it, at, "a value of it is not known with the source readable")
			after, there := valueAt(now, path)
			b.finds(!there, it, at, "leaves a value of it out, and does not say that it is unknown", 0)
			b.finds(there && !unknown(after), it, at, "answers a value of it that it could not read", 0)
		}
	}
	b.judged(judged)
}

// valueAt is the value of an object at a path of keys, a dot between each two.
func valueAt(o canon.Object, path string) (canon.Value, bool) {
	first, rest, deeper := strings.Cut(path, ".")
	v, there := o[first]
	if !there || !deeper {
		return v, there
	}
	inner, is := v.(canon.Object)
	if !is {
		return nil, false
	}
	return valueAt(inner, rest)
}

// unknown is whether v says that a value is not known.
func unknown(v canon.Value) bool {
	s, text := v.(canon.String)
	_, null := v.(canon.Null)
	return null || text && s == "unknown"
}

// judgeOneResult holds the objects of commands with no document of their own to the project's four keys.
func judgeOneResult(b *bench) {
	keys, named := b.one(resultKeysItem)
	if !named {
		return
	}
	word, changes := keys.Values.Text("word"), keys.Values.Text("changes")
	next, failure := keys.Values.Text("next"), keys.Values.Text("error")
	all := []string{word, changes, next, failure}
	slices.Sort(all)
	if len(slices.Compact(all)) != 4 {
		b.ran(false, keys, nil, "one key for two of the four")
		return
	}
	eachProgram(b.of("json"), b.of("json-failure"), func(done, failed []shown) {
		if !slices.ContainsFunc(done, func(s shown) bool { return !s.same(done[0], "") }) {
			b.lacks("the case json for two commands of each program")
		}
		if len(failed) == 0 {
			b.lacks("the case json-failure for each program")
		}
		four := resultShape{word: word, changes: changes, next: next, failure: failure}
		for _, s := range done {
			b.oneResult(s, four, false)
		}
		for _, s := range failed {
			b.oneResult(s, four, true)
		}
	})
}

// resultShape is the project's four keys.
type resultShape struct{ word, changes, next, failure string }

// oneResult holds the object of one command to the four keys; fails says that the command is one that must fail.
func (b *bench) oneResult(s shown, keys resultShape, fails bool) {
	if !b.tells(s, false) || !b.short(s) {
		return
	}
	if fails {
		b.ran(!s.exits(0), s.RecordItem, nil, "case "+s.name()+": the command did not fail")
	} else {
		b.ran(s.exits(0), s.RecordItem, nil, "case "+s.name()+": the command failed")
	}
	o, is, known := jsonObject(s.out)
	b.ran(known, s.RecordItem, nil, "case "+s.name()+": stdout is JSON that is not read here")
	b.fault(known && !is, s, "stdout is not one JSON object")
	if !is {
		return
	}
	_, listed := o[keys.changes].(canon.Array)
	b.fault(!saidText(o[keys.word]), s, "lacks the ending word")
	b.fault(!listed, s, "lacks the changes")
	b.fault(!saidText(o[keys.next]), s, "lacks the next line")
	if fails {
		object, is := o[keys.failure].(canon.Object)
		b.fault(!is || !saidText(object["kind"]), s, "lacks an error with its kind")
	}
}

// saidText is whether v is a text that says something.
func saidText(v canon.Value) bool {
	s, ok := v.(canon.String)
	return ok && s != ""
}
