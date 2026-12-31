package coreapi

import (
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// readLedger reads the record of old findings beside l's pin, where there is
// one.
func (w *switchWrite) readLedger(p port.Ports, l project.Loaded, sa SwitchAsk) error {
	file := besidePin(l, sa.Project.Files.Baselines)
	if file == "" {
		return nil
	}
	var err error
	if w.ledger, err = projectFile(p.Tree, l.Root, file); err != nil || !w.ledger.exists {
		return err
	}
	if w.record, err = parseRecord(p.Owned, sa.Project.NamesFile, w.ledger.file, w.ledger.data); err != nil {
		return projectNotReady(err)
	}
	return nil
}
