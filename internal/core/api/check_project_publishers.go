package coreapi

// The publishers of a release's checks, as gragas check and status hold them
// to the pin: a check by a publisher the pin doesn't name is a finding that
// ends check, whatever it was told to fail on, and a warning of status.

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// openChecks are the checks of one release of a rulebook that want a yes.
type openChecks struct {
	rulebook, version string
	code              []project.CheckerCode
}

// lines say each check in one sentence, by its name. Each name goes through
// say.
func (o openChecks) lines(say func(string) string) []string {
	out := make([]string, 0, len(o.code))
	for _, c := range o.code {
		from := ""
		if c.From != "" {
			from = ", as " + say(c.From) + "'s release says"
		}
		out = append(out, "release "+say(o.version)+" of "+say(o.rulebook)+" has the check "+say(c.Name)+" by "+say(c.Publisher)+from+
			", and this project has not said yes to that")
	}
	return out
}

// releaseAtPin is the release the pin's file names, held to the fingerprint its
// tag states, as the lock holds another one and the run reads that: nil where the run reads the
// pin's, and where the pin's can't be read.
func releaseAtPin(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) *pinnedRelease {
	if l.Bumped == "" {
		return nil
	}
	rs := ask.Releases
	rs.Fetch = false
	pin := l.Pin
	pin.Version = l.Bumped
	got, err := readPinned(ctx, p, rs, sourceOf(pin, "", ""))
	if err != nil {
		return nil
	}
	return &got
}

// entryRelease is the release of the pin's entry i in got: got itself for a
// pin of one, and nil where none was read.
func entryRelease(got *pinnedRelease, i int) *pinnedRelease {
	if got == nil || i >= len(got.entries) {
		return got
	}
	return &got.entries[i]
}

// atPin is a loaded pin and the release the run reads of it.
type atPin struct {
	l   project.Loaded
	got *pinnedRelease
}

// eachPublisherChecks is publisherChecks of each entry of at's pin, by its own
// release and the publishers its own entry names.
func eachPublisherChecks(ctx context.Context, p port.Ports, at atPin, ask ProjectAsk, say func(string) string, out model.ProjectCheck) model.ProjectCheck {
	for i := range at.l.Pin.Entries() {
		view := at.l.Of(i)
		out = publisherChecks(p.Tree, view, entryRelease(at.got, i), releaseAtPin(ctx, p, view, ask), say, out)
	}
	return out
}

// eachPublisherWarnings is publisherWarnings of each entry of l's pin.
func eachPublisherWarnings(ctx context.Context, p port.Ports, l project.Loaded, got *pinnedRelease, ask ProjectAsk, say func(string) string) []model.StatusWarning {
	var out []model.StatusWarning
	for i := range l.Pin.Entries() {
		view := l.Of(i)
		out = append(out, publisherWarnings(p.Tree, view, entryRelease(got, i), releaseAtPin(ctx, p, view, ask), say)...)
	}
	return out
}

// publisherChecks adds to out a finding for each check by a publisher l's pin
// doesn't name: the checks of got, the release the run reads, and those of
// next, the one the pin's file names where that is another (releaseAtPin).
// There a check that went from one named publisher to another wants a yes too,
// as its upgrade says; with the lock at the pin's release nothing says who the
// check was by before. A next that couldn't be read is a finding as well, and
// so are the checks of a release read from its source files; those of a folder
// are a row (unheldCode). It reads the pin, the releases' own tables and the
// names of their files, and opens no plugin.
func publisherChecks(tree port.Tree, l project.Loaded, got, next *pinnedRelease, say func(string) string, out model.ProjectCheck) model.ProjectCheck {
	var here, wants []project.CheckerCode
	var open []openChecks
	if got != nil {
		here = codeOf(got.code)
		wants = project.OpenCode(l.Pin.Publishers, here)
		open = []openChecks{{l.Pin.Rulebook, l.Pin.Version, wants}}
	} else if msg, fix := unheldCode(tree, l, say); fix != "" {
		out.Findings = append(out.Findings, gateFinding(model.GateCheckPublisher, "release "+say(l.Pin.Version), l.PinPath, 0, msg, fix))
	} else if msg != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: msg})
	}
	command := "gragas init"
	if l.Bumped != "" {
		command, wants = "gragas upgrade", nil
	}
	switch {
	case next != nil:
		wants = project.AnswerCode(project.CodeAsk{Recorded: l.Pin.Publishers, Was: here, Code: codeOf(next.code)}).Open
		open = append(open, openChecks{l.Pin.Rulebook, l.Bumped, wants})
	case l.Bumped != "":
		msg, fix := unreadAtPin(l, say)
		out.Findings = append(out.Findings, gateFinding(model.GateCheckPublisher, "release "+say(l.Bumped), l.PinPath, 0, msg, fix))
	}
	fix := publisherFix(command, wants, say)
	for _, o := range open {
		for i, line := range o.lines(say) {
			out.Findings = append(out.Findings, gateFinding(model.GateCheckPublisher, "check "+say(o.code[i].Name), l.PinPath, 0, line, fix))
		}
	}
	return out
}

