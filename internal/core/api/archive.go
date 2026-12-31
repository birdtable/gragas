package coreapi

// archive: the plan that writes into the withdrawn list that this rulebook is
// archived and which one takes its place (S11, S28), with its history entry.
// The rule map toward the successor is the author's, and has to be whole
// before: it is what a project that switches is told. An archive is never
// taken back (A9), so the change names this rulebook, which the form asks for
// besides the yes (cli.commands.3).

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releaseLine is what an owner runs after an archive, and releaseWith what the
// release then takes: the rule map is published before the list says where to
// go. No line of gragas can hold the two folders, which only the owner knows,
// and a release with no --previous is planned as a first one.
const (
	releaseLine = "gragas release --help"
	releaseWith = "with --releases, and with --previous, the folder of the last release"
)

// archiving is one reading of the rulebook for an archive: the book, the list
// as the tree holds it, and the rule map toward the successor.
type archiving struct {
	l format.Loaded
	standingList
	// done says the list holds this archive already: the map is not read.
	done    bool
	entry   release.Archived
	rows    int
	mapFile model.Input
	at      model.Yes
}

// Archive is the change that archives the rulebook in ask.Root in favour of
// req.Successor. A successor that is this rulebook, one the list does not
// name where it names another, and a rule map toward it that is not there, is
// faulty, leaves an active rule out or arrives at a rule the successor
// retired are refused; the same archive again is a plan with nothing to do.
// The successor is read as a release reads it, through rs. The names list is
// read once, before anything else: one that cannot be read ends it not ready.
func Archive(ctx context.Context, p port.Ports, rs Releases, ask model.ChangeAsk, req model.ArchiveRulebook) (*Change, *model.Refusal, error) {
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, nil, unreadNotReady(err)
	}
	say := loginsThen(names.Mask)
	first, err := readArchive(ctx, p, rs, ask, req, names)
	if r, refused, err := refusalOf(err); refused || err != nil {
		return nil, r, err
	}
	name := first.l.Book.Identity.Name
	history := path.Join(first.l.Dir, format.HistoryFile)
	var cur archiving
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{release.WithdrawnPath, history}, Name: name,
		Plan: func(ctx context.Context) (model.Plan, error) {
			a, err := readArchive(ctx, p, rs, ask, req, names)
			if err != nil {
				return model.Plan{}, err
			}
			if a.l.Book.Identity.Name != name {
				return model.Plan{}, errors.New("the rulebook was given another name while its archive was planned")
			}
			cur = a
			return a.plan(ask.Command, history, say), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			return cur.targets(d, "archive", func() ([]byte, error) { return release.WithArchive(cur.list, cur.entry) })
		},
		Record: func(y model.Yes) (model.Target, error) {
			return recordRelease(p, ask.Root, cur.l, release.ArchiveRecord(name))(y)
		},
	}
	ch := NewChange(p, ask.Root, spec)
	ch.closing = func() (string, string) {
		return "rulebook " + say(name) + " is archived, with the successor " + say(req.Successor) +
			"; release it " + releaseWith + ", so that the rule map is published, and then push " + release.WithdrawnPath, releaseLine
	}
	return ch, nil, nil
}

// readArchive reads what an archive in favour of req.Successor plans against.
func readArchive(ctx context.Context, p port.Ports, rs Releases, ask model.ChangeAsk, req model.ArchiveRulebook, names *format.Names) (archiving, error) {
	say := loginsThen(names.Mask)
	if strings.TrimSpace(req.Successor) == "" {
		return archiving{}, &release.Refusal{Msg: "an archive names the rulebook that takes this one's place", Hint: "gragas archive <successor>", Word: model.Usage}
	}
	l, err := loadWritten(ctx, p, ask.Root, names)
	if err != nil {
		return archiving{}, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return archiving{}, err
	}
	a := archiving{l: l.Loaded}
	if a.standingList, err = readStandingList(p.Tree, ask.Root, say, "archive"); err != nil {
		return archiving{}, err
	}
	now := p.Clock.Now().UTC()
	a.at = model.Yes{Who: who, At: now.Unix(), Command: ask.Command}
	if held := a.list.Archived; held != nil {
		if held.Successor != req.Successor {
			return archiving{}, &release.Refusal{
				Msg: fmt.Sprintf("%s says since %s that this rulebook is archived with the successor %s, and an archive is never taken back or changed",
					release.WithdrawnPath, held.Date, say(held.Successor)),
				Hint: "leave the archive as it is: projects have been told to switch to " + say(held.Successor), Advice: true}
		}
		a.done, a.entry = true, *held
		return a, nil
	}
	a.entry = release.Archived{Successor: req.Successor, Date: now.Format("2006-01-02")}
	if a.rows, err = mapHolds(ctx, p, rs, l, req.Successor, names); err != nil {
		return archiving{}, err
	}
	at := mapPathOf(l.Dir, req.Successor)
	data, err := p.Tree.Read(ask.Root, at)
	if err != nil {
		return archiving{}, maskErr(names, fmt.Errorf("read the rule map: %w", err))
	}
	a.mapFile = model.Input{Path: at, Digest: apply.DigestBytes(data)}
	return a, nil
}

