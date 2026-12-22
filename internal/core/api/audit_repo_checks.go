package coreapi

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The checks a repository run makes from what it read: names and counts.

// What the names check and the counts say when no rule binds them.
const (
	noNamesRule = "no rule of the rulebook binds the names key, so the names check did not run"
	noCountRule = "no rule of the rulebook binds a count key, so the counts did not run"
)

// namesIn is what the names check reads: the tracked paths, the takes of the
// texts read (tracked and given), and why each given text that was not read was not.
type namesIn struct {
	tracked []audit.Tracked
	takes   []take
	refused []string
}

func (r *repoRun) names(ctx context.Context, a RepoAudit, n namesIn, base string, baseErr error) {
	in := audit.NamesInput{Rules: audit.RepoRules(a.Rules)}
	switch {
	case !audit.RepoRules(a.Rules).Has(audit.KeyNames):
		r.row(audit.KeyNames, noNamesRule)
		return
	case a.NamesErr != nil:
		r.cannot(audit.KeyNames, model.CauseNamesList, namesNotRead(a.NamesErr))
		return
	case a.Names != nil && a.Names.Len() == 0:
		r.row(audit.KeyNames, "the names list is empty, so the names check did not run")
		return
	case a.Names != nil:
		in.List = matcher{a.Names}
	}
	// A given text not read, and a range whose messages were not read, are
	// each an input the person named: the check they asked for was not made,
	// and ending done would pass it unread, so each halts the run when names
	// binds. A tracked file not read is a
	// part: the rest of the tree was judged.
	for _, why := range n.refused {
		r.cannot(audit.KeyNames, model.CauseText, why)
	}
	for _, t := range n.tracked {
		in.Paths = append(in.Paths, t.Path)
	}
	if a.Range {
		msgs, err := a.messages(ctx, base, baseErr)
		if err != nil {
			r.cannot(audit.KeyNames, baseOr(baseErr), "the commit messages of the range could not be read: "+err.Error())
		}
		in.Messages = msgs
	}
	found, nc := audit.CheckNames(in)
	if nc == nil {
		for _, t := range n.takes {
			found = append(found, t.Hits...)
		}
		slices.SortStableFunc(found, byPlace)
	}
	r.Findings = append(r.Findings, found...)
	if nc != nil {
		r.Rows = append(r.Rows, repoRow{NotChecked: *nc}) // no list named: a row, as the project chose
	}
}

// baseOr is the cause of a read of the range that failed: the merge base when
// it was not found, since nothing of the range is read without it, and the
// history otherwise.
func baseOr(baseErr error) model.GateCause {
	if baseErr != nil {
		return model.CauseBase
	}
	return model.CauseHistory
}

// namesNotRead is why the list was not read, without the file's path: the
// path may hold a login, and a login may be on the list. The reason is
// namesReason's closed set.
func namesNotRead(err error) string {
	return namesReason(err) + ", so the names check did not run"
}

func (a RepoAudit) messages(ctx context.Context, base string, baseErr error) ([]audit.Message, error) {
	if baseErr != nil {
		return nil, baseErr
	}
	head, err := a.History.Base(ctx, a.Root, "HEAD", "HEAD")
	if err != nil {
		return nil, err
	}
	ms, err := a.History.Messages(ctx, a.Root, base, head)
	if err != nil {
		return nil, err
	}
	out := make([]audit.Message, len(ms))
	for i, m := range ms {
		out[i] = audit.Message{Commit: m.Commit, Text: m.Text}
	}
	return out, nil
}

// counted is the files whose lines the count check reads: Go files and the
// tools' configs, in the tracked list.
func (a RepoAudit) counted(p string) bool {
	return strings.HasSuffix(p, ".go") || slices.ContainsFunc(a.Counting, func(c Counting) bool {
		return slices.Contains(c.Configs, path.Base(p))
	})
}

