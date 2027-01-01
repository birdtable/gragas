package proof

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RunsDir is the folder of a project's recorded runs, one folder for each.
const RunsDir = model.RecordedRunsDir

// recordFile is the output that is read as the run's record.
const recordFile = "record.jsonl"

// maxRuns is how many entries RunsDir may hold.
const maxRuns = 32

// OpenedRun is one entry of RunsDir. Run is nil exactly where Err is not.
type OpenedRun struct {
	// Name is the entry's name as the disk gives it, for a caller that says it through the masks. It is empty where that
	// name holds a planted word.
	Name string
	Run  *RecordedRun
	// Record is nil where the run has no output of the record's name.
	Record *Record
	// Err is a *RecordRefusal.
	Err error
}

// OpenRecordedRuns reads every recorded run of the project at root, in the order of their names. None is answered only
// where nothing is there. A run that is refused stops no other; an error is a refusal of the whole folder, as a
// *RecordRefusal with no name, or what the system said. Each file is read once: its sum is taken over the bytes that
// are parsed. No link is followed, and a file with a second name is refused.
func OpenRecordedRuns(tree port.Tree, root model.Root) ([]OpenedRun, error) {
	return openRecordedRuns(tree, root)
}

// openRecordedRuns is OpenRecordedRuns for a project or for one side of a pair.
func openRecordedRuns(tree port.Tree, root model.Root) ([]OpenedRun, error) {
	view, err := tree.FS(root)
	if err != nil {
		return nil, fmt.Errorf("open the recorded runs: %w", err)
	}
	at := "."
	for step := range strings.SplitSeq(RunsDir, "/") {
		entries, err := fs.ReadDir(view, at)
		if err != nil {
			return nil, fmt.Errorf("list the recorded runs: %w", err)
		}
		at = path.Join(at, step)
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == step })
		switch {
		case i < 0:
			return nil, nil
		case !entries[i].IsDir():
			return nil, spot{}.refuse(at + " is not a folder")
		}
	}
	entries, err := fs.ReadDir(view, RunsDir)
	switch {
	case err != nil:
		return nil, fmt.Errorf("list the recorded runs: %w", err)
	case len(entries) > maxRuns:
		return nil, spot{}.refuse("over " + strconv.Itoa(maxRuns) + " runs")
	}
	o := opener{tree: tree, root: root, view: view, left: maxTotalBytes}
	var out []OpenedRun
	for _, e := range entries {
		name := e.Name()
		run, record, err := o.open(e)
		if err != nil {
			run, record = nil, nil
		}
		// A refusal gives the folder's name, or none where that name would show a planted word.
		if refused, ok := errors.AsType[*RecordRefusal](err); ok {
			name = refused.Name
		}
		out = append(out, OpenedRun{Name: name, Run: run, Record: record, Err: err})
	}
	return out, nil
}

// opener reads the runs of one project; left is what all of them may still weigh.
type opener struct {
	tree port.Tree
	root model.Root
	view fs.FS
	left int64
}

func (o *opener) open(e fs.DirEntry) (*RecordedRun, *Record, error) {
	p := spot{name: e.Name()}
	switch {
	case !RecordedRunName(p.name):
		return nil, nil, p.refuse("not a run's name")
	case !e.IsDir():
		return nil, nil, p.refuse("not a folder")
	}
	files, err := o.files(p)
	if err != nil {
		return nil, nil, err
	}
	b, err := o.read(p, runFile, maxRunBytes)
	if err != nil {
		return nil, nil, err
	}
	run, err := ReadRecordedRun(p.name, b)
	if err != nil {
		return nil, nil, err
	}
	var found []FoundOutput
	read := map[string][]byte{}
	for _, name := range files {
		b, err := o.read(p, name, maxOutputBytes)
		if err != nil {
			return nil, nil, err
		}
		found = append(found, FoundOutput{Name: name, Size: int64(len(b)), SHA256: digest.Hex(b)})
		read[name] = b
	}
	if _, err := HeldOutputs(p.name, run, found); err != nil {
		return nil, nil, err
	}
	run.outputs = read
	record, has := read[recordFile]
	if !has {
		return run, nil, nil
	}
	r, err := ReadRecord(p.name, record)
	if err != nil {
		return nil, nil, err
	}
	if r.outputs, err = p.commandOutputs(run, r, read); err != nil {
		return nil, nil, err
	}
	r.wordsIn, err = p.wordsHeld(run, r, b)
	return run, r, err
}

// files is the name of every file beside run.json, once the folder is seen to hold ordinary files alone and to keep
// to each bound. A run over what is left is refused before a byte of it is read, so it takes nothing from the others.
func (o *opener) files(p spot) ([]string, error) {
	dir := path.Join(RunsDir, p.name)
	entries, err := fs.ReadDir(o.view, dir)
	switch {
	case err != nil:
		return nil, p.refuse("the folder could not be listed")
	case !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == runFile }):
		return nil, p.refuse("no " + runFile)
	case len(entries) > maxEach+1:
		return nil, p.refuse("over " + strconv.Itoa(maxEach) + " outputs")
	}
	var names []string
	var weight int64
	for _, e := range entries {
		if !e.Type().IsRegular() {
			return nil, p.file(e.Name(), "not an ordinary file")
		}
		at, err := o.tree.Stat(o.root, path.Join(dir, e.Name()))
		if err != nil {
			return nil, p.file(e.Name(), "could not be read")
		}
		weight += at.Size
		switch {
		case e.Name() == runFile && at.Size > maxRunBytes:
			return nil, p.refuse(runFile + " is over 1 MiB")
		case at.Size > maxOutputBytes:
			return nil, p.file(e.Name(), "over 16 MiB")
		case e.Name() != runFile:
			names = append(names, e.Name())
		}
	}
	if weight > o.left {
		return nil, p.refuse("over 64 MiB, with the runs read before it")
	}
	return names, nil
}

// read is the whole content of one file of the run, by its one name.
func (o *opener) read(p spot, name string, most int64) ([]byte, error) {
	b, err := o.tree.ReadWithin(o.root, path.Join(RunsDir, p.name, name), min(most, o.left), port.SoleName)
	o.left -= int64(len(b))
	switch {
	case errors.Is(err, port.ErrManyNames):
		return nil, p.file(name, "a file with more than one name")
	case err != nil:
		return nil, p.file(name, "could not be read")
	}
	return b, nil
}

// file refuses one file of the run, by its name.
func (p spot) file(name, why string) *RecordRefusal {
	r := p.refuse(why)
	r.Output = name
	return r
}
