package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// threeWay holds a merge of theirs into ours, s's tree after, to its merge
// base (A38, agents.guards.1). history.jsonl is ours's lines, then the other
// side's lines since the merge base that ours lacks, in that side's order,
// and no other line. Each lifecycle field is as the side that changed it
// since the merge base leaves it: ours's where only ours changed it, theirs's
// where only theirs did, the merge base's where neither did. Both sides
// changing one field to two values is refused: no line of either records
// the value a merge would pick. Sides with more than one merge base, as
// after a criss-cross merge, which a drain makes each time a branch merges
// the drain back, are held so to every merge base git names, and the merge
// passes only where each of them passes it. Sides with no commit in common
// have no merge base to hold the merge to, and are refused.
func (s *staged) threeWay(g model.Guard, ours, theirs string) (model.Guard, string, string, error) {
	base, err := s.p.History.Base(s.ctx, s.ask.Root, ours, theirs)
	if err == nil {
		return s.threeWayAt(g, base, theirs, false)
	}
	if !errors.Is(err, port.ErrNoBase) {
		return g, "", "", err
	}
	// Bases is History's capability, tested for by type assertion (port.History)
	mb, ok := s.p.History.(interface {
		Bases(ctx context.Context, root model.Root, a, b string) ([]string, error)
	})
	if !ok {
		return g, "", "", errors.New("the history names no merge bases (History.Bases), so a merge with no one merge base cannot be judged")
	}
	bases, err := mb.Bases(s.ctx, s.ask.Root, ours, theirs)
	if err != nil {
		return g, "", "", fmt.Errorf("find the merge bases: %w", err)
	}
	if len(bases) == 0 {
		return g, fmt.Sprintf("the merge's sides, %s and the other side, have no commit in common, so there is no merge base to hold its lifecycle fields and %s to", s.n.before, s.hist), mergeApart, nil
	}
	for _, base := range bases {
		bg, why, hint, err := s.threeWayAt(g, base, theirs, len(bases) > 1)
		if why != "" && len(bases) > 1 {
			why = fmt.Sprintf("the merge's sides have %d merge bases, and it is held to each: against %s, %s", len(bases), short(base), why)
		}
		if why != "" || err != nil {
			return bg, why, hint, err
		}
	}
	return g, "", "", s.ctx.Err()
}

// threeWayAt is threeWay against the one merge base base. many is true when
// base is one of more than one, and history.jsonl is then held as mergedLines
// holds it there.
func (s *staged) threeWayAt(g model.Guard, base, theirs string, many bool) (model.Guard, string, string, error) {
	baseTree, err := s.cache.listed(s.ctx, s.p, s.ask, base)
	if err != nil {
		return g, "", "", err
	}
	theirTree, err := s.cache.listed(s.ctx, s.p, s.ask, theirs)
	if err != nil {
		return g, "", "", err
	}
	// A side with no one book in force, more than one rulebook.yaml at its
	// shallowest depth, is read as a tree with nothing in it, as any commit
	// is judged. The tree after was read first, and holds one.
	for _, t := range []**revTree{&baseTree, &theirTree} {
		if _, err := format.Find(*t, s.ask.Root); errors.Is(err, ErrTwoBooks) {
			*t = (*t).empty()
		}
	}
	baseBook, why, hint := s.sideBook(baseTree, "the merge base")
	if why != "" {
		return g, why, hint, nil
	}
	theirBook, why, hint := s.sideBook(theirTree, "the other side")
	if why != "" {
		return g, why, hint, nil
	}
	baseHist, err := readOr(baseTree, s.ask.Root, s.hist)
	if err != nil {
		return g, "", "", err
	}
	theirHist, err := readOr(theirTree, s.ask.Root, s.hist)
	if err != nil {
		return g, "", "", err
	}
	if why := s.mergedLines(baseHist, theirHist, many); why != "" {
		return g, why, mergeLines, nil
	}
	return s.mergedFields(g, baseBook, theirBook)
}

