package porttest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// Write is one change the Writer took.
type Write struct {
	// Op is "replace", "append" or "remove".
	Op   string
	Root model.Root
	Path string
	// Data is the bytes given: the whole file for a replace, the line for an
	// append, nothing for a remove.
	Data []byte
}

// WriteFails makes every later write of path, "" for any path, answer err,
// leaving the files as they were.
func (w *World) WriteFails(path string, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.writeErr[path] = err
}

type treePort struct{ w *World }

// ownedPort is the Owned port over the same world: the files SeedOutside put
// outside every root and the refusals SeedRefused planted.
type ownedPort struct{ w *World }

func (x treePort) Open(dir string) (model.Root, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if dir == "" {
		dir = x.w.standing
	}
	r := model.Root(path.Clean(filepath.ToSlash(dir)))
	if _, err := x.w.rootOf("Tree.Open", r); err != nil {
		return "", err
	}
	delete(x.w.unopened, r)
	x.w.held[r] = true
	return r, nil
}

// Stand is host/fs's: the folder at dir stands for the working folder.
func (x treePort) Stand(dir string) error {
	r, err := x.Open(dir)
	if err != nil {
		return err
	}
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	x.w.standing = string(r)
	return nil
}

func (x treePort) Locate(start, marker string) (model.Root, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	for d := path.Clean(filepath.ToSlash(start)); ; d = path.Dir(d) {
		if t := x.w.roots[model.Root(d)]; t != nil {
			if _, ok := t.files[marker]; ok {
				return model.Root(d), nil
			}
		}
		if d == "/" || d == "." {
			return "", notExist("locate", marker)
		}
	}
}

func (x treePort) Read(root model.Root, p string) ([]byte, error) {
	return x.read("Tree.Read", root, p, false)
}

// ReadWithin is Read of at most max bytes: with SoleName, for a file with the
// one name p, a file given a second name by World.Name matching
// port.ErrManyNames; with AnyName, by any of its names; with LinkedName, through
// each link that stays inside the root too. A file with more than
// max bytes matches pluginbundle.ErrOverBound and answers no bytes, as host/fs
// answers. A max outside [0, MaxInt64), or a names that is none of them, is
// refused as host/fs refuses it.
func (x treePort) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	switch names {
	case port.SoleName, port.AnyName:
		return x.within("Tree.ReadWithin", root, p, max, names == port.SoleName)
	case port.LinkedName:
		followed, err := x.followed("Tree.ReadWithin", root, p)
		if err != nil {
			return nil, err
		}
		return x.within("Tree.ReadWithin", root, followed, max, false)
	}
	return nil, fmt.Errorf("read %s: names %d is not SoleName, AnyName or LinkedName", p, names)
}

// followed is the link-free path in root that p leads to, called as call.
func (x treePort) followed(call string, root model.Root, p string) (string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf(call, root)
	if err != nil {
		return "", err
	}
	if err := inside(p); err != nil {
		return "", err
	}
	return t.resolve("read", p, true)
}

// within is ReadWithin, of SoleName when sole is set, called as call.
func (x treePort) within(call string, root model.Root, p string, max int64, sole bool) ([]byte, error) {
	if max < 0 || max == math.MaxInt64 {
		return nil, fmt.Errorf("read %s: the bound %d is outside [0, %d)", p, max, int64(math.MaxInt64))
	}
	data, err := x.read(call, root, p, sole)
	if err == nil && int64(len(data)) > max {
		return nil, fmt.Errorf("read %s: it is over the %d bytes allowed: %w", p, max, pluginbundle.ErrOverBound)
	}
	return data, err
}

