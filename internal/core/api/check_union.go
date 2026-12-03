package coreapi

import (
	"errors"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// withUnionNotice is v with a notice where the working folder's
// .gitattributes beside the rulebook does not give history.jsonl git's union
// merge (A38): two branches that each add entries then conflict on it, and a
// person merges it by hand. It names the line and the file that hold it. A
// notice never changes the word: the gate judges the merged chain either way.
func withUnionNotice(tree port.Tree, root model.Root, v model.Validation) model.Validation {
	path := join(v.Dir, format.AttributesFile)
	attrs, err := tree.Read(root, path)
	msg := "git merges it line by line, so two branches that each add entries conflict on it: add the line " + format.HistoryUnion + " to " + path
	switch {
	case err == nil && format.HoldsHistoryUnion(attrs):
		return v
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		msg = path + " could not be read, so whether git merges it by union is not known: " + err.Error()
	}
	v.Notices = append(v.Notices, model.Notice{Entity: join(v.Dir, format.HistoryFile), Msg: msg, File: path})
	return v
}
