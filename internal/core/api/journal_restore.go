package coreapi

// journal restore: the lines that put a run's files back, printed and never
// run (cli.commands.25). It reads the file journal and the tree and calls no
// Writer method, no journal write and no tool.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The types below live in the model, so the kit can name them.
type (
	// RestoreAsk is the run to restore, as the model holds it.
	RestoreAsk = model.RestoreAsk
	// Moved is a file that does not hold what the run left, as the model holds it.
	Moved = model.Moved
	// Damaged is a file whose kept copy is damaged, as the model holds it.
	Damaged = model.Damaged
	// RestoreFile is one file a restore puts back, as the model holds it.
	RestoreFile = model.RestoreFile
	// Restoration is what a restore of one run says, as the model holds it.
	Restoration = model.Restoration
)

// Liner is argv as the one line a person pastes into a shell, or an error
// when one of its words is a value no line can carry (a NUL or a newline).
// The command tree hands it in, so this package names no shell and holds no
// quoting of its own.
type Liner func(argv []string) (string, error)

// ErrNoLine is a file whose way back no pasted line can carry: its path, or
// the path of its kept copy, holds a value the Liner refused. No line is
// said for any file then, as for a moved one.
var ErrNoLine = errors.New("no line a person pastes can carry it")

// ErrUnsafePath is a run that names a path under .git, or one that is not clean and inside the root. Nothing of it is read.
var ErrUnsafePath = errors.New("the record names a path no run writes")

// JournalRestore says how to put run's files back, each line made by line.
// When line gives model.ErrInWords, as it does for rm and cp in a shell
// other than POSIX (model.ErrOtherProgram) or in one with no safe quoting,
// Lines holds none and Files alone says each step: Lines are lines to type,
// never words a program would run.
// It is refused, by Moved holding the files, when a file's digest is not the
// one the run left. A kept copy that does not hold the bytes the run kept is
// Damaged, and no line is said for it. A run that has not ended is
// ErrRunOpen, a run the journal does not hold ErrNoRun, and a path line
// refuses ErrNoLine.
func JournalRestore(_ context.Context, ports port.Ports, root model.Root, ask RestoreAsk, line Liner) (Restoration, error) {
	runs, err := ports.FileJournal.Runs(root)
	if err != nil {
		return Restoration{}, fmt.Errorf("the journal could not be read: %w", err)
	}
	i := slices.IndexFunc(runs, func(r model.FileRun) bool { return r.ID == ask.Run })
	switch {
	case i < 0:
		return Restoration{}, fmt.Errorf("%w: %s", ErrNoRun, ShownWord(ask.Run))
	case runs[i].Outcome == "":
		return Restoration{}, fmt.Errorf("%w: %s", ErrRunOpen, ask.Run)
	}
	out := Restoration{Schema: JournalSchema, Run: ask.Run, Root: rootDigest(root), Files: []RestoreFile{}, Moved: []Moved{}, Damaged: []Damaged{}, Lines: []string{}}
	later := runs[:i] // Runs answers the newest first
	for _, k := range slices.Backward(runs[i].Kept) {
		if err := vetPath(ports, line, k.Path); err != nil {
			return Restoration{}, err
		}
		m, moved, err := movedSince(ports, root, k, later)
		if err != nil {
			return Restoration{}, err
		}
		if moved {
			out.Moved = append(out.Moved, m)
			continue
		}
		f, argv, d, bad := wayBack(ports, k)
		if bad {
			out.Damaged = append(out.Damaged, d)
			continue
		}
		said, err := sayLine(line, argv, k.Path)
		if err != nil {
			return Restoration{}, err
		}
		out.Files = append(out.Files, f)
		if said != "" {
			out.Lines = append(out.Lines, said)
		}
	}
	if len(out.Moved) > 0 || len(out.Damaged) > 0 {
		out.Files, out.Lines = []RestoreFile{}, []string{}
	}
	return out, nil
}

// sumOf is a digest of the journal, bare hex, as the restore says it: with
// its prefix, and "" for none.
func sumOf(hex string) string {
	if hex == "" {
		return ""
	}
	return digest.Prefix + hex
}