// read is Read, called as call, and ReadWithin of SoleName when sole is set.
func (x treePort) read(call string, root model.Root, p string, sole bool) ([]byte, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf(call, root)
	if err != nil {
		return nil, err
	}
	if err := inside(p); err != nil {
		return nil, err
	}
	if err := t.linked("read", p); err != nil {
		return nil, err
	}
	if c, ok := t.files[p]; ok {
		if n := len(t.names[p]); sole && n > 1 {
			return nil, fmt.Errorf("read %s: %w: %d names", p, port.ErrManyNames, n)
		}
		return []byte(c), nil
	}
	if t.isDir(p) {
		return nil, fmt.Errorf("read %s: is a folder", p)
	}
	return nil, notExist("read", p)
}

func (x treePort) Stat(root model.Root, p string) (model.Entry, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("Tree.Stat", root)
	if err != nil {
		return model.Entry{}, err
	}
	if err := inside(p); err != nil {
		return model.Entry{}, err
	}
	real, err := t.resolve("stat", p, false)
	if err != nil {
		return model.Entry{}, err
	}
	if c, ok := t.files[real]; ok {
		return model.Entry{Path: p, Size: int64(len(c)), Exec: t.exec[real]}, nil
	}
	if t.isDir(real) {
		return model.Entry{Path: p, Dir: true}, nil
	}
	return model.Entry{}, notExist("stat", p)
}

func (x treePort) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	t, err := x.listable(root, dir, scope)
	if err != nil {
		return nil, err
	}
	// As host/fs: a walk an entry went away under is thrown away and walked
	// again, three walks at most.
	for walk := 1; ; walk++ {
		x.reached(walk, "")
		out, err := x.walk(t, dir, scope, walk)
		if err != nil {
			return nil, err
		}
		gone := ""
		for _, e := range out {
			x.reached(walk, e.Path)
			if !x.holds(t, e) {
				gone = e.Path
				break
			}
		}
		switch {
		case gone == "":
			return out, nil
		case walk == 3:
			return nil, wentAway(gone)
		}
	}
}

// OnList makes Tree.List call reached as each walk starts, with entry "", and
// before it reads each entry, so a test changes the folder there.
func (w *World) OnList(reached func(walk int, entry string)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.listing = reached
}

func (x treePort) reached(walk int, entry string) {
	x.w.mu.Lock()
	reached := x.w.listing
	x.w.mu.Unlock()
	if reached != nil {
		reached(walk, entry)
	}
}

// listable is the tree List walks, once the call is one it answers.
func (x treePort) listable(root model.Root, dir string, scope model.Scope) (*tree, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("Tree.List", root)
	if err != nil {
		return nil, err
	}
	if err := inside(dir); err != nil {
		return nil, err
	}
	if scope != model.Every && t.tracked == nil {
		return nil, x.w.unseeded("Tree.List", "the files of %q were not said to be tracked or not; call Track", root)
	}
	return t, nil
}

// holds is whether e is still there, at the path its name leads to.
func (x treePort) holds(t *tree, e model.Entry) bool {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	folder, err := t.resolve("list", path.Dir(e.Path), false)
	if err != nil {
		return false
	}
	p := path.Join(folder, path.Base(e.Path))
	_, link := t.links[p]
	switch {
	case e.Dir:
		return !link && t.isDir(p)
	case e.Special:
		return link
	}
	_, ok := t.files[p]
	return ok && !link
}

// throughFile is whether dir, or a folder on its way, is a file.
func (t *tree) throughFile(dir string) bool {
	for p := dir; p != "."; p = path.Dir(p) {
		if _, ok := t.files[p]; ok {
			return true
		}
	}
	return false
}

// errNotFolder is what List's *fs.PathError holds for a dir that names a file
// or goes through one, as host/fs words it.
var errNotFolder = errors.New("is not a folder")

