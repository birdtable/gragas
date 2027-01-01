package proof

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/canon"
)

// Record is the JSON Lines record one output of a run may be: what line 1 says, and one item a later line.
type Record struct {
	ID, Kind, Commit, Began, Ended, Result string
	Where                                  RecordValues
	Items                                  []RecordItem
	// outputs is the bytes of each output an item of a command names (commandOutputs), for a judge alone: they are a
	// program's own words, so nothing prints them.
	outputs map[string][]byte
	// wordsIn is the names of the outputs that hold each planted word, by the word's label (wordsHeld). The word itself
	// is nowhere in a Record.
	wordsIn map[string][]string
}

// RecordItem is one line of the record after the first.
type RecordItem struct {
	// Line is the line it stands on, from 1.
	Line int
	// Name is the item's word, "check".
	Name   string
	Values RecordValues
}

// RecordValues holds the keys an object has, each as the form's kind of it: a string, an int64, a bool or a
// []string. A key the object leaves out is not in it.
type RecordValues map[string]any

// Text is the text of a key, a digest included; empty where the object has none.
func (v RecordValues) Text(key string) string {
	if s, ok := v[key].(string); ok {
		return s
	}
	return ""
}

// Whole is the number of a key, and whether the object has it.
func (v RecordValues) Whole(key string) (int64, bool) { n, ok := v[key].(int64); return n, ok }

// Flag is the yes or no of a key, and whether the object has it.
func (v RecordValues) Flag(key string) (value, ok bool) { value, ok = v[key].(bool); return value, ok }

// List is the list of a key; nil where the object has none.
func (v RecordValues) List(key string) []string {
	if l, ok := v[key].([]string); ok {
		return l
	}
	return nil
}

// ReadRecord reads the record that the output named name holds.
func ReadRecord(name string, b []byte) (*Record, error) {
	p := spot{name: name}
	if len(b) > maxOutputBytes {
		return nil, p.refuse("over 16 MiB")
	}
	// The count of lines is bounded before the file is cut into them.
	if bytes.Count(b, []byte("\n")) > maxItems+1 {
		return nil, p.refuse("more than 10000 items")
	}
	lines := bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n"))
	p.line = 1
	r, count, err := p.head(lines[0])
	if err != nil {
		return nil, err
	}
	switch {
	case count > maxItems:
		return nil, p.in("items").refuse("more than " + strconv.Itoa(maxItems))
	case count != int64(len(lines)-1):
		return nil, p.in("items").refuse("not the number of lines that follow")
	case count == 0:
		return nil, p.in("items").refuse("no item")
	}
	rows, seen := itemRows(), map[string]bool{}
	for i, line := range lines[1:] {
		p.line = i + 2
		item, row, err := p.item(line, rows)
		switch {
		case err != nil:
			return nil, err
		case row.only != "" && row.only != r.Kind:
			return nil, p.in("item").refuse("stands only in a record of kind " + row.only)
		}
		if row.once {
			key := onceKey(item, row)
			if seen[key] {
				return nil, p.in("item").refuse("a second item where one may be")
			}
			seen[key] = true
		}
		r.Items = append(r.Items, item)
	}
	return r, nil
}

// onceKey is what no two items of a record share: the name, and the value of each key the row is once per.
func onceKey(item RecordItem, row itemRow) string {
	var key strings.Builder
	key.WriteString(item.Name)
	for of := range strings.FieldsSeq(row.per) {
		fmt.Fprintf(&key, "\x00%v", item.Values[of])
	}
	return key.String()
}

// head reads line 1: the record without its items, and the number of them it says.
func (p spot) head(line []byte) (*Record, int64, error) {
	head, err := p.object(line)
	if err != nil {
		return nil, 0, err
	}
	w, ok := head["where"]
	if !ok {
		return nil, 0, p.in("where").refuse("missing")
	}
	delete(head, "where")
	values, err := p.values(head, lineOneKeys())
	if err != nil {
		return nil, 0, err
	}
	if n, _ := values.Whole("form"); n != 1 {
		return nil, 0, p.in("form").refuse("not 1")
	}
	r := &Record{
		ID: values.Text("id"), Kind: values.Text("kind"), Commit: values.Text("commit"),
		Began: values.Text("began"), Ended: values.Text("ended"), Result: values.Text("result"),
	}
	// A commit is a word a caller may hand to git: nothing but an object's id is taken for one.
	if !hexID(r.Commit) {
		return nil, 0, p.in("commit").refuse("not 40 or 64 small hex digits")
	}
	o, ok := w.(canon.Object)
	if !ok {
		return nil, 0, p.in("where").refuse("not an object")
	}
	if r.Where, err = p.in("where").values(o, whereKeys()); err != nil {
		return nil, 0, err
	}
	count, _ := values.Whole("items")
	return r, count, nil
}

