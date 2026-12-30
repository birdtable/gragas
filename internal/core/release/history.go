package release

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// HistoryEntry is one entry read from a line, with where it was and its own digest:
// the canonical digest of the line, which the entry after it names.
type HistoryEntry struct {
	model.HistoryEntry
	// Line is the line of the file the entry was read from, from 1.
	Line int
	// Digest is the canonical digest of the line.
	Digest model.Digest
}

// Skipped is a line that could not be read as an entry. It is not an entry
// and the chain goes on without it (store.state-files.5).
type Skipped struct {
	// Line is the line of the file, from 1.
	Line int
	// Why says what is wrong with it, in words a person reads.
	Why string
}

// Kind is what a finding of the chain is about.
type Kind string

const (
	// BrokenPrevious is an entry whose previous digest is the digest of no
	// entry with a lower number: a line was rewritten or removed.
	BrokenPrevious Kind = "broken-previous"
	// MissingPrevious is an entry after the first that names no previous.
	MissingPrevious Kind = "missing-previous"
	// Gap is a number, or a run of numbers, that no entry holds although a
	// higher one exists.
	Gap Kind = "gap"
	// RestartNotFirst is a restart entry that is not the first of its file: a
	// restart begins a history, and is never appended to one.
	RestartNotFirst Kind = "restart-not-first"
)

// RestartKind is the kind of the entry gragas history restart writes: the
// first of a fresh history, which names the last entry of the one it replaced
// and nothing else of it.
const RestartKind = "restart"

// CheckerReviewKind is the kind of the entry that records a review of a
// checker code artifact: entity checker:<name>, the reviewer in who, and the
// artifact's digest in reviewed, which it must hold. It changes no lifecycle
// field, so it has no after.
const CheckerReviewKind = model.CheckerReviewKind

// Restart is the chain's restart entry, the first of its file, and whether it
// has one.
func (c Chain) Restart() (HistoryEntry, bool) {
	if len(c.Entries) == 0 || c.Entries[0].Kind != RestartKind || c.Entries[0].Number != 1 {
		return HistoryEntry{}, false
	}
	return c.Entries[0], true
}

// Last is the digest of the chain's last entry, "" for an empty chain: the
// digest a restart of it names.
func (c Chain) Last() model.Digest {
	if len(c.Entries) == 0 {
		return ""
	}
	return c.Entries[len(c.Entries)-1].Digest
}

// Finding is one thing wrong with the chain. A shared sequence number is
// normal after a merge (A38) and is never one.
type Finding struct {
	Kind Kind
	// Number is the entry's number; for a gap the first number missing.
	Number int
	// Line is the entry's line; for a gap the line of the entry after it.
	Line int
	// Msg says what is wrong, in words a person reads.
	Msg string
}

// Chain is the history as read: the entries in order, what was skipped, and
// what the check of the links found.
type Chain struct {
	// Entries are the entries read, by number, then when, then plan digest,
	// then the line's own digest, so that two files with the same lines in any
	// order give the same sequence.
	Entries []HistoryEntry
	// Skipped are the lines that were not entries, in file order.
	Skipped []Skipped
	// Findings are the broken links and gaps, in the order of Entries.
	Findings []Finding
}

// Next is the number the next append takes: the highest number plus one, one
// for an empty history. It is what the apply path puts in the delta.
func (c Chain) Next() int {
	if len(c.Entries) == 0 {
		return 1
	}
	return c.Entries[len(c.Entries)-1].Number + 1
}

// Lines splits file content into its lines, leaving out a blank one and the
// carriage return of a CRLF.
func Lines(data []byte) [][]byte {
	lines, _ := split(data)
	return lines
}

// split is Lines with the line of the file each came from.
func split(data []byte) (lines [][]byte, at []int) {
	n := 0
	for len(data) > 0 {
		n++
		var line []byte
		line, data, _ = bytes.Cut(data, []byte("\n"))
		line = bytes.TrimRight(line, "\r")
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		lines, at = append(lines, line), append(at, n)
	}
	return lines, at
}

// ReadFile reads the content of history.jsonl: ReadHistory over its lines, the
// lines of the file numbering any that are skipped.
func ReadFile(data []byte) Chain {
	lines, at := split(data)
	return read(lines, at)
}

// ReadHistory reads lines, one entry each, in one pass: each is decoded and
// digested once, the entries are put in order, and the digest each names as
// the one before it is looked up. A line that is not an entry is skipped and
// listed. The lines are numbered from 1 in the order given.
func ReadHistory(lines [][]byte) Chain {
	return read(lines, nil)
}

