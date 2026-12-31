package project

import (
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// LefthookHolding is the tracked lefthook file at the root that holds hook, ""
// for none; unread is then the first such file that could not be read, since it
// may hold it.
func LefthookHolding(read func(file string) ([]byte, error), tracked []string, hook string) (file, unread string) {
	for _, f := range lefthookFiles() {
		if !slices.Contains(tracked, f) {
			continue
		}
		data, err := read(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var top *ordered.Map
		if err == nil && path.Ext(f) != ".toml" {
			top, err = mapping(f, data, ordered.ParseAliased)
		}
		if top == nil || err != nil {
			unread = first(unread, f+" cannot be read as a mapping")
			continue
		}
		if _, ok := top.Get(hook); ok {
			return f, ""
		}
	}
	return "", unread
}
