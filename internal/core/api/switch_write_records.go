package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pinedit"
)

// nextBaselines is the record with each old finding the switch re-keys or
// drops, its other lines as they were.
func (w switchWrite) nextBaselines() (model.Target, error) {
	record := w.record
	record.Findings, record.Exits = w.moves.Baselines, w.moves.Exits
	data, err := recordBytes(w.ledger.file, record)
	if err != nil {
		return model.Target{}, fmt.Errorf("switch: %w", err)
	}
	return w.ledger.target(data), nil
}

// oneRecord makes one write of the record where s has two, that of its weaker
// lines, which comes first, and that of the old findings the switch moves: a
// plan writes a file once.
func (w switchWrite) oneRecord(s *switching) error {
	of := func(t model.Target) bool { return t.Path == w.ledger.file }
	first := slices.IndexFunc(s.targets, of)
	if first < 0 {
		return nil
	}
	moved := slices.IndexFunc(s.targets[first+1:], of)
	if moved < 0 {
		return nil
	}
	record, err := project.ParseWeakerRecord(w.ledger.file, s.targets[first].Data)
	if err == nil {
		record.Findings, record.Exits = w.moves.Baselines, w.moves.Exits
		s.targets[first].Data, err = recordBytes(w.ledger.file, record)
	}
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	s.targets = slices.Delete(s.targets, first+1+moved, first+moved+2)
	return nil
}

// nextPin is the pin that names the target, with the publishers of the yes and
// each skip and line of change a rule map re-keys, and edits made to the
// latter. It is read back, so a pin the next command could
// not read is refused, and never written.
func (w switchWrite) nextPin(edits []project.ChangeEdit) (model.Target, error) {
	pin := w.r.l.Pin
	if s := w.r.several; s != nil {
		pin = pinWith(s.whole.Pin, s.at, w.r.moved())
	}
	pin.Same = w.r.l.Pin.Same
	// each line is re-keyed in its own place below
	pin.Skips, pin.Changes = w.left.Pin.Skips, w.left.Pin.Changes
	// the order given again, as the one written may name the rulebook left,
	// which the pin is not read back with
	if w.answered != nil {
		pin.Prefer = w.answered.pin.Prefer
	}
	data, err := plannedPin(w.r.l.PinPath, w.pinAt.data, pin)
	if err != nil {
		return model.Target{}, err
	}
	// the writer of a pin keeps a member it is not given
	if len(pin.Same) == 0 && len(w.left.Pin.Same) > 0 {
		if data, err = pinedit.Unset(data, "", "same", func([]byte) error { return nil }); err != nil {
			return model.Target{}, fmt.Errorf("switch: %w", err)
		}
	}
	if data, err = project.RekeySkips(data, w.moves.Skips); err == nil {
		data, err = project.EditChanges(data, edits)
	}
	if err == nil {
		data, err = w.withAnswers(data)
	}
	if err == nil {
		_, err = project.ParsePin(w.r.p.FileNames, w.r.l.PinPath, data)
	}
	if err != nil {
		way, why := "name a release to switch to that a pin can hold", err.Error()
		// the reader's own words for such a source name a login, and a text that
		// does is not said
		if fault := model.SecretFault(pin.Source); fault != "" {
			way = "write an ssh:// source with no secret in it, or a clone's absolute path"
			why = w.r.l.PinPath + ": source " + fault + ", so it is not shown"
		}
		return model.Target{}, refusedOver(err, advise(way), "the pin the switch would write is refused: %s", why)
	}
	return w.pinAt.target(data), nil
}

// nextLock is the lock moved to the target, as an upgrade moves it, with where
// the project came from. It names no package: the one before was of the
// rulebook left.
func (w switchWrite) nextLock(in project.UpgradeInput, got upgradeGot) (model.LockRecord, error) {
	next := w.upgradeWrite.nextLock(in, got.one.held)
	next.Head().Package = ""
	next.Head().Provenance = &model.LockProvenance{
		From: model.LockRelease{Release: w.left.Pin.Rulebook, Version: w.left.Pin.Version},
		To:   model.LockRelease{Release: in.Rulebook, Version: in.To}, On: w.by.On, Map: w.moves.Map}
	return w.withPlugins(next), nil
}
