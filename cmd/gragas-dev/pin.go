package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/dev/say"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hostgit "github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
)

// runPinCheck is `pin-check`: red unless the clone's releases folder (pinned.Folder of
// environ, gragas-dev's own) holds the release the repository's pin names, with the
// fingerprint of pinned.FingerprintFile, and a built release's source beside it. It fetches nothing; the push tier runs it first, so a
// missing or changed copy is one line before any member reads the book.
func runPinCheck(environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("pin-check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding .gragas/pin.json")
	print := fl.Bool("print", false, "print the folder of the release's source alone, for a task that reads the book")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	rel, err := pinned.Book(*dir, environ)
	if err != nil {
		talk.Text("gragas-dev pin-check: " + err.Error() + "\n")
		return exitFailed
	}
	source, err := rel.Source()
	if err != nil {
		talk.Text("gragas-dev pin-check: " + err.Error() + "\n")
		return exitFailed
	}
	out := &say.Speaker{W: stdout}
	if *print {
		out.Text(source + "\n")
		return exitDone
	}
	out.Text(fmt.Sprintf("pin-check: release %s of %s is in %s with its fingerprint %s\n", rel.Pin.Version, rel.Pin.Rulebook, rel.Releases, rel.Hash))
	return exitDone
}

// runPinPlace is `pin-place`: the release the repository's pin names,
// fetched by the git adapter into the clone's releases folder, its cache, and
// kept only on the line of pinned.FingerprintFile. A copy already there with
// that sum is left as it is. With no such file the release is fetched to print
// the line to write, nothing is kept and the command is red; a file that does
// not hold one digest is red and nothing is fetched. A built release's source tree is put beside it
// (placeSource). environ is the one gragas-dev was started with.
func runPinPlace(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("pin-place", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding .gragas/pin.json")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	got, rels, err := pinPlace(ctx, *dir, environ)
	if err != nil {
		talk.Text("gragas-dev pin-place: " + err.Error() + "\n")
		return exitFailed
	}
	out := &say.Speaker{W: stdout}
	if got.State == model.FetchFirst {
		talk.Text(fmt.Sprintf("gragas-dev pin-place: release %s of %s has the fingerprint %s, which is not held to the release's tag here: hold it to the tag's message, then write it as the one line of %s; nothing is kept\n", got.Version, got.Rulebook, got.Sum, pinned.FingerprintFile))
		return exitFailed
	}
	out.Text(fmt.Sprintf("pin-place: release %s of %s is %s in %s\n", got.Version, got.Rulebook, got.State, rels))
	return exitDone
}

// tagUnread says of every tag that it states no fingerprint: the reader of a
// tag's message is core/release's, which this program does not link. The fingerprint
// pin-place prints where the repository holds none is the one of the files
// alone.
func tagUnread(model.TagInfo, string, string) (string, error) { return "", nil }

// pinPlace fetches the pin's release at root into, and answers, its releases folder (pinned.Folder),
// which the git adapter walks before it makes any of it (host/trust.Private), wherever it is.
func pinPlace(ctx context.Context, root string, environ []string) (got model.Fetch, at string, err error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("resolve %s: %w", root, err)
	}
	rels, err := pinned.Folder(abs, environ)
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("the releases folder: %w", err)
	}
	// no file is a first placing; any other fault of it fetches nothing
	hash, err := pinned.Fingerprint(abs)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return model.Fetch{}, "", fmt.Errorf("the recorded fingerprint: %w", err)
	}
	program, err := exec.LookPath("git")
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("git is not on the PATH: %w", err)
	}
	if program, err = filepath.Abs(program); err != nil {
		return model.Fetch{}, "", fmt.Errorf("resolve the git program: %w", err)
	}
	run, err := hostfs.NewRunID()
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("make a run id: %w", err)
	}
	remote, err := hostgit.New(hostgit.Config{Git: program, Releases: rels, Run: run, Parent: true})
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("open the git remote%s: %w", pinned.Named(abs, rels), err)
	}
	tree := &hostfs.Tree{}
	defer func() { err = errors.Join(err, tree.Close()) }()
	got, err = project.FetchAt(ctx, tree, tree, project.FetchFrom{Readers: remote.Readers(), Stated: tagUnread, Hash: hash}, abs, pinned.PinFile)
	if err != nil {
		return got, rels, fmt.Errorf("fetch the pinned release%s: %w", pinned.Named(abs, rels), err)
	}
	// a first placing kept nothing
	if got.State == model.FetchFirst {
		return got, rels, nil
	}
	rel, err := pinned.BookIn(abs, rels)
	if err != nil {
		return got, rels, fmt.Errorf("read the placed release: %w", err)
	}
	if err := holdCommit(ctx, program, environ, rel); err != nil {
		return got, rels, err
	}
	if err := placeSource(ctx, program, environ, rel); err != nil {
		return got, rels, fmt.Errorf("place the release's source: %w", err)
	}
	return got, rels, nil
}