// under is dir with its links followed, once it is a folder a walk can list:
// "" for the root. Nothing is below a root RemoveRoot took away, and any dir
// of it is the error of the root.
func (t *tree) under(dir string, walk int) (string, error) {
	if t.gone {
		return "", wentAway(".")
	}
	if dir == "" || dir == "." {
		return "", nil
	}
	real, err := t.resolve("list", dir, false)
	if err != nil {
		return "", err
	}
	if real == "." {
		return "", nil
	}
	if t.throughFile(real) {
		return "", &fs.PathError{Op: "list", Path: dir, Err: errNotFolder}
	}
	if walk > 1 && !t.isDir(real) {
		return "", wentAway(dir)
	}
	return real, nil
}

// walk is what one walk of dir finds: the files below it and the links, each
// link one special entry with nothing behind it, as host/fs lists them. The
// entries of a dir reached through a link are named by the path asked. The
// fake holds no empty folder, so a folder is there while something is below it.
func (x treePort) walk(t *tree, dir string, scope model.Scope, walk int) ([]model.Entry, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	real, err := t.under(dir, walk)
	if err != nil {
		return nil, err
	}
	prefix, named := "", ""
	if real != "" {
		prefix, named = real+"/", dir+"/"
	}
	found := map[string]model.Entry{}
	add := func(p string, e model.Entry) {
		rel, ok := strings.CutPrefix(p, prefix)
		if !ok || scope == model.Tracked && !t.tracked[p] || scope == model.Untracked && t.tracked[p] {
			return
		}
		e.Path = named + rel
		found[e.Path] = e
		for d := path.Dir(rel); d != "."; d = path.Dir(d) {
			found[named+d] = model.Entry{Path: named + d, Dir: true}
		}
	}
	for p, c := range t.files {
		if t.linked("list", p) == nil {
			add(p, model.Entry{Size: int64(len(c))})
		}
	}
	for p, target := range t.links {
		if t.linked("list", path.Dir(p)) == nil {
			add(p, model.Entry{Special: true, Size: int64(len(target))})
		}
	}
	out := make([]model.Entry, 0, len(found))
	for _, e := range found {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func wentAway(p string) error {
	return &fs.PathError{Op: "list", Path: p, Err: errors.New("went away while it was listed")}
}

// ReadOwned reads what SeedOutside put at the absolute path, unless
// SeedRefused refused it, which wins.
func (x ownedPort) ReadOwned(p string) ([]byte, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if !absolute(p) {
		return nil, fmt.Errorf("the path %q is not absolute", p)
	}
	if r, ok := x.w.refused[p]; ok {
		return nil, &refusal{path: p, r: r}
	}
	if c, ok := x.w.outside[p]; ok {
		return []byte(c), nil
	}
	return nil, notExist("read owned", p)
}

// refusal is ReadOwned's planted refusal: it matches port.ErrNotOwned and
// names the path, as the adapter's does.
type refusal struct {
	path string
	r    Refused
}

func (e *refusal) Error() string { return e.path + " " + e.r.Why }

func (e *refusal) Is(target error) bool {
	return target == port.ErrNotOwned || (e.r.Reason != nil && target == e.r.Reason)
}

// Refusal is why and the fix, as trust.Owned answers them.
func (e *refusal) Refusal() (why string, fix []string) {
	if e.r.Fix == "" {
		return e.r.Why, nil
	}
	return e.r.Why, []string{e.r.Fix}
}

type writerPort struct{ w *World }

// failing is the error a write of p was made to answer, or nil.
func (w *World) failing(p string) error {
	if err, ok := w.writeErr[p]; ok {
		return err
	}
	return w.writeErr[""]
}

func (x writerPort) Replace(root model.Root, p string, data []byte) error {
	return x.replace("Writer.Replace", root, p, data)
}

// LetGo takes dir and what is below it out of the folders held open.
func (x writerPort) LetGo(dir string) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	gone := path.Clean(dir)
	for r := range x.w.held {
		if string(r) == gone || strings.HasPrefix(string(r), gone+"/") {
			delete(x.w.held, r)
		}
	}
	return nil
}

// ReplaceFrom is Replace with the bytes src gives until io.EOF. The fake
// holds files in memory, so it reads src whole first; an error from src
// writes nothing and comes back matching it, and a nil src is refused.
func (x writerPort) ReplaceFrom(root model.Root, p string, src io.Reader) error {
	if src == nil {
		return fmt.Errorf("replace %q: no reader gives the file's bytes: %w", p, fs.ErrInvalid)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return fmt.Errorf("replace %q: read the file's bytes: %w", p, err)
	}
	return x.replace("Writer.ReplaceFrom", root, p, data)
}

// replace is Replace, under the lock of the world.
func (x writerPort) replace(method string, root model.Root, p string, data []byte) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf(method, root)
	if err != nil {
		return err
	}
	if err := inside(p); err != nil || p == "" {
		return fmt.Errorf("replace %q: %w", p, firstErr(err, fmt.Errorf("a file is named by a path")))
	}
	if err := t.linked("replace", p); err != nil {
		return err
	}
	if err := x.w.failing(p); err != nil {
		return err
	}
	t.unname(p)
	t.files[p] = string(data)
	x.w.Writes = append(x.w.Writes, Write{Op: "replace", Root: root, Path: p, Data: slices.Clone(data)})
	return nil
}

