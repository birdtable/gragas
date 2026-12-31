package coreapi

// What init finds beside the files it places: the held lock and the other lock form.

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// besideBook is what a first pin changes in a folder that keeps a rulebook in
// its rulebook/ folder, one line, and none where no rulebook is there: check read
// that rulebook from here, and reads the project once there is a pin. Inside
// rulebook/ it still reads the rulebook, but not one in the old layout, which has
// no identity file there.
func besideBook(tree port.Tree, root model.Root) []string {
	const reads = "gragas check in this folder reads the project from then on"
	for _, at := range []struct{ file, line string }{
		{"rulebook/rulebook.json", reads + ", and the rulebook from inside rulebook/"},
		{"rulebook/rulebook.jsonl", reads + ", and the rulebook from inside rulebook/"},
		{"rulebook/rulebook.yaml", reads + ", and the rulebook from inside rulebook/"},
		{"rulebook/parts.yaml", reads + ", and not the rulebook in rulebook/"},
	} {
		if _, err := tree.Stat(root, at.file); err == nil {
			return []string{at.line}
		}
	}
	return nil
}

// heldLock is the lock in the root, the zero record when there is none or it
// does not read: heldAlready then refuses it by name.
func heldLock(tree port.Tree, root model.Root) model.LockRecord {
	b, err := tree.Read(root, projectLockPath)
	if err != nil {
		return model.LockRecord{}
	}
	lock, err := project.ReadLockRecord(projectLockPath, b)
	if err != nil {
		return model.LockRecord{}
	}
	return lock
}

// otherLockForm is the refusal of init over a pin of a release whose lock is of
// another form than this gragas reads, with the way out, and nil for any other
// lock. init does not make the lock anew over one that is there: a person takes
// it away.
func otherLockForm(p port.Ports, root model.Root) error {
	lock, err := p.Tree.Read(root, projectLockPath)
	if err != nil {
		return fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	why := project.OtherLockForm(lock)
	if why == "" {
		return nil
	}
	pin, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	if _, ok := releasePin(p.FileNames, pin); !ok {
		return nil
	}
	return &release.Refusal{Msg: projectLockPath + ": " + why, Hint: "use the gragas that wrote it, or " + project.LockAnew, Advice: true}
}

// placedSection is the plan's section on the files the release places, none
// when nothing becomes of them, and where say is given as say shows it: each
// word is masked before a long line is cut.
func placedSection(placed project.Placing, say func(string) string) []model.Section {
	if len(placed.Lines) == 0 {
		return nil
	}
	s := model.Section{Title: "files the release places", Lines: placed.Lines}
	if say != nil {
		s.Shown = &model.Section{Title: s.Title, Lines: placed.LinesSaid(say)}
	}
	return []model.Section{s}
}

func isLock(t model.Target) bool { return t.Path == projectLockPath }
