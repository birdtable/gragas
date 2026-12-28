package coreapi

import (
	"errors"
	"io/fs"
	"path"
	"slices"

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
func statusHolds(p port.Ports, l project.Loaded, files ProjectNames, contracts port.Schema, say func(string) string) *model.StatusHolds {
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
		Held: got.Held, Half: got.Half, Reader: got.Reader, Open: []model.StatusOpen{},
		LeftOut: append([]model.LeftOutRule{}, got.LeftOut...),
	}}
	for _, o := range got.Open {
		out.Counts.Open = append(out.Counts.Open, model.StatusOpen(o))
	}
	return out
}