// Remove takes the file at p away. The fake holds no links, so a folder, a
// path some file lies below, is the one thing it refuses.
func (x writerPort) Remove(root model.Root, p string) error {
	return x.remove("Writer.Remove", root, p)
}

// remove is Remove, under the lock of the world.
func (x writerPort) remove(method string, root model.Root, p string) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf(method, root)
	if err != nil {
		return err
	}
	if err := inside(p); err != nil || p == "" {
		return fmt.Errorf("remove %q: %w", p, firstErr(err, fmt.Errorf("a file is named by a path")))
	}
	if err := t.linked("remove", p); err != nil {
		return err
	}
	if t.isDir(p) {
		return fmt.Errorf("remove %q: it is a folder, and only a file is removed", p)
	}
	if err := x.w.failing(p); err != nil {
		return err
	}
	if _, ok := t.files[p]; !ok {
		return nil
	}
	delete(t.files, p)
	delete(t.exec, p)
	t.unname(p)
	x.w.Writes = append(x.w.Writes, Write{Op: "remove", Root: root, Path: p})
	return nil
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// lockKey names one lock of one root.
type lockKey struct {
	root  model.Root
	which model.Lock
}

// HoldLock makes the lock which of root held by another process since the
// given time, in seconds since the Unix epoch.
func (w *World) HoldLock(root model.Root, which model.Lock, since int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.locks[lockKey{root, which}] = since
}

// FreeLock ends the hold of another process that HoldLock made, and wakes the
// Waits for it.
func (w *World) FreeLock(root model.Root, which model.Lock) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.locks, lockKey{root, which})
	if w.freed != nil {
		close(w.freed)
		w.freed = nil
	}
}

type lockPort struct{ w *World }

// Wait is Take that waits for another process's hold until ctx ends, as the
// adapter's does: ctx ending first answers the HeldError joined
// with ctx's error, and a lock this world's own run holds is never waited for.
func (x lockPort) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	x.w.mu.Lock()
	_, err := x.w.rootOf("Lock.Wait", root)
	x.w.mu.Unlock()
	if err != nil {
		return model.Hold{}, err
	}
	for {
		h, err := x.Take(ctx, root, which)
		if !errors.Is(err, port.ErrHeld) {
			return h, err
		}
		x.w.mu.Lock()
		_, other := holder(x.w.locks, lockKey{root, which})
		if x.w.freed == nil {
			x.w.freed = make(chan struct{})
		}
		freed := x.w.freed
		x.w.mu.Unlock()
		if !other {
			return model.Hold{}, err
		}
		select {
		case <-freed:
		case <-ctx.Done():
			return model.Hold{}, errors.Join(err, ctx.Err())
		}
	}
}

