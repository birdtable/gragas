package porttest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// runName is what a run id may be: it names a folder beside the journal.
var runName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// fileJournal is the file journal of one root: its runs in the order they
// began, and whether a change is live.
type fileJournal struct {
	runs []*fileRun
	live bool
}

func (j *fileJournal) open() *fileRun {
	for _, r := range j.runs {
		if r.outcome == "" {
			return r
		}
	}
	return nil
}

// find is the run named id in any case, as a folder that folds case holds it,
// and its place, or -1.
func (j *fileJournal) find(id string) int {
	return slices.IndexFunc(j.runs, func(r *fileRun) bool { return strings.EqualFold(r.id, id) })
}

type fileRun struct {
	id, outcome string
	began       int64
	extra       []byte
	files       []*keptFile
}

func (r *fileRun) file(p string) *keptFile {
	for _, f := range r.files {
		if f.path == p {
			return f
		}
	}
	return nil
}

// keptFile is one file of a run: its bytes before the run, and every state the
// run left it in, the last one the newest.
type keptFile struct {
	path   string
	before fileState
	after  []fileState
}

// fileState is a file's bytes, or that it is not there.
type fileState struct {
	there bool
	data  string
}

func (s fileState) sum() string {
	if !s.there {
		return ""
	}
	return digest.Hex([]byte(s.data))
}

func stateOf(t *tree, p string) fileState {
	data, ok := t.files[p]
	return fileState{there: ok, data: data}
}

func (w *World) fileJournalOf(root model.Root) *fileJournal {
	j := w.fileJournals[root]
	if j == nil {
		j = &fileJournal{}
		w.fileJournals[root] = j
	}
	return j
}

// restore puts every file of r back as it was before the run, or touches
// nothing where one holds what the run never left.
func (w *World) restore(root model.Root, t *tree, r *fileRun) error {
	for _, f := range r.files {
		now := stateOf(t, f.path)
		if now != f.before && !slices.Contains(f.after, now) {
			return fmt.Errorf("%s: %w", f.path, port.ErrFileChanged)
		}
		if err := w.failing(f.path); err != nil {
			return err
		}
	}
	for _, f := range r.files {
		switch now := stateOf(t, f.path); {
		case now == f.before:
		case f.before.there:
			t.unname(f.path)
			t.files[f.path] = f.before.data
			w.Writes = append(w.Writes, Write{Op: "replace", Root: root, Path: f.path, Data: []byte(f.before.data)})
		default:
			t.unname(f.path)
			delete(t.files, f.path)
			delete(t.exec, f.path)
			w.Writes = append(w.Writes, Write{Op: "remove", Root: root, Path: f.path})
		}
	}
	r.outcome = model.RunRolledBack
	return nil
}

type fileJournalPort struct{ w *World }

// held is the journal of root, refused while a change of it is live.
func (x fileJournalPort) held(root model.Root) (*fileJournal, error) {
	j := x.w.fileJournalOf(root)
	if j.live {
		return nil, fmt.Errorf("a change of %s is live: %w", root, port.ErrHeld)
	}
	return j, nil
}

func (x fileJournalPort) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("FileJournal.Begin", root)
	if err != nil {
		return nil, err
	}
	at, err := x.w.now("FileJournal.Begin")
	if err != nil {
		return nil, err
	}
	if !runName.MatchString(run) {
		return nil, fmt.Errorf("a run is 1 to 64 letters, digits, dashes or underscores, got %q: %w", run, fs.ErrInvalid)
	}
	var compact []byte
	if extra != nil {
		var b bytes.Buffer
		if err := json.Compact(&b, extra); err != nil {
			return nil, fmt.Errorf("the extra of run %s is not JSON: %w", run, errors.Join(err, fs.ErrInvalid))
		}
		compact = b.Bytes()
	}
	j, err := x.held(root)
	if err != nil {
		return nil, err
	}
	switch {
	case j.open() != nil:
		return nil, fmt.Errorf("begin run %s of %s: %w", run, root, port.ErrRunOpen)
	case j.find(run) >= 0:
		return nil, fmt.Errorf("the journal of %s holds run %s: %w", root, run, fs.ErrExist)
	}
	r := &fileRun{id: run, began: at.Unix(), extra: compact}
	j.runs = append(j.runs, r)
	j.live = true
	return &fileChange{w: x.w, j: j, r: r, t: t, root: root}, nil
}

func (x fileJournalPort) Recover(root model.Root) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("FileJournal.Recover", root)
	if err != nil {
		return err
	}
	j, err := x.held(root)
	if err != nil {
		return err
	}
	if r := j.open(); r != nil {
		if err := x.w.restore(root, t, r); err != nil {
			return fmt.Errorf("recover the file journal of %s: %w", root, err)
		}
	}
	return nil
}

// Runs answers the runs of root, newest first, each copy at a place below
// the world's state folder, or the folder KeepCopiesIn named.
func (x fileJournalPort) Runs(root model.Root) ([]model.FileRun, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if _, err := x.w.rootOf("FileJournal.Runs", root); err != nil {
		return nil, err
	}
	var out []model.FileRun
	for _, r := range slices.Backward(x.w.fileJournalOf(root).runs) {
		run := model.FileRun{ID: r.id, Outcome: r.outcome, Began: r.began, Extra: slices.Clone(r.extra)}
		for i, f := range r.files {
			rel := path.Join(digest.Hex([]byte(root))+".files", "copies", r.id, strconv.Itoa(i+1))
			at := path.Join("/state", rel)
			if x.w.keepIn != "" {
				at = filepath.Join(x.w.keepIn, filepath.FromSlash(rel))
			}
			run.Kept = append(run.Kept, model.FileKept{
				Path: f.path, At: at, Existed: f.before.there,
				Before: f.before.sum(), After: f.after[len(f.after)-1].sum(),
			})
		}
		out = append(out, run)
	}
	return out, nil
}

