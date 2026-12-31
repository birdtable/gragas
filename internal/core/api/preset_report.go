package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A PresetState is the answer of gragas preset under --json and the lines of
// its screen: each file with whether it was, or would be, written, is the same
// as the book makes, or differs.
type PresetState string

const (
	// PresetWritten is a file the run wrote: the root sets it only after the
	// change ended done. A dry run reports the file as differing.
	PresetWritten PresetState = "written"
	// PresetSame is a file already what the book makes.
	PresetSame PresetState = "same"
	// PresetDiffers is a file that is not what the book makes, or is not there.
	PresetDiffers PresetState = "differs"
	// PresetDropped is a placed file the lock holds and its release places no
	// more. First says what --apply does to it.
	PresetDropped PresetState = "dropped"
	// PresetUnwanted is a generated preset that lies in the tree of a
	// rulebook that keeps none.
	PresetUnwanted PresetState = "unwanted"
)

// A PresetFileState is one file of the answer. First says, of a file that
// differs, where: that it is not there, or the first line that is not what the
// book makes.
type PresetFileState struct {
	Path  string      `json:"path"`
	Tool  string      `json:"tool"`
	State PresetState `json:"state"`
	First string      `json:"first,omitempty"`
	// kept is a list that differs and that no run writes until a binding
	// changes.
	kept bool
}

// Kept is whether the file differs and --apply leaves it as it is.
func (f PresetFileState) Kept() bool { return f.kept }

// AskedLines is what preset and upgrade ask a person to add to the project's
// own files, in their document. CILines to Spoiled are of the project's CI, given
// by upgrade where the lock gets its first gragas row, in the words of init. What
// follows them is what differs between the two releases of an upgrade, names
// hidden; an install line is none of it, since the plan says those.
type AskedLines struct {
	Lines []model.WiringLine `json:"lines"`
	// CILines are the lines to add to the CI, none where it has them.
	CILines []model.WiringLine `json:"ci_lines,omitempty"`
	// Files are the whole workflow, for a new file or in place of a job of one
	// that is there.
	Files []model.WiringFile `json:"files,omitempty"`
	// Plain are the CI files that hold a call without --ci, each by its first.
	Plain []model.WiringPlain `json:"plain,omitempty"`
	// Unjudged is why it is not known whether another CI file, or call, does.
	Unjudged []string `json:"unjudged,omitempty"`
	// Spoiled is the step to change where the line stands after a step that
	// spoils it.
	Spoiled string `json:"spoiled,omitempty"`
	// From and To are the two releases.
	From string `json:"-"`
	To   string `json:"-"`
	// New are the lines only the target asks for.
	New []model.WiringLine `json:"new_lines,omitempty"`
	// Changed are the lines both ask for, each in another form or place than the
	// one it was.
	Changed []model.WiringLine `json:"changed_lines,omitempty"`
	// Gone are the lines only the held release asked for.
	Gone []model.WiringLine `json:"gone_lines,omitempty"`
	// CIStep is what the CI needs before check, in words, where the target is
	// the first to need it and gragas has no line for that CI.
	CIStep string `json:"ci_step,omitempty"`
	// Unknown is why the held release's lines are not known, "" where they are:
	// New then holds every line of the target.
	Unknown string `json:"lines_unknown,omitempty"`
}

// None says that a person is asked for nothing.
func (a AskedLines) None() bool {
	return len(a.Lines)+len(a.CILines)+len(a.Files)+len(a.Plain)+len(a.Unjudged)+len(a.New)+len(a.Changed)+len(a.Gone) == 0 &&
		a.Spoiled == "" && a.CIStep == ""
}

// A PresetReport is what gragas preset answers with under --json: every file
// compared, how many that is, the files the project owns, and the tools the
// identity lists as hand-written. Neither of the last two is compared.
type PresetReport struct {
	Files       []PresetFileState `json:"files"`
	Compared    int               `json:"compared"`
	Owned       []string          `json:"owned,omitempty"`
	HandWritten []string          `json:"hand_written,omitempty"`
	// Notes say what of the upstream lists is not written, and why.
	Notes []string `json:"notes,omitempty"`
	// Lines are what a project's preset asks a person to add to the project's
	// own files.
	Lines []model.WiringLine `json:"lines,omitempty"`
	// NoneKept says the rulebook keeps no generated preset in its tree
	// (presets_in_tree is false): none is compared or written.
	NoneKept bool `json:"none_kept,omitempty"`
	// lists and listNotes are what ReadUpstreamLists read, for the change that
	// writes them.
	lists     []PresetFile
	listNotes []project.Said
	// history are the lines the yes writes to historyFile for the lists whose
	// entries changed.
	history     []format.Entry
	historyFile string
	// firsts is First of each file by its path, as a names list lets it be said.
	firsts map[string]project.Said
}

// add adds f, one file compared, with what is said of it, nil for nothing.
func (r *PresetReport) add(f PresetFileState, first project.Said) {
	if first != nil {
		f.First = first(asIs)
		if r.firsts == nil {
			r.firsts = map[string]project.Said{}
		}
		r.firsts[f.Path] = first
	}
	r.Files, r.Compared = append(r.Files, f), r.Compared+1
}

// join adds each file of more.
func (r *PresetReport) join(more PresetReport) {
	for _, f := range more.Files {
		r.add(f, more.firsts[f.Path])
	}
}

// MaskPreset is rep, and version, the release's its files are held to, as the
// run's names list lets them be said: each word before it is cut or escaped. It
// is for a screen and a document alone, since the change that writes the files
// is made from rep itself. A list that cannot be read is an error that is not
// ready.
func MaskPreset(owned port.Owned, namesFile string, rep PresetReport, version string) (PresetReport, string, error) {
	say, err := planWords(owned, namesFile)
	if err != nil {
		return PresetReport{}, "", err
	}
	out := PresetReport{Files: slices.Clone(rep.Files), Compared: rep.Compared, NoneKept: rep.NoneKept, Owned: slices.Clone(rep.Owned),
		HandWritten: slices.Clone(rep.HandWritten), Notes: eachSaid(rep.listNotes, say)}
	for i, f := range out.Files {
		out.Files[i].Path, out.Files[i].Tool = saidBy("/", f.Path, say), say(f.Tool)
		if first := rep.firsts[f.Path]; first != nil {
			out.Files[i].First = first(say)
		}
	}
	for i, p := range out.Owned {
		out.Owned[i] = saidBy("/", p, say)
	}
	for i, tool := range out.HandWritten {
		out.HandWritten[i] = say(tool)
	}
	return out, say(version), nil
}