// movedSince is the file k names when it does not hold what the run left.
// later are the runs after it, newest first.
func movedSince(ports port.Ports, root model.Root, k model.FileKept, later []model.FileRun) (Moved, bool, error) {
	now, err := digestNow(ports, root, k.Path)
	if err != nil {
		return Moved{}, false, err
	}
	want := sumOf(k.After)
	if now == want {
		return Moved{}, false, nil
	}
	return Moved{Path: k.Path, Now: now, Expected: want, By: laterRuns(later, k.Path)}, true, nil
}

// sayLine is argv as one line, or "" where the shell has no line for rm or cp:
// the file still says its step as data, and the command tree
// says it in words. A path no line can carry is refused; %q, since the path is
// the value the line refused, so it is printed escaped, never raw on the screen.
func sayLine(line Liner, argv []string, p string) (string, error) {
	said, err := line(argv)
	switch {
	case errors.Is(err, model.ErrInWords):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("%w: %q: %w", ErrNoLine, ShownWord(p), err)
	}
	return said, nil
}

// vetPath refuses a path a run names that no run writes: one under .git, or
// outside the root, before it is read or a line is said for it. A path no line
// can carry says that first, as it always has.
func vetPath(ports port.Ports, line Liner, p string) error {
	if apply.UnsafePath(ports.FileNames, p) == "" {
		return nil
	}
	if _, err := line([]string{"rm", "--", p}); err != nil && !errors.Is(err, model.ErrInWords) {
		return fmt.Errorf("%w: %q: %w", ErrNoLine, ShownWord(p), err)
	}
	return fmt.Errorf("%w: %q", ErrUnsafePath, ShownWord(p))
}

// wayBack is the file and the argv that put k back: rm of a file the run
// made, cp of the kept copy over a file it changed. The file says the same as
// the argv as data, op, from and path, so a reader of --json needs no shell to
// read the line. bad is a kept copy that is damaged, and d says how; there is
// then no argv.
func wayBack(ports port.Ports, k model.FileKept) (f RestoreFile, argv []string, d Damaged, bad bool) {
	if !k.Existed {
		return RestoreFile{Path: k.Path, Op: "remove", Digest: sumOf(k.Before)}, []string{"rm", "--", k.Path}, Damaged{}, false
	}
	if d, bad := damaged(ports, k); bad {
		return RestoreFile{}, nil, d, true
	}
	return RestoreFile{Path: k.Path, Op: "restore", From: k.At, Digest: sumOf(k.Before)}, []string{"cp", "--", k.At, k.Path}, Damaged{}, false
}

// damaged reads the copy kept for k through the Tree, which only reads, and
// says whether it is unreadable or does not hold the digest the file had
// before the run (arch.ports.19: the place is shown, and the bytes are
// checked before a line says to copy them).
func damaged(ports port.Ports, k model.FileKept) (Damaged, bool) {
	d := Damaged{Path: k.Path, Copy: k.At, Expected: sumOf(k.Before)}
	cut := strings.LastIndexAny(k.At, `/\`)
	if k.At == "" || cut < 0 {
		return d, true
	}
	dir, err := ports.Tree.Open(k.At[:max(cut, 1)])
	if err != nil {
		return d, true
	}
	b, err := ports.Tree.Read(dir, k.At[cut+1:])
	if err != nil {
		return d, true
	}
	d.Got = string(apply.DigestBytes(b))
	return d, d.Got != d.Expected
}

// digestNow is the digest of the file at p, "" when it is not there.
func digestNow(ports port.Ports, root model.Root, p string) (string, error) {
	b, err := ports.Tree.Read(root, p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("%s could not be read: %w", p, err)
	}
	return string(apply.DigestBytes(b)), nil
}

// laterRuns are the runs of later that kept a copy of p, oldest first: later
// is newest first.
func laterRuns(later []model.FileRun, p string) []string {
	by := []string{}
	for _, r := range slices.Backward(later) {
		if slices.ContainsFunc(r.Kept, func(k model.FileKept) bool { return k.Path == p }) {
			by = append(by, r.ID)
		}
	}
	return by
}
