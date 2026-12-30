package proof

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The proof of a binding that a recorded run shows. Each side of its pair is a small project with its recorded runs in
// it, and gragas judges them as it judges a project's: no program is started and no file is written.

// RecordedRow is one row of a project's line for a rule, as a judge is asked by it.
type RecordedRow struct {
	// Words is the tool and the arguments of the row's command.
	Words []string
	Facts RecordFacts
}

// RecordedRows is the rows that the files of one side of a pair hold for a rule whose judge is named judge. Nil with no
// error is a side with no line at all: each of its runs is then held to its own command, and no fact is given.
type RecordedRows func(rule model.RuleID, judge string, side []model.File) ([]RecordedRow, error)

// recordedSide judges the recorded runs of one side of the pair of c, whose files these are. Every run there is has to
// be judged: one that is refused, or not checked, makes the side one that cannot be counted, and so does a side with no
// run. A finding stands at the record of its run, or at the output its judge names. One that the pair path of the
// binding does not name makes the side uncounted too: judge would leave it out, and a good side would read as clean.
//
// Git is not asked about an example: the commit its record names is held to nothing, and no file counts as changed.
func recordedSide(req Request, j Job, c Case, files []model.File) ([]found, model.Reason, error) {
	if j.Version != Judging {
		return nil, model.ReasonToolMissing, nil
	}
	judge, named := c.Binding.Value.(string)
	switch {
	case !IsRecorded(c.Binding):
		return nil, "", uncounted("no recorded run shows this binding")
	case !named || judge == "":
		return nil, "", uncounted("the binding names no judge")
	case req.Rows == nil:
		return nil, "", uncounted("nobody reads the line of an example")
	}
	runs, err := openRecordedRuns(sideFiles{files: files}, "")
	if err != nil {
		return nil, "", unjudged(req.Say, "", whyUnread(err))
	}
	if len(runs) == 0 {
		return nil, "", uncounted("the example holds no recorded run")
	}
	rows, err := req.Rows(c.Rule, judge, files)
	if err != nil {
		return nil, "", unjudged(req.Say, "", err.Error())
	}
	var out []found
	shown := make([][]*Record, len(rows))
	for _, run := range runs {
		at, row, why := rowOf(judge, run, rows, req.Systems)
		if why != "" {
			return nil, "", unjudged(req.Say, run.Name, why)
		}
		// not nil: nil is a git that did not say
		row.Facts.Changed, row.Facts.Systems = []string{}, req.Systems
		row.Facts.Files = namedBy(files, run.Record)
		v := HoldRecorded(run, RecordedAsk{Judge: judge, Words: row.Words, Facts: row.Facts, Example: true})
		switch v.Answer {
		case RecordNothingFound:
		case RecordFinding:
			f := found{key: c.Binding.Key, path: path.Join(RunsDir, run.Name, faultOutput(judge))}
			if !flags([]found{f}, c.Binding, c.Pair.Tree()) {
				return nil, "", unjudged(req.Say, run.Name, "the fault is in this run, and pair_path names another")
			}
			out = append(out, f)
		default:
			return nil, "", unjudged(req.Say, run.Name, whyNot(v))
		}
		if at >= 0 {
			shown[at] = append(shown[at], run.Record)
		}
	}
	if why := unshownRow(judge, rows, shown); why != "" {
		return nil, "", unjudged(req.Say, "", why)
	}
	return out, "", nil
}

// namedBy is each file of the side that the record names, with the digest of its bytes.
func namedBy(side []model.File, r *Record) []RecordedFile {
	var out []RecordedFile
	for _, p := range r.CitedPaths() {
		if at := slices.IndexFunc(side, func(f model.File) bool { return f.Path == p }); at >= 0 {
			out = append(out, RecordedFile{Path: p, Digest: digest.Prefixed(side[at].Data)})
		}
	}
	return out
}

// unshownRow is what a row asks for and none of its records shows: a run at all, or one of its engines.
func unshownRow(judge string, rows []RecordedRow, shown [][]*Record) string {
	for i, row := range rows {
		if len(shown[i]) == 0 {
			return "the example holds no run by the command of its row"
		}
		for _, engine := range canon.SortedKeys(row.Facts.Floors) {
			if !slices.ContainsFunc(shown[i], func(r *Record) bool { return slices.Contains(r.Engines(judge), engine) }) {
				return "no run shows the engine " + engine
			}
		}
	}
	return ""
}

// rowOf is the row that asks for run, with its place in rows, or why there is none. With no rows it is the run's own
// command, at -1.
func rowOf(judge string, run OpenedRun, rows []RecordedRow, systems *RunSystems) (int, RecordedRow, string) {
	if run.Err != nil || run.Run == nil {
		return -1, RecordedRow{}, whyUnread(run.Err)
	}
	if rows != nil {
		for _, fit := range []RunFit{RunFitsWhole, RunFitsPart} {
			if at := slices.IndexFunc(rows, func(r RecordedRow) bool { return FitOf(judge, run.Run, r.Words, systems) == fit }); at >= 0 {
				return at, rows[at], ""
			}
		}
		return -1, RecordedRow{}, "made by another command than the example's own"
	}
	if f := stepsOf(judge); f != nil {
		words, ok := f.ownWords(run.Run)
		if !ok {
			return -1, RecordedRow{}, "the run holds none of the commands this rule is shown by"
		}
		return -1, RecordedRow{Words: words}, ""
	}
	by, wrote := run.Run.Wrote()
	if !wrote {
		return -1, RecordedRow{}, "the run holds no " + recordFile
	}
	return -1, RecordedRow{Words: append([]string{by.Tool}, by.Args...)}, ""
}

