package coreapi

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Why status has no count of how far the project holds its rules.
const (
	holdsNone         = "not compared: no gragas check has written it here"
	holdsUnread       = "not compared: it cannot be read"
	holdsOtherRelease = "not compared: it was made over another release than the pin names"
	holdsChanged      = "not compared: a file it was judged by has changed since"
)

// statusHolds is what the last whole check wrote of how far the project holds
// its rules, read as it stands: no plugin is opened. A record made over
// another release or other project files gives no number.
func statusHolds(p port.Ports, l project.Loaded, files ProjectNames, contracts port.Schema, book model.Book, say func(string) string) *model.StatusHolds {
	if files.Holds == "" || contracts == nil {
		return nil
	}
	not := func(why string) *model.StatusHolds { return &model.StatusHolds{Reason: why} }
	data, err := p.Tree.ReadWithin(l.Root, path.Join(l.Folder, files.Holds), maxHolds, port.SoleName)
	if errors.Is(err, fs.ErrNotExist) {
		return not(holdsNone)
	}
	if err != nil {
		return not(holdsUnread)
	}
	got, err := contract.ReadHolds(data, contract.Schemas{Check: contracts, Files: p.Assets, Say: say})
	if err != nil {
		return not(holdsUnread)
	}
	if got.Rulebook != l.Pin.Rulebook || got.Version != l.Pin.Version {
		return not(holdsOtherRelease)
	}
	if len(got.MadeOver) > maxJudgedFiles {
		return not(holdsChanged)
	}
	var read []string
	for _, f := range got.MadeOver {
		read = append(read, f.Path)
	}
	over, lock, err := judgedByFiles(p, l, files, read)
	if err != nil || lock != got.LockDigest || !slices.Equal(over, got.MadeOver) {
		return not(holdsChanged)
	}
	out := &model.StatusHolds{Counts: &model.HoldsCounts{
		Held: got.Held, Half: got.Half, Reader: got.Reader, ReaderBy: got.ReaderBy, Open: []model.StatusOpen{},
		LeftOut: append([]model.LeftOutRule{}, got.LeftOut...), Required: got.Required,
	}}
	for _, o := range got.Open {
		out.Counts.Open = append(out.Counts.Open, model.StatusOpen{Rule: o.Rule, Why: o.Why})
	}
	withStrength(out, book)
	withLayers(out, project.SkipsByRuleID(l.Pin.Skips, book.Rules), say)
	return out
}

// withLayers notes on each row left out the package whose line it is, and where
// a package lifts it.
func withLayers(h *model.StatusHolds, skips []model.Skip, say func(string) string) {
	for i, row := range h.Counts.LeftOut {
		var notes []string
		for _, k := range skips {
			switch {
			case k.Package == "" || k.Rule != string(row.Rule):
			case k.Lift:
				notes = append(notes, "lifted in "+say(k.Package))
			case slices.Contains(k.In, row.Path):
				notes = append(notes, "package "+say(k.Package))
			}
		}
		h.Counts.LeftOut[i].Note = strings.Join(notes, ", ")
	}
}

// withStrength gives each rule h names its strength in book, by the id as
// read, before a listed name is masked out of it.
func withStrength(h *model.StatusHolds, book model.Book) {
	of := map[model.RuleID]model.Strength{}
	for _, r := range book.Rules {
		of[r.ID] = r.Strength
	}
	for i := range h.Counts.Open {
		h.Counts.Open[i].Strength = of[h.Counts.Open[i].Rule]
	}
	for i := range h.Counts.LeftOut {
		h.Counts.LeftOut[i].Strength = of[h.Counts.LeftOut[i].Rule]
	}
}
