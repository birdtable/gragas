package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// HistoryRestart is the change of gragas history restart: history.jsonl
// begins again at one restart entry, so a book's history can go public with
// none of the old lines. It is made only from a book that check ends done on,
// with no finding of validate's and none of the gate's, so what the old lines
// proved is proved before they go. The entry names the old file's last entry,
// the digest of the book's files with the history left out, of ids.lock, which
// it keeps as it is, the engine and the reason, and carries forward the
// statement digests the migrate entries recorded, so the prose hold stands.
// check nil is guard staged's replay of the line over a commit's tree, which
// reads no repository: the run that wrote the line was held to check.
func HistoryRestart(ctx context.Context, p port.Ports, ask model.ChangeAsk, check *CheckAsk, req model.RestartHistory) (*Change, *model.Refusal, error) {
	if ref, err := checkedClean(ctx, p, check); ref != nil || err != nil {
		return nil, ref, err
	}
	to := func(l format.Loaded) (model.PlanFiles, error) {
		return model.PlanFiles{History: path.Join(l.Dir, format.HistoryFile), Decisions: path.Join(l.Dir, format.DecisionsFile)}, nil
	}
	plan := withFiles(&req, &req.Files, lifecycle.PlanRestart)
	first, err := reading(ctx, p, ask, to, plan)
	if r, refused, err := refusalOf(err); refused || err != nil {
		return nil, r, err
	}
	var (
		cur     made
		old     []byte
		restart format.Entry
	)
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Scope: written(first.files),
		Plan: func(ctx context.Context) (model.Plan, error) {
			m, err := reading(ctx, p, ask, to, plan)
			if err != nil {
				return model.Plan{}, err
			}
			cur = m
			var read []string
			if old, restart, read, err = restartOf(p, ask, req, m); err != nil {
				return model.Plan{}, err
			}
			in, err := inputs(p, ask.Root, m.l, m.files, beyond(m, read)...)
			if err != nil {
				return model.Plan{}, err
			}
			y := m.at
			return model.Plan{Command: ask.Command, Delta: m.plan.Delta, Sections: m.plan.Sections, Inputs: in, Yes: &y}, nil
		},
		// The history's change is the record's to write; the rest, a new
		// decision, is rendered as any other.
		Render: func(d model.Delta) ([]model.Target, error) {
			var rest model.Delta
			for _, ch := range d.Changes {
				if ch.Entity != lifecycle.RestartEntity {
					rest.Changes = append(rest.Changes, ch)
				}
			}
			return format.Render(p.Tree, p.Schema, ask.Root, cur.l, rest)
		},
		Record: func(y model.Yes) (model.Target, error) {
			return format.HistoryRestart(p.Schema, cur.l, old, restart)(y)
		},
	}
	return NewChange(p, ask.Root, spec), nil, nil
}

// checkedClean refuses a restart while check lists a finding of validate's or
// of the gate's; check nil is a replay, which is not held to check again.
func checkedClean(ctx context.Context, p port.Ports, check *CheckAsk) (*model.Refusal, error) {
	if check == nil {
		return nil, nil
	}
	c, ref, err := CheckRulebook(ctx, p, *check)
	if ref != nil || err != nil {
		return ref, err
	}
	if n := len(c.Validation.Findings) + len(c.Gate); n > 0 {
		r, err := model.NewRefusal(model.Refused, fmt.Sprintf("check lists %s, and a history begins again only from a book check ends done on", model.Plural(n, "finding")),
			nil, "run gragas check, and correct what it lists")
		return &r, err
	}
	return nil, nil
}

// beyond are the files a restart's plan reads past the ones inputs takes
// itself (the written files and the two roots): the book's files the entry's
// digests read, and ids.lock, each once.
func beyond(m made, read []string) []string {
	taken := append(written(m.files), path.Join(m.l.Dir, format.IdentityFile), path.Join(m.l.Dir, format.StructureFile))
	more := []string{}
	for _, f := range append(read, path.Join(m.l.Dir, format.LockFile)) {
		if !slices.Contains(taken, f) && !slices.Contains(more, f) {
			more = append(more, f)
		}
	}
	return more
}

// restartOf is the history as it is now, the restart entry that replaces it,
// and the files of the book the entry's digests read, history.jsonl left out.
func restartOf(p port.Ports, ask model.ChangeAsk, req model.RestartHistory, m made) ([]byte, format.Entry, []string, error) {
	old, err := p.Tree.Read(ask.Root, m.files.History)
	if err != nil {
		return nil, format.Entry{}, nil, fmt.Errorf("%s could not be read: %w", m.files.History, err)
	}
	last := lifecycle.ReadFile(old).Last()
	if last == "" {
		return nil, format.Entry{}, nil, fmt.Errorf("%s holds no entry for the restart to name", m.files.History)
	}
	lockFile := path.Join(m.l.Dir, format.LockFile)
	lock, err := p.Tree.Read(ask.Root, lockFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, format.Entry{}, nil, fmt.Errorf("%s could not be read: %w", lockFile, err)
	}
	tree, read, err := bookTree(p, ask.Root, m.l.Dir, m.files.History)
	if err != nil {
		return nil, format.Entry{}, nil, err
	}
	statements := format.Recorded(m.l.Book.History)
	if len(statements) == 0 {
		statements = nil
	}
	r := m.plan.Record
	e := format.Entry{
		Kind: r.Kind, Entity: r.Entity, Decision: r.Decision, Statements: statements,
		Restarts: last, Tree: tree, IDsLock: apply.DigestBytes(lock), Engine: ask.Engine, Reason: req.Reason,
	}
	return old, e, read, nil
}

// bookTree is the digest of the book's files below dir, history left out: the
// canonical digest of one object that maps each file's path to the digest of
// its bytes. A file below a folder Find passes over, .git's when the book is
// the repository's root, is none of the book's. The paths are the files it
// read.
func bookTree(p port.Ports, root model.Root, dir, history string) (model.Digest, []string, error) {
	all, err := p.Tree.List(root, dir, model.Every)
	if err != nil {
		return "", nil, fmt.Errorf("the rulebook could not be listed: %w", err)
	}
	files := canon.Object{}
	var read []string
	for _, e := range all {
		if e.Dir || e.Path == history || format.Skipped(strings.TrimPrefix(e.Path, dir+"/")) {
			continue
		}
		b, err := p.Tree.Read(root, e.Path)
		if err != nil {
			return "", nil, fmt.Errorf("%s could not be read: %w", e.Path, err)
		}
		files[e.Path] = canon.String(string(apply.DigestBytes(b)))
		read = append(read, e.Path)
	}
	d, err := canon.DigestOf(files)
	if err != nil {
		return "", nil, err
	}
	return model.Digest(d.String()), read, nil
}

// refusalOf is a first reading's error as the change answers it: a refusal of
// the lifecycle context with its word (refused when it names none) and hint,
// or the error itself.
func refusalOf(err error) (*model.Refusal, bool, error) {
	ref, ok := errors.AsType[*lifecycle.Refusal](err)
	if !ok {
		return nil, false, err
	}
	w := ref.Word
	if w == "" {
		w = model.Refused
	}
	r, nerr := model.NewRefusal(w, ref.Msg, nil, ref.Hint)
	return &r, true, nerr
}
