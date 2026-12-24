package coreapi

// The publishers of a release's checks, as a project says yes to them: a plan
// that takes a release names each check by a publisher the project's pin
// doesn't name, and is applied only by a command that names that publisher.

import (
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// publisherFlag is the flag a person says yes to a publisher by.
const publisherFlag = "--publisher"

// The sections of a plan that takes a release with checks nobody said yes to
// before.
const (
	openCodeTitle  = "Checks by publishers this project has not said yes to"
	takenCodeTitle = "Checks by publishers this yes takes"
)

// codeYes is what a plan says of the publishers of the checks of the release
// it takes: which release, the checks of the one before, what was asked and
// what it came to.
type codeYes struct {
	rulebook, version string
	ask               project.CodeAsk
	answer            project.CodeAnswer
	// say is a word as the names list lets it be said.
	say func(string) string
}

// answerCode judges ask over version of rulebook. A name that isn't a
// publisher's is refused and not repeated, and so is one no check of the
// release is by.
func answerCode(rulebook, version string, ask project.CodeAsk, say func(string) string) (codeYes, error) {
	if err := publishersFormed(ask.Given); err != nil {
		return codeYes{say: say}, err
	}
	y := codeYes{rulebook: rulebook, version: version, ask: ask, answer: project.AnswerCode(ask), say: say}
	if none := y.answer.Unborne; len(none) > 0 {
		return codeYes{say: say}, &apply.RefusedError{
			Reason: "no check of release " + say(version) + " of " + say(rulebook) + " is by " + y.names(none) + ", so there is nothing to say yes to",
			Hint:   "leave out each " + publisherFlag + " the plan names no check of", Advice: true,
		}
	}
	return y, nil
}

// publishersFormed refuses a given name no publisher may have.
func publishersFormed(given []string) error {
	for _, p := range given {
		if !model.PublisherName(p) {
			return &apply.RefusedError{
				Reason: "a name given with " + publisherFlag + " is not a publisher's: one has small letters, digits, dots, underscores and hyphens, after one @ or none",
				Hint:   "give the name as the plan shows it", Advice: true,
			}
		}
	}
	return nil
}

// names are publishers as they may be said, in one text.
func (y codeYes) names(publishers []string) string {
	said := make([]string, len(publishers))
	for i, p := range publishers {
		said[i] = y.say(p)
	}
	return strings.Join(said, ", ")
}

// moves is whether the yes changes the publishers the pin names.
func (y codeYes) moves() bool { return len(y.answer.Publishers) != len(y.ask.Recorded) }

// sections are the plan's words on the checks that want a yes, each with its
// shown form, none where no check does.
func (y codeYes) sections() []model.Section {
	var out []model.Section
	for _, s := range []struct {
		title string
		code  []project.CheckerCode
	}{{openCodeTitle, y.answer.Open}, {takenCodeTitle, y.answer.Taken}} {
		if len(s.code) == 0 {
			continue
		}
		out = append(out, model.Section{
			Title: s.title, Lines: project.CodeLines(s.code, y.ask.Was, asIs),
			Shown: &model.Section{Title: s.title, Lines: project.CodeLines(s.code, y.ask.Was, y.say)},
		})
	}
	return out
}

// unanswered is why the plan can't be applied as it was asked for, and the way
// on from applies, the line that applies it: the same line with a flag for
// each publisher. "" where every check has its yes. Where the names list hides
// a publisher, the way on says so and where the name stands.
func (y codeYes) unanswered(applies string) (why string, way wayOn) {
	if len(y.answer.Open) == 0 {
		return "", wayOn{}
	}
	open := project.PublishersOf(y.answer.Open)
	why = "release " + y.say(y.version) + " of " + y.say(y.rulebook) + " has " + model.Plural(len(y.answer.Open), "check") +
		" by publishers this project has not said yes to: " + y.names(open)
	flags, whole := project.PublisherFlags(open, y.say)
	if !whole {
		return why, advise("say yes with " + publisherFlag + " and each name; the names list hides one, which stands in the release's own list of checks")
	}
	return why, toType(applies + flags)
}

// refused is the refusal of ch's plan where it is made to be applied, nil for
// one that is only shown and where every check has its yes.
func (y codeYes) refused(ch *Change) error {
	if !ch.applying {
		return nil
	}
	return y.refusal(ch.spec.Applies)
}

// refusal is unanswered as a refusal, nil where every check has its yes.
func (y codeYes) refusal(applies string) error {
	why, way := y.unanswered(applies)
	if why == "" {
		return nil
	}
	return &apply.RefusedError{Reason: why, Hint: way.hint, Advice: way.advice}
}

// entries are the lines of the project's history for the checks the yes takes,
// one a check: the release, the publisher and the check, with its digest.
func (y codeYes) entries() []format.Entry {
	out := make([]format.Entry, 0, len(y.answer.Taken))
	for _, c := range y.answer.Taken {
		out = append(out, format.Entry{
			Kind:    "publisher",
			Entity:  "release:" + y.rulebook + "@" + y.version + " publisher:" + c.Publisher + " check:" + c.Name,
			Changed: []model.FieldChange{{Field: "digest", After: model.Digest(c.Digest)}},
		})
	}
	return out
}

// yesAtLock refuses a yes to a publisher from an upgrade with nothing to move:
// the project is at release version, and gragas init records a yes there.
func (r upgradeRead) yesAtLock(version string) error {
	if len(r.publishers) == 0 {
		return nil
	}
	if err := publishersFormed(r.publishers); err != nil {
		return err
	}
	way := advise("say yes with gragas init and the same " + publisherFlag)
	if flags, whole := project.PublisherFlags(r.publishers, r.say); whole {
		way = toType("gragas init" + flags + " --apply")
	}
	return refusedUpgrade(way, "the project is at release %s already, so the upgrade records no yes", version)
}
