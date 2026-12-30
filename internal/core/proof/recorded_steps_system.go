package proof

import (
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/canon"
)

// RunSystems is what a judge of a run's steps knows of the systems a run is made on: the command lines that one system
// alone has, and which bits of a file's mode let others write it. It is read from gragas's own files, never from a run.
type RunSystems struct{ byOS map[string]runSystem }

// runSystem is one system's row. A stat line ends with the name of the file it is asked about, which the run chooses.
type runSystem struct {
	// list lists every file below the folder with its digest, kind prints what a name is, and mode the mode of a file.
	list, kind, mode []string
	// othersWrite is the bits of a mode by which the file's group or anybody else writes it.
	othersWrite uint64
}

// ReadRunSystems reads that table, which is closed: a system or a key gragas does not know is refused, and so is a mask
// of no bits, under which every file would be nobody else's to write.
func ReadRunSystems(data []byte) (*RunSystems, error) {
	p := spot{name: "systems"}
	o, err := p.object(data)
	if err != nil {
		return nil, err
	}
	if len(o) == 0 {
		return nil, p.refuse("no system")
	}
	out := &RunSystems{byOS: map[string]runSystem{}}
	for _, name := range canon.SortedKeys(o) {
		if !slices.Contains(runSystemNames(), name) {
			return nil, p.refuse("a system no run names")
		}
		if out.byOS[name], err = p.in(name).system(o[name]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p spot) system(v canon.Value) (s runSystem, err error) {
	o, ok := v.(canon.Object)
	if !ok {
		return s, p.refuse("not an object")
	}
	if err := p.keys(o, []string{"list", "kind", "mode", "others_write"}, nil); err != nil {
		return s, err
	}
	if s.list, err = p.in("list").words(o["list"]); err != nil {
		return s, err
	}
	if s.kind, err = p.in("kind").words(o["kind"]); err != nil {
		return s, err
	}
	if s.mode, err = p.in("mode").words(o["mode"]); err != nil {
		return s, err
	}
	mask, err := p.in("others_write").text(o["others_write"])
	if err != nil {
		return s, err
	}
	bits, octal := modeBits(mask)
	if !octal || bits == 0 {
		return s, p.in("others_write").refuse("no octal number of a bit or more")
	}
	s.othersWrite = bits
	return s, nil
}

// words is a command line, one word each.
func (p spot) words(v canon.Value) ([]string, error) {
	words, err := p.texts(v, maxEach)
	if err != nil {
		return nil, err
	}
	if len(words) == 0 || slices.Contains(words, "") {
		return nil, p.refuse("not a command line")
	}
	return words, nil
}

// modeBits is a mode as a system prints it, in octal: the three digits of who may do what, and one before them. False is
// a text that is no such number.
func modeBits(said string) (uint64, bool) {
	bits, err := strconv.ParseUint(said, 8, 12)
	return bits, err == nil
}

// listed is the one command that lists a run's folder.
func listed() runStep {
	return runStep{from: func(s runSystem) []string { return s.list }}
}

// kindStep prints what the name the run chose is, and modeStep the mode of the file of that name.
func kindStep() runStep {
	return runStep{from: func(s runSystem) []string { return s.kind }, named: true}
}

func modeStep() runStep {
	return runStep{from: func(s runSystem) []string { return s.mode }, named: true}
}

// of is the row of the system a run names, and false where there is none.
func (r *RunSystems) of(system string) (runSystem, bool) {
	if r == nil {
		return runSystem{}, false
	}
	s, known := r.byOS[system]
	return s, known
}

// ReadsSteps is whether the judge of that name reads the steps of a run, so that it has to be given RunSystems.
func ReadsSteps(judge string) bool { return stepsOf(judge) != nil }
