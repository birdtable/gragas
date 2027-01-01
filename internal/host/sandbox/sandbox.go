// Package sandbox is the Sandbox adapter: the isolated run level
// (architecture 4.2). Prepare makes a scratch folder under the engine's
// cache, never under a project, places each fixture and each file of the
// config set at its declared path, links the tool's resolve-from folder,
// and answers the limits a run in it is held to; Release removes it. The
// Steps adapter (package tool) runs the tool in the folder, with PATH and LANG alone, held
// to those limits.
//
// The memory limit is held in one way at both levels, by the Steps adapter
// and not by the block: go-proc caps the run's whole tree where this system
// holds one, else its peak is judged after the run, and where neither can be
// done the run is refused before it starts (architecture 4.2).
//
// An isolated run cannot deny a network socket or a write through the
// linked folder: only the sandboxed level does, through go-proc's block
// (go-proc/sandbox), which this package alone of the product
// imports. With the sandbox setting netblock, a sandboxed Prepare makes the
// folder as an isolated one and answers the sandboxed level only once the
// start check passed: go-proc gives a block here that closes the network
// (given), and gragas's own binary as the probe (Probe), which reached a
// loopback listener and a file outside the grants with no block, was denied
// both behind it through the held child (exit.HeldWord, Child), answering
// its nonce. With any other
// setting, or a check that does not pass, it answers port.ErrUnavailable,
// which the core reads as "sandbox missing", with the error's text as the
// hint line. The Steps adapter (package tool) starts a sandboxed step through
// the same held child.
//
// The adapter reads no other port. Each folder holds a lock of its own from
// Prepare to Release (inuse.go), so a sweep removes only a folder no run
// holds, and runs of two roots never wait on one another. The run that
// prepares a folder releases it on every path, a cancel included.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/scratch"
	"github.com/birdtable/go-files/trust"
	gosandbox "github.com/birdtable/go-proc/sandbox"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Seconds is the adapter's own deadline of a run, as the Steps adapter's own,
// for a Prepare that asks for 0. There is no memory limit of the adapter's
// own: a Prepare that asks for 0 MiB is held to none, and a run is held to a
// memory limit only where one is set.
const Seconds = 120

const (
	// Folder is the folder of the cache the scratch folders are made in:
	// the scratch kind of the cache command.
	Folder = "scratch"
	// prefix starts the name of every scratch folder, so Release and Sweep
	// remove only one Prepare could have made.
	prefix = "box-"
)

// Config is what the adapter is made from.
type Config struct {
	// Dir is the engine's cache folder, absolute: config.Config's CacheDir.
	Dir string
	// Mounts are config.Config's Mounts: folders on whose disks the base,
	// mounted nosuid, or noexec without nosuid, is judged by its owners in
	// place of refused.
	Mounts []string
	// Block is the sandbox setting netblock: the sandboxed level is
	// go-proc's block. false answers every sandboxed Prepare
	// port.ErrUnavailable, naming the setting.
	Block bool
	// SettingsFile is config.Config's: the file the refusal of a sandboxed
	// Prepare names while Block is false, "" where there is none.
	SettingsFile string
	// StartCheck runs gragas's own binary with exit.ProbeWord twice, with
	// no block and behind it through the held child, dir, a scratch folder
	// Prepare made, granted read-write, and answers nil only when the
	// control reached a loopback listener and a file outside the grants and
	// the blocked run was denied both, its nonce coming back (
	// host/tool's StartCheck). cmd/gragas hands it the Steps adapter's, the one
	// importer of go-proc's proc; nil is a build that wires none, and every
	// sandboxed Prepare answers port.ErrUnavailable.
	StartCheck func(ctx context.Context, dir string) error
	// Gives is the block this system gives, asked before the start check:
	// nil is go-proc's own answer, sandbox.Check with no folders. A test
	// hands its own, so the start check is tried on a host with no block.
	Gives func() (gosandbox.Block, error)
}

// ErrNoSystem is go-proc's: an error of Prepare or Works matches it on a
// system that has no block at all, and not where one could not be set.
var ErrNoSystem = gosandbox.ErrNoSystem

// Sandbox is the adapter. Make it with New.
type Sandbox struct {
	cfg Config
	// mu guards started and folders. started is true once a start check
	// passed: the machine does not change within a process, so one passed
	// check stands for every later Prepare and Works, and a failed one is asked again.
	// folders is each scratch folder this adapter prepared and holds until
	// Release, by its name.
	mu      sync.Mutex
	started bool
	folders map[string]holding
}

