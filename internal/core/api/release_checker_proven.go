package coreapi

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A release ships a checker's files into other repositories, so it holds each
// one of the rulebook's own to two things: the files given are the checkout's,
// and every binding that names the checker and can pass is proven on the
// checkout. A row from another rulebook is that rulebook's code, held to
// neither.

// provenDigest is the digest of the files of the checker r in the folder typed,
// which for the rulebook's own are those a proof at root is keyed by.
func provenDigest(p port.Ports, root model.Root, r model.CheckerRecord, typed string) (string, error) {
	digest, files, err := checkerDigest(p, r.Name, typed)
	if err != nil || r.From != "" {
		return digest, err
	}
	return digest, isCheckoutCode(p, root, r.Name, files)
}

// isCheckoutCode refuses given, the files of the checker name as --checkers
// holds them, unless each stands in checkers/name at root with the same bytes
// and each file of a dist there is among them. The refusal names the first path
// that differs. Only those files are read: a checkout's folder also holds tests,
// sources and what a build leaves.
func isCheckoutCode(p port.Ports, root model.Root, name string, given []model.File) error {
	folder := path.Join(folderCheckers, name)
	refused := func(format string, args ...any) error {
		return checkerRefusal("build the checker, prove it, and give --checkers its files as "+folder+"/ holds them", "the checker %s: "+format, append([]any{model.ShownApart(name)}, args...)...)
	}
	// by the listing's own names, so another letter case is another file
	entries, err := p.Tree.List(root, folder, model.Every)
	if err != nil {
		return fmt.Errorf("list %s: %w", folder, err)
	}
	named := map[string]bool{}
	for _, f := range given {
		named[f.Path] = true
	}
	var files []model.File
	found := false
	for _, e := range entries {
		at := strings.TrimPrefix(e.Path, folder+"/")
		if e.Dir {
			continue
		}
		found = true
		if !named[at] && !strings.HasPrefix(at, "dist/") {
			continue
		}
		data, err := p.Tree.Read(root, e.Path)
		if err != nil {
			return fmt.Errorf("read %s: %w", e.Path, err)
		}
		files = append(files, model.File{Path: at, Data: data})
	}
	if !found {
		return refused("the checkout holds no %s", folder)
	}
	if at, differs := firstDiffering(given, files); differs {
		return refused("%s differs between the files given and %s", model.ShownApart(at), folder)
	}
	return nil
}

// firstDiffering is the first path, in path order, that one of a and b holds
// and the other does not, or holds with other bytes.
func firstDiffering(a, b []model.File) (string, bool) {
	byPath := func(files []model.File) map[string][]byte {
		out := map[string][]byte{}
		for _, f := range files {
			out[f.Path] = f.Data
		}
		return out
	}
	of, other := byPath(a), byPath(b)
	all := maps.Clone(of)
	maps.Copy(all, other)
	for _, at := range slices.Sorted(maps.Keys(all)) {
		x, inA := of[at]
		y, inB := other[at]
		if inA != inB || !bytes.Equal(x, y) {
			return at, true
		}
	}
	return "", false
}

// unprovenCheckers refuses each binding that names a checker of code and is not
// proven by cells, the current ones, to pass. A cell whose age was not compared
// proves nothing here. A binding that can never pass holds nothing back: one at
// severity off, one of a retired rule and one a review judges. The Go analyzers
// are given by another folder, and a row from another rulebook is that
// rulebook's code, so neither is held.
func unprovenCheckers(book model.Book, cells []model.Cell, aged proofAge, code []model.CheckerRecord) []model.BundleRefusal {
	compared := slices.DeleteFunc(slices.Clone(cells), func(c model.Cell) bool { return aged.unknown[c.Key()] != "" })
	truths := proof.Truths(book, compared)
	var out []model.BundleRefusal
	for _, r := range book.Rules {
		if r.Status == model.Retired {
			continue
		}
		for _, b := range r.Bindings {
			held := slices.ContainsFunc(code, func(c model.CheckerRecord) bool {
				return c.Name == b.Checker && c.Name != release.GoAnalyzers && c.From == ""
			})
			if held && b.Severity != model.SeverityOff && b.Rung < model.MaxRung && truths[b.Ref(r.ID)] != model.TruthPass {
				out = append(out, model.BundleRefusal{
					Subject: "checker code " + b.Checker,
					Why:     fmt.Sprintf("%s binds %s to it, and no current cell proves that binding passes: run gragas prove --apply", r.ID, b.Tool),
				})
			}
		}
	}
	return out
}
