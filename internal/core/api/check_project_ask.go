package coreapi

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectAsk is what the layer above gives check in a project: the tables and
// the program's answers the read needs, the clock, and the names list's path.
// Nothing in it is read from the repository.
type ProjectAsk struct {
	// Books are what the command answers for the rulebooks of the pin, nil for
	// nothing.
	Books *BookAnswers
	// Since is the ref the list of rules compares with, "" for none.
	Since string
	// Publishers are the publishers PublishersIn gives a yes to.
	Publishers []string
	Readers    Readers
	Tiers      TierTable
	// Plugins is the ports the tools' installed plugins are read through; its
	// zero value reads no tool (ErrNoPlugin).
	Plugins AuditPlugins
	TOML    TOML
	// Today is the date, YYYY-MM-DD; nil gives no date.
	Today func() string
	// NamesFile is the private names list's path; "" when none is named.
	NamesFile string
	// OpenHistory opens the repository's history for the names, tracked-files
	// and counts checks, nil in a build with no git; BaseRef is the ref whose
	// merge base with HEAD the counts are taken against, "" for DefaultBase.
	OpenHistory func() (port.History, error)
	BaseRef     string
	// CI is true where the run is a CI's: no merge base is then a finding.
	CI bool
	// Unreleased is --try-rulebook: the folder read in the pinned release's place
	// (loadTried), "" without the flag.
	Unreleased string
	// Fresh is --fresh: preset and upgrade replace a changed placed file.
	Fresh bool
	// NeedInstall is true where the command line says the release has to be
	// installed (--ci). It is typed, and never worked out from the environment.
	NeedInstall bool
	// Files names the project's files beside the pin; a file with no name is
	// not read.
	Files ProjectNames
	// WithdrawnDays is the last fetch's age past which the list is read again.
	WithdrawnDays int
	// Kept is where the explain index is kept; its zero value keeps none.
	Kept Kept
	// Answers is where check keeps the plugins' answers for its next run, nil to
	// keep none and read none. Its Plugins are beneath the OpenOnce of Plugins.
	Answers port.Answers
	// Releases is the releases cache a book's parent is read from, to resolve
	// the chain the explain index keeps its preset of.
	Releases Releases
	// further is set by explain and query alone, which show what a release says
	// and judge nothing, run nothing and change no project by it: with no fetched
	// copy they read the filled one, or the project's installed package (looking).
	further bool
	// through is set by check alone: what it reads its release through, wherever
	// in the run (checkReaders).
	through        *port.Readers
	start, pinFile string // where the pin was found from, to make exports again
	// read gathers what the check reads to judge, nil where no record is kept
	read *heldInputs
	// Engine is this build's version, as the build recorded it; "" when it
	// recorded none. A pinned release's engine minimum is held to it.
	Engine string
	// Line makes the wiring's command lines, as init's; nil says them in words.
	Line LineMaker
	// Env makes the line that sets the variable name to value in the run's
	// shell, to name the base ref, as init's; model.ErrInWords where the shell
	// has none; nil says it in words.
	Env func(name, value string) (string, error)
	// RunPoint is where in the work this check runs, as its command line names
	// it; "" for a check told none, as at a desk. A recorded run is asked for
	// from its rule's own run point on.
	RunPoint model.RunPoint
	// FailOn are the kinds --fail-on names: a listed finding of one ends the
	// check too. They are typed, and take nothing out of what ends it.
	FailOn []model.GateKind
}

// readers is what the command of a reads its project's release through.
func (a ProjectAsk) readers(p port.Ports) port.Readers {
	if a.through != nil {
		return *a.through
	}
	if a.further {
		return furtherReaders(p, SayBeforeCut(p.Owned, a.NamesFile))
	}
	return readersOf(p)
}
