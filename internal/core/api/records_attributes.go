package coreapi

// The .gitattributes gragas keeps in its own folder, so that git checks its
// records out with the bytes they were committed with where a person's git
// would write CR LF. init and upgrade write it where it is missing; from then
// on the file is the project's, as its .gitignore beside it is. gragas never
// reads it to judge a record.

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const recordsAttributesPath = ".gragas/.gitattributes"

// recordsHeld are the records gragas reads by their bytes, each named from
// its folder. The placed files are not among them: their line ends are read
// alike.
func recordsHeld() []string {
	return []string{"baseline.jsonl", "checks.json", "history.jsonl", "lock.json", "pin.json"}
}

// recordsAttributesText is that file as gragas writes it.
func recordsAttributesText() string {
	var data strings.Builder
	for _, record := range recordsHeld() {
		data.WriteString("/" + record + " text eol=lf\n")
	}
	return data.String()
}

// recordsAttributesWrite is the write of that file below folder and the
// plan's line for it, and whether there is one to make: only where it is
// missing. A file that is there, a link and one that cannot be read are left.
func recordsAttributesWrite(tree port.Tree, root model.Root, folder string) (model.Target, model.Change, bool) {
	file := path.Join(folder, recordsAttributesPath)
	if _, err := tree.Read(root, file); !errors.Is(err, fs.ErrNotExist) {
		return model.Target{}, model.Change{}, false
	}
	return model.Target{Path: file, Data: []byte(recordsAttributesText())},
		model.Change{Entity: "file:" + file, Field: "content", After: "git checks out gragas's records with LF line ends"}, true
}

// ownWrite is the write of one file gragas keeps in its folder for git, and
// whether there is one to make.
type ownWrite func(port.Tree, model.Root, string) (model.Target, model.Change, bool)

// ownWrites are those of the two, in the order each is put first: the
// .gitignore is written before the .gitattributes.
func ownWrites() []ownWrite { return []ownWrite{recordsAttributesWrite, stateIgnoreWrite} }

// writeOwn puts into the upgrade the write of each of the two that is missing
// below folder.
func (u *upgrading) writeOwn(tree port.Tree, root model.Root, folder string) {
	for _, write := range ownWrites() {
		if t, c, ok := write(tree, root, folder); ok {
			u.targets = slices.Insert(u.targets, 0, t)
			u.in.Own = slices.Insert(u.in.Own, 0, c)
			u.inputs = append(u.inputs, model.Input{Path: t.Path})
		}
	}
}

// writeWeaker puts into the upgrade the write of the record of weaker lines
// below folder, where there is one to make.
func (u *upgrading) writeWeaker(seen *weakerSeen, tree port.Tree, root model.Root, folder string, say func(string) string) {
	if seen == nil {
		return
	}
	t, c, read, ok, unmade := seen.weakerRecordWrite(tree, root, folder, say)
	u.weaker = slices.Concat(u.weaker, unmade)
	u.notes = withUnwritten(slices.Clip(u.notes), unmade)
	if ok {
		u.targets = slices.Insert(u.targets, 0, t)
		u.in.Own = append(u.in.Own, c)
		u.inputs = append(u.inputs, read)
	}
}
