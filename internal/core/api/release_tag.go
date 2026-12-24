package coreapi

// release tag: the step that stores a release folder in the rulebook's own
// repository as one commit and the annotated tag v<version> on it, the tag's
// message stating the release and the fingerprint (docs/spec.md, the
// release flow). The fingerprint is recomputed from the folder, never read
// from a file in it, and the message is written by release.WriteTagMessage,
// the one writer of the form a fetch reads. The plan writes nothing; the
// apply makes the commit and the tag through Remote.TagFolder and nothing
// else: no work tree, branch or HEAD moves, no hook runs and nothing is
// pushed.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TagAsk is what release tag is asked: Root, the rulebook's repository the
// tag is made in, and Folder, the release folder, absolute or relative to the
// working folder, which may lie outside Root.
type TagAsk struct {
	Root   model.Root
	Folder string
	// Say hides what the names list holds in a refusal before its words are
	// cut; nil hides logins alone. The plan does not go through it.
	Say func(word string) string
	// NamesFile is the names list the tag may hold no name of, "" for none.
	NamesFile string
}

// TagPlan is a release folder read for its tag: the repository, the
// folder as the root it opened as, and release.PlanTag's tag and message,
// stated here in plain fields so a command reaches no domain type.
type TagPlan struct {
	// Tag is v and the version the folder's rulebook.json states.
	Tag string
	// Rulebook and Version are the message's: the name and the version
	// that file states.
	Rulebook, Version string
	// Fingerprint is the tree sum taken again from the folder.
	Fingerprint string
	// Message is release.WriteTagMessage's text of the three above.
	Message string
	// Files is how many files the folder holds, each in the tag's tree.
	Files int
	// Names is what the names list was asked of, or that the names check did not
	// run.
	Names  string
	Root   model.Root
	Folder string
	// Named is the folder as an answer names it: Folder, or for one typed as an
	// address that may not be shown, why it is not (typedFolder).
	Named string
	// typed is the folder as the command was given it.
	typed string
}

// tagHint is what a person does with a folder that is not a release: make
// one.
const tagHint = "gragas release --apply writes a release folder; tag the folder it wrote"

// PlanReleaseTag reads the folder and answers the tag it would make, writing
// nothing. A folder that is not a release is refused as a fetch refuses it, and
// so is one whose files are not those its fingerprint was taken of, or one that
// holds a name on the names list; a list that is set and cannot be read or holds no name is not ready;
// a tag of its name already in Root is refused, for a tag is made once and
// never moved; a repository with no identity to tag as is not ready,
// naming what is missing. Each refusal is found here, so the dry run ends
// on it and the apply is never reached.
func PlanReleaseTag(ctx context.Context, p port.Ports, ask TagAsk) (TagPlan, error) {
	folder, name, err := typedFolder(p.Tree, ask.Folder)
	if errors.Is(err, fs.ErrNotExist) {
		return TagPlan{}, &release.Refusal{Msg: fmt.Sprintf("there is no folder %s to tag", name), Hint: tagHint, Advice: true}
	}
	if err != nil {
		return TagPlan{}, fmt.Errorf("open the release folder: %w", err)
	}
	if model.SecretFault(ask.Folder) == "" {
		name = string(folder)
	}
	names, notice, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return TagPlan{}, listNotReady(err)
	}
	if err := listThere(notice); err != nil {
		return TagPlan{}, err
	}
	walked, err := p.Remote.SumFiles(ctx, folder)
	if err != nil {
		return TagPlan{}, fmt.Errorf("sum the release folder: %w", folderCause(ask.Folder, err))
	}
	plan, err := release.PlanTag(typedTree{Tree: p.Tree, dir: ask.Folder}, folder, walked, sayOf(names))
	if err != nil {
		return TagPlan{}, tagRefusal(err, ask.Say)
	}
	tags, err := p.History.Tags(ctx, ask.Root)
	if err != nil {
		return TagPlan{}, fmt.Errorf("read the rulebook's tags: %w", err)
	}
	if slices.ContainsFunc(tags, func(t model.Tag) bool { return t.Name == plan.Tag }) {
		return TagPlan{}, tagThere(plan.Tag)
	}
	if _, err := p.History.Who(ctx, ask.Root); err != nil {
		return TagPlan{}, fmt.Errorf("read who tags the release: %w", err)
	}
	return TagPlan{
		Tag: plan.Tag, Rulebook: plan.Stated.Rulebook, Version: plan.Stated.Version,
		Fingerprint: plan.Stated.Fingerprint, Message: plan.Message, Files: plan.Files,
		Names: namesAsked(names, plan.Unjudged),
		Root:  ask.Root, Folder: string(folder), Named: name, typed: ask.Folder,
	}, nil
}

