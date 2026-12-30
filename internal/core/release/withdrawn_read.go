package release

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// WithdrawnRead is a rulebook's withdrawn list as a project read it: at the
// tip of its source's default branch, never at a tag, so a withdrawal made
// after a release reaches every project that pins it (S11).
type WithdrawnRead struct {
	// List is the list read; empty when the tip holds none.
	List Withdrawn
	// Commit is the commit the list was read at, the kept tip's for a cached
	// read with or without a list, "" when a live tip holds no list. Display
	// only: "withdrawn list as of <commit>".
	Commit string
	// Cached is whether the source could not be reached, so the list is the
	// one at the last tip the cache kept. Decides: whether the list is as old
	// as the last fetch that reached the source.
	Cached bool
	// Unread is, beside Cached, the words that say why the source was not
	// read, and else "". Display only.
	Unread string
}

// ReadWithdrawn reads the withdrawn list of the rulebook at source through
// Medium.Withdrawn. A tip with no list has none withdrawn; a kept tip with no
// list is still cached, as of that tip, so a blocked fetch is never read as
// a live one. A list at OldWithdrawnPath alone is refused (OldList), so it is
// never read as none, and so is something at WithdrawnPath that is no plain
// file. A list that breaks its format is refused malformed, and one
// that no longer withdraws a release kept withdraws, or no longer names the
// archive kept names, kept being this machine's last read of the list, is
// refused rewritten (StillWithdraws, StillArchived). A source that cannot be
// reached with no tip kept is the error matching port.ErrNotFetched.
func ReadWithdrawn(ctx context.Context, medium port.Medium, source string, kept model.WithdrawnList) (WithdrawnRead, error) {
	var out WithdrawnRead
	tip, err := medium.Withdrawn(ctx, source)
	switch {
	case errors.Is(err, port.ErrOldList):
		return WithdrawnRead{}, OldList()
	case errors.Is(err, port.ErrNoPlainList):
		return WithdrawnRead{}, refuse(WithdrawnMalformed, "%s is a link, a folder or a submodule, so what it withdraws is not known: write the list as a plain file", WithdrawnPath)
	case errors.Is(err, fs.ErrNotExist):
		out.Commit, out.Cached, out.Unread = tip.Commit, tip.Cached, tip.Unread
	case err != nil:
		return WithdrawnRead{}, fmt.Errorf("read %s at the tip of %s: %w", WithdrawnPath, source, err)
	default:
		out.Commit, out.Cached, out.Unread = tip.Commit, tip.Cached, tip.Unread
		if out.List, err = ParseWithdrawn(tip.Bytes); err != nil {
			return WithdrawnRead{}, err
		}
	}
	if out.Cached && out.Unread == "" {
		out.Unread = "could not be reached"
	}
	if err := StillWithdraws(kept.Releases, out.List); err != nil {
		return WithdrawnRead{}, err
	}
	if err := StillArchived(kept.Archived, out.List); err != nil {
		return WithdrawnRead{}, err
	}
	return out, nil
}

// StillArchived refuses the list now when kept, the archive this machine's
// last read of the list named, is not the archive now names: an archive is
// never taken back, as AppendOnly holds of the list kept beside it, so a list
// that drops or changes one this machine has read is a list rewritten. A nil
// kept holds nothing.
func StillArchived(kept *model.StateArchive, now Withdrawn) error {
	if kept == nil {
		return nil
	}
	if a := now.Archived; a == nil || a.Successor != kept.Successor || a.Date != kept.Date {
		return refuse(WithdrawnRewritten, "%s no longer says the rulebook is archived with the successor %s of %s, which this machine's last read of it says: an archive is never taken back",
			WithdrawnPath, word(kept.Successor), kept.Date)
	}
	return nil
}

// Shown is a word of the unsigned list, such as an archive's successor, as a
// message shows it: quoted, so no control character reaches a terminal, and
// clipped to a line.
func Shown(s string) string { return strconv.Quote(clip(s)) }

// StateArchive is the archive of l as the state file keeps it, nil when l
// names none.
func StateArchive(l Withdrawn) *model.StateArchive {
	if l.Archived == nil {
		return nil
	}
	return &model.StateArchive{Successor: l.Archived.Successor, Date: l.Archived.Date}
}

// StillWithdraws refuses the list now when it does not withdraw a release in
// kept: a withdrawal is never taken back (A9), so a list that drops one this
// machine has read is a list rewritten, not a release returned. A machine
// keeps only the releases, so a reason or a date changed is not seen here.
func StillWithdraws(kept []string, now Withdrawn) error {
	for _, v := range kept {
		if _, ok := Listed(now, v); !ok {
			return refuse(WithdrawnRewritten, "%s no longer withdraws %s, which this machine's last read of it withdraws: a withdrawal is never taken back", WithdrawnPath, v)
		}
	}
	return nil
}

// Releases are the releases l withdraws, in its order.
func Releases(l Withdrawn) []string {
	out := make([]string, 0, len(l.Entries))
	for _, e := range l.Entries {
		out = append(out, e.Release)
	}
	return out
}
