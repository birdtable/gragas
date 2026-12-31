package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pinedit"
	"github.com/birdtable/gragas/internal/port"
)

// withoutGoing is the pin's file was without its lines of skip, level and
// change that go: a write of the whole pin leaves those three as they stand.
func (f ProjectInit) withoutGoing(was []byte) ([]byte, error) {
	change, level, skip := f.linesGone()
	lists := []struct {
		name string
		at   []bool
	}{{"change", change}, {"level", level}, {"skip", skip}}
	// the text was read as a pin already, and RewritePin judges what comes of it
	judge := func([]byte) error { return nil }
	var err error
	for _, l := range lists {
		if len(l.at) > 0 && !slices.Contains(l.at, false) {
			if was, err = pinedit.Unset(was, "", l.name, judge); err != nil {
				return nil, fmt.Errorf("take %s out of %s: %w", l.name, projectPinPath, err)
			}
			continue
		}
		for i, goes := range slices.Backward(l.at) {
			if !goes {
				continue
			}
			if was, err = pinedit.Remove(was, "/"+l.name, i, judge); err != nil {
				return nil, fmt.Errorf("take a line of %s out of %s: %w", l.name, projectPinPath, err)
			}
		}
	}
	return was, nil
}

// lockWithNoPin refuses a lock that stands where the pin is gone, naming the
// file to bring back: a pin init made anew could name another release than the
// lock's.
func lockWithNoPin(p port.Ports, root model.Root) error {
	if _, err := p.Tree.Stat(root, projectPinPath); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return &release.Refusal{
		Msg:  fmt.Sprintf("%s is there and %s is gone", projectLockPath, projectPinPath),
		Hint: "bring back " + projectPinPath + ", from the last commit that holds it", Advice: true,
	}
}
