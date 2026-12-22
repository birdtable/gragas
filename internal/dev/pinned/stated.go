package pinned

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/host/jsonschema"
)

// BundleFile is the bundle a built release holds at its root, in place of the
// rulebook's source files.
const BundleFile = "bundle.json"

// Rule is what the dev tools read of one rule of a release's bundle. It is an
// alias of an unnamed struct, so internal/dev/gate, which imports nothing of
// this package, takes it as it is.
type Rule = struct {
	ID, Status, Strength, Statement, Definition string
	Pros, Cons, Paths                           []string
}

// Stated is the rules the release's bundle.json states, read through the
// engine's own reader (contract.ReadBundle). held is false for a release that
// has no bundle.json: that release is its source files, in rulebook/. A
// bundle.json that is there and cannot be read is an error, never a fall back
// to the files. BookIn has held every byte of the folder to the pin's hash.
func (r Release) Stated() (rules []Rule, held bool, err error) {
	name := filepath.Join(r.Dir, BundleFile)
	info, err := os.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("the release's %s: %w", BundleFile, err)
	case !info.Mode().IsRegular():
		return nil, false, fmt.Errorf("the release's %s is no plain file", BundleFile)
	}
	data, err := fs.ReadFile(os.DirFS(r.Dir), BundleFile)
	if err != nil {
		return nil, false, fmt.Errorf("read the release's %s: %w", BundleFile, err)
	}
	a := assets.New()
	doc, err := contract.ReadBundle(data, contract.Schemas{Check: jsonschema.Embedded(a, contract.SchemaDir), Files: a})
	if err != nil {
		return nil, false, fmt.Errorf("the release's %s: %w", BundleFile, err)
	}
	rules = make([]Rule, 0, len(doc.Rules))
	for _, in := range doc.Rules {
		out := Rule{ID: string(in.ID), Status: string(in.Status), Strength: string(in.Strength), Statement: string(in.Statement), Definition: string(in.Reasoning)}
		for _, s := range in.Pros {
			out.Pros = append(out.Pros, string(s))
		}
		for _, s := range in.Cons {
			out.Cons = append(out.Cons, string(s))
		}
		if in.Scope != nil {
			for _, s := range in.Scope.Paths {
				out.Paths = append(out.Paths, string(s))
			}
		}
		rules = append(rules, out)
	}
	return rules, true, nil
}
