package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// typedPorts is p for what is read of the folder typed as dir and written into
// it, once it is open: an error of its tree, its writer, its locks or its
// journal is what folderCause says of it.
func typedPorts(p port.Ports, dir string) port.Ports {
	if model.SecretFault(dir) == "" {
		return p
	}
	p.Tree = typedTree{Tree: p.Tree, dir: dir}
	p.Writer = typedWriter{Writer: p.Writer, dir: dir}
	p.Lock = typedLock{Lock: p.Lock, dir: dir}
	p.FileJournal = typedJournal{FileJournal: p.FileJournal, dir: dir}
	return p
}

type typedWriter struct {
	port.Writer
	dir string
}

func (w typedWriter) Replace(root model.Root, p string, data []byte) error {
	return folderCause(w.dir, w.Writer.Replace(root, p, data))
}

type typedLock struct {
	port.Lock
	dir string
}

func (l typedLock) Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	h, err := l.Lock.Take(ctx, root, which)
	return h, folderCause(l.dir, err)
}

func (l typedLock) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	h, err := l.Lock.Wait(ctx, root, which)
	return h, folderCause(l.dir, err)
}

func (l typedLock) Release(h model.Hold) error { return folderCause(l.dir, l.Lock.Release(h)) }

type typedJournal struct {
	port.FileJournal
	dir string
}

func (j typedJournal) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := j.FileJournal.Begin(root, run, extra)
	if err != nil {
		return nil, folderCause(j.dir, err)
	}
	return typedChange{FileChange: ch, dir: j.dir}, nil
}

func (j typedJournal) Recover(root model.Root) error {
	return folderCause(j.dir, j.FileJournal.Recover(root))
}

func (j typedJournal) Runs(root model.Root) ([]model.FileRun, error) {
	runs, err := j.FileJournal.Runs(root)
	return runs, folderCause(j.dir, err)
}

func (j typedJournal) Forget(root model.Root, run string) error {
	return folderCause(j.dir, j.FileJournal.Forget(root, run))
}

type typedChange struct {
	port.FileChange
	dir string
}

func (c typedChange) Replace(p string, data []byte, holds string) error {
	return folderCause(c.dir, c.FileChange.Replace(p, data, holds))
}

func (c typedChange) Append(p string, data []byte) error {
	return folderCause(c.dir, c.FileChange.Append(p, data))
}

func (c typedChange) Remove(p string) error { return folderCause(c.dir, c.FileChange.Remove(p)) }

func (c typedChange) Done() error { return folderCause(c.dir, c.FileChange.Done()) }

func (c typedChange) RollBack() error { return folderCause(c.dir, c.FileChange.RollBack()) }
