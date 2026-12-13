package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/birdtable/gragas/internal/dev/say"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// buildRequest is what build's flags asked for: the repository, the folder the
// clones are made in, goreleaser's path (held to its pin before it runs), and
// for a publish the tag and the folder of its notes.
type buildRequest struct {
	repo, out, goreleaser string
	// prebuilt is the folder of the engine's builds, <os>_<arch>/gragas in it, copied into each clone's
	// .tools/engine before goreleaser runs: the release has no cgo cross build, so it joins binaries built elsewhere.
	prebuilt   string
	publish    bool
	tag, notes string
}

// goreleaserRun is one start of goreleaser: the program at program, an
// absolute path, with args, in dir, in the person's environment with extra
// over it, its streams on stdout and stderr.
type goreleaserRun struct {
	dir, program   string
	args, extra    []string
	stdout, stderr io.Writer
}

func buildFlags(args []string, diag *say.Speaker) (buildRequest, bool) {
	set := flag.NewFlagSet("gragas-release build", flag.ContinueOnError)
	set.SetOutput(diag.W)
	repo := set.String("C", ".", "the repository whose HEAD is built")
	out := set.String("out", "", "the folder the two clones are made in, emptied first")
	goreleaser := set.String("goreleaser", "", "goreleaser, by its absolute path; refused unless its sha256 is the one tools.yaml pins for this host")
	prebuilt := set.String("prebuilt", "", "the folder of the engine's builds, <os>_<arch>/gragas in it, which each clone is given as .tools/engine")
	publish := set.Bool("publish", false, "make the first build a draft release")
	tag := set.String("tag", "", "the tag of a publish, vX.Y.Z")
	notes := set.String("notes", "", "the folder of a publish's release notes, <tag>.md in it")
	if err := set.Parse(args); err != nil {
		return buildRequest{}, false
	}
	bad := func(why string) (buildRequest, bool) {
		diag.Text("gragas-release build: " + why + "\n" + usage)
		return buildRequest{}, false
	}
	switch {
	case set.NArg() > 0:
		return bad(fmt.Sprintf("it takes no argument, and was given %q", set.Arg(0)))
	case *out == "":
		return bad("-out names no folder")
	case *goreleaser == "":
		return bad("-goreleaser names no program")
	case *publish && !tagForm.MatchString(*tag):
		return bad(fmt.Sprintf("-tag %q is not a release tag, v and a semantic version", *tag))
	case *publish && *notes == "":
		return bad("-notes names no folder, and a publish takes its notes from it")
	case !*publish && (*tag != "" || *notes != ""):
		return bad("-tag and -notes are a publish's, and a snapshot takes neither")
	}
	return buildRequest{repo: *repo, out: *out, goreleaser: *goreleaser, prebuilt: *prebuilt, publish: *publish, tag: *tag, notes: *notes}, true
}

// buildStep is the release's build (supply.release.6, .11),
// the Taskfile's release-build, which was a sh script of rm, mkdir, a clone loop
// and goreleaser twice. goreleaser runs twice, from two clean clones of HEAD
// in out, each clone's sources first held to plain files (sourcesStep), the
// second with a cold build cache; the two checksum files are
// compared. The Taskfile then holds the first folder with hatch release check
// and unpacks it with verify. With publish the first build is the draft release, made with
// GITHUB_TOKEN and the tag's notes, and the second publishes nothing and is
// given no token. Before any of it, the goreleaser named is held to the
// sha256 tools.yaml pins for this host (heldGoreleaser), so only the pinned
// program is started. This step starts goreleaser and is the one that does;
// it still tags, signs and publishes nothing itself.
func buildStep(ctx context.Context, tc toolchain, req buildRequest, out, diag *say.Speaker) error {
	if err := heldGoreleaser(ctx, tc, req); err != nil {
		return err
	}
	dir, err := releaseFolder(req.repo, req.out)
	if err != nil {
		return err
	}
	notes, err := publishNotes(tc, req)
	if err != nil {
		return err
	}
	if err := cleanClones(ctx, tc, req.repo, dir, out); err != nil {
		return err
	}
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, clone := range []string{a, b} {
		if err := giveEngine(req.prebuilt, filepath.Join(clone, engineFolder)); err != nil {
			return err
		}
	}
	first := goreleaserRun{dir: a, program: req.goreleaser, args: []string{"release", "--clean", "--snapshot"}, stdout: out.W, stderr: diag.W}
	second := first
	second.dir, second.extra = b, []string{"GOCACHE=" + filepath.Join(dir, "cache-b")}
	if req.publish {
		first.args = []string{"release", "--clean", "--release-notes", notes}
		second.args = []string{"release", "--clean", "--skip=publish"}
		second.extra = append(second.extra, "GITHUB_TOKEN=")
	}
	for _, r := range []goreleaserRun{first, second} {
		if err := tc.Release(ctx, r); err != nil {
			return fmt.Errorf("release: %w", err)
		}
	}
	return compareStep(filepath.Join(a, "dist", sumsName), filepath.Join(b, "dist", sumsName), out)
}

