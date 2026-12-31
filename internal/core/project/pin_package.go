package project

// A pin below a project's folder with format and no rulebooks is a package of
// that project (spec S14). It has a reader of its own: ParsePin goes on
// refusing it, since a pin it reads makes a project.

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// isPackagePin says whether data, of file, has the form of a package's pin:
// one JSON object with format, and none of rulebooks and the old form's
// rulebook and source. What it holds beside them ParsePackagePin judges.
func isPackagePin(file string, data []byte) bool {
	r := pinReader{file: file}
	top, err := r.object(data)
	if err != nil {
		return false
	}
	has := func(k string) bool {
		_, ok := top.Get(k)
		return ok
	}
	return has("format") && !has("rulebooks") && !has("rulebook") && !has("source")
}

// ParsePackagePin reads the pin of a package, at file, of the project whose
// pin is at projectPin. It holds format and level, and any other member is
// refused, naming the project's pin. A fault is a *PinError, and a format
// newer than PinFormat a *PinNotReady.
func ParsePackagePin(names port.FileNames, file, projectPin string, data []byte) (model.Pin, error) {
	r := pinReader{file: file, names: names, data: data}
	top, err := r.object(data)
	if err != nil {
		return model.Pin{}, err
	}
	if err := r.format(top); err != nil {
		return model.Pin{}, err
	}
	for _, k := range top.Keys() {
		if k != "format" && k != levelMember {
			return model.Pin{}, r.refuse(top.KeyLine(k), "%s is not a member of a package's pin, which holds format and %s: the rest is the project's, in %s", memberWord(k), levelMember, projectPin)
		}
	}
	levels, err := r.levels(top)
	return model.Pin{Format: PinFormat, Levels: levels}, err
}