// mapPathOf is the rule map toward successor of the book in dir.
func mapPathOf(dir, successor string) string {
	return below(dir, release.RuleMapDir+"/"+successor+".json")
}

// mapRefused is the refusal of an archive whose rule map does not hold: msg
// and then parts, each said by say, and hint, what mends it before the archive.
func mapRefused(say func(string) string, hint, msg string, parts []string) error {
	said := make([]string, len(parts))
	for i, s := range parts {
		said[i] = saidSentence(s, say)
	}
	return &release.Refusal{Msg: msg + strings.Join(said, "; "), Hint: hint + ", then archive again", Advice: true}
}

// mapHolds holds the rule map of l toward successor to what an archive needs
// of it, and says how many rows it has: it is there, no rule map is faulty,
// each row arrives at a rule the successor holds and has not retired, and
// each active rule has a row. No row is made up for one that lacks it.
func mapHolds(ctx context.Context, p port.Ports, rs Releases, l writtenBook, successor string, names *format.Names) (int, error) {
	say := loginsThen(names.Mask)
	at := saidBy("/", mapPathOf(l.Dir, successor), say)
	if successor == l.Book.Identity.Name {
		return 0, mapRefused(say, "name the rulebook that takes this one's place", "a rulebook is not its own successor", nil)
	}
	var faults []string
	for _, f := range l.found {
		if strings.HasPrefix(f.File, below(l.Dir, release.RuleMapDir)+"/") {
			faults = append(faults, f.Entity+": "+f.Msg)
		}
	}
	if len(faults) > 0 {
		return 0, mapRefused(say, "mend the rule maps", "a rule map of this rulebook is faulty: ", faults)
	}
	i := slices.IndexFunc(l.Book.RuleMaps, func(m model.RuleMapDecl) bool { return m.Toward == successor })
	if i < 0 {
		return 0, mapRefused(say, "write "+at+" with a row for each active rule", at+" is not there, so a project would not be told where its rules go", nil)
	}
	one := l.Book
	one.RuleMaps = l.Book.RuleMaps[i : i+1]
	if losesWord(rs.Again, say) {
		rs.Again = "gragas archive --help" // a person would type the mask
	}
	toward, err := towardBooks(ctx, p, rs, one, nil)
	if ref, ok := errors.AsType[*release.Refusal](err); ok {
		said := *ref
		said.Msg, said.Hint = saidSentence(ref.Msg, say), saidSentence(ref.Hint, say)
		return 0, &said
	}
	if err != nil {
		return 0, maskErr(names, err)
	}
	// The marks are the release's to compute: an archive asks which rules go where.
	m, found, err := release.RuleMapOf(l.Book, one.RuleMaps[0], toward[0].Book, func(model.Rule, model.Rule) (model.MapMark, bool) { return "", false })
	if err != nil {
		return 0, maskErr(names, fmt.Errorf("read the rule map: %w", err))
	}
	if len(found) > 0 {
		wrong := make([]string, len(found))
		for i, f := range found {
			wrong[i] = f.Message
		}
		return 0, mapRefused(say, "mend those rows of "+at, at+" leads nowhere for a rule: ", wrong)
	}
	if left := release.Unmapped(l.Book, m); len(left) > 0 {
		ids := make([]string, len(left))
		for i, id := range left {
			ids[i] = string(id)
		}
		return 0, mapRefused(say, "add a row for each to "+at+": the rule it goes to, or the mark none, with the reason", at+" has no row for these active rules: ", ids)
	}
	return len(m.Rows), nil
}

// plan is the plan of a: nothing to do when the list holds the archive
// already, and otherwise the archive added, the history line and what the
// owner does after it, each word shown as mask has it.
func (a archiving) plan(command, history string, mask func(string) string) model.Plan {
	y := a.at
	out := model.Plan{Command: command, Inputs: []model.Input{a.input()}, Yes: &y}
	if a.done {
		return out
	}
	out.Inputs = append(out.Inputs, a.mapFile)
	name, e := a.l.Book.Identity.Name, a.entry
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "rulebook:" + name, After: "archived, successor " + e.Successor}}}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section {
		return []model.Section{
			{Title: "what changes", Lines: []string{"rulebook " + say(name) + ": active, then archived on " + e.Date + " with the successor " + say(e.Successor)}},
			{Title: "where its rules go", Lines: []string{fmt.Sprintf("%s: each active rule has a row, %d in all", saidBy("/", a.mapFile.Path, say), a.rows)}},
			{Title: "what is written where", Lines: []string{
				release.WithdrawnPath + ": the archive added",
				saidBy("/", history, say) + ": appends one entry (archive)",
			}},
			{Title: "what you do next", Lines: []string{
				"1. release this rulebook, so that the rule map is published: gragas release " + releaseWith,
				"2. push " + release.WithdrawnPath + ", which tells each project to switch",
			}},
		}
	})
	return out
}