// publishNotes is the absolute path of a publish's notes, <tag>.md in its
// folder, once the file is there and GITHUB_TOKEN is set; "" for a snapshot.
func publishNotes(tc toolchain, req buildRequest) (string, error) {
	if !req.publish {
		return "", nil
	}
	if tc.Getenv("GITHUB_TOKEN") == "" {
		return "", errors.New("GITHUB_TOKEN is not set, and the draft is made with it")
	}
	notes, err := filepath.Abs(filepath.Join(req.notes, req.tag+".md"))
	if err != nil {
		return "", fmt.Errorf("resolve notes path: %w", err)
	}
	if _, err := os.Stat(notes); err != nil {
		return "", fmt.Errorf("the notes of %s: %w", req.tag, err)
	}
	return notes, nil
}

// cleanClones empties dir and makes in it a and b, two clones of repo's
// common git folder with no hard links into it, each with repo's HEAD checked
// out detached and its sources held to plain files (sourcesStep).
func cleanClones(ctx context.Context, tc toolchain, repo, dir string, out *say.Speaker) error {
	head, err := gitLine(ctx, tc, repo, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	common, err := gitLine(ctx, tc, repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("empty clone folder: %w", err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("make clone folder: %w", err)
	}
	for _, c := range []string{"a", "b"} {
		clone := filepath.Join(dir, c)
		if err := gitDo(ctx, tc, dir, "clone", "-q", "--no-local", "--no-checkout", common, clone); err != nil {
			return err
		}
		if err := gitDo(ctx, tc, clone, "-c", "advice.detachedHead=false", "checkout", "-q", "--detach", head); err != nil {
			return err
		}
		if err := sourcesStep(ctx, tc, clone, out); err != nil {
			return err
		}
	}
	return nil
}

// releaseFolder is out by its absolute path, refused when emptying it would take
// the repository with it: the repository itself, or a folder that holds it.
func releaseFolder(repo, out string) (string, error) {
	dir, err := filepath.Abs(out)
	if err != nil {
		return "", fmt.Errorf("resolve release folder: %w", err)
	}
	root, err := filepath.Abs(repo)
	if err != nil {
		return "", fmt.Errorf("resolve repository path: %w", err)
	}
	if rel, err := filepath.Rel(dir, root); err == nil && filepath.IsLocal(rel) {
		return "", fmt.Errorf("-out %s is the repository or holds it, and the build empties it first", dir)
	}
	return dir, nil
}

// gitDo runs git with args in dir through the toolchain's git, and a git
// that fails is an error.
func gitDo(ctx context.Context, tc toolchain, dir string, args ...string) error {
	_, code, err := tc.Git(ctx, dir, args...)
	if err == nil && code != 0 {
		err = fmt.Errorf("git %s exited %d", strings.Join(args, " "), code)
	}
	return err
}

// gitLine is the one line git prints for args in dir, through the toolchain's
// git; a git that fails or prints no line is an error.
func gitLine(ctx context.Context, tc toolchain, dir string, args ...string) (string, error) {
	text, code, err := tc.Git(ctx, dir, args...)
	line := strings.TrimSpace(text)
	switch {
	case err != nil:
		return "", fmt.Errorf("run git: %w", err)
	case code != 0:
		return "", fmt.Errorf("git %s exited %d", strings.Join(args, " "), code)
	case line == "" || strings.Contains(line, "\n"):
		return "", fmt.Errorf("git %s printed %q, not one line", strings.Join(args, " "), line)
	}
	return line, nil
}

// engineFolder is where .goreleaser.yaml's tool (engine-copy.sh) reads the engine's builds, in a clone.
const engineFolder = ".tools/engine"

// giveEngine copies the files of from, the engine's builds, one folder a system
// with its binary in it, into to; with no from it does nothing, and the build
// then refuses at engine-copy.sh for want of the binary.
func giveEngine(from, to string) error {
	if from == "" {
		return nil
	}
	systems, err := os.ReadDir(from)
	if err != nil {
		return fmt.Errorf("read the engine's builds: %w", err)
	}
	for _, sys := range systems {
		files, err := os.ReadDir(filepath.Join(from, sys.Name()))
		if err != nil {
			return fmt.Errorf("read the engine's build of %s: %w", sys.Name(), err)
		}
		for _, f := range files {
			if err := giveFile(filepath.Join(from, sys.Name(), f.Name()), filepath.Join(to, sys.Name(), f.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// giveFile copies the file src to dst, keeping its mode (a binary stays executable).
func giveFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("stat the engine's build: %w", err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read the engine's build: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return fmt.Errorf("make the engine folder: %w", err)
	}
	if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
		return fmt.Errorf("write the engine's build: %w", err)
	}
	return nil
}