// New makes the adapter. It makes no folder until Prepare.
func New(cfg Config) *Sandbox { return &Sandbox{cfg: cfg} }

// Prepare makes the scratch folder of p (port.Sandbox). Every path is
// checked before the folder is made, and a folder is removed again on any
// refusal or cancel past that point. The folder is made fresh and private,
// and held by a lock of its own, by go-files' scratch.Make in the base held as
// a root.
func (s *Sandbox) Prepare(ctx context.Context, p model.Prepare) (_ model.Scratch, err error) {
	if err := s.check(p); err != nil {
		return model.Scratch{}, err
	}
	if err := ctx.Err(); err != nil {
		return model.Scratch{}, err
	}
	base, err := s.base(true)
	if err != nil {
		return model.Scratch{}, err
	}
	top, err := s.held(base)
	if err != nil {
		return model.Scratch{}, err
	}
	defer func() { err = errors.Join(err, top.Close()) }()
	made, err := scratch.Make(top, prefix)
	if err != nil {
		return model.Scratch{}, fmt.Errorf("the scratch folder could not be made in %s: %w", base, err)
	}
	dir := filepath.Join(base, made.Name())
	if err := s.fill(ctx, top, dir, p); err != nil {
		if s.cfg.Block && !p.Claim && errors.Is(err, port.ErrUnavailable) {
			// no level is below the block with the setting netblock
			err = fmt.Errorf("%w. Or: %s", err, model.WithoutBlock)
		}
		if rm := made.Remove(); rm != nil {
			err = errors.Join(err, fmt.Errorf("and the scratch folder %s could not be removed: %w", filepath.ToSlash(dir), rm))
		}
		return model.Scratch{}, err
	}
	s.keep(made, dir)
	var above []string
	for _, l := range p.Above {
		above = append(above, l.Dir)
	}
	return model.Scratch{
		Dir: filepath.ToSlash(dir), Root: model.Root(filepath.ToSlash(dir)), Level: p.Level,
		Seconds: or(p.Seconds, Seconds), MemoryMiB: p.MemoryMiB,
		Linked: p.Resolve.Dir, LinkedAbove: above,
	}, nil
}

// fill places the files and links of p in the scratch folder dir, made in
// top, and runs the start check in it for the sandboxed level.
func (s *Sandbox) fill(ctx context.Context, top *os.Root, dir string, p model.Prepare) error {
	in, err := top.OpenRoot(filepath.Base(dir))
	if err != nil {
		return fmt.Errorf("the scratch folder %s could not be opened: %w", filepath.ToSlash(dir), err)
	}
	if err := errors.Join(place(ctx, in, p), in.Close()); err != nil {
		return err
	}
	if p.Level != model.Sandboxed {
		return nil
	}
	return s.startCheck(ctx, dir)
}

// Floor is sandboxed with the sandbox setting netblock, which holds every
// program of a tool, and isolated otherwise (port.Sandbox).
func (s *Sandbox) Floor() model.Level {
	if s.cfg.Block {
		return model.Sandboxed
	}
	return model.Isolated
}

// Works runs the start check in a scratch folder of its own, whatever the
// sandbox setting is (port.Sandbox), and removes the folder. Once a check
// passed, of Works or of Prepare, it answers nil and makes none. The setting is not
// changed by a pass: check still refuses a sandboxed Prepare without it.
func (s *Sandbox) Works(ctx context.Context) error {
	if s.cfg.StartCheck == nil {
		return fmt.Errorf("the sandboxed level needs its start check, and this build wires none: %w", port.ErrUnavailable)
	}
	if s.passed() {
		return nil
	}
	// a system with no block is answered before a folder is made
	if err := s.given(); err != nil {
		return err
	}
	sc, err := s.Prepare(ctx, model.Prepare{Level: model.Isolated})
	if err != nil {
		return err
	}
	return errors.Join(s.startCheck(ctx, filepath.FromSlash(sc.Dir)), s.Release(sc))
}

