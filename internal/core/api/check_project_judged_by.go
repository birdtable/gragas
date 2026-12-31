package coreapi

// The files a record of held rules was judged by: the project's own and every
// config a tool was compared over, each with its digest as it was first read.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// maxHolds bounds the read of the holds file.
const maxHolds = 1 << 20

// The holds file is the project's and names the files status reads before it
// compares, so their number and the size of each are bounded.
const (
	maxJudgedFiles = 4096
	maxJudgedBytes = 16 << 20
)

var errJudgedMoved = errors.New("a file it was judged by changed while the check ran")

// heldInputs gathers what a check reads to judge. A nil one gathers nothing.
type heldInputs struct {
	p     port.Ports
	root  model.Root
	mu    sync.Mutex
	first map[string]string
	lock  string
	// lockName is the lock file, "" for none.
	lockName string
	// failed is why the first file with no digest has none; it stops the write.
	failed error
	// noRecord is why the check has no record of how far the rules are held.
	noRecord string
}

// sayNoRecord keeps why the check has no record, where holds is none and the
// run keeps its inputs.
func (j *heldInputs) sayNoRecord(holds *model.HoldsRecord, from holdsFrom) {
	if j != nil && holds == nil {
		j.noRecord = whyNoRecord(from)
	}
}

// newHeldInputs takes the digests of the project's own files before anything
// is judged.
func newHeldInputs(p port.Ports, l project.Loaded, files ProjectNames) *heldInputs {
	j := &heldInputs{p: p, root: l.Root, first: map[string]string{}}
	for _, name := range fixedJudgedBy(l, files) {
		j.note(name)
	}
	if files.Lock != "" {
		j.lockName = path.Join(l.Folder, files.Lock)
		// one that cannot be read fails the write, which says so
		if sum, err := digestAt(p, l.Root, j.lockName); err == nil {
			j.lock = sum
		}
	}
	return j
}

// note takes the digest of name, "" for no file, the first time it is met. A
// folder and an installed package's file are not of the record.
func (j *heldInputs) note(name string) {
	if j == nil || name == "." || strings.Contains("/"+name, "/node_modules/") {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, seen := j.first[name]; seen {
		return
	}
	if e, err := j.p.Tree.Stat(j.root, name); err == nil && e.Dir {
		return
	}
	// A file that is there and gives no digest, unreadable or past the bound,
	// may still have been judged: a record without it would go on standing
	// after it changed, so there is none.
	sum, err := digestAt(j.p, j.root, name)
	if err != nil {
		if j.failed == nil {
			j.failed = err
		}
		return
	}
	j.first[name] = sum
}

// noteBytes takes the digest of data, the bytes read of name, the first time
// name is met.
func (j *heldInputs) noteBytes(name string, data []byte) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, seen := j.first[name]; !seen {
		j.first[name] = digest.Prefixed(data)
	}
}

// unsummed is why a file the check read has no digest, nil when all have one.
func (j *heldInputs) unsummed() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.failed
}

func (j *heldInputs) paths() []string {
	if j == nil {
		return nil
	}
	return slices.Collect(maps.Keys(j.first))
}

// stands says whether the files are still as they were first read.
func (j *heldInputs) stands(now []model.JudgedBy, lock string) bool {
	if j == nil {
		return true
	}
	return lock == j.lock && !slices.ContainsFunc(now, func(f model.JudgedBy) bool {
		was, seen := j.first[f.Path]
		return seen && was != f.Digest
	})
}

// repo is view, noting each file opened in it.
func (j *heldInputs) repo(view fs.FS) fs.FS { return notingFS{view, j} }

// tree is t, noting each file read below the project's root.
func (j *heldInputs) tree(t port.Tree) port.Tree { return notingTree{t, j} }

type notingFS struct {
	fs.FS
	j *heldInputs
}

func (n notingFS) Open(name string) (fs.File, error) {
	n.j.note(name)
	f, err := n.FS.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	return f, nil
}

type notingTree struct {
	port.Tree
	j *heldInputs
}

func (n notingTree) Read(root model.Root, name string) ([]byte, error) {
	if n.j != nil && root == n.j.root {
		n.j.note(name)
	}
	b, err := n.Tree.Read(root, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return b, nil
}

func (n notingTree) ReadWithin(root model.Root, name string, most int64, names port.Names) ([]byte, error) {
	if n.j != nil && root == n.j.root {
		n.j.note(name)
	}
	b, err := n.Tree.ReadWithin(root, name, most, names)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return b, nil
}

// digestAt is the digest of the file name, "" when there is none.
func digestAt(p port.Ports, root model.Root, name string) (string, error) {
	data, err := p.Tree.ReadWithin(root, name, maxJudgedBytes, port.AnyName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	return digest.Prefixed(data), nil
}

// fixedJudgedBy are the project files every record is judged by.
func fixedJudgedBy(l project.Loaded, files ProjectNames) []string {
	names := []string{l.PinPath, project.ExemptionsFile}
	for _, p := range l.Packages {
		names = append(names, p.Path)
	}
	for _, name := range []string{files.Checks, files.Layout, files.Owners} {
		if name != "" {
			names = append(names, path.Join(l.Folder, name))
		}
	}
	return names
}

// judgedByFiles is the digest of each project file a record is judged by, the
// fixed ones and more, in the order of their paths, and the lock's; "" for a
// file that is not there.
func judgedByFiles(p port.Ports, l project.Loaded, files ProjectNames, more []string) (over []model.JudgedBy, lock string, err error) {
	names := append(fixedJudgedBy(l, files), more...)
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		sum, err := digestAt(p, l.Root, name)
		if err != nil {
			return nil, "", err
		}
		over = append(over, model.JudgedBy{Path: name, Digest: sum})
	}
	if files.Lock != "" {
		lock, err = digestAt(p, l.Root, path.Join(l.Folder, files.Lock))
	}
	return over, lock, err
}

// forSource is the tree and the input one source is judged over, noting what
// is read of them. A source that reads the whole repository reads the
// project's code: only its configs are of the record (configs).
func (j *heldInputs) forSource(src audit.Source, tree port.Tree, in audit.Input) (port.Tree, audit.Input) {
	if src.WholeRepo() {
		return tree, in
	}
	in.Repo = j.repo(in.Repo)
	return j.tree(tree), in
}

func (j *heldInputs) configs(src audit.Source, groups []configGroup) {
	if !src.WholeRepo() {
		return
	}
	for _, g := range groups {
		for _, name := range src.Files {
			j.note(path.Join(g.dir, name))
		}
	}
}
