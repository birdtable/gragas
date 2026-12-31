package coreapi

import (
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tree is read with files in the folder. Where back are values to fall back
// to, it is read with them too.
func (l baseLay) tree(files map[string][]byte, back []project.BaseDifference) (port.Tree, error) {
	lay := func(files map[string][]byte) port.Tree {
		book := overlaid{Tree: l.read, root: l.root, dir: l.dir, files: files, opened: map[model.Root]bool{}}
		return overlaid{Tree: book, root: l.root, files: l.checks.laid()}
	}
	if len(back) == 0 {
		return lay(files), nil
	}
	l.compose.diffs = back
	other, err := l.compose.files(l.own, l.held)
	if err != nil {
		return nil, err
	}
	values := map[baseSetting]any{}
	for _, d := range back {
		values[baseSetting{d.Rule, d.Tool, d.Key}] = d.Is
	}
	return baseValued{Tree: lay(files), at: lay(other), values: values}, nil
}

// bookData are the files at paths, by their path in the rulebook folder dir.
func bookData(tree port.Tree, root model.Root, dir string, paths []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, p := range paths {
		data, err := tree.Read(root, p)
		if err != nil {
			return nil, err
		}
		rel, _ := format.Below(dir, p)
		out[rel] = data
	}
	return out, nil
}
