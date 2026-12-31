package coreapi

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// A run line's {build} and {table} are filled from the release, by the one
// function here, so the line init prints is the line upgrade prints and check
// looks for.

// runWords is what a release fills {build} and {table} with.
type runWords struct {
	// Package is the name the release is published under, nil when no release was read.
	Package func(modelplugin.LocateNpm) (string, error)
	// Table is the digest of the release's checkers.jsonl as the lock writes it,
	// "" when no verified copy lists one.
	Table string
}

// saying is w with the words of Package's error as say makes them, before
// filledRunLine escapes them.
func (w runWords) saying(say func(string) string) runWords {
	read := w.Package
	if read == nil {
		return w
	}
	w.Package = func(l modelplugin.LocateNpm) (string, error) {
		name, err := read(l)
		if err != nil {
			return "", errors.New(say(err.Error()))
		}
		return name, nil
	}
	return w
}

// words is what the release r fills a run line with.
func (r releaseAt) words() runWords {
	return runWords{Package: r.packageName, Table: r.tableDigest()}
}

// tableDigest is the digest of the release's checkers.jsonl, "" when the run
// verified no copy that lists it.
func (r releaseAt) tableDigest() string {
	if r.held == nil {
		return ""
	}
	if d := listedDigest(*r.held, checkersTable); d != "" {
		return digest.Prefix + d
	}
	return ""
}

// takesTable says that m's run line holds {table}: the line of a CI job, which
// goes into no hook.
func takesTable(m modelplugin.Tool) bool {
	return m.Wiring != nil && m.Wiring.RunLine != nil && strings.Contains(*m.Wiring.RunLine, "{"+modelplugin.HoleTable+"}")
}

// filledRunLine is the tool's run line with every word filled, "" where its
// plugin gives none. A line with {table} that the release cannot fill is no
// line, and why says so.
func filledRunLine(tool string, m modelplugin.Tool, from runWords) (line, why string, err error) {
	if !takesTable(m) {
		line, err = runLine(tool, m.Wiring)
		return line, "", err
	}
	none := func(why string) (string, string, error) { return "", "no run line: " + why, nil }
	switch {
	case m.Locate == nil || m.Locate.Npm == nil:
		return none("its plugin locates no package of the release")
	case from.Package == nil:
		return none("no release was read")
	case from.Table == "":
		return none("the release lists no " + checkersTable + " that was verified")
	}
	name, err := from.Package(*m.Locate.Npm)
	if err != nil {
		return none(modelplugin.Shown(err.Error()))
	}
	text, err := modelplugin.FillLine(*m.Wiring.RunLine, map[string]string{
		"tool": tool, modelplugin.HoleBuild: name, modelplugin.HoleTable: from.Table,
	})
	if err != nil {
		return "", "", fmt.Errorf("the run line of %s: %w", tool, err)
	}
	return modelplugin.Shown(text), "", nil
}

// upgradedRunLines is the plan's section of the CI lines of the release to, one
// for each tool its rules use whose line holds that release's table: the line a
// person changes in CI, or why there is none. It has no lines where no tool's
// line holds a table. A line that holds a login is given in no form of the
// section, held or shown; one with a listed name is held as it is and not shown.
func upgradedRunLines(tree port.Tree, to pinnedRelease, scopes []project.Scope, off func(tool string) bool, say func(string) string) (model.Section, error) {
	out := model.Section{Title: "the line of a CI job, which you change by hand; gragas never runs it"}
	shown := model.Section{Title: out.Title}
	shipped, err := releasedTools(tree, to.held)
	if err != nil {
		return out, err
	}
	used := usedTools(to.book(), scopes)
	from := atRelease(tree, "", &to).words().saying(linesNoLogin)
	for _, tool := range slices.Sorted(maps.Keys(shipped)) {
		if !takesTable(shipped[tool]) || !slices.Contains(used, tool) || off(tool) {
			continue
		}
		line, why, err := filledRunLine(tool, shipped[tool], from)
		if err != nil {
			return out, err
		}
		held := whyNotGiven(say, line)
		if held == heldLogin {
			line = held
		}
		out.Lines = append(out.Lines, tool+": "+firstSaid(line, why))
		shown.Lines = append(shown.Lines, say(tool+": "+firstSaid(held, firstSaid(line, why))))
	}
	out.Shown = &shown
	return out, nil
}
