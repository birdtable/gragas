package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// boundPair is the pair a bind writes: what the rule's line says of it, the
// path it stands at where it is run, and its files.
type boundPair struct {
	line   linePair
	path   string
	writes []model.RuleWrite
	shown  []string
	notes  []string
}

// pairFrom is the pair made of the examples typed as bad and good, with the
// next number of the rule id. Each file is read once, a link is never
// followed, and a file that is there is never written over.
func (b *ruleStoreBook) pairFrom(p port.Ports, id model.RuleID, bad, good string, bound model.Binding, say proof.Say) (boundPair, error) {
	var out boundPair
	n, err := b.nextPair(p, id)
	if err != nil {
		return out, err
	}
	badFiles, err := readExample(p, "bad", bad)
	if err != nil {
		return out, err
	}
	goodFiles, err := readExample(p, "good", good)
	if err != nil {
		return out, err
	}
	files := slices.Concat(badFiles, goodFiles)
	why, err := proof.CheckPair(say, p.FileNames, id, n, bound.Target, files)
	if err != nil {
		return out, fmt.Errorf("check the example pair: %w", err)
	}
	if why != "" {
		return out, &model.RuleRefused{Msg: textSaid(b.names, "the two examples make no pair: "+why), Hint: "give a bad and a good example of one kind"}
	}
	out.path = bound.PairPath
	if out.path == "" {
		out.path = standsAt(badFiles, goodFiles)
	}
	if out.path == "" {
		return out, &model.RuleRefused{Msg: "the examples do not say which of their files the entry reports", Hint: "give it as --pair-path"}
	}
	if err := proof.Confine(out.path); err != nil {
		return out, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("%q is not a path a pair can stand at", out.path)), Hint: "give --pair-path as a path below the folder, with no .."}
	}
	out.line = linePair{Number: n, Target: string(bound.Target)}
	for _, f := range files {
		rel := proof.PairsDir + "/" + string(id) + "/" + strconv.Itoa(n) + "/" + f.Path
		out.writes = append(out.writes, model.RuleWrite{Path: below(b.dir, rel), Data: f.Data})
		out.shown = append(out.shown, textSaid(b.names, fmt.Sprintf("%s: new file, %d bytes", rel, len(f.Data))))
		// the plan shows no text of a copied file, so it is said here
		if _, hid := saidHiding(b.names, string(f.Data)); hid {
			out.notes = append(out.notes, textSaid(b.names, rel)+" holds a login or a listed name, and is copied as it is")
		}
	}
	return out, nil
}

// nextPair is the number after the highest of the rule's pair folders.
func (b *ruleStoreBook) nextPair(p port.Ports, id model.RuleID) (int, error) {
	dir := below(b.dir, proof.PairsDir+"/"+string(id))
	entries, err := p.Tree.List(b.root, dir, model.Every)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("list the rule's pairs: %w", err)
	}
	next := 1
	for _, e := range entries {
		step, _, _ := strings.Cut(strings.TrimPrefix(e.Path, dir+"/"), "/")
		if n, err := strconv.Atoi(step); err == nil && n >= next {
			next = n + 1
		}
	}
	return next, nil
}

// readExample is the files of one side of a pair from the file or folder typed
// as typed, each by its path below the pair's folder: side and the file's
// extension, or side as a folder.
func readExample(p port.Ports, side, typed string) ([]model.File, error) {
	refuse := func(why string) error {
		return &model.RuleRefused{Msg: fmt.Sprintf("the %s example %s %s", side, shownFolder(typed), why), Hint: "give --" + side + " a file or a folder of files, with no link"}
	}
	unread := func(err error) error { return refuse("could not be read: " + folderCause(typed, err).Error()) }
	// cut first: Dir of a folder typed with its slash would be the folder
	clean := strings.TrimRight(typed, "/")
	base := path.Base(clean)
	if base == "." || base == ".." || base == "/" {
		return nil, refuse("is not named: give the file or folder itself")
	}
	root, err := p.Tree.Open(path.Dir(clean))
	if err != nil {
		return nil, unread(err)
	}
	isDir, err := plainEntry(p.Tree, root, base)
	if err != nil {
		return nil, unread(err)
	}
	if !isDir {
		ext := path.Ext(base)
		if ext == "" {
			return nil, refuse("has no extension, which says what it is")
		}
		data, err := p.Tree.ReadWithin(root, base, proof.MostExample, port.SoleName)
		if err != nil {
			return nil, unread(err)
		}
		return []model.File{{Path: side + ext, Data: data}}, nil
	}
	entries, err := p.Tree.List(root, base, model.Every)
	if err != nil {
		return nil, unread(err)
	}
	var out []model.File
	left := int64(proof.MostExample)
	for _, e := range entries {
		switch {
		case e.Special:
			return nil, refuse("holds a link or a file that is not a plain one")
		case e.Dir:
			continue
		case len(out) == proof.MostTreeFiles:
			return nil, refuse(fmt.Sprintf("holds more than %d files", proof.MostTreeFiles))
		}
		data, err := p.Tree.ReadWithin(root, e.Path, left, port.SoleName)
		if err != nil {
			return nil, unread(err)
		}
		left -= int64(len(data))
		out = append(out, model.File{Path: side + "/" + strings.TrimPrefix(e.Path, base+"/"), Data: data})
	}
	if len(out) == 0 {
		return nil, refuse("holds no file")
	}
	return out, nil
}

