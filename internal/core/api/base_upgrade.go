package coreapi

// gragas plan and gragas upgrade in a rulebook's folder (S64): moving the
// base a rulebook names to a newer release. Only the direct base is fetched,
// its release and the new one, each held to its fingerprint; a yes writes
// base.version, base.fingerprint and a history line, whose field is
// base-version, and nothing else.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// BaseUpgradeKind is the history line of a moved base.
const BaseUpgradeKind = "upgrade"

// The titles of the sections of a base's plan.
const (
	baseMoveRules   = "rules of the base"
	baseMoveOwn     = "your lines on them"
	baseMoveOpen    = "to take out before the move"
	baseMoveNotices = "read before a yes"
)

// BaseUpgradeAsk is what a move of a rulebook's base is asked.
type BaseUpgradeAsk struct {
	Root model.Root
	// Version is the release given, "" for the newest the source lists and
	// does not withdraw, and ContentHash the fingerprint the person gave for
	// it, "" for none.
	Version, ContentHash string
	// Look is gragas plan: nothing is applied, so no fingerprint is asked.
	Look bool
	// Typed is how the command is typed where the folder needs the subject
	// said, else empty.
	Typed string
	// NamesFile and State are the names list and the state file kept beside
	// the rulebook, "" for none.
	NamesFile, State string
	Releases         Releases
}

// baseReading is one reading of a rulebook for a move of its base.
type baseReading struct {
	file, history string
	name          string
	was           []byte
	next          []byte
	from, to      string
	hash          string
	sections      []model.Section
	open          []string
}

// BaseUpgrade is the change that moves the base of the rulebook at
// ask.Root. A rulebook with no base, and one whose base is the newest its
// source lists, is ErrNothingToUpgrade.
func BaseUpgrade(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua BaseUpgradeAsk) (*Change, *model.Refusal, error) {
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	names, _, err := readBookNames(p.Owned, ua.NamesFile)
	if err != nil {
		return nil, nil, unreadNotReady(err)
	}
	first, err := readBaseMove(ctx, p, ua, names)
	if r, stopped, err := upgradeEnding(err); stopped || err != nil {
		return nil, r, err
	}
	// the release the plan is of is the one the yes takes, so a newer one
	// listed meanwhile does not move under it
	ua.Version = first.to
	cur := first
	var ch *Change
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file, first.history},
		Plan: func(ctx context.Context) (model.Plan, error) {
			made, err := readBaseMove(ctx, p, ua, names)
			if err != nil {
				return model.Plan{}, upgradePlanError(err)
			}
			cur = made
			if ch.applying && len(made.open) > 0 {
				way := wayOn{hint: "edit " + made.file + ", then run " + ua.typed() + " again", advice: true}
				return model.Plan{}, &apply.RefusedError{Reason: "the base cannot move while a line of the rulebook does not fit the new release", Hint: way.hint, Advice: way.advice}
			}
			return made.plan(ask.Command, who, p.Clock.Now().Unix()), nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			return []model.Target{{Path: cur.file, Before: model.Digest(digest.Prefixed(cur.was)), Data: cur.next}}, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			e := format.Entry{
				Kind: BaseUpgradeKind, Entity: "rulebook:" + cur.name,
				After: model.Lifecycle{Status: model.Active},
				Changed: []model.FieldChange{
					{Field: "base-version", Before: model.Digest(digest.Prefixed([]byte(cur.from))), After: model.Digest(digest.Prefixed([]byte(cur.to)))},
				},
			}
			return format.YesRecord(p.Tree, p.Schema, ua.Root, cur.history, e)(y)
		},
	}
	ch = NewChange(p, ua.Root, spec)
	ch.unanswered = func() (string, wayOn) {
		if len(cur.open) == 0 {
			return "", wayOn{}
		}
		return "the base cannot move while these lines stand", advise("change each line as it is said there, or take it out of " + cur.file + ", then run " + ua.typed() + " again")
	}
	// no --apply: a plan vouches for no fingerprint, and upgrade says it
	ch.nextLine = func() string { return ua.typed() + " --to " + cur.to }
	return ch, nil, nil
}

func (r baseReading) plan(command, who string, at int64) model.Plan {
	entity := "rulebook:" + r.name
	return model.Plan{
		Command: command,
		Delta: model.Delta{Changes: []model.Change{
			{Entity: entity, Field: "base.version", Before: r.from, After: r.to},
			{Entity: entity, Field: "base.fingerprint", After: r.hash},
		}},
		Sections: r.sections,
		Yes:      &model.Yes{Who: who, At: at, Command: command},
	}
}

// FindBaseBook is the folder a move of a rulebook's base is made from: here,
// where a rulebook that can name a base is found as a move finds it, else the
// nearest folder above that holds a rulebook.json, up to the repository's root.
// The bool is false where there is none; a rulebook of the old form names no
// base.
func FindBaseBook(tree port.Tree, here model.Root) (model.Root, bool, error) {
	at, err := findBook(tree, here)
	switch {
	case err == nil:
		return here, at.tables, nil
	case errors.Is(err, ErrOldForm):
		return here, false, nil
	case !errors.Is(err, format.ErrNoBook):
		return here, false, err
	}
	book, err := tree.Locate(string(here), format.RulebookFile)
	if errors.Is(err, fs.ErrNotExist) {
		return here, false, nil
	} else if err != nil {
		return here, false, fmt.Errorf("locate %s: %w", format.RulebookFile, err)
	}
	top, err := tree.Locate(string(here), ".git")
	if errors.Is(err, fs.ErrNotExist) {
		return book, true, nil
	} else if err != nil {
		return here, false, fmt.Errorf("locate .git: %w", err)
	}
	if book != top && !strings.HasPrefix(string(book), string(top)+"/") {
		return here, false, nil
	}
	return book, true, nil
}

func (ua BaseUpgradeAsk) typed() string {
	if ua.Typed == "" {
		return "gragas upgrade"
	}
	return ua.Typed
}

// planTyped is how plan is typed where typed is how upgrade is.
func (ua BaseUpgradeAsk) planTyped() string {
	return strings.Replace(ua.typed(), "upgrade", "plan", 1)
}