// unreadAtPin is what is said of the checks of the release the pin was bumped
// to, where it could not be read, and the way on: fetched first, as a release
// that is not held is not read.
func unreadAtPin(l project.Loaded, say func(string) string) (msg, fix string) {
	return "the checks of release " + say(l.Bumped) + " of " + say(l.Pin.Rulebook) + ", which the pin names, were not held to the pin's publishers: the release could not be read",
		project.FetchLine + ", then " + publisherFix("gragas upgrade", nil, say)
}

// unheldCode is what is said of the checks of a rulebook read from its source
// files, which give no table to hold to the pin's publishers: "" where it holds
// none. The files of a release are those of the walk that held it to the pin,
// and a walk that names no file holds nothing, so its checks are not known to
// be none. fix is the way on for a release, "" for a folder of the repository,
// which has no release to take a publisher's yes for.
func unheldCode(tree port.Tree, l project.Loaded, say func(string) string) (msg, fix string) {
	const unheld = " were not held to the pin's publishers: "
	if l.Pin.Version == "" {
		why := "the pin names a folder, which is no release"
		whose := "the rulebook " + say(l.Pin.Rulebook)
		if l.Tried != "" {
			why, whose = "it is no release", l.Tried
		}
		for _, at := range []string{release.CheckerTable, model.CheckersDir} {
			if _, err := tree.Stat(l.Rulebook, at); !errors.Is(err, fs.ErrNotExist) {
				return "the checks of " + whose + unheld + why, ""
			}
		}
		return "", ""
	}
	coded := len(l.Sum.Files) == 0
	for at := range l.Sum.Files {
		top, _, _ := strings.Cut(at, "/")
		coded = coded || model.SameName(top, model.CheckersDir) || model.SameName(top, release.CheckerTable)
	}
	if !coded {
		return "", ""
	}
	return "the checks of release " + say(l.Pin.Version) + " of " + say(l.Pin.Rulebook) + unheld + "the release holds no " + release.RulebookTable,
		newerRelease(pinned{role: "project", rulebook: say(l.Pin.Rulebook), say: say})
}

// publisherWarnings are status's words on the checks of got, the release the
// run reads, and of next, the one a bumped pin names (releaseAtPin), by a
// publisher the pin doesn't name, each with the way to say yes, and on checks
// that could not be held to it (unheldCode, unreadAtPin).
func publisherWarnings(tree port.Tree, l project.Loaded, got, next *pinnedRelease, say func(string) string) []model.StatusWarning {
	var out []model.StatusWarning
	warn := func(msg, fix string) {
		if fix != "" {
			msg += "; " + fix
		}
		out = append(out, model.StatusWarning{Kind: model.WarnPublisher, Msg: msg})
	}
	command := "gragas init"
	if l.Bumped != "" {
		command = "gragas upgrade"
	}
	opened := func(version string, code []project.CheckerCode) {
		open := openChecks{l.Pin.Rulebook, version, project.OpenCode(l.Pin.Publishers, code)}
		fix := publisherFix(command, open.code, say)
		for _, line := range open.lines(say) {
			warn(line, fix)
		}
	}
	if got != nil {
		opened(l.Pin.Version, codeOf(got.code))
	} else if msg, fix := unheldCode(tree, l, say); msg != "" {
		warn(msg, fix)
	}
	switch {
	case next != nil:
		opened(l.Bumped, codeOf(next.code))
	case l.Bumped != "":
		warn(unreadAtPin(l, say))
	}
	return out
}

// publisherFix is the way to say yes to each publisher of code: the line to
// type, or the words for it where the names list hides a publisher or no check
// of the release the line would take is known to want one.
func publisherFix(command string, code []project.CheckerCode, say func(string) string) string {
	flags, whole := project.PublisherFlags(project.PublishersOf(code), say)
	if !whole || flags == "" {
		return "look at the plan of " + command + ", and say yes with " + publisherFlag + " and each name it asks for"
	}
	return "look at the check, then say yes: " + command + flags + " --apply"
}