// holder is the start time of the hold in held that k contends with: the
// lock which of k's root, or the log lock of any root, which is one for
// the account as the adapter's is (model.LogLock).
func holder(held map[lockKey]int64, k lockKey) (int64, bool) {
	if k.which != model.LogLock {
		since, ok := held[k]
		return since, ok
	}
	for h, since := range held {
		if h.which == model.LogLock {
			return since, true
		}
	}
	return 0, false
}

// lockRank is which's place in the order, as the adapter's.
func lockRank(which model.Lock) int {
	switch which {
	case model.RunLock:
		return 0
	case model.RootLock:
		return 1
	default:
		return 2
	}
}

func (x lockPort) Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return model.Hold{}, err
	}
	if _, err := x.w.rootOf("Lock.Take", root); err != nil {
		return model.Hold{}, err
	}
	k := lockKey{root, which}
	if since, held := holder(x.w.locks, k); held {
		return model.Hold{}, &HeldError{Root: root, Which: which, Since: since}
	}
	if since, mine := holder(x.w.taken, k); mine {
		return model.Hold{}, &HeldError{Root: root, Which: which, Since: since}
	}
	for held := range x.w.taken {
		if lockRank(held.which) > lockRank(which) {
			return model.Hold{}, fmt.Errorf("the run lock is taken first, the root lock next and the log lock last, and this run holds the %s lock of %q", held.which, held.root)
		}
	}
	now, err := x.w.now("Lock.Take")
	if err != nil {
		return model.Hold{}, err
	}
	x.w.taken[k] = now.Unix()
	return model.Hold{Root: root, Which: which, Since: now.Unix()}, nil
}

func (x lockPort) Release(h model.Hold) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	k := lockKey{h.Root, h.Which}
	if _, mine := x.w.taken[k]; h == (model.Hold{}) || !mine {
		return fmt.Errorf("release: %s lock of %q is not held", h.Which, h.Root)
	}
	delete(x.w.taken, k)
	return nil
}

// absolute is whether p is an absolute path the world takes: a slash path,
// as it spells its own roots, or this system's, for a place outside them. A
// path of this system's is never below a root, so it is outside every one.
func absolute(p string) bool {
	return path.IsAbs(p) || filepath.IsAbs(p)
}

// HeldError is the error of a Take that found the lock held by another run:
// which lock of which root, and since when, in seconds. It matches port.ErrHeld.
type HeldError struct {
	Root  model.Root
	Which model.Lock
	Since int64
}

func (e *HeldError) Error() string {
	if e.Root == "" {
		return fmt.Sprintf("the %s lock is held by another run since %d", e.Which, e.Since)
	}
	return fmt.Sprintf("the %s lock of %q is held by another run since %d", e.Which, e.Root, e.Since)
}

// WithoutFolder is e for an answer that may not name the folder.
func (e *HeldError) WithoutFolder() error { return &HeldError{Which: e.Which, Since: e.Since} }

// Is makes a HeldError match port.ErrHeld.
func (e *HeldError) Is(target error) bool { return target == port.ErrHeld }

// HeldSince is the start time a Take's error names, and whether it names one.
func HeldSince(err error) (int64, bool) {
	if held, ok := errors.AsType[*HeldError](err); ok {
		return held.Since, true
	}
	return 0, false
}

// Written answers abs, a slash path below root, as the path relative to it;
// an abs that is not clean is ErrNotClean, as for Within. The world spells a
// path one way, so it is Within without the links.
func (x treePort) Written(root model.Root, abs string) (string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if _, err := x.w.rootOf("Tree.Written", root); err != nil {
		return "", err
	}
	if !absolute(abs) {
		return "", fmt.Errorf("written %q: not an absolute path", abs)
	}
	if path.Clean(abs) != abs {
		return "", fmt.Errorf("written %s: %w", abs, port.ErrNotClean)
	}
	rel, ok := strings.CutPrefix(abs, strings.TrimSuffix(string(root), "/")+"/")
	if !ok {
		return "", fmt.Errorf("written %s: %w", abs, port.ErrOutside)
	}
	return rel, nil
}

