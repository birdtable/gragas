package coreapi

// The lines of an older init that no longer run. init names them for a person
// to take out: the hook files are read and never run or written.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// removedCall is the command an older init printed for the pre-commit hook,
// which gragas has no more.
const removedCall = "gragas guard staged"

// removedLines are the places in the project's hook files that run a command
// gragas has no more, in the files the tier table names for the hooks: the
// file, the line's number and the command alone. The line is the person's own
// and may hold a value set before the command, so none of it is repeated. A
// line that starts with # runs nothing. A file that cannot be read is passed
// over: a check of the project says it.
func removedLines(p port.Ports, root model.Root, t TierTable) []model.WiringRemoved {
	var places []string
	for _, tier := range model.WiringTiers() {
		for _, place := range t.table.Wired[tier] {
			if !slices.Contains(places, place) {
				places = append(places, place)
			}
		}
	}
	if len(places) == 0 {
		return nil
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		// a folder that cannot be opened holds no line to name
		return nil
	}
	files, _ := wiredFiles(repo, ".", places)
	var out []model.WiringRemoved
	for _, file := range files {
		text, err := readCapped(repo, file)
		if err != nil {
			continue
		}
		n := 0
		for l := range strings.SplitSeq(text, "\n") {
			n++
			trimmed := strings.TrimSpace(l)
			if !strings.HasPrefix(trimmed, "#") && strings.Contains(strings.Join(strings.Fields(trimmed), " "), removedCall) {
				out = append(out, model.WiringRemoved{File: file, Line: n, Command: removedCall})
			}
		}
	}
	return out
}