// TagRelease makes plan's commit and tag through Remote.TagFolder, then sums
// the folder again: a folder that changed between the plan and the tag
// would leave a tag whose message states a fingerprint its tree may not
// have, so that is a failure naming the tag to remove. A tag made meanwhile
// of the same name is refused and not moved.
func TagRelease(ctx context.Context, p port.Ports, plan TagPlan) (model.FolderTag, error) {
	made, err := p.Remote.TagFolder(ctx, plan.Root, plan.Folder, plan.Tag, plan.Message)
	if errors.Is(err, fs.ErrExist) {
		return model.FolderTag{}, tagThere(plan.Tag)
	}
	if err != nil {
		return model.FolderTag{}, fmt.Errorf("tag the release folder: %w", folderCause(plan.typed, err))
	}
	folder, err := p.Tree.Open(plan.Folder)
	if err != nil {
		return made, fmt.Errorf("open the release folder again: %w", folderCause(plan.typed, err))
	}
	sum, err := p.Remote.Sum(ctx, folder)
	if err != nil {
		return made, fmt.Errorf("sum the release folder again: %w", folderCause(plan.typed, err))
	}
	if sum != plan.Fingerprint {
		return made, fmt.Errorf("%w: the folder %s changed while it was tagged (%s, now %s), so the tag %s may not hold what its message states: remove it with git tag -d %s and tag again",
			ErrTagMoved, plan.Named, plan.Fingerprint, sum, plan.Tag, plan.Tag)
	}
	return made, nil
}

// ErrTagMoved is a tag made of a folder that changed under it.
var ErrTagMoved = errors.New("the release folder changed while it was tagged")

// tagThere refuses a tag already in the repository: it is never moved, and
// there is no flag that moves it.
func tagThere(tag string) error {
	return &release.Refusal{
		Msg:  fmt.Sprintf("the tag %s is already there, and a release's tag is made once and never moved", tag),
		Hint: "git show " + tag,
	}
}

// tagRefusal is release.PlanTag's refusal as the run ends on it: refused for
// a folder that is not a release or that changed while it was read, not ready
// for one of a contract this engine does not read.
func tagRefusal(err error, say func(word string) string) error {
	mask := loginsSaid
	if say != nil {
		mask = func(text string) (string, bool) {
			said, _ := loginsSaid(text)
			said = say(said)
			return said, said != text
		}
	}
	if r, ok := errors.AsType[*release.Refused](err); ok {
		if r.Cause == release.ListedName {
			return listedInTag()
		}
		r = refusedSaid(r, mask)
		if r.Cause == release.FileChanged {
			return &release.Refusal{Msg: r.Msg, Hint: "run this again when nothing writes to the folder", Advice: true}
		}
		return &release.Refusal{Msg: "the folder is not a release: " + r.Msg, Hint: tagHint, Advice: true}
	}
	if r, ok := errors.AsType[*release.NotReady](err); ok {
		return &release.Refusal{Word: model.NotReady, Msg: r.Msg, Hint: "update gragas to one that reads contract " + r.Theirs, Advice: true}
	}
	return fmt.Errorf("read the release folder: %w", err)
}