// passed is whether a start check passed in this process.
func (s *Sandbox) passed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// startCheck is the start check of the sandboxed level, run in dir until
// one passes: StartCheck's answer, which is port.ErrUnavailable on every
// answer but a pass, held so here too, and the caller's cancel as it is.
func (s *Sandbox) startCheck(ctx context.Context, dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return nil
	}
	if err := s.given(); err != nil {
		return err
	}
	err := s.cfg.StartCheck(ctx, dir)
	switch {
	case err == nil:
		s.started = true
		return nil
	case ctx.Err() != nil:
		return errors.Join(ctx.Err(), err)
	case errors.Is(err, port.ErrUnavailable):
		return err
	}
	return fmt.Errorf("%w: %w", err, port.ErrUnavailable)
}

// given is nil when this system gives go-proc's block, and one that refuses
// the network: the start check then proves it by gragas's binary
// (Config.StartCheck), the probe denied a dial and a read outside its
// folders that its control, with no block, reached. go-proc's
// block that closes the service manager proves itself before the program
// runs as well; one that leaves it open, macOS's, is proved by the start
// check alone, and what it leaves open, launchd among it, is said in
// docs/checks.md. A block that leaves the network open is the sandbox
// missing.
func (s *Sandbox) given() error {
	gives := s.cfg.Gives
	if gives == nil {
		gives = func() (gosandbox.Block, error) { return gosandbox.Check(gosandbox.Folders{}, "") }
	}
	b, err := gives()
	switch {
	case err != nil:
		return fmt.Errorf("the sandboxed level is go-proc's block, and this system gives none: %w: %w", err, port.ErrUnavailable)
	case !b.Network:
		return fmt.Errorf("the sandboxed level is go-proc's block with the network closed, and the block here leaves the network open: %w", port.ErrUnavailable)
	}
	return nil
}

// Release removes a scratch folder Prepare made and every file in it
// (port.Sandbox). The linked folder is not followed: the link goes, and what
// it named stays. Any folder but one Prepare could have made is refused, a
// folder's lock file among them. A removal that fails lets the folder's lock
// go, so a later sweep removes what is left, and so does a Release run again.
func (s *Sandbox) Release(sc model.Scratch) (err error) {
	if reflect.DeepEqual(sc, model.Scratch{}) {
		return refused("the zero scratch folder names no folder, so nothing is removed")
	}
	dir := filepath.FromSlash(sc.Dir)
	foreign := refused(fmt.Sprintf("%q is no scratch folder this adapter makes, so nothing is removed", sc.Dir))
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !named(filepath.Base(dir)) {
		return foreign
	}
	name := filepath.Base(dir)
	base, err := s.base(false)
	if errors.Is(err, fs.ErrNotExist) {
		at, rerr := confine.Resolve(filepath.Clean(s.cfg.Dir))
		// A cache folder that is gone whole has no name to ask the system for,
		// so a path this adapter answered itself needs none.
		if rerr == nil && !s.answered(dir) {
			at, rerr = systemName(at)
			if rerr == nil && filepath.Dir(dir) != filepath.Join(at, Folder) {
				return foreign
			}
		}
		if rerr != nil {
			return errors.Join(foreign, rerr)
		}
		if _, err := s.drop(name); err != nil {
			return fmt.Errorf("the scratch folder %s could not be let go: %w", sc.Dir, err)
		}
		return nil
	} else if err != nil {
		return err
	}
	if filepath.Dir(dir) != base {
		return foreign
	}
	root, err := s.held(base)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err := s.remove(root, name); err != nil {
		return fmt.Errorf("the scratch folder %s could not be removed: %w", sc.Dir, err)
	}
	return nil
}

// Sweep removes every scratch folder Prepare could have made that no run
// holds (port.Sandbox), by go-files' scratch.Sweep, which goes by the lock
// files: a folder whose lock file nobody holds is removed with it. A folder
// whose lock a run holds, of any root, in this process or another, is in use:
// it stays, and Sweep names it. A link at a folder's name is removed, never
// followed. A folder with no lock file stays, and so does an entry of any
// other name. The base is held as Prepare holds it, so a link planted in its
// place sweeps nothing.
func (s *Sandbox) Sweep() (int, []string, error) { return s.left(true) }

// Left counts the scratch folders Sweep would remove now (port.Sandbox), by
// the same rule and over the same checked base, and makes and removes
// nothing.
func (s *Sandbox) Left() (int, error) {
	n, _, err := s.left(false)
	return n, err
}