// counts reads the three counts of the work tree against the merge base.
// "Now" is the work tree: each file's text as its take read it through Src,
// staged or not. The base side reads a blob for each counted file of the
// merge base but one that is unchanged, and a file is unchanged only when
// its object id at the merge base equals the id git gives its work-tree
// bytes, hashed with no filter in one run over the counted paths
// (History.WorkObjects); its lines then stand on both sides.
// Anything else is read: an entry with no id, a path given no id now, a
// hash that fails, and a file git would filter, whose bytes on disk are not
// what git stored. One git read for each of a thousand files took nine
// minutes; the ids leave the reads to the files that changed. gragas makes
// no object id of its own.
//
// A counted file that cannot be read, in the work tree (lost) or at the merge
// base, or that is past maxRead, is left out of both sides and named in a row
// of its own: its lines on one side alone would hide or make a rise. The row
// ends the run not ready, since its lines were judged by nothing, unless git's
// id says the file is as at the merge base, or it is past maxRead there alone
// and was deleted or now holds no counted line a rule binds: none of those can
// hold a new line. The other files are counted all the same.
//
// The take's read and git's hash are two reads of the work tree, made one
// after the other. A file edited between them that is back at its base
// bytes when git hashes it is taken as unchanged, with the lines the take
// read: a gap only a tree edited during the run opens, and a landing tree
// nobody edits closes it.
func (r *repoRun) counts(ctx context.Context, a RepoAudit, takes []take, lost map[string]string, base string, baseErr error) {
	if rules := audit.RepoRules(a.Rules); !rules.Has(audit.KeyDebt) && !rules.Has(audit.KeyDirective) {
		r.row(audit.KeyCounts, noCountRule)
		return
	}
	if baseErr != nil {
		r.noBase(a, baseErr)
		return
	}
	files, err := a.History.Files(ctx, a.Root, base)
	if err != nil {
		r.cannot(audit.KeyCounts, model.CauseHistory, "the files at the merge base could not be read: "+err.Error())
		return
	}
	object := map[string]string{}
	for _, f := range files {
		if !f.Dir && !f.Link && a.counted(f.Path) {
			object[f.Path] = f.Object
		}
	}
	var head []audit.Counted
	for _, t := range takes {
		if a.counted(t.Path) {
			head = append(head, t.Counted...)
		}
	}
	r.leaveOut(ctx, a, lost, object)
	adopting := a.Pin != "" && !slices.ContainsFunc(files, func(f model.Entry) bool { return f.Path == a.Pin })
	was := unchanged(ctx, a, takes, object)
	holds := map[string]bool{}
	for _, c := range head {
		if audit.RepoRules(a.Rules).Counts(c) {
			holds[c.File] = true
		}
	}
	counted, left, ok := r.baseCounts(ctx, a, base, object, holds)
	if !ok {
		return
	}
	was = append(was, counted...)
	head = slices.DeleteFunc(head, func(c audit.Counted) bool { return left[c.File] })
	r.Findings = append(r.Findings, a.compare(was, head, adopting)...)
}

// leaveOut takes each counted file of lost out of object and names it in a
// row, which ends the run not ready unless git's id says the file is as at the
// merge base.
func (r *repoRun) leaveOut(ctx context.Context, a RepoAudit, lost, object map[string]string) {
	for _, p := range slices.Sorted(maps.Keys(lost)) {
		if !a.counted(p) {
			continue
		}
		why := p + " " + lost[p] + " and was not counted"
		if id := object[p]; id != "" && slices.Equal(workObjects(ctx, a, []take{{Path: p}}), []string{id}) {
			r.part(audit.KeyCounts, why)
		} else {
			r.gap(audit.KeyCounts, model.CauseFile, why)
		}
		delete(object, p)
	}
}

// baseCounts is the counted lines of each file of object at the merge base,
// and the paths it left out: one that could not be read or is past maxRead,
// each named in a row. holds is the paths whose work-tree text has a counted
// line a rule binds. ok is false where the run is over.
func (r *repoRun) baseCounts(ctx context.Context, a RepoAudit, base string, object map[string]string, holds map[string]bool) (was []audit.Counted, left map[string]bool, ok bool) {
	count := audit.NewCounter(countings(a.Counting))
	left = map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(object)) {
		b, err := a.History.Blob(ctx, a.Root, base, p)
		switch {
		case ctx.Err() != nil:
			r.cannot(audit.KeyCounts, model.CauseHistory, "the files at the merge base could not be read: "+ctx.Err().Error())
			return nil, nil, false
		case err != nil:
			left[p] = true
			r.gap(audit.KeyCounts, model.CauseHistory, p+" could not be read at the merge base and was not counted: "+err.Error())
		case len(b) > maxRead:
			left[p] = true
			why := p + " " + pastCap() + " at the merge base and was not counted"
			if holds[p] {
				r.gap(audit.KeyCounts, model.CauseBaseCopy, why+", so the counted lines it holds now cannot be told from old ones")
			} else {
				r.part(audit.KeyCounts, why)
			}
		default:
			was = append(was, count(audit.Doc{Path: p, Text: string(b)})...)
		}
	}
	return was, left, true
}