// plainEntry is whether name below root is a folder. It is asked of the open
// handle: the view opens no link, so a link under that name is an error, where
// the view's own Stat would follow one.
func plainEntry(tree port.Tree, root model.Root, name string) (bool, error) {
	fsys, err := tree.FS(root)
	if err != nil {
		return false, fmt.Errorf("open the folder: %w", err)
	}
	f, err := fsys.Open(name)
	if err != nil {
		return false, fmt.Errorf("open: %w", err)
	}
	info, err := f.Stat()
	if err = errors.Join(err, f.Close()); err != nil {
		return false, fmt.Errorf("stat: %w", err)
	}
	return info.IsDir(), nil
}

// standsAt is the path a pair stands at when none is given: a file pair at
// example and its extension, a folder pair at the one file of the bad side that
// the good side does not hold as it is; "" when there is no one such file.
func standsAt(bad, good []model.File) string {
	if len(bad) == 1 && !strings.Contains(bad[0].Path, "/") {
		return "example" + path.Ext(bad[0].Path)
	}
	held := map[string][]byte{}
	for _, f := range good {
		_, rel, _ := strings.Cut(f.Path, "/")
		held[rel] = f.Data
	}
	found := ""
	for _, f := range bad {
		_, rel, _ := strings.Cut(f.Path, "/")
		if data, ok := held[rel]; ok && bytes.Equal(data, f.Data) {
			continue
		}
		if found != "" {
			return ""
		}
		found = rel
	}
	return found
}

// planBytes is what a plan's digest is taken over: the bytes of its writes,
// joined, and framed each under its path and length, so that no two sets of
// files give the same.
func planBytes(writes []model.RuleWrite, framed bool) []byte {
	var data []byte
	for _, w := range writes {
		if framed {
			data = fmt.Appendf(data, "%q %d\n", w.Path, len(w.Data))
		}
		data = append(data, w.Data...)
	}
	return data
}

// treePair is whether pair n of the rule, made where the bind makes it, has
// sides of several files.
func (b *ruleStoreBook) treePair(p port.Ports, id model.RuleID, n int, made boundPair) (bool, error) {
	dir := below(b.dir, proof.PairsDir+"/"+string(id)+"/"+strconv.Itoa(n))
	good := dir + "/good/"
	if slices.ContainsFunc(made.writes, func(w model.RuleWrite) bool { return strings.HasPrefix(w.Path, good) }) {
		return true, nil
	}
	entries, err := p.Tree.List(b.root, dir, model.Every)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("list the rule's pair: %w", err)
	}
	return slices.ContainsFunc(entries, func(e model.Entry) bool { return !e.Dir && strings.HasPrefix(e.Path, good) }), nil
}

// oneFileOnly refuses a bind that runs a pair of several files with a tool whose
// plugin takes none.
func (b *ruleStoreBook) oneFileOnly(p port.Ports, id model.RuleID, bound model.Binding, made boundPair, oneFile bool) error {
	if !oneFile || bound.Rung == model.MaxRung {
		return nil
	}
	tree, err := b.treePair(p, id, bound.Pair, made)
	if err != nil || !tree {
		return err
	}
	return &model.RuleRefused{Msg: fmt.Sprintf("pair %d of %s is of several files: %v", bound.Pair, id, proof.OneFileAlone(bound.Tool)), Hint: "give a pair of one file: a file as --bad and one as --good"}
}