// left counts, and when remove is set removes, every scratch folder of the
// base whose lock no run holds, and answers the ones a run holds. One that
// cannot be removed is said, and stops no other's removal. The base is opened
// as a root and held to the folder base checked, so a base swapped for a link
// after the check is refused, and every removal is made through that handle:
// none follows a link, and none leaves the folder that was checked.
func (s *Sandbox) left(remove bool) (n int, inUse []string, err error) {
	if !filepath.IsAbs(s.cfg.Dir) {
		return 0, nil, refused(fmt.Sprintf("the cache folder %q is not an absolute path", s.cfg.Dir))
	}
	base, err := s.base(false)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	root, err := s.held(base)
	if err != nil {
		return 0, nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	found, err := scratch.Sweep(root, prefix, scratch.Options{Dry: !remove})
	if err != nil {
		return 0, nil, fmt.Errorf("the scratch folders in %s could not be read: %w", base, err)
	}
	for _, f := range found {
		at := filepath.ToSlash(filepath.Join(base, f.Name))
		switch {
		case f.Held:
			inUse = append(inUse, at)
		case f.Err != nil:
			err = errors.Join(err, fmt.Errorf("the scratch folder %s could not be swept: %w", at, f.Err))
		default:
			n++
		}
	}
	return n, inUse, err
}

// held opens base, as base checked it, as a root, and refuses one that same
// refuses. The caller closes it.
func (s *Sandbox) held(base string) (*os.Root, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, fmt.Errorf("the scratch folders in %s could not be opened: %w", base, err)
	}
	if err := s.same(base, root); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

// same refuses a root opened at base that is not the folder at base now, as
// base checks it: not a link, this account's, and written by no one else.
// A link planted at base before the open is followed by it, and found here.
func (s *Sandbox) same(base string, root *os.Root) error {
	held, err := root.Stat(".")
	if err != nil {
		return fmt.Errorf("the scratch folder %s could not be read: %w", base, err)
	}
	at, err := s.base(false)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(at)
	if err != nil {
		return fmt.Errorf("lstat: %w", err)
	}
	if !os.SameFile(held, fi) {
		return refused(fmt.Sprintf("%s, where scratch folders are made, was moved while it was opened", base))
	}
	return nil
}

// settingOffError is a sandboxed Prepare refused for the setting, file the
// settings file or "". It matches port.ErrUnavailable and prints none of its
// words: the platform may well serve it.
type settingOffError struct{ file string }

func (e settingOffError) Error() string { return model.SettingOff(e.file) }

func (settingOffError) Unwrap() error { return port.ErrUnavailable }

// check refuses p before anything is made: a level this build cannot
// reach, a limit below 0, a file path that leaves the folder, and a linked
// folder that is not a folder of its own.
func (s *Sandbox) check(p model.Prepare) error {
	switch p.Level {
	case model.Isolated:
	case model.Sandboxed:
		if !s.cfg.Block {
			return settingOffError{s.cfg.SettingsFile}
		}
		if s.cfg.StartCheck == nil {
			return fmt.Errorf("the sandboxed level needs its start check, and this build wires none: %w", port.ErrUnavailable)
		}
	default:
		return refused(fmt.Sprintf("the level %q is neither isolated nor sandboxed", p.Level))
	}
	if p.Seconds < 0 || p.MemoryMiB < 0 {
		return refused(fmt.Sprintf("a limit of %d seconds or %d MiB is below none", p.Seconds, p.MemoryMiB))
	}
	if !filepath.IsAbs(s.cfg.Dir) {
		return refused(fmt.Sprintf("the cache folder %q is not an absolute path", s.cfg.Dir))
	}
	for _, f := range p.Fixtures {
		if err := inside(f.Path); err != nil {
			return err
		}
	}
	for _, f := range p.Config {
		if err := inside(f.Path); err != nil {
			return err
		}
	}
	for _, l := range links(p) {
		if err := linkable(l); err != nil {
			return err
		}
	}
	return nil
}

// links are the links p asks for.
func links(p model.Prepare) []model.Link {
	if p.Resolve == (model.Link{}) {
		return p.Above
	}
	return append([]model.Link{p.Resolve}, p.Above...)
}

// linkable refuses a link whose path leaves the scratch folder or whose target
// is not a folder of its own.
func linkable(l model.Link) error {
	if err := inside(l.Path); err != nil {
		return err
	}
	d := filepath.FromSlash(l.Dir)
	if !filepath.IsAbs(d) || filepath.Clean(d) != d {
		return refused(fmt.Sprintf("the folder %q to link is not an absolute, clean path", l.Dir))
	}
	fi, err := os.Lstat(d)
	switch {
	case err != nil:
		return fmt.Errorf("refused: the folder %s to link: %w", l.Dir, err)
	case fi.Mode().Type() == fs.ModeSymlink:
		return refused(fmt.Sprintf("the folder %s to link is itself a link", l.Dir))
	case !fi.IsDir():
		return refused(fmt.Sprintf("%s, the folder to link, is not a folder", l.Dir))
	}
	return nil
}

// inside refuses a path that is not relative, slash-separated and clean, or
// that climbs out of the folder: such a file is not placed.
func inside(p string) error {
	switch {
	case p == "" || p == ".":
		return refused("a file of the run is named by no path")
	case strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return refused(fmt.Sprintf("the path %q holds a control character", p))
	case strings.ContainsAny(p, `\:`):
		return refused(fmt.Sprintf("the path %q holds a backslash or a colon", p))
	case path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../"):
		return fmt.Errorf("refused: the path %q leaves the scratch folder, so it is not placed: %w", p, port.ErrOutside)
	}
	return nil
}

// basePath is the folder the scratch folders are made in, as the setting
// names it; base answers its real path.
func (s *Sandbox) basePath() string { return filepath.Join(filepath.Clean(s.cfg.Dir), Folder) }

// base is basePath, made first when made is set. It must be a folder and
// not a link: a link planted in its place would put every run, and every
// removal, elsewhere. It must be this account's, and writable by no one
// else: MkdirAll leaves a folder that is already there as it is, and an
// account that can write it could put a folder of its own, its config files
// in it, where a run of this account's is about to start.
//
// The base is held; the cache folder above it, and every folder up to the
// root, is first walked by host/trust. An account that may
// write the cache folder, or a folder above it, could rename the judged base
// away and put a folder of its own at the name, or, on Windows, swap in a
// junction the base's open and its Lstat both follow. With every folder
// above it trusted, neither swap is open to another account, so the base's
// Lstat-then-open needs nothing more.
//
// It answers the base by its real path, below the cache folder as the walk
// answers it and the system names it, with no link left in it: the one name of
// a scratch folder, which a run's program is started in, its block is granted
// and Release takes back.
// go-proc's block takes a read-write folder by its real path alone.
func (s *Sandbox) base(made bool) (string, error) {
	base := s.basePath()
	if made {
		if err := s.make(base); err != nil {
			return "", err
		}
	}
	dir, err := s.cache()
	if err != nil {
		return "", err
	}
	base = filepath.Join(dir, Folder)
	fi, err := os.Lstat(base)
	switch {
	case err != nil:
		return "", fmt.Errorf("lstat: %w", err)
	case fi.Mode().Type() == fs.ModeSymlink:
		return "", refused(fmt.Sprintf("%s, where scratch folders are made, is a link", base))
	case !fi.IsDir():
		return "", refused(fmt.Sprintf("%s, where scratch folders are made, is not a folder", base))
	}
	if err := owned(base, fi, s.cfg.Mounts); err != nil {
		return "", err
	}
	return base, nil
}

// cache walks the cache folder the base is made in, and every folder up to
// the root, as host/trust's walk does a program's, and answers its real path: links
// followed, each name judged by its owner and who else may write it, the
// configured mounts as its Who.Mounts. A cache folder that is not there
// answers the read's error, which matches fs.ErrNotExist, so Release and
// Sweep find nothing; one the walk does not trust is refused by name, in
// the walk's words and with its fix. host/trust's refusal keeps go-files'
// words, not its error, so a name on a disk whose owners go-files does not
// judge, the one refusal whose line is MountFix, is joined to trust.ErrMount
// here, as the base's own judgement of such a disk is.
//
// On macOS a folder the admin group may write passes, on purpose: the walk
// hands go-files the admin group for a package manager's folders,
// and an admin is root by sudo, so a cache folder its group
// may write is refused for every group but that one.
func (s *Sandbox) cache() (string, error) {
	real, err := s.walk(filepath.Clean(s.cfg.Dir))
	if err != nil {
		return "", err
	}
	return systemName(real)
}

// systemName is the system's own name for the folder at real, which has no
// link left in it, by go-files' confine.Final, as a root is named (host/fs):
// the walk answers a name as it was written, a Windows short name or another
// case, and a tool started below it names its files from that. It answers
// real where Final cannot say, where this account may not read the folder and
// where nothing is there.
func systemName(real string) (string, error) {
	name, err := confine.Final(real)
	switch {
	case err == nil:
		return name, nil
	case errors.Is(err, errors.ErrUnsupported), errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist):
		return real, nil
	}
	return "", fmt.Errorf("the system's name for %s: %w", real, err)
}