func read(lines [][]byte, at []int) Chain {
	var c Chain
	c.Entries = make([]HistoryEntry, 0, len(lines))
	for i, line := range lines {
		n := i + 1
		if at != nil {
			n = at[i]
		}
		e, err := historyEntryOf(line)
		if err != nil {
			c.Skipped = append(c.Skipped, Skipped{Line: n, Why: err.Error()})
			continue
		}
		e.Line = n
		c.Entries = append(c.Entries, e)
	}
	slices.SortStableFunc(c.Entries, func(a, b HistoryEntry) int {
		return cmp.Or(
			cmp.Compare(a.Number, b.Number),
			strings.Compare(a.When, b.When),
			strings.Compare(string(a.Plan), string(b.Plan)),
			strings.Compare(string(a.Digest), string(b.Digest)),
		)
	})
	c.Findings = check(c.Entries)
	return c
}

// check lists the links that do not hold. An entry's previous must be the
// digest of an entry with a lower number; entries that share a number and
// name the same parent both hold. Numbers must run on from 1 without a hole.
func check(entries []HistoryEntry) []Finding {
	lowest := make(map[model.Digest]int, len(entries))
	for _, e := range entries {
		if _, seen := lowest[e.Digest]; !seen {
			lowest[e.Digest] = e.Number
		}
	}
	var out []Finding
	seen := 0
	for _, e := range entries {
		if e.Number > seen+1 {
			out = append(out, Finding{Kind: Gap, Number: seen + 1, Line: e.Line, Msg: gapText(seen+1, e.Number-1)})
		}
		seen = max(seen, e.Number)
		if e.Kind == RestartKind && (e.Number != 1 || e.Line != entries[0].Line) {
			out = append(out, Finding{Kind: RestartNotFirst, Number: e.Number, Line: e.Line,
				Msg: fmt.Sprintf("entry %d is a restart, and a restart begins a history: it is the first entry of its file, never appended", e.Number)})
			continue
		}
		switch n, ok := lowest[e.Previous]; {
		case e.Previous == "" && e.Number == 1:
		case e.Previous == "":
			out = append(out, Finding{Kind: MissingPrevious, Number: e.Number, Line: e.Line,
				Msg: fmt.Sprintf("entry %d names no previous entry, so the chain does not reach back from it", e.Number)})
		case !ok || n >= e.Number:
			out = append(out, Finding{Kind: BrokenPrevious, Number: e.Number, Line: e.Line,
				Msg: fmt.Sprintf("entry %d names %s as the entry before it, and no entry with a lower number has that digest: a line was rewritten or removed", e.Number, e.Previous)})
		}
	}
	return out
}

func gapText(from, to int) string {
	if from == to {
		return fmt.Sprintf("no entry has number %d, and a higher one exists", from)
	}
	return fmt.Sprintf("no entry has a number from %d to %d, and a higher one exists", from, to)
}