// faultOutput is the output a finding of judge stands at.
func faultOutput(judge string) string {
	if f := stepsOf(judge); f != nil {
		return strconv.Itoa(f.fault) + ".out"
	}
	return recordFile
}

// Engines is each engine the record names a test of in the items judge reads, in its order: none for a run that holds
// no record. An item that another judge reads was not judged, and shows no engine.
func (r *Record) Engines(judge string) []string {
	if r == nil {
		return nil
	}
	item := "engine"
	if judge == "each-engine" {
		item = "engine-run"
	}
	var out []string
	for _, it := range r.Items {
		if it.Name == item {
			out = append(out, it.Values.Text("engine"))
		}
	}
	return out
}

// whyUnread is why a run, or the folder of them, was not read.
func whyUnread(err error) string {
	if err == nil {
		return "the run could not be read"
	}
	if r, ok := errors.AsType[*RecordRefusal](err); ok && r.Output != "" {
		return strconv.Quote(r.Output) + ": " + r.Error()
	}
	return err.Error()
}

// whyNot is what kept v from being an answer that counts: the words of the form alone, and no value of the record.
func whyNot(v RecordVerdict) string {
	var out []string
	for _, p := range v.Parts {
		if p.Answer != v.Answer {
			continue
		}
		why := p.Why
		if p.Item != "" {
			why = p.Item + ": " + why
		}
		if p.Line > 0 {
			why = "line " + strconv.Itoa(p.Line) + ": " + why
		}
		out = append(out, why)
	}
	if len(out) == 0 {
		return "the record was not judged"
	}
	return strings.Join(out, "; ")
}

// unjudged is a side that cannot be counted, for the run of that name; none is the side as a whole.
func unjudged(say Say, run, why string) error {
	raw, said := why, quoted(say, why)
	if run != "" {
		raw, said = "run "+strconv.Quote(run)+": "+raw, "run "+strconv.Quote(clip(say, run))+": "+said
	}
	return uncountedError{compared: raw, said: said}
}

// sideFiles is one side of a pair as a folder in memory, which its recorded runs are read from as a project's are. Its
// files are ordinary ones, each with one name. It is a port.Tree of the three reads openRecordedRuns makes, FS, Stat
// and ReadWithin; the embedded Tree is nil, so any other call fails loudly.
type sideFiles struct {
	port.Tree
	files []model.File
}

func (s sideFiles) FS(model.Root) (fs.FS, error) { return sideList(s.files), nil }

func (s sideFiles) at(p string) ([]byte, error) {
	i := slices.IndexFunc(s.files, func(f model.File) bool { return f.Path == p })
	if i < 0 {
		return nil, &fs.PathError{Op: "read", Path: p, Err: fs.ErrNotExist}
	}
	return s.files[i].Data, nil
}

func (s sideFiles) Stat(_ model.Root, p string) (model.Entry, error) {
	b, err := s.at(p)
	return model.Entry{Path: p, Size: int64(len(b))}, err
}

func (s sideFiles) ReadWithin(_ model.Root, p string, most int64, _ port.Names) ([]byte, error) {
	b, err := s.at(p)
	if err == nil && int64(len(b)) > most {
		return nil, &fs.PathError{Op: "read", Path: p, Err: errors.New("over the bytes it may hold")}
	}
	return b, err
}

// sideList is the folders of a side, for listing alone.
type sideList []model.File

// Open opens nothing: a side is listed, and its files are read by ReadWithin.
func (s sideList) Open(p string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrInvalid}
}

// ReadDir lists one folder, by name.
func (s sideList) ReadDir(dir string) ([]fs.DirEntry, error) {
	below := dir + "/"
	if dir == "." {
		below = ""
	}
	isDir := map[string]bool{}
	for _, f := range s {
		if rest, in := strings.CutPrefix(f.Path, below); in {
			name, _, deeper := strings.Cut(rest, "/")
			isDir[name] = deeper
		}
	}
	if len(isDir) == 0 && dir != "." {
		return nil, &fs.PathError{Op: "list", Path: dir, Err: fs.ErrNotExist}
	}
	out := make([]fs.DirEntry, 0, len(isDir))
	for _, name := range canon.SortedKeys(isDir) {
		out = append(out, sideEntry{name, isDir[name]})
	}
	return out, nil
}

// sideEntry is one name of a listed folder.
type sideEntry struct {
	name string
	dir  bool
}

func (e sideEntry) Name() string { return e.name }
func (e sideEntry) IsDir() bool  { return e.dir }

func (e sideEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}
	return 0
}

// Info says nothing of the file: its size is Stat's to answer.
func (e sideEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }
