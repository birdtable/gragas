package tool

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-proc/proc"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// A held run is granted folders by path, and a program that ran with no block
// can have changed what stands at one. So each folder such a program could
// write is kept as it was found: the scratch folder at Bind, a cache folder and
// the config's Home at their first use by this Tool, and a folder made for the
// one run when it was made. The run is given each by its real path, and last
// before the start the path is resolved again: a run whose path or folder is
// another now is not made. Nor is one after a run that may have left a process
// running, since that process could change a folder after the look.

// stood is a folder as it was found: the path it was named by, its real path,
// and its identity.
type stood struct {
	// what names the folder in a refusal.
	what, path, real string
	info             fs.FileInfo
}

// standing is the folder at p, in either slash form, as it stands now.
func standing(what, p string) (stood, error) {
	path := filepath.Clean(filepath.FromSlash(p))
	fail := func(err error) (stood, error) {
		return stood{what: what, path: path}, fmt.Errorf("%s %s: %w", what, hosttrust.Quote(path), err)
	}
	resolved, err := realPath(path)
	if err != nil {
		return fail(err)
	}
	root, err := os.OpenRoot(resolved)
	if err != nil {
		return fail(err)
	}
	info, err := identity(root)
	if err = errors.Join(err, root.Close()); err != nil {
		return fail(err)
	}
	return stood{what: what, path: path, real: resolved, info: info}, nil
}

// found is the folder at p as it stands now, and with no real path and no
// identity when it can't be read: no held run is given it.
func found(what, p string) stood {
	s, err := standing(what, p)
	if err != nil {
		return stood{what: what, path: s.path}
	}
	return s
}

// identity is the identity of the open folder root, read from the folder
// itself, so that no later look at its name changes it.
func identity(root *os.Root) (fs.FileInfo, error) {
	f, err := root.Open(".")
	if err != nil {
		return nil, fmt.Errorf("open the folder: %w", err)
	}
	info, err := f.Stat()
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("read the folder: %w", err)
	}
	return info, nil
}

// still is nil while s's path leads to the real path and the folder it was
// found at, and says otherwise that it does not.
func (s stood) still() error {
	now, err := standing(s.what, s.path)
	if err != nil {
		return err
	}
	if s.info == nil || now.real != s.real || !os.SameFile(s.info, now.info) {
		return fmt.Errorf("%s %s is no longer the folder it was", s.what, hosttrust.Quote(s.path))
	}
	return nil
}

// firstUse is the folder now stands for as this Tool first used it, now itself
// at the first use.
func (t *Tool) firstUse(now stood) stood {
	t.mu.Lock()
	defer t.mu.Unlock()
	if was, ok := t.used[now.path]; ok {
		return was
	}
	if t.used == nil {
		t.used = map[string]stood{}
	}
	t.used[now.path] = now
	return now
}

// forgetCaches forgets the folders below the tools cache, which a sweep took
// away, so the next step's are first uses again.
func (t *Tool) forgetCaches() {
	cache := filepath.Clean(filepath.FromSlash(t.cfg.Cache))
	t.mu.Lock()
	defer t.mu.Unlock()
	for p := range t.used {
		if below, err := filepath.Rel(cache, p); err == nil && filepath.IsLocal(below) {
			delete(t.used, p)
		}
	}
}

// ready is l, whose Home is home, as it is started, and that Home. The config's
// Home is kept as it was first used. A held run is refused after a run that may
// have left a process running, and is given its folders by their real paths.
func (t *Tool) ready(l launch, home string) (launch, string, error) {
	if home != "" && l.home == "" {
		if at := found("the Home", home); at.info != nil {
			l.stood = append(slices.Clone(l.stood), t.firstUse(at))
		}
	}
	if l.hold == nil {
		return l, home, nil
	}
	if err := t.noneLeft(l); err != nil {
		return l, home, err
	}
	return l.byRealPath(home)
}

// byRealPath is l, a held run whose Home is home, and that Home, with every
// folder it keeps (stood) named by its real path. A read-write folder that is
// not kept is refused, so each one is compared before the start.
func (l launch) byRealPath(home string) (launch, string, error) {
	reals := map[string]string{}
	for _, s := range l.stood {
		reals[s.path] = s.real
	}
	for _, p := range l.hold.rw {
		if reals[p] == "" {
			return l, home, refused(l.asksFor()+", and its folder "+hosttrust.Quote(p)+" could not be resolved to its real path", "run the command again")
		}
	}
	at := func(p string) string {
		if r := reals[filepath.Clean(filepath.FromSlash(p))]; p != "" && r != "" {
			return r
		}
		return p
	}
	all := func(paths []string) []string {
		named := make([]string, len(paths))
		for i, p := range paths {
			named[i] = at(p)
		}
		return named
	}
	l.hold = heldIn(all(l.hold.rw), all(l.hold.ro))
	l.dir, l.homeCache = filepath.ToSlash(at(l.dir)), at(l.homeCache)
	cache := make([]string, len(l.cache))
	for i, v := range l.cache {
		name, dir, _ := strings.Cut(v, "=")
		cache[i] = name + "=" + at(dir)
	}
	l.cache = cache
	return l, filepath.ToSlash(at(home)), nil
}

// stillThere is nil for a run with no block, and for a held one while each
// folder l keeps is the one it was; it refuses the held run otherwise. It is
// asked last before the start.
func (l launch) stillThere() error {
	if l.hold == nil {
		return nil
	}
	for _, s := range l.stood {
		if err := s.still(); err != nil {
			return refused(l.asksFor()+", and "+err.Error(), "run the command again")
		}
	}
	return nil
}

// What is said of a run go-proc's Result.Left is true of, which is so too when
// the system could not list what it left, and what to do.
const (
	leftOrUnread = "may have left a process running, or gragas could not tell"
	leftFix      = "run the command again; in a container, start it with an init that clears ended processes, such as docker run --init"
	endedInError = "ended with an error, so a process of it may still be running"
	errorFix     = "run the command again"
)

// leaver is a run that may have left a process running: its tool, what is said
// of it and what to do. The zero leaver is none.
type leaver struct{ tool, says, fix string }

// keep judges what go-proc's Run answered for a run of the tool named name,
// held to limits, and keeps the first run that may have left a process running
// (noneLeft): one with Left true, or with any error, whatever its kind, since
// a run that ends with an error need not say what it left. A refusal alone is
// not one: go-proc says of proc.ErrRefused that nothing was started, but for a
// Contained run, and an Ended beside it is a run that did start. An exit code
// is no error.
func (t *Tool) keep(name string, limits proc.Limits, res proc.Result, err error) {
	by := leaver{name, leftOrUnread, leftFix}
	if !res.Left {
		_, ended := errors.AsType[proc.Ended](err)
		if err == nil || errors.Is(err, proc.ErrRefused) && !ended && !limits.Contained {
			return
		}
		by = leaver{name, endedInError, errorFix}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.leftBy == (leaver{}) {
		t.leftBy = by
	}
}

// leaver is the first run that may have left a process running (keep).
func (t *Tool) leaver() leaver {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.leftBy
}

// errAfterLeft is what noneLeft's refusal matches.
var errAfterLeft = errors.New("a run before it may have left a process running")

// afterLeft is a refusal that matches errAfterLeft, and reads as the refusal.
type afterLeft struct{ error }

func (e *afterLeft) Is(target error) bool { return target == errAfterLeft }

func (e *afterLeft) Unwrap() error { return e.error }

// noneLeft refuses l's held run after a run that may have left a process
// running, naming that run's tool.
func (t *Tool) noneLeft(l launch) error {
	if by := t.leaver(); by != (leaver{}) {
		return &afterLeft{refused(l.asksFor()+", and "+by.tool+", run before it, "+by.says, by.fix)}
	}
	return nil
}
