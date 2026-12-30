package release

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// WithdrawnPath is where a rulebook's repository holds its withdrawn list.
const WithdrawnPath = "withdrawn.json"

// OldWithdrawnPath is a list in YAML, which is known by name alone and never
// read: a rulebook that holds it and no WithdrawnPath is refused
// (OldList), since what it withdraws is not known.
const OldWithdrawnPath = "withdrawn.yaml"

// OldList is the refusal of a rulebook that holds its list at OldWithdrawnPath
// and none at WithdrawnPath: what is read, and how the list gets there.
func OldList() *Refused {
	return refuse(WithdrawnMalformed, "%s is not read, so what it withdraws is not known: %s", OldWithdrawnPath, CarryOldList)
}

// CarryOldList is what a maintainer does with a list at OldWithdrawnPath.
const CarryOldList = "write the list as " + CarriedList

// CarriedList is CarryOldList after its first words: the file, its form, and
// the old one deleted.
const CarriedList = WithdrawnPath + `, {"format":1,"withdrawn":[{"release":"1.2.3","reason":"one sentence","date":"2026-12-01"}]}, and delete ` + OldWithdrawnPath

// WithdrawnVersion is the version of the withdrawn list this engine reads.
const WithdrawnVersion = 1

// MaxWithdrawn is the most bytes a withdrawn list may hold.
const MaxWithdrawn = 1 << 20

// Withdrawn is a withdrawn list as read (S11): the releases no longer to be
// used, and whether the rulebook is archived. It is read unsigned, and a
// forged one can fake a withdrawal or hide one (S11 accepts that).
type Withdrawn struct {
	// Entries is each release withdrawn, in the order the list names them.
	Entries []Withdrawal
	// Archived is the rulebook's archive, or nil when it is not archived.
	// Decides: whether a fetch warns that the rulebook is frozen.
	Archived *Archived
}

// Withdrawal is one release the list withdraws.
type Withdrawal struct {
	// Release is the version withdrawn. Decides: a fetch of it warns.
	Release string
	// Reason is the maintainer's sentence. Display only.
	Reason string
	// Date is when it was withdrawn, YYYY-MM-DD. Display only.
	Date string
	// Line is the list's line it starts on. Display only.
	Line int
}

// Archived is a rulebook frozen with a successor (S10's archived rulebook).
type Archived struct {
	// Successor is the rulebook to switch to, as its maintainer names it.
	// Display only.
	Successor string
	// Date is when it was archived, YYYY-MM-DD. Display only.
	Date string
}

var (
	semverRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	dateRE   = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)
)

// ParseWithdrawn reads a withdrawn list. The format, which
// docs/architecture.md holds, is one JSON object, no key in it twice, with
// three keys: format, the whole number 1; withdrawn, a list of entries each
// with release (a version major.minor.patch), reason (a sentence) and date
// (YYYY-MM-DD), no release named twice; and archived, absent or an object of
// successor and date. Any other key is refused with its line; a newer format
// ends not ready.
func ParseWithdrawn(data []byte) (Withdrawn, error) {
	if len(data) > MaxWithdrawn {
		return Withdrawn{}, refuse(WithdrawnMalformed, "%s holds %d bytes, over the %d a withdrawn list may", WithdrawnPath, len(data), MaxWithdrawn)
	}
	v, err := ordered.ParseJSON(data)
	if err != nil {
		return Withdrawn{}, refuse(WithdrawnMalformed, "%s: %v", WithdrawnPath, err)
	}
	top, ok := v.(*ordered.Map)
	if !ok {
		return Withdrawn{}, refuse(WithdrawnMalformed, "%s is not an object of format, withdrawn and archived", WithdrawnPath)
	}
	if err := onlyKeys(top, "format", "withdrawn", "archived"); err != nil {
		return Withdrawn{}, err
	}
	if err := withdrawnFormat(top); err != nil {
		return Withdrawn{}, err
	}
	entries, err := withdrawals(top)
	if err != nil {
		return Withdrawn{}, err
	}
	archived, err := archivedOf(top)
	if err != nil {
		return Withdrawn{}, err
	}
	return Withdrawn{Entries: entries, Archived: archived}, nil
}

// withdrawnFormat refuses a format key that is no whole number from 1, and
// ends not ready on a newer one.
func withdrawnFormat(top *ordered.Map) error {
	raw, _ := top.Get("format")
	switch n, is := ordered.Version(raw, WithdrawnVersion); is {
	case ordered.VersionRead:
		return nil
	case ordered.VersionNewer:
		theirs, ours := strconv.FormatInt(n, 10), strconv.Itoa(WithdrawnVersion)
		return &NotReady{What: withdrawnList, Theirs: theirs, Ours: ours, Msg: newerList(theirs, ours)}
	default:
		return refuse(WithdrawnMalformed, "%s:%d: format is not a whole number from 1", WithdrawnPath, top.KeyLine("format"))
	}
}

// withdrawnList is NotReady.What of a withdrawn list.
const withdrawnList = "withdrawn list"