func (x fileJournalPort) Forget(root model.Root, run string) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if _, err := x.w.rootOf("FileJournal.Forget", root); err != nil {
		return err
	}
	j, err := x.held(root)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(j.runs, func(r *fileRun) bool { return r.id == run })
	switch {
	case run == "": // the fake removes a run and its bytes at once, so none are left
		return nil
	case i < 0:
		return fmt.Errorf("the journal of %s holds no run %q: %w", root, run, fs.ErrNotExist)
	case j.runs[i].outcome == "":
		return fmt.Errorf("forget run %s of %s: %w", run, root, port.ErrRunOpen)
	}
	j.runs = slices.Delete(j.runs, i, i+1)
	return nil
}

// fileChange is a live run of the fake.
type fileChange struct {
	w      *World
	j      *fileJournal
	r      *fileRun
	t      *tree
	root   model.Root
	failed error
	ended  bool
}

var errFileChangeEnded = errors.New("the change is ended, and takes no more")

func (c *fileChange) usable() error {
	switch {
	case c.ended:
		return errFileChangeEnded
	case c.failed != nil:
		return fmt.Errorf("the change failed, and takes no more until RollBack: %w", c.failed)
	}
	return nil
}

// op runs one operation on p: next answers the state the file is to have
// from the one it has, and the file is given it once it is kept.
func (c *fileChange) op(verb, p string, next func(now fileState) (fileState, error)) error {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if err := c.usable(); err != nil {
		return fmt.Errorf("%s %s: %w", verb, p, err)
	}
	if err := c.change(verb, p, next); err != nil {
		c.failed = fmt.Errorf("%s %s: %w", verb, p, err)
		return c.failed
	}
	return nil
}

// change is op's work, under the world's lock: nothing is kept or written
// unless all of it is.
func (c *fileChange) change(verb, p string, next func(now fileState) (fileState, error)) error {
	if err := c.names(verb, p); err != nil {
		return err
	}
	now := stateOf(c.t, p)
	f := c.r.file(p)
	if f != nil && now != f.after[len(f.after)-1] {
		return port.ErrFileChanged
	}
	to, err := next(now)
	if err != nil {
		return err
	}
	if err := c.w.failing(p); err != nil {
		return err
	}
	if f == nil {
		f = &keptFile{path: p, before: now}
		c.r.files = append(c.r.files, f)
	}
	f.after = append(f.after, to)
	c.give(verb, p, to)
	return nil
}

// names refuses a p that names no file a run may write.
func (c *fileChange) names(verb, p string) error {
	if err := inside(p); err != nil || p == "" || p == "." {
		return firstErr(err, errors.New("a file is named by a path"))
	}
	if err := c.t.linked(verb, p); err != nil {
		return err
	}
	if _, ok := c.t.files[p]; !ok && c.t.isDir(p) {
		return errors.New("it is a folder, not a file")
	}
	return nil
}

// give makes p hold to, and records the write.
func (c *fileChange) give(verb, p string, to fileState) {
	c.t.unname(p)
	w := Write{Op: verb, Root: c.root, Path: p}
	if to.there {
		c.t.files[p] = to.data
		w.Data = []byte(to.data)
	} else {
		delete(c.t.files, p)
		delete(c.t.exec, p)
	}
	c.w.Writes = append(c.w.Writes, w)
}

func (c *fileChange) Replace(p string, data []byte, holds string) error {
	return c.op("replace", p, func(now fileState) (fileState, error) {
		if holds != "" {
			if len(holds) != 64 || strings.Trim(holds, "0123456789abcdefABCDEF") != "" {
				return now, fmt.Errorf("%q is no SHA-256 in hex: %w", holds, fs.ErrInvalid)
			}
			if !strings.EqualFold(now.sum(), holds) {
				return now, port.ErrFileChanged
			}
		}
		return fileState{there: true, data: string(data)}, nil
	})
}

// Append records the write with the whole content the file then has.
func (c *fileChange) Append(p string, data []byte) error {
	return c.op("append", p, func(now fileState) (fileState, error) {
		return fileState{there: true, data: now.data + string(data)}, nil
	})
}

func (c *fileChange) Remove(p string) error {
	return c.op("remove", p, func(now fileState) (fileState, error) {
		if !now.there {
			return now, notExist("remove", p)
		}
		return fileState{}, nil
	})
}

func (c *fileChange) Done() error {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if err := c.usable(); err != nil {
		return fmt.Errorf("end the run: %w", err)
	}
	c.r.outcome = model.RunDone
	c.ended, c.j.live = true, false
	return nil
}

func (c *fileChange) RollBack() error {
	c.w.mu.Lock()
	defer c.w.mu.Unlock()
	if c.ended {
		return fmt.Errorf("roll back: %w", errFileChangeEnded)
	}
	c.ended, c.j.live = true, false
	if err := c.w.restore(c.root, c.t, c.r); err != nil {
		return fmt.Errorf("roll back: %w", err)
	}
	return nil
}

// Kill ends the live change of root as the death of its process does: the
// run stays open with the files it wrote as written, and the journal takes
// a Begin or a Recover again. The change itself is never called after.
func (w *World) Kill(root model.Root) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.fileJournalOf(root).live = false
}
