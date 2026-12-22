package main

// The plant mode: the runs a journey's world needs, made in the root's file
// journal through the host's own adapter, so a journey plants what the write
// path writes and never the journal library's form by hand.

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/birdtable/gragas/internal/exit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// plantedRun is one run of a plant: its id, its extra as given, the files it
// changes in order, and how it ends: done, rolled back, or open, a run left
// as a crash leaves it, which only the last run may be.
type plantedRun struct {
	Run    string          `json:"run"`
	Extra  json.RawMessage `json:"extra"`
	Writes []plantedWrite  `json:"writes"`
	End    string          `json:"end"`
}

// plantedWrite is one change of a planted run: the whole content of the file
// at path, or with Remove, its removal.
type plantedWrite struct {
	Path   string `json:"path"`
	Data   string `json:"data"`
	Remove bool   `json:"remove"`
}

// planted is what a plant still holds when it returns: the Tree the root is
// open in, and the open run's change. The program ends there, as a crash does,
// and the system lets both go; a caller that goes on calls release, since
// Windows removes no folder a process holds open.
type planted struct {
	tree *hostfs.Tree
	root model.Root
	open port.FileChange
}

// release ends the open run, if the plant left one, and closes the Tree.
func (p planted) release() error {
	var err error
	if p.open != nil {
		err = p.open.Done()
	}
	if p.tree != nil {
		err = errors.Join(err, p.tree.Close())
	}
	return err
}

// plant reads the runs from in, a JSON array of plantedRun, and makes each,
// oldest first, in the file journal of the root under the state folder.
func plant(args []string, in io.Reader, errs *say) (held planted, code int) {
	fl := flag.NewFlagSet("gragas-crash plant", flag.ContinueOnError)
	fl.SetOutput(errs.w)
	dir := fl.String("root", "", "the root the runs change")
	state := fl.String("state", "", "the state folder the file journal is kept in")
	if err := fl.Parse(args); err != nil || *dir == "" || *state == "" || fl.NArg() != 0 {
		errs.line("usage: gragas-crash plant -root dir -state dir < runs.json")
		return held, exit.Usage
	}
	var runs []plantedRun
	if err := json.NewDecoder(in).Decode(&runs); err != nil {
		errs.line("gragas-crash: the runs to plant: %v", err)
		return held, exit.Usage
	}
	tree := &hostfs.Tree{}
	root, err := tree.Open(*dir)
	if err != nil {
		errs.line("gragas-crash: %v", err)
		return held, exit.Failed
	}
	held.tree, held.root = tree, root
	fj := hostfs.FileJournal{Tree: tree, Dir: *state}
	for i, r := range runs {
		if r.End == "open" && i != len(runs)-1 {
			errs.line("gragas-crash: run %s is open and not the last: a journal holds one open run", r.Run)
			return held, exit.Usage
		}
		var extra []byte
		if len(r.Extra) > 0 {
			extra = r.Extra
		}
		ch, err := fj.Begin(root, r.Run, extra)
		if err != nil {
			errs.line("gragas-crash: %v", err)
			return held, exit.Failed
		}
		if err := plantRun(ch, r); err != nil {
			errs.line("gragas-crash: run %s: %v", r.Run, err)
			return held, exit.Failed
		}
		if r.End == "open" {
			held.open = ch
		}
	}
	return held, exit.Done
}

// plantRun makes r's writes through ch and ends it as r says. An open run is
// left as it is: the change is never ended, as a run a crash stopped.
func plantRun(ch port.FileChange, r plantedRun) error {
	for _, w := range r.Writes {
		var err error
		if w.Remove {
			err = ch.Remove(w.Path)
		} else {
			err = ch.Replace(w.Path, []byte(w.Data), "")
		}
		if err != nil {
			return errors.Join(fmt.Errorf("change %s: %w", w.Path, err), ch.RollBack())
		}
	}
	switch r.End {
	case "done":
		return wrapEnd(ch.Done())
	case "rolled back":
		return wrapEnd(ch.RollBack())
	case "open":
		return nil
	}
	return errors.Join(fmt.Errorf("the end %q is none of done, rolled back or open", r.End), ch.RollBack())
}

// wrapEnd names an error ending a planted run.
func wrapEnd(err error) error {
	if err != nil {
		return fmt.Errorf("end the run: %w", err)
	}
	return nil
}
