package project

// A pin below a project's folder with format and no rulebooks is a package of
// that project (spec S14). It has a reader of its own: ParsePin goes on
// refusing it, since a pin it reads makes a project.

import (
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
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
// pin is at projectPin. It holds format, level, tags, take and skip, and any
// other member is refused, naming the project's pin. Its tags are a part at
// least and any kinds, which stand in the folder where a manifest's would. A
// skip may be a lift, which takes back a skip of the project's: rule, lift and
// reason. A fault is a *PinError, and a format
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
		if k != "format" && k != levelMember && k != tagsMember && k != "take" && k != "skip" {
			return model.Pin{}, r.refuse(top.KeyLine(k), "%s is not a member of a package's pin, which holds format, %s, %s, take and skip: the rest is the project's, in %s", memberWord(k), levelMember, tagsMember, projectPin)
		}
	}
	r.ofPackage = true
	out := model.Pin{Format: PinFormat}
	if out.Levels, err = r.levels(top); err != nil {
		return model.Pin{}, err
	}
	if out.Take, err = r.takes(top); err != nil {
		return model.Pin{}, err
	}
	if out.Skips, err = r.skips(top); err != nil {
		return model.Pin{}, err
	}
	out.Tags, err = r.packageTags(top, projectPin)
	return out, err
}

// TaggedPin is the pin that data, the package's pin file of the project l,
// holds, where it has tags: false where data has no package's form or no tags.
func TaggedPin(names port.FileNames, l Loaded, file string, data []byte) (model.Pin, bool, error) {
	if !isPackagePin(file, data) {
		return model.Pin{}, false, nil
	}
	pin, err := ParsePackagePin(names, file, l.PinPath, data)
	return pin, err == nil && len(pin.Tags) > 0, err
}

// PinIn is where the folder dir, from the repository's root, holds a pin.
func (l Loaded) PinIn(dir string) string { return path.Join(dir, l.pinName()) }

const tagsMember = "tags"

// packageTags are the tags of a package's pin, nil where it has none: as the
// project's pin writes them, of the two dimensions a folder has of its own.
func (r pinReader) packageTags(top *ordered.Map, projectPin string) ([]string, error) {
	raw, ok := top.Get(tagsMember)
	if !ok {
		return nil, nil
	}
	r.doc, r.at = map[string]any{tagsMember: plainPin(raw)}, top.KeyLine(tagsMember)
	tags, err := r.tags()
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		if d, _, _ := strings.Cut(t, ":"); d != model.PartDimension && d != model.KindDimension {
			return nil, r.refuse(r.at, "the tag %s is not a part or a kind, which are all a package's tags hold: the rest is the project's, in %s", asJSON(t), projectPin)
		}
	}
	return tags, nil
}
