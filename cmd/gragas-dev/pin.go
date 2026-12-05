package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/dev/say"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hostgit "github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
)

// runPinCheck is `pin-check`: red unless the clone's releases folder
// (pinned.Folder) holds the release the repository's pin names, with its
// content hash. It reads that folder alone and fetches nothing; the push tier
// runs it first, so a missing or changed copy is one line before any member
// reads the book. environ is the one gragas-dev was started with.
func runPinCheck(environ []string, args []string, stdout, stderr io.Writer) int {
	return pinCheck(args, stdout, stderr, func(root string) (string, error) { return pinned.Folder(root, environ) })
}

// pinCheck is runPinCheck with folder as the releases folder of a clone: a
// test that places a release of its own names its folder, so the run's
// pinned.ReleasesVar never sends it elsewhere.
func pinCheck(args []string, stdout, stderr io.Writer, folder func(root string) (string, error)) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("pin-check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding .gragas/pin.yaml")
	print := fl.Bool("print", false, "print the release's folder alone, for a task that reads the book")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	rels, err := folder(*dir)
	if err != nil {
		talk.Text("gragas-dev pin-check: " + err.Error() + "\n")
		return exitFailed
	}
	rel, err := pinned.BookIn(*dir, rels)
	if err != nil {
		talk.Text("gragas-dev pin-check: " + err.Error() + "\n")
		return exitFailed
	}
	out := &say.Speaker{W: stdout}
	if *print {
		out.Text(rel.Dir + "\n")
		return exitDone
	}
	out.Text(fmt.Sprintf("pin-check: release %s of %s is in %s with its content hash %s\n", rel.Pin.Version, rel.Pin.Rulebook, rels, rel.Pin.ContentHash))
	return exitDone
}

// runPinPlace is `pin-place`: the release the repository's pin names,
// fetched by the git adapter into the clone's releases folder and kept only
// on the pin's content hash, which is gragas fetch with that folder as its
// cache. A copy already there with the hash is left as it is. A pin with a
// version and no content_hash yet is fetched to print the line to add, and
// nothing is kept. environ is the one gragas-dev was started with.
func runPinPlace(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("pin-place", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding .gragas/pin.yaml")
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
	switch got.State {
	case model.FetchFirst:
		out.Text(fmt.Sprintf("pin-place: release %s of %s has content_hash: %s; write it in %s, nothing is kept\n", got.Version, got.Rulebook, got.Sum, pinned.PinFile))
	default:
		out.Text(fmt.Sprintf("pin-place: release %s of %s is %s in %s\n", got.Version, got.Rulebook, got.State, rels))
	}
	return exitDone
}

// pinPlace fetches the pin's release at root into root's releases folder
// (pinned.Folder), and answers that folder. Nothing is made here: the git
// adapter walks the folder, or the nearest part of it that is there, before
// it makes what is missing (host/trust.Private), whether the clone holds it or
// pinned.ReleasesVar names it, and a refusal of a folder that variable names
// says so.
func pinPlace(ctx context.Context, root string, environ []string) (model.Fetch, string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("resolve %s: %w", root, err)
	}
	rels, err := pinned.Folder(abs, environ)
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("the releases folder: %w", err)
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
	remote, err := hostgit.New(hostgit.Config{Git: program, Releases: rels, Run: run})
	if err != nil {
		return model.Fetch{}, "", fmt.Errorf("open the git remote: %w", err)
	}
	tree := &hostfs.Tree{}
	got, err := project.Fetch(ctx, tree, tree, remote, abs, pinned.PinFile)
	if err != nil {
		if rels != filepath.Join(abs, filepath.FromSlash(pinned.Releases)) {
			return got, rels, fmt.Errorf("fetch the pinned release into %s, the folder %s names: %w", rels, pinned.ReleasesVar, err)
		}
		return got, rels, fmt.Errorf("fetch the pinned release: %w", err)
	}
	return got, rels, nil
}
