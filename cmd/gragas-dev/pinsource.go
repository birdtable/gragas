package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/dev/pinned"
)

// sourceEntries caps the files of a source tree, as a release's own are; its
// bytes are capped by runOutput, past which git is ended.
const sourceEntries = 20_000

// cacheGit runs program on the cache repository the fetch left beside the
// release rel, with stdin, and answers what it printed.
func cacheGit(ctx context.Context, program string, environ []string, rel pinned.Release, stdin []byte, args ...string) ([]byte, error) {
	repo := filepath.Dir(rel.Dir) + ".git"
	res, err := progRun{
		name: program, dir: filepath.Dir(rel.Dir),
		args: append([]string{"--git-dir=" + repo, "--no-replace-objects"}, args...),
		// a hook's GIT_ variables would name other objects than the cache's
		env:     slices.DeleteFunc(slices.Clone(environ), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") }),
		stdin:   bytes.NewReader(stdin),
		timeout: time.Minute,
	}.do(ctx)
	if err != nil {
		return nil, fmt.Errorf("git %s in %s: %w", args[0], repo, err)
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("git %s in %s: exit %d: %s", args[0], repo, res.Code, strings.TrimSpace(string(res.Stderr)))
	}
	return res.Stdout, nil
}

// holdCommit holds the pinned release's tag, as the cache has it, to the line
// of pinned.CommitFile: a tag that points elsewhere, a missing line and a
// short name are all refused.
func holdCommit(ctx context.Context, program string, environ []string, rel pinned.Release) error {
	tag := "v" + rel.Pin.Version
	out, err := cacheGit(ctx, program, environ, rel, nil, "rev-parse", "--verify", "--end-of-options", "refs/tags/"+tag+"^{commit}")
	if err != nil {
		return err
	}
	if got := strings.TrimSpace(string(out)); got != rel.Commit {
		return fmt.Errorf("%s names the commit %q and the tag %s points at %s: a moved tag is not read, and a new pin changes the line with the version", pinned.CommitFile, rel.Commit, tag, got)
	}
	return nil
}

// placeSource puts the source tree of a built release at rel.SourceDir: the
// tree of the one parent of the commit rel.Commit, which holdCommit has held
// to the tag and which gragas release tag makes so. A commit with no parent or
// with two is refused. A release that is not built is its own source. A source
// tree already there that holds the sum it was placed with is left as it is,
// and any other is made again. Each file is written as git stores it, so no
// attribute of the tree leaves one out or changes it.
func placeSource(ctx context.Context, program string, environ []string, rel pinned.Release) (err error) {
	built, err := rel.Built()
	if err != nil {
		return fmt.Errorf("read the release: %w", err)
	}
	if !built {
		return nil
	}
	// a tree that is not the one placed is made again
	if _, err := rel.Source(); err == nil {
		return nil
	}
	commit := rel.Commit
	git := func(stdin []byte, args ...string) ([]byte, error) {
		return cacheGit(ctx, program, environ, rel, stdin, args...)
	}
	out, err := git(nil, "rev-list", "--parents", "--max-count=1", commit, "--")
	if err != nil {
		return err
	}
	ids := strings.Fields(string(out))
	if len(ids) != 2 {
		return fmt.Errorf("the commit %s of release %s has %d parents, and a built release's has exactly one, its source", commit, rel.Pin.Version, len(ids)-1)
	}
	listing, err := git(nil, "ls-tree", "-r", "-z", "--full-tree", ids[1])
	if err != nil {
		return err
	}
	var names []string
	var want bytes.Buffer
	for line := range strings.SplitSeq(strings.TrimSuffix(string(listing), "\x00"), "\x00") {
		head, name, ok := strings.Cut(line, "\t")
		f := strings.Fields(head)
		if !ok || len(f) != 3 || (f[0] != "100644" && f[0] != "100755") {
			return fmt.Errorf("the source %s holds %q, which is no plain file", ids[1], line)
		}
		names = append(names, name)
		want.WriteString(f[2] + "\n")
	}
	if len(names) > sourceEntries {
		return fmt.Errorf("the source %s holds %d files, over %d", ids[1], len(names), sourceEntries)
	}
	blobs, err := git(want.Bytes(), "cat-file", "--batch")
	if err != nil {
		return err
	}
	return writeTree(rel, names, blobs)
}

// writeTree writes the files of blobs into rel.SourceDir, made anew, and then
// the file that says it is whole.
func writeTree(rel pinned.Release, names []string, blobs []byte) (err error) {
	dir := rel.SourceDir()
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return fmt.Errorf("make the folder of the source: %w", err)
	}
	// what a run that was cut short left
	if err := removeTree(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("make the folder of the source: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the folder of the source: %w", err)
	}
	if err := errors.Join(writeBlobs(root, names, blobs), root.Close()); err != nil {
		return fmt.Errorf("write the source %s: %w", dir, err)
	}
	sum, err := rel.SourceSum()
	if err != nil {
		return fmt.Errorf("mark the source whole: %w", err)
	}
	if err := os.WriteFile(rel.SourceWhole(), []byte(sum), 0o600); err != nil {
		return fmt.Errorf("mark the source whole: %w", err)
	}
	return nil
}

// writeBlobs writes below root the files names, from what cat-file --batch
// printed for them in that order. No name leads out of root.
func writeBlobs(root *os.Root, names []string, batch []byte) error {
	r := bufio.NewReader(bytes.NewReader(batch))
	for _, name := range names {
		head, err := r.ReadString('\n')
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		f := strings.Fields(head)
		if len(f) != 3 || f[1] != "blob" {
			return fmt.Errorf("%s: git printed %q for it", name, head)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil || size < 0 || size > len(batch) {
			return fmt.Errorf("%s: git printed %q for it", name, head)
		}
		data := make([]byte, size+1)
		if _, err := io.ReadFull(r, data); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		path := filepath.FromSlash(name)
		if err := root.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := root.WriteFile(path, data[:size], 0o600); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}
