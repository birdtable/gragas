package release

import "github.com/birdtable/gragas/internal/model"

// The writer of a rulebook's archive (archive): the archived key of the
// withdrawn list, its history entry, and which rules the map toward the
// successor leaves out. An archive is never taken back, as AppendOnly holds.

// WithArchive is the withdrawn list l with the archive a, written whole as
// WithWithdrawal writes it. A list that is archived already is refused,
// whatever its successor, and so is an archive the list cannot hold
// (archivedOf).
func WithArchive(l Withdrawn, a Archived) ([]byte, error) {
	if l.Archived != nil {
		return nil, refuse(WithdrawnMalformed, "%s says already that the rulebook is archived, with the successor %s", WithdrawnPath, cut(l.Archived.Successor))
	}
	out, back, err := writeList(l, Withdrawn{Entries: l.Entries, Archived: &a})
	if err != nil {
		return nil, err
	}
	if back.Archived == nil || *back.Archived != a {
		return nil, refuse(WithdrawnMalformed, "%s, written, does not say the archive with the successor %s", WithdrawnPath, cut(a.Successor))
	}
	return out, nil
}

// ArchiveRecord is the history entry an archive of the rulebook named name
// writes: the rulebook, active before and retired after. Nothing reverses it.
func ArchiveRecord(name string) Record {
	return Record{Kind: "archive", Entity: "rulebook:" + name,
		Before: &model.Lifecycle{Status: model.Active}, After: model.Lifecycle{Status: model.Retired}}
}

// Unmapped is each active rule of book that m, its rule map as RuleMapOf
// makes it, holds no row for, in the book's order. A project that switches by
// the map is told nothing of such a rule.
func Unmapped(book model.Book, m RuleMap) []model.RuleID {
	rows := make(map[model.RuleID]bool, len(m.Rows))
	for _, r := range m.Rows {
		rows[r.Left] = true
	}
	var out []model.RuleID
	for _, r := range book.Rules {
		if r.Status == model.Active && !rows[r.ID] {
			out = append(out, r.ID)
		}
	}
	return out
}