// Within answers abs, a slash path below root, as the path relative to it; an
// abs that is not clean is ErrNotClean, as host/fs answers. The world follows
// no link: a link at the last part alone, leading inside, is ErrLinked naming
// where it leads, as host/fs answers, and a link at any other part, or one
// that leads out, is outside, the strictest answer host/fs could give, so a
// fake run never passes a path the host might not.
func (x treePort) Within(root model.Root, abs string) (string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("Tree.Within", root)
	if err != nil {
		return "", err
	}
	if !absolute(abs) {
		return "", fmt.Errorf("within %q: not an absolute path", abs)
	}
	if path.Clean(abs) != abs {
		return "", fmt.Errorf("within %s: %w", abs, port.ErrNotClean)
	}
	rel, ok := strings.CutPrefix(abs, strings.TrimSuffix(string(root), "/")+"/")
	if !ok {
		return "", fmt.Errorf("within %s: %w", abs, port.ErrOutside)
	}
	if err := inside(rel); err != nil || rel == "." {
		return "", fmt.Errorf("within %s: %w", abs, port.ErrOutside)
	}
	if target, ok := t.links[rel]; ok && t.linked("within", path.Dir(rel)) == nil {
		if to := path.Join(path.Dir(rel), target); inside(to) == nil && to != "." {
			return "", fmt.Errorf("within %s: %w", abs, &model.LinkedError{To: to, Err: port.ErrLinked})
		}
	}
	if err := t.linked("within", rel); err != nil {
		return "", fmt.Errorf("within %s: a link: %w: %w", abs, port.ErrOutside, err)
	}
	return rel, nil
}

// OpenIn opens the folder at dir in root as a root of its own, following a
// link whose target stays inside root as host/fs does and refusing one that
// leads out. The new root is named by the folder it reached,
// so a folder reached through a link is the same root as by its own path.
// It holds a copy of the files below that folder, made at its first open:
// a write through one root is not seen through the other, and no test
// writes through both.
func (x treePort) OpenIn(root model.Root, dir string) (model.Root, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("Tree.OpenIn", root)
	if err != nil {
		return "", err
	}
	if err := inside(dir); err != nil {
		return "", fmt.Errorf("open %q in %s: %w", dir, root, err)
	}
	real, err := t.resolve("open", dir, true)
	if err != nil {
		return "", err
	}
	if real == "" || real == "." {
		return root, nil
	}
	if _, ok := t.files[real]; ok {
		return "", fmt.Errorf("open %s: it is a file, not a folder", dir)
	}
	if !t.isDir(real) {
		return "", notExist("open", dir)
	}
	sub := model.Root(path.Join(string(root), real))
	if x.w.roots[sub] == nil {
		x.w.roots[sub] = t.below(real)
	}
	return sub, nil
}

// FS answers root's files as a read-only view, a copy made at the call. A
// path with .., or with a link at any step, is not in it, as host/fs
// refuses to open one; host/fs lists the link itself, the world does not.
func (x treePort) FS(root model.Root) (fs.FS, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	t, err := x.w.rootOf("Tree.FS", root)
	if err != nil {
		return nil, err
	}
	if t.gone {
		return nil, notExist("view", string(root))
	}
	view := fstest.MapFS{}
	for p, c := range t.files {
		if t.linked("view", p) != nil {
			continue
		}
		view[p] = &fstest.MapFile{Data: []byte(c)}
	}
	listed := map[string]*fstest.MapFile{}
	for p := range t.links {
		if t.linked("view", path.Dir(p)) == nil {
			listed[p] = &fstest.MapFile{Mode: fs.ModeSymlink}
		}
	}
	return linkView{MapFS: view, links: listed}, nil
}