func (p spot) item(line []byte, rows []itemRow) (RecordItem, itemRow, error) {
	it := RecordItem{Line: p.line}
	var row itemRow
	o, err := p.object(line)
	if err != nil {
		return it, row, err
	}
	name, ok := o["item"]
	if !ok {
		return it, row, p.in("item").refuse("missing")
	}
	if it.Name, err = p.in("item").text(name); err != nil {
		return it, row, err
	}
	at := slices.IndexFunc(rows, func(r itemRow) bool { return r.name == it.Name })
	if at < 0 {
		return it, row, p.in("item").refuse("an unknown item")
	}
	row = rows[at]
	delete(o, "item")
	if it.Values, err = p.values(o, row.keys); err != nil {
		return it, row, err
	}
	if it.Name == commandItem {
		err = p.caseHeld(it)
	}
	return it, row, err
}

// values reads an object against its closed list of keys.
func (p spot) values(o canon.Object, fields map[string]recordKey) (RecordValues, error) {
	var must, may []string
	for _, k := range canon.SortedKeys(fields) {
		if fields[k].may || fields[k].only != nil {
			may = append(may, k)
		} else {
			must = append(must, k)
		}
	}
	if err := p.keys(o, must, may); err != nil {
		return nil, err
	}
	out := RecordValues{}
	for _, k := range canon.SortedKeys(o) {
		v, err := p.in(k).value(o[k], fields[k])
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	// The keys that stand only with another key's value, once that value has been read.
	for _, k := range canon.SortedKeys(fields) {
		f := fields[k]
		if f.only == nil {
			continue
		}
		_, there := out[k]
		switch holds := out[f.only.key] == f.only.value; {
		case there && !holds:
			return nil, p.in(k).refuse("stands only with another value of " + f.only.key)
		case !there && holds && !f.may:
			return nil, p.in(k).refuse("missing")
		}
	}
	return out, nil
}

// bounded is a whole number inside the bounds of form, where it has one.
func (p spot) bounded(v canon.Value, form *valueForm) (any, error) {
	n, err := p.whole(v)
	if err == nil && form != nil && (n < form.low || n > form.high) {
		return nil, p.refuse(fmt.Sprintf("not from %d to %d", form.low, form.high))
	}
	return n, err
}

// listed is a list of texts, held to the form of its key.
func (p spot) listed(v canon.Value, f recordKey) (any, error) {
	most := maxList
	if f.most > 0 {
		most = f.most
	}
	out, err := p.texts(v, most)
	if err != nil || f.form == nil {
		return out, err
	}
	switch at, why := f.form.heldList(out); {
	case why == "":
		return out, nil
	case at < 0:
		return nil, p.refuse(why)
	default:
		return nil, p.nth(at).refuse(why)
	}
}

func (p spot) value(v canon.Value, f recordKey) (any, error) {
	switch f.kind {
	case wholeKind:
		return p.bounded(v, f.form)
	case flagKind:
		return p.flag(v)
	case listKind:
		return p.listed(v, f)
	case textKind, digestKind, numberKind, dateKind:
	}
	s, err := p.text(v)
	switch {
	case err != nil:
		return nil, err
	case f.kind == digestKind:
		if _, err := canon.ParseDigest(s); err != nil {
			return nil, p.refuse("not a digest, sha256: and 64 small hex digits")
		}
	case f.kind == numberKind && (s == "" || strings.Trim(s, "0123456789") != ""):
		return nil, p.refuse("not a number written as text")
	case f.kind == dateKind:
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return nil, p.refuse("not a day, written 2030-01-02")
		}
	case f.words != nil && !slices.Contains(f.words, s):
		return nil, p.refuse("not one of " + strings.Join(f.words, ", "))
	case f.form != nil && f.form.bad(s) != "":
		return nil, p.refuse(f.form.bad(s))
	}
	return s, nil
}
