package proof

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// MostCheckerFile is the most bytes one file of checker code may hold for its
// digest to be taken. Checker code is a repository's own data: a file past it
// ends the run with an error naming it, and is never read whole.
const MostCheckerFile = 8 << 20

// CheckerCode is the digest of the checker code each binding of rules names,
// by the checker's name: every file below checkers/<name>/ in root, the
// repository's for a rulebook kept in tables and else its own folder, in every scope, since a tool loads an untracked file as
// readily as a tracked one; each by its path below that folder and its bytes,
// in path order, each part framed by its length. A checker whose folder holds
// no file, or is not there, has the digest of no files. A checker an import
// carries, which this rulebook declares by reference, is its declaration
// here: its code is the import's, fixed by the import's own version.
//
// It is the checker code a cell is keyed by (Job.Checkers, Inputs): the
// binding names its checker, and the code that name stands for changes
// without the name. A cell proven under the old code is stale under the new.
func CheckerCode(say Say, tree port.Tree, root model.Root, rules []model.Rule) (map[string]model.Digest, error) {
	out := map[string]model.Digest{}
	for _, r := range rules {
		for _, b := range r.Bindings {
			if b.Checker == "" {
				continue
			}
			if _, done := out[b.Checker]; done {
				continue
			}
			d, err := checkerDigest(say, tree, root, b.Checker)
			if err != nil {
				return nil, err
			}
			out[b.Checker] = d
		}
	}
	return out, nil
}

// NoCheckerCode is the digest of a checker whose folder holds no file, or is
// not there.
func NoCheckerCode() model.Digest { return model.Digest(digest.Prefixed([]byte("1:0"))) }

// PinCheckers adds to the digest of each checker that decls take from another
// rulebook (from) what the book pins that rulebook at: its name, its version
// and its sum where the pin holds one. The code is that rulebook's, so a cell
// is proven on the pin of it. No release is fetched. A checker of the book's
// own keeps its digest.
func PinCheckers(code map[string]model.Digest, decls []model.Checker, id model.RulebookIdentity) {
	for _, c := range decls {
		d, bound := code[c.Name]
		if !bound || c.From == "" {
			continue
		}
		var b bytes.Buffer
		part := func(s string) {
			b.WriteString(strconv.Itoa(len(s)))
			b.WriteByte(':')
			b.WriteString(s)
		}
		part(string(d))
		pin := func(rulebook, version string, sum model.Digest) {
			if rulebook == c.From {
				part(rulebook)
				part(version)
				part(string(sum))
			}
		}
		if e := id.Extends; e != nil {
			pin(e.Rulebook, e.Version, e.ContentHash)
		}
		for _, im := range id.Imports {
			pin(im.Rulebook, im.Version, im.ContentHash)
		}
		code[c.Name] = model.Digest(digest.Prefixed(b.Bytes()))
	}
}

// NoCheckerFile says whether the checker name has no file below checkers/ in
// root, by the listing alone: no file is read, so none is too large or refused.
func NoCheckerFile(say Say, tree port.Tree, root model.Root, name string) (bool, error) {
	files, err := checkerFiles(say, tree, root, name)
	return err == nil && len(files) == 0, err
}

// checkerFiles are the files below checkers/<name>/ in root. A name that is no
// folder's name is refused, since it goes into a path.
func checkerFiles(say Say, tree port.Tree, root model.Root, name string) ([]model.Entry, error) {
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("the checker %s is not a name of a folder of %s/", clip(say, name), model.CheckersDir)
	}
	entries, err := tree.List(root, path.Join(model.CheckersDir, name), model.Every)
	if err != nil {
		return nil, fmt.Errorf("the checker code of %s could not be listed: %w", name, err)
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e model.Entry) bool { return e.Dir }), nil
}

// checkerDigest is the digest of the files below checkers/<name>/ in root.
func checkerDigest(say Say, tree port.Tree, root model.Root, name string) (model.Digest, error) {
	dir := path.Join(model.CheckersDir, name)
	entries, err := checkerFiles(say, tree, root, name)
	if err != nil {
		return "", err
	}
	slices.SortFunc(entries, func(x, y model.Entry) int { return strings.Compare(x.Path, y.Path) })
	var b bytes.Buffer
	part := func(s string) {
		b.WriteString(strconv.Itoa(len(s)))
		b.WriteByte(':')
		b.WriteString(s)
	}
	part(strconv.Itoa(len(entries)))
	for _, e := range entries {
		if e.Size > MostCheckerFile {
			return "", fmt.Errorf("the checker code file %s is over %d bytes", clip(say, e.Path), MostCheckerFile)
		}
		data, err := tree.ReadWithin(root, e.Path, MostCheckerFile, port.SoleName)
		if err != nil {
			return "", fmt.Errorf("the checker code file %s could not be read: %w", clip(say, e.Path), err)
		}
		part(strings.TrimPrefix(e.Path, dir+"/"))
		part(string(data))
	}
	return model.Digest(digest.Prefixed(b.Bytes())), nil
}
