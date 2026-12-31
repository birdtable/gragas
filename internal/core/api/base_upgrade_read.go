package coreapi

// What a move of a rulebook's base reads of the rulebook, and what it makes of
// it.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func readBaseMove(ctx context.Context, p port.Ports, ua BaseUpgradeAsk, names *format.Names) (baseReading, error) {
	var none baseReading
	say := func(text string) string { return upgradeWord(names, text) }
	row, err := readBaseRow(p, ua.Root, say)
	if err != nil {
		return none, err
	}
	at, file, data, lines := row.at, row.file, row.data, row.lines
	pin, _ := basePin(model.Book{Identity: model.RulebookIdentity{Base: row.base}}, say)
	source := pin.want().Source

	rs := ua.Releases
	rs.Fetch, rs.Again = true, ua.typed()
	ua.Releases = rs
	old, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return none, baseMoveUnread(ctx, err, pin, "set "+pin.field+" to the fingerprint of release "+pin.version+" of the base")
	}

	list, err := baseMoveList(ctx, p, ua, source)
	if err != nil {
		return none, err
	}
	to, err := baseTarget(ctx, p, ua.Version, pin, list, say)
	if err != nil {
		return none, err
	}

	next, got, err := readNewBase(ctx, p, pin, to, ua, say)
	if err != nil {
		return none, err
	}

	move := project.PlanBaseMove(file, lines, old.whole.Unshown().Rules, got.whole.Unshown().Rules, to, say)
	clashes, err := ownClashes(p, ua.Root, at, got.whole.Unshown().Rules, to, say)
	if err != nil {
		return none, err
	}
	move.Open = append(move.Open, clashes...)
	held, err := linesHeldToBase(ctx, baseLocked{plugins: p.Plugins, root: ua.Root, file: file, lines: lines, name: pin.rulebook, base: got.whole.Unshown()})
	if err != nil {
		// a line that already keeps the move from being made may be one that
		// can't be judged: it is judged once that is gone
		if len(move.Open) == 0 {
			again := ua.typed()
			if ua.Look {
				again = ua.planTyped()
			}
			return none, refusedUpgrade(advise("mend what the error names, then run "+again+" again"), "the lines of %s could not be held to release %s of the base: %s", file, say(to), say(err.Error()))
		}
		move.Open = append(move.Open, "the locks and required fields of release "+say(to)+" of the base were not judged: "+say(err.Error())+": the next run judges them")
	}
	for _, f := range held {
		move.Open = append(move.Open, say(lineOf(f.File, f.Line)+": "+f.Msg))
	}
	sections := baseMoveSections(move, layerMoves(old.whole.Unshown().Identity.Bases, got.whole.Unshown().Identity.Bases, say), list, []string{to, pin.version}, say)

	out := baseReading{file: file, history: path.Join(at.dir, format.HistoryFile), name: row.name,
		was: data, from: pin.version, to: to, hash: next.hash, sections: sections, open: move.Open}
	out.next, err = movedBase(p, file, data, to, next.hash)
	if err != nil {
		return none, refusedUpgrade(advise("write the new release into "+file+" by hand"), "%s could not be edited: %v", file, err)
	}
	return out, nil
}

// baseRow is what a move reads of rulebook.json: name is the rulebook's own,
// base the base it names.
type baseRow struct {
	at    bookAt
	file  string
	data  []byte
	name  string
	base  *model.Base
	lines project.BaseLines
}

// readBaseRow is the base row of the rulebook at root and its lines on it; a
// rulebook with no base has nothing to upgrade.
func readBaseRow(p port.Ports, root model.Root, say func(string) string) (baseRow, error) {
	var none baseRow
	at, err := findBook(p.Tree, root)
	if err != nil || !at.tables {
		return none, notReadyUpgrade(toType("gragas validate"), "the rulebook here could not be read")
	}
	file := path.Join(at.dir, format.RulebookFile)
	data, err := p.Tree.ReadWithin(root, file, contract.MaxDocument, port.SoleName)
	if errors.Is(err, fs.ErrNotExist) {
		// a rulebook kept in another file is read by no move of a base
		return none, notReadyUpgrade(toType("gragas validate"), "the rulebook here could not be read")
	} else if err != nil {
		return none, notReadyUpgrade(toType("gragas validate"), "%s could not be read: %v", file, err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return none, notReadyUpgrade(toType("gragas validate"), "%s is not JSON", file)
	}
	name, named, err := namedBase(p.FileNames, file, data)
	if err != nil {
		return none, notReadyUpgrade(toType("gragas validate"), "%s", say(err.Error()))
	}
	if named == nil {
		return none, &upToDate{said: func(func(string) string) string {
			return "this rulebook names no base: nothing to upgrade"
		}}
	}
	lines, err := project.ParseBaseLines(p.FileNames, file, data)
	if err != nil {
		return none, refusedUpgrade(toType("gragas validate"), "%s", say(err.Error()))
	}
	return baseRow{at: at, file: file, data: data, name: name, base: named, lines: lines}, nil
}

// ownClashes are the rulebook's own rules under an id that a rule of release to
// of the base, rules, has or had: the release over it would be refused.
func ownClashes(p port.Ports, root model.Root, at bookAt, rules []model.Rule, to string, say func(string) string) ([]string, error) {
	paths, err := format.BookFiles(p.Tree, root, at.dir)
	if err != nil {
		return nil, notReadyUpgrade(toType("gragas validate"), "the rulebook's files could not be listed: %v", err)
	}
	files, err := bookData(p.Tree, root, at.dir, paths)
	if err != nil {
		return nil, notReadyUpgrade(toType("gragas validate"), "the rulebook's files could not be read: %v", err)
	}
	own, err := baseOwnLines(files)
	if err != nil {
		return nil, refusedUpgrade(toType("gragas validate"), "%s", say(err.Error()))
	}
	var out []string
	for _, r := range own {
		if ownOverBase([]model.Rule{r}, rules) != nil {
			out = append(out, "own rule "+say(string(r.ID))+": release "+say(to)+" of the base has a rule under that id: give the rulebook's own rule another id")
		}
	}
	return out, nil
}
