package coreapi

// The change `gragas tags add` and `gragas tags remove` make: one tag of the
// pin put in or taken out, every other byte of the pin kept, with the files
// the release places for the project's parts written again where those change.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pinedit"
	"github.com/birdtable/gragas/internal/port"
)

// ErrTagUnchanged is a tag that is in the pin already, or is not there to take
// out: nothing is written, and that is no failure.
var ErrTagUnchanged = errors.New("nothing is written")

// tagChange is what a run of TagsProject reads: the project, its release's
// book, and the pin's bytes before and after.
type tagChange struct {
	l             project.Loaded
	book          model.Book
	after         model.Pin
	before        model.Input
	data          []byte
	begin, cease  []string
	partsAreOther bool
	// keeps is the manifest or package's pin that narrows the folder the
	// command was typed in, "" where none does: it is not changed.
	keeps string
}

// TagsProject is the change at asks. A tag the rulebook does not declare is
// refused, unless it is one the pin holds and Remove takes out. The change is
// the pin, and where the parts it names change in a project of a release, the
// files that release places, with their digests in the lock. A tag that asks for
// no change is ErrTagUnchanged, but for a project with an open run, which is not
// ready.
func TagsProject(ctx context.Context, p port.Ports, ask model.ChangeAsk, at PlacesAsk) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, at.Project.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	first, ref, err := readTagChange(ctx, p, at, mask)
	if errors.Is(err, ErrTagUnchanged) {
		return nothingToChange(ctx, p, first.l.Root, ask, err)
	}
	if err != nil || ref != nil {
		return nil, ref, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	folder, pinPath := first.l.Folder, first.l.PinPath
	scope := []string{pinPath, path.Join(folder, format.ProjectHistoryFile)}
	placedToo := first.partsAreOther && first.l.Pin.Version != ""
	if placedToo {
		scope = append(scope, placeScope(folder), path.Join(folder, at.Project.Files.Lock))
	}
	run := &tagRun{p: p, ask: ask, at: at, mask: mask, who: who, placedToo: placedToo}
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run,
		Scope:  scope,
		Plan:   run.plan,
		Render: func(model.Delta) ([]model.Target, error) { return run.targets, nil },
		Record: format.ProjectRecord(p.Tree, p.Schema, first.l.Root, folder, format.Entry{Kind: "tags", Entity: "file:" + pinPath}),
	}
	ch := NewChange(p, first.l.Root, spec)
	if placedToo {
		ch.lateScope(func() []string { return rootScope(p.Tree, first.l.Root, folder, at.Project.Files.Lock) })
	}
	ch.notes = func() []string { return run.notes }
	return ch, nil, nil
}

// tagRun makes the plan of one tag change, and holds the files it writes.
type tagRun struct {
	p         port.Ports
	ask       model.ChangeAsk
	at        PlacesAsk
	mask      func(string) string
	who       string
	placedToo bool
	targets   []model.Target
	notes     []string
}

// plan reads the pin again and says the change of it, with the files the
// release places where the parts change.
func (t *tagRun) plan(ctx context.Context) (model.Plan, error) {
	c, ref, err := readTagChange(ctx, t.p, t.at, t.mask)
	if err != nil {
		return model.Plan{}, err
	}
	if ref != nil {
		return model.Plan{}, &apply.RefusedError{Reason: ref.Observed()}
	}
	var plan model.Plan
	t.targets, plan = nil, model.Plan{Inputs: []model.Input{c.before}}
	if t.placedToo {
		of := PlacesAsk{Start: t.at.Start, PinFile: t.at.PinFile, Project: t.at.Project, tags: c.after.Tags}
		r, err := readProjectPlaces(ctx, t.p, of, t.mask)
		if err != nil {
			return model.Plan{}, err
		}
		if t.targets, plan, err = r.plan(t.p.Tree, t.mask); err != nil {
			return model.Plan{}, err
		}
		if len(plan.Sections) > 0 {
			t.notes = saidNotes(project.Placing{Lines: plan.Sections[0].Lines}, r.files.said, t.mask)
		}
	}
	verb := "gains"
	if t.at.Remove {
		verb = "loses"
	}
	plan.Sections = append(c.sections(ctx, t.p, t.at, verb, t.mask), plan.Sections...)
	plan.Delta.Changes = append(slices.Clone(plan.Delta.Changes), model.Change{Entity: "file:" + c.l.PinPath, Field: "content", After: "tags " + verb + " " + t.mask(t.at.Tag)})
	t.targets = append([]model.Target{{Path: c.l.PinPath, Before: c.before.Digest, Data: c.data}}, t.targets...)
	plan.Command, plan.Yes = t.ask.Command, &model.Yes{Who: t.who, At: t.p.Clock.Now().Unix(), Command: t.ask.Command}
	return plan, nil
}