// sideBook is the book of one side of a merge, an empty one where the side
// holds none, with why it cannot be judged: its rulebook cannot be read, or
// stands in another folder than the merge's. A side read at the merge's
// folder while its rulebook stands elsewhere would read as empty, and every
// change on it would pass as the merge base's.
func (s *staged) sideBook(tree port.Tree, name string) (model.Book, string, string) {
	l, err := format.Load(s.ctx, tree, s.p.Schema, s.ask.Root)
	switch {
	case errors.Is(err, ErrNoBook):
		return model.Book{}, "", ""
	case err != nil:
		return model.Book{}, name + "'s rulebook could not be read: " + err.Error(), "gragas validate"
	case l.Dir != s.dir:
		return model.Book{}, fmt.Sprintf("%s holds the rulebook in %s, and the merge in %s: a merge is judged only where the rulebook stands on every side", name, orRoot(l.Dir), orRoot(s.dir)), mergeMoved
	}
	return l.Book, "", ""
}

// mergedLines is why history.jsonl after the merge is not ours's lines and then, byte for byte,
// each line the other side added since the merge base that ours lacks, in that side's order and
// each ended by a newline, or holds a restart; "" when it is ours's lines and those. many is
// true when the merge base is one of more than one: each side then keeps the merge base's lines
// as since holds them there.
func (s *staged) mergedLines(baseHist, theirHist []byte, many bool) string {
	if s.restart {
		return fmt.Sprintf("%s after the merge begins again at a restart: gragas history restart is made in a commit of its own, never in a merge", s.hist)
	}
	var added [][]byte
	for i, h := range []struct {
		name string
		data []byte
	}{{"the other side's", theirHist}, {s.n.before + "'s", s.headHist}} {
		lines, ok := since(baseHist, h.data, many)
		switch {
		case !ok && many:
			return fmt.Sprintf("%s %s does not keep every line the merge base has, in the merge base's order", h.name, s.hist)
		case !ok:
			return fmt.Sprintf("%s %s does not keep every line the merge base has, byte for byte", h.name, s.hist)
		case i == 0:
			added = lines
		}
	}
	ours := map[string]bool{}
	for _, l := range lifecycle.Lines(s.headHist) {
		ours[string(l)] = true
	}
	theirs := map[string]bool{}
	var want [][]byte
	for _, l := range added {
		theirs[string(l)] = true
		if !ours[string(l)] {
			want = append(want, l)
		}
	}
	tail := s.staging[len(s.headHist):]
	n, got := lineAt(s.staging, len(s.headHist)), 0
	for ; len(tail) > 0; n++ {
		l, rest, ended := bytes.Cut(tail, []byte("\n"))
		switch {
		case !ended:
			return fmt.Sprintf("line %d of %s is not ended by a newline", n, s.hist)
		case !theirs[string(l)]:
			return fmt.Sprintf("line %d of %s is new in this merge: the other side's history does not hold it as it is", n, s.hist)
		case got >= len(want) || !bytes.Equal(l, want[got]):
			return fmt.Sprintf("line %d of %s is the other side's, out of that side's order or twice", n, s.hist)
		}
		got++
		tail = rest
	}
	if got < len(want) {
		return fmt.Sprintf("the merge leaves out a line the other side's %s holds, %d of the %d it adds that %s lacks: %s", s.hist, got+1, len(want), s.n.before, want[got])
	}
	return ""
}

// since is the lines of hist past the merge base's, base, and whether hist
// keeps every line base has. Where base is the one merge base, hist keeps
// them as its first bytes, byte for byte, and the lines past them are the
// rest. Where base is one of more than one, as after a criss-cross merge,
// each side merged the other's lines before the cross in its own order, so
// a line of the other side can stand among base's: hist keeps base's lines
// in base's order, and the lines past them are each of hist's that is not
// one of those.
func since(base, hist []byte, many bool) ([][]byte, bool) {
	if !many {
		if !bytes.HasPrefix(hist, base) {
			return nil, false
		}
		return lifecycle.Lines(hist[len(base):]), true
	}
	keep := lifecycle.Lines(base)
	var out [][]byte
	for _, l := range lifecycle.Lines(hist) {
		if len(keep) > 0 && bytes.Equal(l, keep[0]) {
			keep = keep[1:]
			continue
		}
		out = append(out, l)
	}
	return out, len(keep) == 0
}
