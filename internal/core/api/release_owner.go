package coreapi

// The owner's inputs to a release folder (docs/spec.md S11): the package file
// and the checker code the owner builds and hands the release, each landed
// in the folder whole at its place and stated with its digest.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// OwnerInputs are what the rulebook's owner builds and hands the release,
// which gragas does not make. Each lands in the folder whole, at its place.
type OwnerInputs struct {
	// Package is the package file, written at the folder's root by its name.
	// The zero value is none.
	Package OwnerFile
	// CheckersDir is the folder of the built checkers, one folder for each row
	// of the rulebook's checkers.jsonl; "" is none.
	CheckersDir string
	// Checkers are the checker code the owner built, each folder written under
	// checkers/<name>/. A plan fills it from CheckersDir.
	Checkers []OwnerFolder
	// GoAnalyzers is the folder of the Go analyzers' source, written under
	// checkers/go-analyzers/; "" is none.
	GoAnalyzers string
}

// OwnerFile is one file of the owner's: the folder it is in and its name.
type OwnerFile struct{ Dir, Name string }

// OwnerFolder is one folder of the owner's, by the name it is held under.
type OwnerFolder struct{ Name, Dir string }

// ReleaseInput is one input of a release as the plan states it.
type ReleaseInput struct {
	// At is where it lands in the folder, a file or a folder ending in "/".
	At string
	// From is where it was read: the folder gragas read, or the rulebook.
	From string
	// Digest is its digest: of a file its bytes, of a folder its treesum.
	Digest string
}

// checkerName says whether name has the form a checker's name takes:
// lowercase letters, digits and hyphens, not starting with a hyphen, so one
// path segment, and a name never places a file outside checkers/<name>/.
func checkerName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// checkerFolders are the folders of checker code the release holds, each
// named checker in turn and the Go analyzers last. A name that is not one
// path segment, or the Go analyzers' own, or a name given twice is refused.
func checkerFolders(in OwnerInputs) ([]OwnerFolder, error) {
	folders := slices.Clone(in.Checkers)
	for i, c := range folders {
		if !checkerName(c.Name) || c.Name == release.GoAnalyzers {
			called := ShownPieces([]string{c.Name}, []string{c.Name})[0]
			// the = it was cut at may be a login's own, and so may a slash at its
			// start, which would make a path of the whole. A folder that starts with
			// an @ is no reason to repeat a name that is refused
			if model.SecretFault(strings.TrimLeft(c.Name, "/")+"="+c.Dir) != "" {
				called = notShown
			}
			return nil, &release.Refusal{
				Msg:  fmt.Sprintf("the checker name %q is not a name the release can hold", called),
				Hint: "name a checker in lower case letters, digits and hyphens, and not " + release.GoAnalyzers, Advice: true,
			}
		}
		if slices.ContainsFunc(folders[:i], func(o OwnerFolder) bool { return o.Name == c.Name }) {
			return nil, &release.Refusal{
				Msg:  fmt.Sprintf("the checker %s is named twice", c.Name),
				Hint: "give each checker its own name", Advice: true,
			}
		}
	}
	if in.GoAnalyzers != "" {
		folders = append(folders, OwnerFolder{Name: release.GoAnalyzers, Dir: in.GoAnalyzers})
	}
	return folders, nil
}

