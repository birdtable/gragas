package plugin

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
)

// Scope is what the steps of one read are run under: the
// manifest whose grants name every program a step may run, the project the
// programs are found for, the prepared folder every step runs and reads in,
// and the engine's floor. The host's step runner is bound to one Scope, and
// holds no table of tools: what it runs is the manifest's.
type Scope struct {
	// Manifest is the opened plugin's.
	Manifest Tool
	// Root is the project, absolute and slash-separated, the grants' programs
	// are found for, in the order settings, the grant's own place, the tools
	// file.
	Root model.Root
	// Folder is the project's folder where Root is the top of a repository
	// that holds it further down, "" or Root otherwise. The settings'
	// tool-paths are keyed by it and the grant's own place lies below it;
	// what a pinned find takes no program from stays Root.
	Folder model.Root
	// OwnPlace lets the find take the grant's own place below the project, a
	// program at its path or a script under the manifest, for a project the
	// person wrote. The zero value is the pinned find, over the pinned places
	// alone, so a Scope filled with no thought for it never runs a program the
	// repository supplies.
	OwnPlace bool
	// Scratch is the prepared folder, with the config set mirrored into it,
	// and the level it reached.
	Scratch model.Scratch
	// Floor is the lowest level a step runs at: a step that asks for less
	// runs at the floor, one that asks for more runs at its own.
	Floor Level
	// Note journals a step before it starts (Noted); the step does not start
	// when it answers an error.
	Note func(ctx context.Context, n Noted) error
	// Ran is told the level of each step whose program ran, once the run is
	// over: one that ended by itself, and one ended at its cap, its deadline,
	// its memory bound or by the caller. A step that was refused, or whose
	// start failed, is not told, and neither is a version ask. Steps of one
	// round may tell it at once. It changes nothing of the step; nil is
	// nobody to tell.
	Ran func(l Level)
	// Installed is the installed package the tool of a manifest that starts no
	// program (Tool.NoProgram) is judged by. No other manifest's is read.
	Installed Installed
}

// Installed is an installed package as its own manifest says it.
type Installed struct {
	// Package is its name, and At its folder relative to the project's root.
	Package, At string
	// Version is the version its manifest states; "" where none was read, which
	// makes the tool not ready.
	Version string
}

// Noted is a step as it is about to run, the line it is journalled by:
// the grant, the program and the version it was found at, the words as the
// program is given them, and the level it runs at.
type Noted struct {
	// Round and Step are the step's place in the read.
	Round, Step int
	// Grant is the id the step named its program by.
	Grant string
	// Program is the absolute path started, and Version the version it
	// printed. A script grant's Program is the interpreter, and Script the
	// script put first in its words; "" for any other grant.
	Program, Script, Version string
	// Words are the words after the program's own, as it is given them.
	Words []string
	// Level is the level the step runs at; "" for a version ask, which runs
	// in a fresh folder of its own and at no step's level.
	Level Level
	// VersionAsk is a start that asks a grant's program its version, the
	// first time the read finds it: at Bind for the tool's grant, where
	// Round and Step are 0, and at the first step that names any other
	// grant, with that step's Round and Step. Words are the grant's version
	// argv, and Version is "": it is what the start is to print. Every start
	// is journalled first, this one included.
	VersionAsk bool
}
