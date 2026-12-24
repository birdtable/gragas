package proof

import (
	"strconv"

	"github.com/birdtable/gragas/internal/canon"
)

// FoundOutput is one file the caller found beside run.json, with the size and the sha256 the caller counted.
type FoundOutput struct {
	Name   string
	Size   int64
	SHA256 string
}

// HeldOutputs holds the files found beside run.json to what run.json says of them, and answers the outputs in
// run.json's order. found holds every file of the folder but run.json. name is the run's folder.
func HeldOutputs(name string, run *RecordedRun, found []FoundOutput) ([]RecordedOutput, error) {
	p := spot{name: name}
	left := map[string]FoundOutput{}
	for _, f := range found {
		if _, twice := left[f.Name]; twice {
			r := p.refuse("one file found twice")
			r.Output = f.Name
			return nil, r
		}
		left[f.Name] = f
	}
	var held []RecordedOutput
	for i, c := range run.Commands {
		for j, out := range c.Outputs {
			at := p
			at.at = "commands[" + strconv.Itoa(i) + "].outputs[" + strconv.Itoa(j) + "]"
			refused := func(at spot, why string) error {
				r := at.refuse(why)
				r.Output = out.Name
				return r
			}
			f, ok := left[out.Name]
			switch {
			case !ok:
				return nil, refused(at, "no file of this output")
			case f.Size != out.Size:
				return nil, refused(at.in("size"), "the file has another size")
			case f.SHA256 != out.SHA256:
				return nil, refused(at.in("sha256"), "the file has another sum")
			}
			delete(left, out.Name)
			held = append(held, out)
		}
	}
	if names := canon.SortedKeys(left); len(names) > 0 {
		r := p.refuse("a file run.json does not name")
		r.Output = names[0]
		return nil, r
	}
	return held, nil
}
