package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// takeGenerator is the program that writes Go that hand-written code imports.
const takeGenerator = "cmd/gragas-generate"

// generatorFolders hold the generator itself, which the ref may have changed.
func generatorFolders() []string { return []string{"internal/dev/generate", takeGenerator} }

// generateFromHead runs, on the merged tree, a generator built from HEAD's tree.
// The ref's generated Go can lack a type only the branch has, and then no program
// of the merged tree compiles, the generator that would write the type back among
// them. HEAD is the same on a second call. The generator's own folders are first
// the merged index's, which knows what both sides' schemas hold, then HEAD's. When
// neither runs that is said and left to task gen.
func (t *taker) generateFromHead(ctx context.Context) (err error) {
	if _, held, err := t.blob(ctx, t.ours, takeGenerator+"/main.go"); err != nil || !held {
		return err
	}
	dir, err := os.MkdirTemp("", "gragas-take-*")
	if err != nil {
		return fmt.Errorf("temp folder: %w", err)
	}
	defer func() { err = errors.Join(err, removeTree(dir)) }()
	// An index of its own, so the open merge's is not touched.
	head := append(slices.Clone(t.environ), "GIT_INDEX_FILE="+filepath.Join(dir, "index"))
	tree := filepath.Join(dir, "tree")
	out := "--prefix=" + filepath.ToSlash(tree) + "/"
	if _, err := t.step(ctx, progRun{name: "git", args: []string{"-C", t.root, "read-tree", t.ours}, env: head}); err != nil {
		return err
	}
	if _, err := t.step(ctx, progRun{name: "git", args: []string{"-C", t.root, "checkout-index", "-a", out}, env: head}); err != nil {
		return err
	}
	program := filepath.Join(dir, "generate.exe")
	var failed error
	for _, env := range [][]string{t.environ, head} {
		if err := t.putFolders(ctx, env, tree, out); err != nil {
			return err
		}
		if _, failed = t.step(ctx, progRun{name: "go", dir: tree, args: []string{"build", "-trimpath", "-buildvcs=false", "-o", program, "./" + takeGenerator}, env: t.environ}); failed != nil {
			continue
		}
		if _, failed = t.step(ctx, progRun{name: program, args: []string{"-C", t.root}, env: t.environ}); failed == nil {
			break
		}
	}
	if failed != nil {
		t.out.Text("HEAD's " + takeGenerator + " did not run, task gen goes on without it: " + failed.Error() + "\n")
		return nil
	}
	// What it removes as left over can be a file the ref's generator makes.
	gone, err := t.names(ctx, "diff", "--name-only", "--diff-filter=D", "--no-renames", "-z")
	if err != nil || len(gone) == 0 {
		return err
	}
	return t.do(ctx, append([]string{"checkout", "-q", "--"}, gone...)...)
}

// putFolders makes the generator's folders of tree those of the index env names.
func (t *taker) putFolders(ctx context.Context, env []string, tree, prefix string) error {
	for _, folder := range generatorFolders() {
		if err := removeTree(filepath.Join(tree, filepath.FromSlash(folder))); err != nil {
			return err
		}
	}
	listed, err := t.step(ctx, progRun{name: "git", args: append([]string{"-C", t.root, "ls-files", "-z", "--"}, generatorFolders()...), env: env})
	if err != nil || len(listed) == 0 {
		return err
	}
	_, err = t.step(ctx, progRun{name: "git", args: []string{"-C", t.root, "checkout-index", prefix, "-z", "--stdin"}, env: env, stdin: bytes.NewReader(listed)})
	return err
}

// step runs one program to its end; an exit other than 0 is an error that holds
// what it wrote to stderr.
func (t *taker) step(ctx context.Context, p progRun) ([]byte, error) {
	p.timeout = takeTimeout
	res, err := p.do(ctx)
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("%s: %s: %s: %w", p.name, exitWords(res.Code), bytes.TrimSpace(res.Stderr), errTake)
	}
	return res.Stdout, err
}
