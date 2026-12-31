package tool

// The run of a claim's command over one example.

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	gotrust "github.com/birdtable/go-files/trust"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
)

// shapeClaim is the shape of the run of a claim's command.
const shapeClaim = "claim"

// TryCommand is port.Steps' run of a claim's command: the program ClaimProgram
// found, its words as they are and no shell, in the scratch folder, behind the
// block or not at all. It reads and writes that folder and a Home of its own,
// reads the folders of its program and of what runs it, none of which may
// hold the project or the account's home, and nothing of the project. The start check of the sandboxed level goes first.
func (t *Tool) TryCommand(ctx context.Context, c model.TryCommand) (model.Output, error) {
	if err := ctx.Err(); err != nil {
		return model.Output{}, err
	}
	if c.Scratch.Level != model.Sandboxed || c.Scratch.Seconds < 1 {
		return model.Output{}, refused("the command of a claim is run in a folder prepared at the level "+hosttrust.Quote(string(c.Scratch.Level))+", and it runs sandboxed or not at all", blockFix)
	}
	if err := t.blockWorks(ctx, c.Name, shapeClaim); err != nil {
		return model.Output{}, err
	}
	in := t.within(c.Root, true)
	if in.empty() {
		return model.Output{}, refused(emptyPinnedPath(t.cfg.Path), emptyPinnedPathFix)
	}
	home, end, err := t.runHome("claim's command", hosttrust.WorkTree(string(c.Root)), hosttrust.Apart{Name: "the command's scratch folder", Dir: c.Scratch.Dir})
	if err != nil {
		return model.Output{}, err
	}
	defer end()
	at, err := standing("the command's Home", home)
	if err != nil {
		return model.Output{}, err
	}
	root, folder, err := boundFolder(c.Scratch.Dir, nil)
	if err != nil {
		return model.Output{}, err
	}
	if err := root.Close(); err != nil {
		return model.Output{}, fmt.Errorf("the scratch folder %s: %w", hosttrust.Quote(c.Scratch.Dir), err)
	}
	l := launch{
		name: c.Name, shape: shapeClaim, path: c.Program, argv: c.Args, dir: c.Scratch.Dir, root: string(c.Root), env: in.path,
		wait: min(t.wait, time.Duration(c.Scratch.Seconds)*time.Second), mib: c.Scratch.MemoryMiB, home: filepath.ToSlash(home),
		stood: append(scratchStood(c.Scratch, folder), at),
	}
	ro, err := t.programFolders(l, model.Found{Path: c.Program})
	if err != nil {
		return model.Output{}, err
	}
	chain, err := gotrust.Interpreters(filepath.FromSlash(c.Program))
	if err != nil {
		return model.Output{}, refused("the program "+hosttrust.Quote(c.Program)+" of a claim could not be read for what runs it: "+err.Error(), "name a program the system starts")
	}
	// what runs it is granted as the program is: a `#!` line names any folder
	for _, p := range chain {
		dirs, err := t.programFolders(l, model.Found{Path: filepath.ToSlash(p)})
		if err != nil {
			return model.Output{}, err
		}
		ro = append(ro, dirs...)
	}
	l.hold = heldIn([]string{l.dir, l.home}, ro)
	return t.start(ctx, l)
}
