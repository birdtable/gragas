package coreapi

// The built file a plugin's root_file lets a project have at its root too. It
// is a placed file, held by the lock, and it is written only for a project
// whose lock holds it or whose person has just said yes.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// rootAsk is what a command that asks about root files holds of the question:
// the files its last plan could add, and the tools answered yes for.
type rootAsk struct {
	folder string // the project's, from the root
	offers []model.RootOffer
	taken  map[string]bool
}

// takes says whether the answer for tool was yes. A command that asks nothing
// holds no rootAsk.
func (a *rootAsk) takes(tool string) bool { return a != nil && a.taken[tool] }

// offer notes that m's tool may have name at the root.
func (a *rootAsk) offer(tool, name string) {
	if a != nil && !slices.ContainsFunc(a.offers, func(o model.RootOffer) bool { return o.Tool == tool }) {
		a.offers = append(a.offers, model.RootOffer{Tool: tool, Name: name})
	}
}

// RootOffers are the files at the root the plan made last could add.
func (c *Change) RootOffers() []model.RootOffer {
	if c.rooted == nil {
		return nil
	}
	return c.rooted.offers
}

// TakeRoot has the plans from here on add offer's file.
func (c *Change) TakeRoot(offer model.RootOffer) {
	c.rooted.taken[offer.Tool] = true
	c.spec.Scope = append(c.spec.Scope, path.Join(c.rooted.folder, offer.Name))
}

// ownConfigs are the project's own files at the root that a tool takes by
// itself, where a file of the tool is placed there beside them.
func ownConfigs(tree port.Tree, root model.Root, folder string, from toPlace) (out []project.PlaceRefusal) {
	for _, f := range from.rooted {
		for _, name := range slices.Sorted(maps.Keys(from.roots)) {
			at := path.Join(folder, name)
			if from.roots[name] != f.Tool || name == f.Name {
				continue
			}
			if _, err := tree.Stat(root, at); !errors.Is(err, fs.ErrNotExist) {
				out = append(out, project.PlaceRefusal{Path: at, Why: "is a config of " + f.Tool + " of the project's own, which " + f.Name + " at the root would stand beside"})
			}
		}
	}
	return out
}

// rootScope is each file at the root of folder that the lock there holds, which
// a command that places files may write.
func rootScope(tree port.Tree, root model.Root, folder, lockName string) []string {
	data, err := tree.Read(root, path.Join(folder, lockName))
	if err != nil {
		return nil
	}
	lock, err := project.ReadLockRecord(lockName, data)
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range lock.Tools {
		if project.PlacedEntry(f.Path) && !project.Placed(f.Path) {
			out = append(out, path.Join(folder, f.Path))
		}
	}
	return out
}

// builtBeside is what follows the build of a tool whose answer is got: root,
// which builds the file at the root, or, where none is placed, no run lines,
// which would run over a file that is not there.
func builtBeside(got *plugin.BuildResponse, none bool, root func() error) error {
	if none {
		got.Lines = []plugin.AddLine{}
		return nil
	}
	return root()
}

// heldBeside is f.held where added are files newly at the root, which a
// project set up already does not hold yet.
func (f ProjectInit) heldBeside(own []model.Input, targets []model.Target, added []string) (bool, error) {
	before, err := unrooted(targets, added)
	if err != nil {
		return false, err
	}
	return f.held(own, before)
}

// lockToo adds the lock to what is written and said where a file is newly at
// the root: the lock holds it.
func lockToo(own []model.Input, targets []model.Target, added []string, written *[]model.Target, changes *[]model.Change) {
	if len(added) == 0 {
		return
	}
	lockAt := targets[slices.IndexFunc(targets, isLock)]
	lockAt.Before = digestIn(own, projectLockPath)
	*written = append(slices.Clip(*written), lockAt)
	*changes = append(slices.Clip(*changes), model.Change{Entity: "file:" + lockPath(), Field: "content", After: "the files at the root, and the digest of each"})
}

// ownAt is the first file at the project's root that the tool of m takes by
// itself, from the root, "" where none is there.
func (o ownSettings) ownAt(m plugin.Tool) string {
	names := []string{*m.RootFile}
	if m.Config != nil {
		names = append(names, m.Config.Files...)
	}
	for _, name := range names {
		at := path.Join(o.folder, name)
		if _, err := o.tree.Stat(o.root, at); !errors.Is(err, fs.ErrNotExist) {
			return at
		}
	}
	return ""
}

// newRoots are the names of from's files at the root that held does not have.
func newRoots(from toPlace, held []model.LockFile) (out []string) {
	for _, f := range from.rooted {
		if !slices.ContainsFunc(held, func(h model.LockFile) bool { return h.Path == f.Name }) {
			out = append(out, f.Name)
		}
	}
	return out
}

// unrooted is targets as they would be with none of the files at the root in
// added, which a project already set up is held to.
func unrooted(targets []model.Target, added []string) ([]model.Target, error) {
	if len(added) == 0 {
		return targets, nil
	}
	out := slices.DeleteFunc(slices.Clone(targets), func(t model.Target) bool { return slices.Contains(added, t.Path) })
	i := slices.IndexFunc(out, isLock)
	lock, err := project.ReadLockRecord(projectLockPath, out[i].Data)
	if err != nil {
		return nil, fmt.Errorf("the lock planned: %w", err)
	}
	lock.Tools = slices.DeleteFunc(lock.Tools, func(f model.LockFile) bool { return slices.Contains(added, f.Path) })
	if out[i].Data, err = project.WriteLockRecord(lock); err != nil {
		return nil, fmt.Errorf("the lock planned: %w", err)
	}
	return out, nil
}

// buildRoot adds to to the file at the root of m's tool, built from req with
// stands_at naming it, where the lock holds it or the person said yes.
func (o ownSettings) buildRoot(ctx context.Context, pl port.Plugin, in projectBooked, req plugin.BuildRequest, own string, to *toPlace) error {
	m := pl.Manifest()
	if m.RootFile == nil {
		return nil
	}
	name := *m.RootFile
	held := slices.ContainsFunc(in.held, func(h model.LockFile) bool { return h.Path == name })
	if !held && !o.rooted.takes(m.Tool) {
		switch mine := o.ownAt(m); {
		case o.rooted == nil:
		case mine == "":
			o.rooted.offer(m.Tool, name)
		default:
			said := func(say func(string) string) string {
				return say(m.Tool) + " takes " + say(name) + " at the root by itself; " + saidBy("/", mine, say) +
					" is a file of the project's own, so none is added there"
			}
			to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
		}
		return nil
	}
	req.StandsAt = &name
	got, err := pl.Build(ctx, req)
	if err != nil {
		return err
	}
	if err := judgeBuild(m, req.Packages, got); err != nil {
		return err
	}
	i := slices.IndexFunc(got.Files, func(f plugin.BuiltFile) bool { return f.Role == plugin.RoleBuilt && f.Path == name })
	if i < 0 {
		return &plugin.AnswerError{Path: "/files", Why: "the plugin " + m.Name + " builds no " + name + ", which may stand at the root"}
	}
	to.rooted = append(to.rooted, project.PlaceFile{Tool: m.Tool, Name: name, Data: []byte(got.Files[i].Text), Own: own, Root: true})
	return nil
}
