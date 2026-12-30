package coreapi

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// maxManifestBytes is the most bytes a manifest is read to for a recorded run's judge.
const maxManifestBytes = 8 << 20

// maxManifestsTotal is the most bytes the manifests of one row have together, the bound the recorded runs have in all.
const maxManifestsTotal = 64 << 20

// rowFiles is the tree the files of a project's row are read from, HEAD's for a check and the side's own for an
// example, so both are read one way.
type rowFiles struct {
	// entries is each file of the tree by its path from the root.
	entries map[string]model.Entry
	// blobs is the bytes of each path, in their order. It is asked for files of entries alone.
	blobs func(paths []string) ([][]byte, error)
	// none is what is said of a path that is no file there.
	none     string
	requires port.Dependencies
	// folder is the project's from the root.
	folder string
}

// notCited is a path of the project's row that no run can be held to. The path is the project's own text: it is said
// through the masks and quoted.
type notCited struct{ path, why string }

func (e *notCited) Error() string { return "a file the row names " + e.why }

// notReadFile is a file that no row names and a judge needs, and that can't be read as what it is, or all such files
// together. Where path is empty, why names what is at fault itself. fix is what mends it, empty where that is to mend the
// one file.
type notReadFile struct{ path, why, fix string }

func (e *notReadFile) Error() string { return "a file of the project " + e.why }

// named is the bytes of each path the row names, none over most bytes. A path that is no file of the tree, is a link or
// is larger is refused by its name before anything is read.
func (f rowFiles) named(paths []string, most int64) ([][]byte, error) {
	for _, p := range paths {
		switch e, ok := f.entries[p]; {
		case !ok:
			return nil, &notCited{p, f.none}
		case e.Link:
			return nil, &notCited{p, "is a link"}
		case most > 0 && e.Size > most:
			return nil, &notCited{p, "is too large to read"}
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	return f.blobs(paths)
}

// cited is each path as a file of the tree, with the digest of its bytes there.
func (f rowFiles) cited(paths []string) ([]proof.RecordedFile, error) {
	blobs, err := f.named(paths, 0)
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	out := make([]proof.RecordedFile, len(paths))
	for i, p := range paths {
		out[i] = proof.RecordedFile{Path: p, Digest: digest.Prefixed(blobs[i])}
	}
	return out, nil
}

// facts is what the project says for the judge of a rule, whole, or the reason it is not. of is whether a name is the
// rule's.
func (f rowFiles) facts(judge string, r *model.HeldRecorded) (proof.RecordFacts, error) {
	out, err := factsOf(r, f.cited)
	if err == nil && r != nil {
		out.Forbidden, err = f.list(r.Forbidden)
	}
	if err != nil || judge != "dependency-health" && judge != "module-lag" {
		return out, err
	}
	at := f.manifestPaths()
	out.LeftOut = at.ownLeft
	if judge == "dependency-health" {
		out.LeftOut += at.othersLeft
	} else {
		at.others = nil // it asks for no name of theirs
	}
	if err = f.boundTogether(at.own, at.others); err != nil {
		return out, err
	}
	if r != nil {
		if out.Private, err = f.list(r.Private); err != nil {
			return out, err
		}
		if out.Shared, err = f.list(r.Shared); err != nil {
			return out, err
		}
	}
	if out.Manifests, err = f.manifests(at.own); err != nil || judge != "dependency-health" {
		return out, err
	}
	beside, err := f.manifests(at.others)
	if err != nil {
		return out, err
	}
	for _, m := range beside {
		out.Neighbours = append(out.Neighbours, proof.OwnName{Ecosystem: m.Says.Ecosystem, Name: m.Says.Name})
	}
	return out, nil
}

// list is the list of module paths at p, nil where the row names none.
func (f rowFiles) list(p string) (*proof.ModuleList, error) {
	if p == "" {
		return nil, nil
	}
	b, err := f.named([]string{p}, proof.MaxListBytes)
	if err != nil {
		return nil, err
	}
	read, err := proof.ReadModuleList(p, b[0])
	if err != nil {
		return nil, fmt.Errorf("a list the row names: %w", err)
	}
	return read, nil
}

// notTheProjects is the folders whose manifests are nobody's own.
func notTheProjects() []string { return []string{"testdata", "vendor", "node_modules"} }

// manifestsAt is the paths of a tree's manifests: the project's own, and those of the rest of the tree. ownLeft and
// othersLeft are how many of each lie under a folder of notTheProjects, which are in neither list.
type manifestsAt struct {
	own, others         []string
	ownLeft, othersLeft int64
}

// manifestPaths is every go.mod and package.json at and below the project's folder, and those of the rest of the tree.
// A folder of notTheProjects is looked for below the project's, so a project that lies in one has its manifests, and for
// the rest from the root.
func (f rowFiles) manifestPaths() manifestsAt {
	var out manifestsAt
	for _, p := range canon.SortedKeys(f.entries) {
		below, is := p, true
		if f.folder != "" {
			below, is = strings.CutPrefix(p, f.folder+"/")
		}
		dir, base := path.Split(below)
		if base != "go.mod" && base != "package.json" {
			continue
		}
		left := slices.ContainsFunc(strings.Split(dir, "/"), func(d string) bool { return slices.Contains(notTheProjects(), d) })
		switch {
		case left && is:
			out.ownLeft++
		case left:
			out.othersLeft++
		case is:
			out.own = append(out.own, p)
		default:
			out.others = append(out.others, p)
		}
	}
	return out
}

// boundTogether refuses manifests that have over maxManifestsTotal bytes in all, by the sizes the tree lists.
func (f rowFiles) boundTogether(lists ...[]string) error {
	var sum int64
	for _, p := range slices.Concat(lists...) {
		sum += f.entries[p].Size
	}
	if sum > maxManifestsTotal {
		return &notReadFile{
			why: "the go.mod and package.json files it needs have over 64 MiB together, so none was read",
			fix: "make those files smaller or fewer, commit, and make the run again",
		}
	}
	return nil
}

// manifests is the go.mod or package.json at each path, with what it requires. One that can't be read is refused, and
// never left out.
func (f rowFiles) manifests(paths []string) ([]proof.RecordedManifest, error) {
	blobs, err := f.needed(paths)
	if err != nil {
		return nil, err
	}
	var out []proof.RecordedManifest
	for i, p := range paths {
		says, ok, err := f.requires.Requires(p, blobs[i])
		switch {
		case err != nil:
			return nil, &notReadFile{why: err.Error()}
		case !ok:
			return nil, &notReadFile{path: p, why: "is no manifest this gragas reads"}
		}
		out = append(out, proof.RecordedManifest{File: proof.RecordedFile{Path: p, Digest: digest.Prefixed(blobs[i])}, Says: says})
	}
	return out, nil
}

// needed is the bytes of each path a judge needs and no row names.
func (f rowFiles) needed(paths []string) ([][]byte, error) {
	blobs, err := f.named(paths, maxManifestBytes)
	if no, ok := errors.AsType[*notCited](err); ok {
		return nil, &notReadFile{path: no.path, why: no.why}
	}
	return blobs, err
}