// linkView is a view that lists each link as one, as a folder's own listing
// shows it, and opens nothing at or through it.
type linkView struct {
	fstest.MapFS
	links map[string]*fstest.MapFile
}

func (v linkView) ReadDir(name string) ([]fs.DirEntry, error) {
	return v.all().ReadDir(name)
}

// Open opens a folder no link is on the way to with its links listed, as
// ReadDir lists them, and anything else as the files alone hold it.
func (v linkView) Open(name string) (fs.File, error) {
	for at := name; at != "." && at != "/"; at = path.Dir(at) {
		if _, ok := v.links[at]; ok {
			return v.MapFS.Open(name)
		}
	}
	if info, err := v.all().Stat(name); err != nil || !info.IsDir() {
		return v.MapFS.Open(name)
	}
	return v.all().Open(name)
}

// all is the files and the links together.
func (v linkView) all() fstest.MapFS {
	all := fstest.MapFS{}
	maps.Copy(all, v.MapFS)
	maps.Copy(all, v.links)
	return all
}

// resolve is p, a path inside t, with every link on it followed: one whose
// target stays inside t is followed, one that climbs out matches
// port.ErrOutside, and so does a loop, a link reached a second time. An
// absolute target is followed only where absolute is set and it lies in t, as
// host/fs's OpenIn and its ReadWithin of LinkedName follow one; else it
// matches port.ErrOutside too.
func (t *tree) resolve(op, p string, absolute bool) (string, error) {
	seen := map[string]bool{}
	for {
		at, target, rest, ok := t.firstLink(p)
		if !ok {
			return p, nil
		}
		if seen[at] {
			return "", fmt.Errorf("%s %s: %w", op, p, &fs.PathError{Op: "resolve", Path: at,
				Err: fmt.Errorf("it is a link in a loop: %w", port.ErrOutside)})
		}
		seen[at] = true
		next := path.Join(path.Dir(at), target, rest)
		leaves := false
		if strings.HasPrefix(target, "/") {
			to := path.Clean(target)
			below, ok := strings.CutPrefix(to, t.at+"/")
			if to == t.at {
				below, ok = ".", true
			}
			next, leaves = path.Join(below, rest), !absolute || !ok
		}
		if leaves || inside(next) != nil {
			return "", fmt.Errorf("%s %s: %w", op, p, &fs.PathError{Op: "resolve", Path: at,
				Err: fmt.Errorf("it is a link that leads out of the root: %w", port.ErrOutside)})
		}
		p = next
	}
}

// firstLink is the first component of p that is a link, its target and the
// rest of p below it.
func (t *tree) firstLink(p string) (at, target, rest string, ok bool) {
	if p == "" || p == "." {
		return "", "", "", false
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		at = strings.Join(parts[:i+1], "/")
		if target, ok = t.links[at]; ok {
			return at, target, strings.Join(parts[i+1:], "/"), true
		}
	}
	return "", "", "", false
}

// below is a new tree holding a copy of what t holds below the folder dir,
// each path made relative to it.
func (t *tree) below(dir string) *tree {
	sub := &tree{files: map[string]string{}, exec: map[string]bool{}, links: map[string]string{}, at: path.Join(t.at, dir)}
	prefix := dir + "/"
	for p, c := range t.files {
		if rel, ok := strings.CutPrefix(p, prefix); ok {
			sub.files[rel] = c
			sub.exec[rel] = t.exec[p]
		}
	}
	for p, target := range t.links {
		if rel, ok := strings.CutPrefix(p, prefix); ok {
			sub.links[rel] = target
		}
	}
	if t.tracked != nil {
		sub.tracked = map[string]bool{}
		for p, yes := range t.tracked {
			if rel, ok := strings.CutPrefix(p, prefix); ok {
				sub.tracked[rel] = yes
			}
		}
	}
	return sub
}