// narrowedBy is the manifest or package's pin that narrows the folder at was
// typed in, "" where none does.
func narrowedBy(p port.Ports, l project.Loaded, at PlacesAsk) (string, error) {
	if at.Project.Files.Manifest == "" {
		return "", nil
	}
	here, err := hereOf(p.Tree, l.Root, at.Start)
	if err != nil {
		return "", err
	}
	if l, err = project.WithPackagesAbove(p.Tree, p.FileNames, l, here); err != nil {
		return "", projectNotReady(maskedRefusal(p.Owned, at.Project.NamesFile, err))
	}
	s, err := scopeOf(p, at.Project.NamesFile, l, project.Names(at.Project.Files), here)
	if errors.Is(err, port.ErrOutside) {
		return "", nil
	}
	return s.Manifest, err
}

// readTagChange reads the project and what asking for at would do to it.
func readTagChange(ctx context.Context, p port.Ports, at PlacesAsk, mask func(string) string) (tagChange, *model.Refusal, error) {
	var out tagChange
	l, err := loadAtLock(ctx, p, at.Start, at.PinFile, at.Project)
	if err != nil {
		return out, nil, err
	}
	rep, _, err := projectBook(ctx, p, l, at.Project)
	if err != nil {
		return out, nil, err
	}
	out.l, out.book = l, rep.Book
	inputs, err := namedInputs(p.Tree, l.Root, l.PinPath)
	if err != nil {
		return out, nil, err
	}
	out.before = inputs[0]
	raw, there, why, err := readPlaced(p.Tree, l.Root, l.PinPath)
	if err != nil {
		return out, nil, err
	}
	if !there || why != "" {
		return out, nil, fmt.Errorf("%w: %s is no file that can be read", ErrNotReady, l.PinPath)
	}
	judge := func(data []byte) error {
		_, err := project.ParsePin(p.FileNames, l.PinPath, data)
		if err != nil {
			return fmt.Errorf("%w", err)
		}
		return nil
	}
	was, err := project.ParsePin(p.FileNames, l.PinPath, raw)
	if err != nil {
		return out, nil, projectNotReady(err)
	}
	declared := declaredTags(rep.Book)
	index := slices.Index(was.Tags, at.Tag)
	switch {
	case index < 0 && !slices.Contains(declared, at.Tag):
		ref, err := unknownTag(declared, at, mask)
		return out, ref, err
	case at.Remove && index < 0:
		return out, nil, fmt.Errorf("%s does not hold the tag %s: %w", mask(l.PinPath), mask(at.Tag), ErrTagUnchanged)
	case !at.Remove && index >= 0:
		return out, nil, fmt.Errorf("%s holds the tag %s already: %w", mask(l.PinPath), mask(at.Tag), ErrTagUnchanged)
	case at.Remove:
		out.data, err = pinedit.Remove(raw, "/tags", index, judge)
	default:
		out.data, err = pinedit.Append(raw, "/tags", []byte(strconv.Quote(at.Tag)), judge)
	}
	if err != nil {
		r, err := model.NewRefusal(model.Refused, saidSentence(err.Error(), mask), nil, "gragas status")
		if err != nil {
			return out, nil, fmt.Errorf("say the refusal: %w", err)
		}
		return out, &r, nil
	}
	if out.after, err = project.ParsePin(p.FileNames, l.PinPath, out.data); err != nil {
		return out, nil, projectNotReady(err)
	}
	out.partsAreOther = !slices.Equal(was.Parts(), out.after.Parts())
	if out.keeps, err = narrowedBy(p, l, at); err != nil {
		return out, nil, err
	}
	before, err := rulesInForce(ctx, p, l, at.Project, rep.Book)
	if err != nil {
		return out, nil, err
	}
	changed := l
	changed.Pin.Tags = out.after.Tags
	after, err := rulesInForce(ctx, p, changed, at.Project, rep.Book)
	if err != nil {
		return out, nil, err
	}
	out.begin = slices.DeleteFunc(slices.Clone(after), func(id string) bool { return slices.Contains(before, id) })
	out.cease = slices.DeleteFunc(before, func(id string) bool { return slices.Contains(after, id) })
	return out, nil, nil
}
