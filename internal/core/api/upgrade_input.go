package coreapi

import (
	"context"
	"github.com/birdtable/gragas/internal/port"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// input is what the plan is made from: the release the lock holds and the
// target, each read and held, and how the target was chosen.
func (r upgradeRead) input(ctx context.Context) (upgradeGot, error) {
	from, err := r.locked(ctx)
	if err != nil {
		return upgradeGot{}, err
	}
	src, err := r.source(ctx)
	if err != nil {
		return upgradeGot{}, err
	}
	builds, err := r.installed(ctx, from)
	if err != nil {
		return upgradeGot{}, err
	}
	r.recordOwed = r.owesRecord(from)
	t, err := r.choose(builds, src)
	if err != nil {
		return upgradeGot{}, err
	}
	if err := r.open(t, src); err != nil {
		return upgradeGot{}, err
	}
	newer := src.newest()
	if model.CompareVersions(newer, t.version) <= 0 {
		newer = ""
	}
	if t.version == r.lock.ReleaseVersion() {
		if err := r.atLock(t, builds, newer); err != nil {
			return upgradeGot{}, err
		}
	}
	to, err := r.target(ctx, t, builds)
	if err != nil {
		return upgradeGot{}, err
	}
	code, err := answerCode(r.l.Pin.Rulebook, t.version,
		project.CodeAsk{Recorded: r.l.Pin.Publishers, Given: r.publishers, Was: codeOf(from.code), Code: codeOf(to.code)}, r.say)
	if err != nil {
		return upgradeGot{}, err
	}
	log, err := r.changelog(to)
	if err != nil {
		return upgradeGot{}, err
	}
	install, err := r.upgradeInstall(ctx, from, to, t.version)
	if err != nil {
		return upgradeGot{}, err
	}
	in := project.UpgradeInput{
		Rulebook: r.l.Pin.Rulebook, From: r.lock.ReleaseVersion(), To: t.version,
		Old: from.book.Rules, New: to.book.Rules,
		OldScopes: unitScopes(ctx, r.p, r.l, r.ask, from.book), NewScopes: unitScopes(ctx, r.p, r.l, r.ask, to.book),
		OldCode: code.ask.Was, NewCode: code.ask.Code, Changelog: log,
		Withdrawn: "release " + t.version + " is not withdrawn, as the source's list says now",
		Chosen:    t.how.String(), ChosenSaid: t.how.said, Newer: newer, Say: r.say, NoLogin: sayNoLogin,
		Engine:  engineLines(to.held, r.ask.Engine, r.said.say),
		Taken:   len(code.answer.Taken),
		Install: install,

		Fingerprint: to.held.Hash,
		Behind:      vouched(to.held, r.l.Pin.Rulebook, t.version, to.held.Hash) + buildSaid(builds, to.held, r.l.Pin.Rulebook, t.version),
	}
	in.OtherTools = otherTools(from.book, to.book, in.OldScopes, in.NewScopes)
	if r.l.Pin.Version != t.version {
		in.Pin = &project.PinMove{File: r.l.PinPath, From: r.l.Pin.Version}
	}
	if code.moves() {
		in.Publishers = &project.PublishersMove{File: r.l.PinPath, From: r.l.Pin.Publishers, To: code.answer.Publishers}
	}
	return upgradeGot{in: in, code: code, src: src, from: from, to: to, place: buildPlace(builds, r.lock.Package)}, nil
}

// otherTools are the tools that was and now, the books of the two releases, give
// to parts no package of the project has; one that only one of them names is
// judged by that one. There are none where the packages of either are not known.
func otherTools(was, now model.Book, wasIn, nowIn []project.Scope) []string {
	if len(wasIn) == 0 || len(nowIn) == 0 {
		return nil
	}
	here := func(book model.Book, scopes []project.Scope, tool string) bool {
		_, named := book.ToolParts[tool]
		var parts []string
		for _, s := range scopes {
			parts = append(parts, s.Parts...)
		}
		return named && !toolUnused(book.ToolParts, tool, parts)
	}
	named := maps.Clone(now.ToolParts)
	if named == nil {
		named = map[string][]string{}
	}
	maps.Copy(named, was.ToolParts)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(named)), func(tool string) bool {
		return here(was, wasIn, tool) || here(now, nowIn, tool)
	})
}

// owesRecord says whether the record of weaker lines is not there, does not
// name a tool from places that upgrade can compare, or does not mark the
// comments of one that a comment silences. A record that does not read is left
// to check.
func (r upgradeRead) owesRecord(from pinnedRelease) bool {
	file := path.Join(r.l.Folder, weakerRecordPath)
	data, there, why, err := readPlaced(r.p.Tree, r.l.Root, file)
	if err != nil || why != "" {
		return false
	}
	var record project.WeakerRecord
	if there {
		if record, err = project.ParseWeakerRecord(file, data); err != nil {
			return false
		}
	}
	places, err := placesOf(r.p.Tree, from, r.l.Pin.Parts(), placedProject{root: r.l.Root, folder: r.l.Folder})
	if err != nil {
		// placing the release says what is wrong with it
		return !there
	}
	return slices.ContainsFunc(places.tools(), func(tool string) bool {
		return !slices.Contains(record.Tools, tool) && places.recordable(tool) ||
			!slices.Contains(record.CommentTools, tool) && commented(r.ask.Readers.Rows, tool)
	})
}

// pinBytes is the pin's file, nil where it cannot be read: such a pin is
// written anew, and the plan's digest guards what was there.
func pinBytes(tree port.Tree, root model.Root, path string) []byte {
	data, err := tree.Read(root, path)
	if err != nil {
		return nil
	}
	return data
}