// cacheSubject names the cache folder in the walks of cache and make.
func cacheSubject() hosttrust.Subject {
	return hosttrust.Subject{
		Name: "the cache folder", File: "the cache folder", Last: trust.Folder, Bare: true,
		Point: "point this account's cache folder there",
	}
}

// walk is cache's walk of the cache folder at, refused by its name.
func (s *Sandbox) walk(at string) (string, error) {
	dir := filepath.Clean(s.cfg.Dir)
	real, err := hosttrust.Walk(cacheSubject(), at, hosttrust.Who{Mounts: s.cfg.Mounts})
	return real, untrusted(dir, err)
}

// untrusted is the refusal of the cache folder dir that the walk refused
// with err, in its words and with its fix; the disk's, whose line is
// MountFix, matches trust.ErrMount. Any error that is not the
// walk's refusal is err as it is.
func untrusted(dir string, err error) error {
	u, ok := errors.AsType[*hosttrust.Unsafe](err)
	if !ok {
		return err
	}
	if slices.Equal(u.Fix, []string{hosttrust.MountFix}) {
		err = fmt.Errorf("%w: %w", err, trust.ErrMount)
	}
	return refusedBy(u.Said(fmt.Sprintf("%s, the cache folder scratch folders are made in, is not trusted: %s", dir, u.Observed)), err)
}

