package release

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/canon"
)

// The writer of the withdrawn list (withdraw) and the check a fetch makes of a
// list it reads against the list it kept. The list is read unsigned (S11), so
// nothing here says who wrote it. What a machine can hold it to is that the
// list only grows: an entry it has seen is never dropped and never changed
// (A9: nothing reverses a withdrawal), so a list that would hide a withdrawal
// this machine has read is refused, not taken.

// Listed is the entry of l that withdraws release, and whether there is one.
func Listed(l Withdrawn, release string) (Withdrawal, bool) {
	for _, e := range l.Entries {
		if e.Release == release {
			return e, true
		}
	}
	return Withdrawal{}, false
}

// AppendOnly refuses the list now when it drops or changes an entry the list
// kept holds: the release, the reason or the date. Entries now adds, and an
// archive it adds, are taken. The line an entry starts on is not compared, as
// an entry added above another moves it and changes nothing it says.
func AppendOnly(kept, now Withdrawn) error {
	for _, k := range kept.Entries {
		n, ok := Listed(now, k.Release)
		switch {
		case !ok:
			return refuse(WithdrawnRewritten, "%s no longer withdraws %s, which the list kept on this machine withdraws (%s, %s): a withdrawal is never taken back",
				WithdrawnPath, k.Release, k.Date, cut(k.Reason))
		case n.Reason != k.Reason || n.Date != k.Date:
			return refuse(WithdrawnRewritten, "%s:%d: the withdrawal of %s says %q of %s, and the list kept on this machine says %q of %s: an entry is never changed",
				WithdrawnPath, n.Line, k.Release, cut(n.Reason), n.Date, cut(k.Reason), k.Date)
		}
	}
	if kept.Archived != nil && (now.Archived == nil || *now.Archived != *kept.Archived) {
		return refuse(WithdrawnRewritten, "%s no longer says the rulebook is archived with the successor %s, which the list kept on this machine says", WithdrawnPath, cut(kept.Archived.Successor))
	}
	return nil
}

// Reason refuses a reason the list cannot hold as one sentence on one line:
// an empty one, one that is not UTF-8, one with a line break or a control
// character, or one longer than a line of the list should be.
func Reason(reason string) error {
	switch {
	case strings.TrimSpace(reason) == "":
		return refuse(WithdrawnMalformed, "a withdrawal gives a reason, a sentence")
	case !utf8.ValidString(reason):
		return refuse(WithdrawnMalformed, "the reason is not UTF-8 text")
	case strings.IndexFunc(reason, unicode.IsControl) >= 0:
		return refuse(WithdrawnMalformed, "the reason is one line, with no line break or control character")
	case len(reason) > maxReason:
		return refuse(WithdrawnMalformed, "the reason is %d bytes, over the %d one line of the list holds", len(reason), maxReason)
	}
	return nil
}

// maxReason is the most bytes a reason may hold.
const maxReason = 400

// WithWithdrawal is the withdrawn list l with w added at its end, written
// whole: the format, each entry in order and the archive. The list is the
// engine's to write, like the history, so it is written from what it holds
// and not edited in place. The bytes are read back before they are returned,
// so a list this package would refuse is never written.
func WithWithdrawal(l Withdrawn, w Withdrawal) ([]byte, error) {
	if _, ok := Listed(l, w.Release); ok {
		return nil, refuse(WithdrawnMalformed, "%s withdraws %s already", WithdrawnPath, w.Release)
	}
	if err := Reason(w.Reason); err != nil {
		return nil, err
	}
	out, back, err := writeList(l, Withdrawn{Entries: append(append([]Withdrawal(nil), l.Entries...), w), Archived: l.Archived})
	if err != nil {
		return nil, err
	}
	if _, ok := Listed(back, w.Release); !ok {
		return nil, refuse(WithdrawnMalformed, "%s, written, does not withdraw %s", WithdrawnPath, w.Release)
	}
	return out, nil
}

// writeList is the withdrawn list next as the file's bytes, and as they read
// back: a list this package would refuse, or one that takes back what kept,
// the list it is written over, holds, is not written.
func writeList(kept, next Withdrawn) ([]byte, Withdrawn, error) {
	entries := canon.Array{}
	for _, e := range next.Entries {
		entries = append(entries, canon.Object{
			"release": canon.String(e.Release), "reason": canon.String(e.Reason), "date": canon.String(e.Date)})
	}
	list := canon.Object{"format": canon.Int(WithdrawnVersion), "withdrawn": entries}
	if a := next.Archived; a != nil {
		list["archived"] = canon.Object{"successor": canon.String(a.Successor), "date": canon.String(a.Date)}
	}
	out, err := canon.Encode(list, canon.Document)
	if err != nil {
		return nil, Withdrawn{}, fmt.Errorf("write %s: %w", WithdrawnPath, err)
	}
	back, err := ParseWithdrawn(out)
	if err != nil {
		return nil, Withdrawn{}, err
	}
	return out, back, AppendOnly(kept, back)
}
