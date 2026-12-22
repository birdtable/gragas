package coreapi

// What an upgrade's yes writes in the project (spec flow 4 step 2, S71), made
// from the releases as they were read and held: the waivers the move re-keys
// or closes, what the source withdraws, the pin when it names another
// release, and the lock. The write path writes them in that order and appends
// the line of the yes last.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// upgradeScope are the files an upgrade of the project in folder may write.
func upgradeScope(folder string, ua UpgradeAsk) []string {
	var out []string
	for _, name := range []string{ua.PinFile, ua.Project.Files.Lock, ua.Project.Files.State, ua.Project.Files.Waivers, format.ProjectHistoryFile} {
		if name != "" {
			out = append(out, path.Join(folder, name))
		}
	}
	return out
}

// upgradeWrite makes an upgrade's files: the reading r, who says the yes and
// on what day, the waivers as they were parsed, and each file as read saw it.
type upgradeWrite struct {
	r                              upgradeRead
	by                             model.Stamp
	waivers                        model.Waivers
	pinAt, lockAt, waiverAt, state ledgerFile
}

// projectFile reads file in root, which may be absent.
func projectFile(tree port.Tree, root model.Root, file string) (ledgerFile, error) {
	out := ledgerFile{root: root, file: file}
	data, err := tree.Read(root, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return out, nil
	case err != nil:
		return out, fmt.Errorf("read %s: %w", file, err)
	}
	out.data, out.exists = data, true
	return out, nil
}

// target is the file replaced whole by data, held to the bytes it was read as.
func (r ledgerFile) target(data []byte) model.Target {
	return model.Target{Path: r.file, Data: data, Before: r.input().Digest}
}

// read reads the files the yes may write, as they are before the source is
// asked anything.
func (w *upgradeWrite) read() error {
	l, names := w.r.l, w.r.ask.Files
	for _, f := range []struct {
		at   *ledgerFile
		file string
	}{
		{&w.pinAt, l.PinPath}, {&w.lockAt, w.r.lockFile},
		{&w.waiverAt, besidePin(l, names.Waivers)}, {&w.state, besidePin(l, names.State)},
	} {
		if f.file == "" {
			continue
		}
		var err error
		if *f.at, err = projectFile(w.r.p.Tree, l.Root, f.file); err != nil {
			return err
		}
	}
	return nil
}

// besidePin is name in the project's folder, "" for no name.
func besidePin(l project.Loaded, name string) string {
	if name == "" {
		return ""
	}
	return path.Join(l.Folder, name)
}

// files is the reading of an upgrade that read got: its plan's input, the
// files it depends on and the files it writes, the lock last.
func (w upgradeWrite) files(got upgradeGot) (upgrading, error) {
	l := w.r.l
	u := upgrading{root: l.Root, folder: l.Folder, in: got.in, inputs: []model.Input{w.pinAt.input(), w.lockAt.input()}}
	u.in.Waivers = w.waivers.Waivers
	u.in.Files = project.UpgradeFiles{Waivers: w.waiverAt.file, Lock: w.lockAt.file, History: path.Join(l.Folder, format.ProjectHistoryFile)}
	if w.waiverAt.file != "" {
		u.inputs = append(u.inputs, w.waiverAt.input())
	}
	if moves := project.WaiverMoves(u.in); len(moves) > 0 {
		// a file with a waiver in it was there to be read
		if n, ok := project.WaiversLineOff(w.waiverAt.data, w.waivers); !ok {
			return upgrading{}, refusedUpgrade("move the file's own comments and layout out of it "+againLine,
				"%s is not in gragas's own form from line %d, and the upgrade changes %s in it and writes the file whole", w.waiverAt.file, n, model.Plural(len(moves), "waiver"))
		}
		u.targets = append(u.targets, w.waiverAt.target(project.RenderWaivers(project.MovedWaivers(w.waivers, moves, w.by))))
	}
	if kept := got.src.kept; kept.own {
		next := kept.held.Read(l.Pin.Source, w.by.On, release.Releases(got.src.list), release.StateArchive(got.src.list))
		data, write, err := project.StateWrite(kept.file, w.state.data, w.state.exists, next)
		if err != nil {
			return upgrading{}, projectNotReady(err)
		}
		if write {
			u.in.Files.State = kept.file
			u.inputs = append(u.inputs, w.state.input())
			u.targets = append(u.targets, w.state.target(data))
		}
	}
	if u.in.Pin != nil {
		pin := l.Pin
		pin.Version, pin.ContentHash = u.in.To, got.to.held.Hash
		data, err := project.RenderPin(pin)
		if err != nil {
			return upgrading{}, fmt.Errorf("the pin the upgrade would write is refused: %w", err)
		}
		u.targets = append(u.targets, w.pinAt.target(data))
	}
	data, err := project.WriteLockRecord(w.nextLock(u.in, got.to.held))
	if err != nil {
		return upgrading{}, fmt.Errorf("upgrade: %w", err)
	}
	u.targets = append(u.targets, w.lockAt.target(data))
	return u, nil
}

// nextLock is the lock moved to the release held: its commit, its fingerprint
// and the digest of each of its files. The tool files and the plugins the lock
// names stay, since an upgrade installs neither.
func (w upgradeWrite) nextLock(in project.UpgradeInput, held release.Fetched) model.LockRecord {
	next := *w.r.lock
	next.Release, next.Version, next.Commit, next.Fingerprint = in.Rulebook, in.To, held.Commit, held.Hash
	next.Files = make([]model.LockFile, 0, len(held.List.Files))
	for _, f := range held.List.Files {
		next.Files = append(next.Files, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
	}
	return next
}