// make makes base, and each folder above it that is missing, once every
// name that is there is judged, by host/trust's Private, which
// is go-files' judged private make: the nearest folder that is there is
// walked first, as cache walks the cache folder, so nothing is made through a
// name the walk refuses, a link another account may change among them, and
// each folder below it is made private to this account whatever the umask,
// with no link followed and nothing made through one.
// host/fs's state folder and host/git's releases cache make theirs the same
// way (gate/shared.json private-dir). A base that is there, a
// link included, is left as it is for base to judge.
func (s *Sandbox) make(base string) error {
	if _, err := os.Lstat(base); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the scratch folder's parent %s could not be made: %w", base, err)
	}
	made, err := hosttrust.Private(base, cacheSubject(), hosttrust.Who{Mounts: s.cfg.Mounts})
	if _, ok := errors.AsType[*hosttrust.Unsafe](err); ok {
		return untrusted(filepath.Clean(s.cfg.Dir), err)
	}
	if err == nil {
		err = made.Close()
	}
	if err != nil {
		return fmt.Errorf("the scratch folder's parent %s could not be made: %w", base, err)
	}
	return nil
}

// owned holds the folder at path, which fi describes from its Lstat, to
// judge. The folder is opened, the handle held to fi, and its owner, mode
// and access list read on the handle, never by the name, so a folder swapped
// in at the name after the Lstat is refused, not judged. Where the Lstat's
// file id is read by the name only when it is compared (Windows), a plain
// folder swapped in and left there passes the compare, and is the folder the
// handle judges: what is judged is what is at the name.
//
// The owner must be this account (judge); who else may write the folder is
// go-files' trust.Held's to judge on the handle, by the mode bits, a macOS
// access list, a Linux one's mask and a Windows one, and the volume it is
// on, through host/trust's Held, with mounts as its
// Who.Mounts, each judged by go-files as an entry first, as the walk judges
// them.
func owned(path string, fi fs.FileInfo, mounts []string) (err error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return fmt.Errorf("the scratch folder %s could not be opened: %w", path, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("the scratch folder %s could not be opened: %w", path, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	held, err := f.Stat()
	if err != nil {
		return fmt.Errorf("the scratch folder %s could not be read: %w", path, err)
	}
	if !os.SameFile(held, fi) {
		return refused(fmt.Sprintf("%s, where scratch folders are made, was moved while it was opened", path))
	}
	owner, err := trust.OwnerOf(f)
	if err != nil {
		return refusedBy(fmt.Sprintf("the owner of %s, where scratch folders are made, cannot be read", path), err)
	}
	me, err := trust.Account()
	if err != nil || me == "" {
		return refusedBy("this account cannot be read, so no folder can be held to it", err)
	}
	if err := judge(path, owner, me); err != nil {
		return err
	}
	if err := hosttrust.Held(f, trust.Folder, mounts); err != nil {
		if u, ok := errors.AsType[*hosttrust.Unsafe](err); ok {
			return refusedBy(u.Said(fmt.Sprintf("%s, where scratch folders are made, is judged with a mount gragas cannot trust: %s", path, u.Observed)), err)
		}
		return unheld(path, err)
	}
	return nil
}

// unheld is the refusal of the base at path that trust.Held refused with
// err. A base on a mount whose owners go-files does not judge (ErrMount: a
// disk mounted nosuid, or noexec without nosuid, a file system it does not
// judge) gets host/trust's line for it, as the walk's refusals do: the disk
// is why, so another folder on it is refused too, and the line names the
// setting that lets such a disk be judged. Any other refusal
// says who may write it.
func unheld(path string, err error) error {
	if errors.Is(err, trust.ErrMount) {
		return refusedBy(fmt.Sprintf("%s, where scratch folders are made, is on a disk whose owners are not judged: %s", path, hosttrust.MountFix), err)
	}
	return refusedBy(fmt.Sprintf("%s, where scratch folders are made, can be written by another account, or its owner cannot be judged where it is", path), err)
}

// judge refuses the folder at path, owned by owner, for the account me, both
// in the form trust.Account gives: one owned by another account, root and
// the system's own included, which trust.Held would pass as root's. A SID is
// judged as uid:N is: the access list a Windows owner's mode bits say
// nothing of is Held's, where until go-files judged it the
// isolated level was shut on Windows.
func judge(path, owner, me string) error {
	if owner != me {
		return refused(fmt.Sprintf("%s, where scratch folders are made, is owned by account %s, not by this one (%s)", path, owner, me))
	}
	return nil
}

// place writes every file of p into root, the fresh scratch folder, so no
// file lands outside it, each file new: two files at one path, or at a path
// a folder or the link takes, are refused. The link is placed last.
func place(ctx context.Context, root *os.Root, p model.Prepare) error {
	for _, f := range append(append([]model.File(nil), p.Fixtures...), p.Config...) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := write(root, f); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// check held each target to an absolute, clean path of a folder that is no
	// link. LinkFolder makes a symbolic link, or on Windows a junction, and
	// refuses a link at any folder on the way to it.
	for _, l := range links(p) {
		if err := parent(root, l.Path); err != nil {
			return err
		}
		if err := confine.LinkFolder(root, filepath.FromSlash(l.Dir), filepath.FromSlash(l.Path)); err != nil {
			return refusedBy(fmt.Sprintf("the folder %s could not be linked at %s", l.Dir, l.Path), err)
		}
	}
	return nil
}

// write places one file, new, readable and writable by this account alone,
// opened through confine.Open: no link followed at any component, and no
// wait on a pipe at the name.
func write(root *os.Root, f model.File) error {
	if err := parent(root, f.Path); err != nil {
		return err
	}
	w, err := confine.Open(root, filepath.FromSlash(f.Path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return refusedBy(fmt.Sprintf("the file %s is not placed", f.Path), err)
	}
	_, err = w.Write(f.Data)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}

// parent makes the folders above p, level by level through go-files'
// confine.MkdirPrivate: each private to this account as it is made, with no
// link followed and nothing made through one.
func parent(root *os.Root, p string) error {
	d := path.Dir(p)
	if d == "." {
		return nil
	}
	made, err := confine.MkdirPrivate(root, filepath.FromSlash(d))
	if err != nil {
		return refusedBy(fmt.Sprintf("the folder %s is not made", d), err)
	}
	if err := made.Close(); err != nil {
		return fmt.Errorf("close root: %w", err)
	}
	return nil
}

// refused is a refusal that matches port.ErrRefused.
func refused(why string) error { return fmt.Errorf("refused: %s: %w", why, port.ErrRefused) }

// refusedBy is a refusal for the reason err, which it keeps, on one line. With
// no err it is refused.
func refusedBy(why string, err error) error {
	if err == nil {
		return refused(why)
	}
	return fmt.Errorf("refused: %s: %w: %w", why, port.ErrRefused, err)
}

// or is v, or bound for a v of 0.
func or(v, bound int) int {
	if v == 0 {
		return bound
	}
	return v
}