// noBase is the counts' answer to a merge base that was not found: a history
// that has none for the base ref, as a shallow clone's has not, is a finding
// that names the fetch depth; any other failure halts the run (CauseBase).
func (r *repoRun) noBase(a RepoAudit, err error) {
	if errors.Is(err, port.ErrNoBase) || errors.Is(err, port.ErrNoRev) {
		rev := a.Base
		if rev == "" {
			rev = DefaultBase
		}
		r.Findings = append(r.Findings, audit.NoBase(audit.RepoRules(a.Rules), rev, err.Error()))
		return
	}
	r.cannot(audit.KeyCounts, model.CauseBase, err.Error())
}

// compare is the counts' findings of head against was, once the lines the
// pinned preset ships and the owner exclusions of the shared registry's rows
// are taken out of both, and, in a first adoption of the
// pin, the loosening rows of head, which adopt the tool and loosen nothing.
func (a RepoAudit) compare(was, head []audit.Counted, adopting bool) []audit.Finding {
	count := audit.NewCounter(countings(a.Counting))
	var shipped []audit.Counted
	for _, f := range a.Shipped {
		shipped = append(shipped, count(audit.Doc{Path: f.Path, Text: f.Text})...)
	}
	was, head = audit.Without(was, shipped), audit.Without(head, shipped)
	owners := a.sharedOwners()
	was, head = audit.WithoutOwners(was, owners), audit.WithoutOwners(head, owners)
	if adopting {
		head = audit.WithoutLoosening(head)
	}
	return audit.CheckCounts(audit.RepoRules(a.Rules), was, head)
}

// unchanged is the counted lines of each take whose work-tree id is the id
// object holds for its path at the merge base, a non-empty one, and takes
// each such path out of object, so that what object keeps is read. object
// holds the counted files of the merge base, so a take of no counted file is
// never asked for.
func unchanged(ctx context.Context, a RepoAudit, takes []take, object map[string]string) []audit.Counted {
	var asked []take
	for _, t := range takes {
		if _, ok := object[t.Path]; ok {
			asked = append(asked, t)
		}
	}
	var was []audit.Counted
	for i, id := range workObjects(ctx, a, asked) {
		if p := asked[i].Path; id != "" && id == object[p] {
			was = append(was, asked[i].Counted...)
			delete(object, p)
		}
	}
	return was
}

// workObjects is git's id of each of takes' work-tree bytes, in their order,
// from one History.WorkObjects. None is asked for no take. A hash that fails,
// or an answer that is not one id a take, is none: each file is then read at
// the merge base, which costs reads and lets no file through.
func workObjects(ctx context.Context, a RepoAudit, takes []take) []string {
	if len(takes) == 0 {
		return nil
	}
	paths := make([]string, len(takes))
	for i, t := range takes {
		paths[i] = t.Path
	}
	ids, err := a.History.WorkObjects(ctx, a.Root, paths)
	if err != nil || len(ids) != len(paths) {
		return nil
	}
	return ids
}

// byPlace orders findings as the audit package does: by file, line, rule and
// what is missing. The names check sorts its own findings that way, and the
// takes' are joined to them here.
func byPlace(x, y audit.Finding) int {
	switch {
	case x.File != y.File:
		return strings.Compare(x.File, y.File)
	case x.Line != y.Line:
		return x.Line - y.Line
	case x.Rule != y.Rule:
		return strings.Compare(x.Rule, y.Rule)
	}
	return strings.Compare(x.Missing, y.Missing)
}
