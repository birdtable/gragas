package proof

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// ErrPath is what an error matches when a path that decides where a file is
// placed leaves the scratch folder: absolute, climbing, empty, spelled with a
// backslash, a drive or a control character, or not in its cleanest form.
var ErrPath = errors.New("the path does not stay inside the scratch folder")

// ErrPlaced is what an error matches when a pair would be written where the
// run writes a file of its own, the config set: the pair's cells are then not
// run.
var ErrPlaced = errors.New("the pair does not stand beside the run's own files")

// Placement is the two folders a pair is run in: the good example and the bad
// one, each at the path the binding declares, with the config set mirrored
// around it. A tool's path-scoped config applies to a file as it would to real
// code only if the file stands where the config expects it (S44).
type Placement struct {
	// NotRun is why nothing was placed, ReasonNoPair for a binding that
	// declares no path, and empty when the files are placed.
	NotRun model.Reason
	// Good and Bad are the files of each folder, sorted by path.
	Good, Bad []model.File
	// MoreBad has the files of one more folder for each further bad example.
	MoreBad [][]model.File
}

// Place puts the pair inside a scratch folder the caller makes: the good
// example in Good, the bad one in Bad, and every config file at its own path
// beside it, so a path-scoped config reaches the example. A side that is one
// file lies at the path binding declares. A side that is a tree is the
// project's root: each of its files lies at its own path, and the declared
// path, a file or a folder, says where the finding has to be. A binding with
// no declared path places nothing and is not run, no pair path. It is a pure function: it
// makes no folder and reads no file, and the pair's bytes are placed and never
// executed here. A plant marker in an example, @@plant:PART|PART@@, is placed
// as its parts joined: the joined bytes are in the placed copy alone, never in
// the Pair.
//
// An error matches ErrPath for a declared path, a config path or a path in a
// tree that is not a plain relative path of slash-separated names, and
// ErrPlaced for an example that would be written where a config file stands.
// It is an error, too, for a binding that names another pair than the one
// given, and for an example whose plant marker matches ErrPlant.
func Place(say Say, p Pair, b model.Binding, config []model.File) (Placement, error) {
	if b.PairPath == "" {
		return Placement{NotRun: model.ReasonNoPair}, nil
	}
	if b.Pair != p.Number {
		return Placement{}, fmt.Errorf("the binding names pair %d, not pair %d", b.Pair, p.Number)
	}
	if err := Confine(b.PairPath); err != nil {
		return Placement{}, fmt.Errorf("the declared path %s: %w", clip(say, b.PairPath), err)
	}
	mirror, err := mirrorOf(say, config)
	if err != nil {
		return Placement{}, err
	}
	good, err := beside(say, mirror, b.PairPath, p.Good)
	if err != nil {
		return Placement{}, err
	}
	bad, err := beside(say, mirror, b.PairPath, p.Bad)
	if err != nil {
		return Placement{}, err
	}
	out := Placement{Good: good, Bad: bad}
	for _, e := range p.MoreBad {
		files, err := beside(say, mirror, b.PairPath, e)
		if err != nil {
			return Placement{}, err
		}
		out.MoreBad = append(out.MoreBad, files)
	}
	return out, nil
}

// mirrorOf is the config set, each path confined and named once.
func mirrorOf(say Say, config []model.File) ([]model.File, error) {
	seen := map[string]bool{}
	for _, f := range config {
		if err := Confine(f.Path); err != nil {
			return nil, fmt.Errorf("the config file %s: %w", clip(say, f.Path), err)
		}
		if seen[f.Path] {
			return nil, fmt.Errorf("the config file %s is in the config set twice", clip(say, f.Path))
		}
		seen[f.Path] = true
	}
	return slices.Clone(config), nil
}

// beside is the files of one side of a pair, a file placed at at or a tree
// placed at the root, and the config files, sorted by path.
func beside(say Say, mirror []model.File, at string, e Example) ([]model.File, error) {
	of := []model.File{{Path: at, Data: e.Data}}
	if len(e.Files) > 0 {
		of = make([]model.File, len(e.Files))
		for i, f := range e.Files {
			of[i] = model.File{Path: f.Path, Data: f.Data}
		}
	}
	files := slices.Clone(mirror)
	for i, f := range of {
		if err := Confine(f.Path); err != nil {
			return nil, fmt.Errorf("the example's file %s: %w", clip(say, f.Path), err)
		}
		if i := slices.IndexFunc(mirror, func(c model.File) bool { return model.PathsOverlap(c.Path, f.Path) }); i >= 0 {
			return nil, fmt.Errorf("%w: the pair would write %s where %s stands, a file the run places itself", ErrPlaced, clip(say, f.Path), clip(say, mirror[i].Path))
		}
		if j := slices.IndexFunc(of[:i], func(o model.File) bool { return model.PathsOverlap(o.Path, f.Path) }); j >= 0 {
			return nil, fmt.Errorf("%w: the pair holds %s and %s, which are one file on some disk, or one stands below the other", ErrPlaced, clip(say, of[j].Path), clip(say, f.Path))
		}
		data, err := plant(f.Data)
		if err != nil {
			return nil, fmt.Errorf("the example %s: %w", clip(say, e.Name), err)
		}
		files = append(files, model.File{Path: f.Path, Data: data})
	}
	slices.SortFunc(files, func(a, b model.File) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// overLink is ErrPlaced for a pair one of whose files would be written over,
// or below, the folder link places: the folder could not be prepared, and that
// is this pair's fault alone.
func overLink(say Say, pl Placement, config []model.File, link model.Link) error {
	if link == (model.Link{}) {
		return nil
	}
	for _, f := range slices.Concat(pl.Good, pl.Bad, slices.Concat(pl.MoreBad...)) {
		if model.PathsOverlap(f.Path, link.Path) && !slices.ContainsFunc(config, func(c model.File) bool { return c.Path == f.Path }) {
			return fmt.Errorf("%w: the pair would write %s where %s is linked", ErrPlaced, clip(say, f.Path), clip(say, link.Path))
		}
	}
	return nil
}

// Confine is nil for a path that names a place inside a folder: relative,
// slash-separated, in its cleanest form, with no part empty, "." or "..", no
// backslash, colon or control character, and at most 4096 bytes. Anything
// else matches ErrPath.
func Confine(p string) error {
	if p == "" || len(p) > 4096 || path.IsAbs(p) || path.Clean(p) != p {
		return ErrPath
	}
	for _, r := range p {
		if r < ' ' || r == 0x7f || r == '\\' || r == ':' {
			return ErrPath
		}
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." {
			return ErrPath
		}
	}
	return nil
}