// newerList says that a withdrawn list is of format theirs, where this engine
// reads ours.
func newerList(theirs, ours string) string {
	return WithdrawnPath + " is format " + theirs + " of the withdrawn list, and this engine reads format " + ours + ": not ready"
}

// NewerList is the sentence of a withdrawn list of a newer format, made again
// of its two numbers and fixed words, so that it quotes nothing; false for a
// NotReady of anything else, whose words can be a source's or a release's.
func (e *NotReady) NewerList() (string, bool) {
	_, theirs := strconv.ParseInt(e.Theirs, 10, 64)
	_, ours := strconv.ParseInt(e.Ours, 10, 64)
	if e.What != withdrawnList || theirs != nil || ours != nil {
		return "", false
	}
	return newerList(e.Theirs, e.Ours), true
}

// withdrawals is the withdrawn key's entries, refusing one out of its form
// and a release withdrawn twice; an absent or empty key is none.
func withdrawals(top *ordered.Map) ([]Withdrawal, error) {
	w, there := top.Get("withdrawn")
	if !there || w == nil {
		return nil, nil
	}
	list, ok := w.([]any)
	if !ok {
		return nil, refuse(WithdrawnMalformed, "%s:%d: withdrawn is not a list", WithdrawnPath, top.KeyLine("withdrawn"))
	}
	var out []Withdrawal
	for i, item := range list {
		e, err := withdrawal(item, i, top.KeyLine("withdrawn"))
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(x Withdrawal) bool { return x.Release == e.Release }) {
			return nil, refuse(WithdrawnMalformed, "%s:%d: release %s is withdrawn twice", WithdrawnPath, e.Line, e.Release)
		}
		out = append(out, e)
	}
	return out, nil
}

// archivedOf is the archived key, or nil when it is absent, refusing one
// that is not an object of successor and date. The archive is kept in the
// state file, so it is held to that file's own rules: a successor that is
// not blank once trimmed and a date that is a real day. One the state file
// would refuse, written there, would lock every later run out of the file.
func archivedOf(top *ordered.Map) (*Archived, error) {
	a, there := top.Get("archived")
	if !there {
		return nil, nil
	}
	m, ok := a.(*ordered.Map)
	if !ok {
		return nil, refuse(WithdrawnMalformed, "%s:%d: archived is not an object of successor and date", WithdrawnPath, top.KeyLine("archived"))
	}
	if err := onlyKeys(m, "successor", "date"); err != nil {
		return nil, err
	}
	succ, date := m.Str("successor"), dateOf(m)
	if strings.TrimSpace(succ) == "" || !realDay(date) {
		return nil, refuse(WithdrawnMalformed, "%s:%d: archived names its successor and its date, a real day YYYY-MM-DD", WithdrawnPath, m.Line)
	}
	return &Archived{Successor: succ, Date: date}, nil
}

// realDay says whether s is a day that exists, YYYY-MM-DD, as the state file
// reads one: 2026-02-30 has the shape and is no day.
func realDay(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Format(time.DateOnly) == s
}

func withdrawal(item any, i, listLine int) (Withdrawal, error) {
	m, ok := item.(*ordered.Map)
	if !ok {
		return Withdrawal{}, refuse(WithdrawnMalformed, "%s: entry %d of withdrawn (line %d) is not an object of release, reason and date", WithdrawnPath, i+1, listLine)
	}
	if err := onlyKeys(m, "release", "reason", "date"); err != nil {
		return Withdrawal{}, err
	}
	e := Withdrawal{Release: m.Str("release"), Reason: m.Str("reason"), Date: dateOf(m), Line: m.Line}
	switch {
	case !semverRE.MatchString(e.Release):
		return Withdrawal{}, refuse(WithdrawnMalformed, "%s:%d: release is not a version major.minor.patch", WithdrawnPath, m.Line)
	case e.Reason == "":
		return Withdrawal{}, refuse(WithdrawnMalformed, "%s:%d: the withdrawal of %s gives no reason", WithdrawnPath, m.Line, e.Release)
	case e.Date == "":
		return Withdrawal{}, refuse(WithdrawnMalformed, "%s:%d: the withdrawal of %s gives no date, YYYY-MM-DD", WithdrawnPath, m.Line, e.Release)
	}
	return e, nil
}

// dateOf is the date under "date" when it is YYYY-MM-DD, or "".
func dateOf(m *ordered.Map) string {
	s := m.Str("date")
	if !dateRE.MatchString(s) {
		return ""
	}
	return s
}

// onlyKeys refuses a key of m that is not one of keys, naming its line.
func onlyKeys(m *ordered.Map, keys ...string) error {
	for _, k := range m.Keys() {
		if !slices.Contains(keys, k) {
			var said any = word(k)
			if model.SecretFault(k) != "" {
				said = "(not shown: it may hold a login)"
			}
			return refuse(WithdrawnMalformed, "%s:%d: %s is no key of the withdrawn list here", WithdrawnPath, m.KeyLine(k), said)
		}
	}
	return nil
}