// packageFile is the package file as the folder holds it, at its root under
// its own name, and its input with the digest of its bytes. A name that is
// not one file name is refused before anything is read.
func packageFile(p port.Ports, pkg OwnerFile) (model.File, ReleaseInput, error) {
	// the whole path is judged: the end of an address may be all of its login
	whole := path.Join(pkg.Dir, pkg.Name)
	called, cause := typedFile(whole)
	if called == whole {
		called = pkg.Name
	}
	if n := pkg.Name; n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\`) {
		return model.File{}, ReleaseInput{}, &release.Refusal{
			Msg:  fmt.Sprintf("the package file %q is not one file name", called),
			Hint: "give the package file's path; the release holds it at its root under its own name", Advice: true,
		}
	}
	if strings.EqualFold(pkg.Name, release.PackageFile) {
		return model.File{}, ReleaseInput{}, &release.Refusal{
			Msg:  "gragas release writes the release's " + release.PackageFile + " itself, and takes none",
			Hint: "leave the package file out; its name, version and licence are the rulebook's", Advice: true,
		}
	}
	root, err := p.Tree.Open(pkg.Dir)
	if err != nil {
		return model.File{}, ReleaseInput{}, fmt.Errorf("open the folder of the package file %s: %w", called, cause(err))
	}
	data, err := p.Tree.Read(root, pkg.Name)
	if err != nil {
		return model.File{}, ReleaseInput{}, fmt.Errorf("read the package file %s: %w", called, cause(err))
	}
	input := ReleaseInput{At: pkg.Name, From: ShownFile(whole), Digest: digest.Prefixed(data)}
	return model.File{Path: pkg.Name, Data: data}, input, nil
}

// ownerFiles are the owner's inputs as the folder holds them, and each input
// with its digest: a file's of its bytes, a folder's its treesum, taken where
// it was read. The files of a folder are the ones its treesum is of, so a
// folder that changes between the two is refused, and so is one that holds a
// .git, before a file of it is read. A checker named in a form that is not one
// path segment, or named twice, is refused before anything is read.
func ownerFiles(ctx context.Context, p port.Ports, in OwnerInputs) ([]model.File, []ReleaseInput, error) {
	folders, err := checkerFolders(in)
	if err != nil {
		return nil, nil, err
	}
	var files []model.File
	var inputs []ReleaseInput
	if in.Package != (OwnerFile{}) {
		f, input, err := packageFile(p, in.Package)
		if err != nil {
			return nil, nil, err
		}
		files, inputs = append(files, f), append(inputs, input)
	}
	for _, c := range folders {
		root, name, err := openTyped(p.Tree, "checker folder", c.Dir)
		if err != nil {
			return nil, nil, err
		}
		if err := holdsNoGit(p, root, c.Dir, name); err != nil {
			return nil, nil, err
		}
		at := path.Join(folderCheckers, c.Name)
		got, err := filesBelow(p, root, "", at)
		if err != nil {
			return nil, nil, fmt.Errorf("read the checker folder %s: %w", name, folderCause(c.Dir, err))
		}
		sum, err := p.Remote.SumFiles(ctx, root)
		if err != nil {
			return nil, nil, fmt.Errorf("sum the checker folder %s: %w", name, folderCause(c.Dir, err))
		}
		if unlike := release.Unlike(sum.Files, entriesOf(got, at)); unlike != "" {
			return nil, nil, &release.Refusal{
				Msg:  fmt.Sprintf("%s of the checker folder %s changed while the release read it", unlike, name),
				Hint: "run this again when nothing writes to the folder", Advice: true,
			}
		}
		files = append(files, got...)
		inputs = append(inputs, ReleaseInput{At: at + "/", From: name, Digest: sum.Fingerprint})
	}
	return files, inputs, nil
}

// holdsNoGit refuses the checker folder typed as dir, shown as name and opened
// as root, where a .git stands in it at any depth, a repository's folder or the
// file that stands for one: a tag holds no such path, and the folder's treesum
// leaves its own out, so the release would ship what its digest does not cover.
func holdsNoGit(p port.Ports, root model.Root, dir, name string) error {
	entries, err := p.Tree.List(root, "", model.Every)
	if err != nil {
		return fmt.Errorf("list the checker folder %s: %w", name, folderCause(dir, err))
	}
	for _, e := range entries {
		if at := link.GitIn(e.Path); at != "" && !e.Dir {
			return &release.Refusal{
				Msg:  fmt.Sprintf("the checker folder %s holds %s, a repository's own, which no release can hold", name, at),
				Hint: "give a folder of the checker's files alone, with no .git in it", Advice: true,
			}
		}
	}
	return nil
}

// entriesOf is each of files, placed below at, by its path there and the
// digest of its bytes.
func entriesOf(files []model.File, at string) []release.Entry {
	out := make([]release.Entry, 0, len(files))
	for _, f := range files {
		out = append(out, release.Entry{Path: strings.TrimPrefix(f.Path, at+"/"), Digest: digest.Hex(f.Data)})
	}
	return out
}