// historyEntryOf reads one line. Every field the schema requires must be there with
// its type; a field the reader does not know is left alone, since a newer
// writer may add one.
func historyEntryOf(line []byte) (HistoryEntry, error) {
	v, err := canon.Decode(line)
	if err != nil {
		// canon's detail can quote a key of the file, so it is not said
		if ce, ok := errors.AsType[*canon.Error](err); ok {
			err = &canon.Error{Kind: ce.Kind, Offset: ce.Offset}
		}
		return HistoryEntry{}, fmt.Errorf("the line is not JSON: %w", err)
	}
	o, ok := v.(canon.Object)
	if !ok {
		return HistoryEntry{}, fmt.Errorf("the line is not an object")
	}
	var e HistoryEntry
	f, err := intField(o, "format")
	if err != nil {
		return HistoryEntry{}, err
	}
	n, err := intField(o, "number")
	if err != nil {
		return HistoryEntry{}, err
	}
	if n < 1 {
		return HistoryEntry{}, fmt.Errorf("the number %d is not 1 or more", n)
	}
	e.Format, e.Number = f, n
	for _, s := range []struct {
		key string
		to  *string
	}{{"kind", &e.Kind}, {"entity", &e.Entity}, {"who", &e.Who}, {"when", &e.When}} {
		if *s.to, err = textField(o, s.key, true); err != nil {
			return HistoryEntry{}, err
		}
	}
	// A restart names what it replaced; any other entry may not carry it. A
	// checker review names the digest it is of.
	restart, review := e.Kind == RestartKind, e.Kind == CheckerReviewKind
	for _, s := range []struct {
		key      string
		to       *string
		required bool
	}{
		{"plan", (*string)(&e.Plan), true}, {"previous", (*string)(&e.Previous), false},
		{"decision", &e.Decision, false}, {"reverts", (*string)(&e.Reverts), false}, {"command", &e.Command, false},
		{"restarts", (*string)(&e.Restarts), restart}, {"tree", (*string)(&e.Tree), restart},
		{"ids_lock", (*string)(&e.IDsLock), restart}, {"engine", &e.Engine, false}, {"reason", &e.Reason, restart},
		{"reviewed", (*string)(&e.Reviewed), review},
	} {
		if *s.to, err = textField(o, s.key, s.required); err != nil {
			return HistoryEntry{}, err
		}
	}
	// A source, a decision, a tool and the governance have no lifecycle, so
	// their entries leave none.
	none := slices.ContainsFunc([]string{"source:", "decision:", "tool:", GovernanceEntity}, func(kind string) bool { return strings.HasPrefix(e.Entity, kind) })
	if e.After, err = lifecycleField(o, "after", !restart && !review && !none); err != nil {
		return HistoryEntry{}, err
	}
	if _, has := o["before"]; has {
		b, err := lifecycleField(o, "before", true)
		if err != nil {
			return HistoryEntry{}, err
		}
		e.Before = &b
	}
	if e.Changed, err = changedField(o); err != nil {
		return HistoryEntry{}, err
	}
	d, err := canon.DigestOf(v)
	if err != nil {
		return HistoryEntry{}, fmt.Errorf("the line cannot be digested: %w", err)
	}
	e.Digest = model.Digest(d.String())
	return e, nil
}

// changedField reads the fields an entry says moved outside the lifecycle.
func changedField(o canon.Object) ([]model.FieldChange, error) {
	v, ok := o["changed"]
	if !ok {
		return nil, nil
	}
	list, ok := v.(canon.Array)
	if !ok {
		return nil, fmt.Errorf("changed is not a list")
	}
	out := make([]model.FieldChange, len(list))
	for i, one := range list {
		m, ok := one.(canon.Object)
		if !ok {
			return nil, fmt.Errorf("changed holds a value that is not an object")
		}
		var err error
		if out[i].Field, err = textField(m, "field", true); err != nil {
			return nil, fmt.Errorf("changed: %w", err)
		}
		for key, to := range map[string]*model.Digest{"before": &out[i].Before, "after": &out[i].After} {
			t, err := textField(m, key, false)
			if err != nil {
				return nil, fmt.Errorf("changed: %w", err)
			}
			*to = model.Digest(t)
		}
	}
	return out, nil
}

func intField(o canon.Object, key string) (int, error) {
	v, ok := o[key]
	if !ok {
		return 0, fmt.Errorf("the line has no %s", key)
	}
	n, ok := v.(canon.Int)
	if !ok {
		return 0, fmt.Errorf("%s is not a whole number", key)
	}
	return int(n), nil
}

func textField(o canon.Object, key string, required bool) (string, error) {
	v, ok := o[key]
	if !ok {
		if required {
			return "", fmt.Errorf("the line has no %s", key)
		}
		return "", nil
	}
	s, ok := v.(canon.String)
	if !ok {
		return "", fmt.Errorf("%s is not text", key)
	}
	if required && s == "" {
		return "", fmt.Errorf("%s is empty", key)
	}
	return string(s), nil
}

func lifecycleField(o canon.Object, key string, required bool) (model.Lifecycle, error) {
	v, ok := o[key]
	if !ok {
		if required {
			return model.Lifecycle{}, fmt.Errorf("the line has no %s", key)
		}
		return model.Lifecycle{}, nil
	}
	m, ok := v.(canon.Object)
	if !ok {
		return model.Lifecycle{}, fmt.Errorf("%s is not an object", key)
	}
	var l model.Lifecycle
	for _, s := range []struct {
		field string
		to    *string
	}{{"status", (*string)(&l.Status)}, {"owner", &l.Owner}, {"review_by", &l.ReviewBy}, {"zero_by", &l.ZeroBy}, {"replaced_by", (*string)(&l.ReplacedBy)}} {
		t, err := textField(m, s.field, false)
		if err != nil {
			return model.Lifecycle{}, fmt.Errorf("%s: %w", key, err)
		}
		*s.to = t
	}
	return l, nil
}
