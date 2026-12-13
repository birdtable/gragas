package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/digest"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
)

// publicTextFiles are the files of birdtable/ci's public-text/ folder kept as byte copies under gate/public-text.
func publicTextFiles() []string { return []string{"patterns.json", "check.mjs"} }

// publicTextCall is the ci commit .github/workflows/public-text.yml calls.
func publicTextCall() *regexp.Regexp {
	return regexp.MustCompile(`birdtable/ci/\.github/workflows/public-text\.yml@([0-9a-f]{40})\b`)
}

// publicTextFetch answers the bytes of one file of ci's public-text/ folder at sha.
type publicTextFetch func(ctx context.Context, sha, name string) ([]byte, error)

// ghFetch is publicTextFetch through gh: its exit is read.
func ghFetch(environ []string) publicTextFetch {
	return func(ctx context.Context, sha, name string) ([]byte, error) {
		res, err := progRun{name: "gh", args: []string{"api", "repos/birdtable/ci/contents/public-text/" + name + "?ref=" + sha, "-H", "Accept: application/vnd.github.raw"}, env: environ, timeout: outputTimeout}.do(ctx)
		if err != nil {
			return nil, err
		}
		if res.Code != 0 {
			return nil, errors.New("gh " + exitWords(res.Code))
		}
		return res.Stdout, nil
	}
}

// publicTextPin is the text of gate/public-text/pin: the commit and the digest of each copy.
func publicTextPin(sha string, copies map[string][]byte) []byte {
	var b strings.Builder
	b.WriteString("# The birdtable/ci commit public-text.yml calls, and the digest of each byte copy of its public-text/ files here.\n")
	b.WriteString("# task public-text-patterns writes this file and the copies; nothing is edited by hand.\n")
	b.WriteString("sha " + sha + "\n")
	for _, name := range publicTextFiles() {
		b.WriteString(name + " " + digest.Prefix + digest.Hex(copies[name]) + "\n")
	}
	return []byte(b.String())
}

// runPublicTextPatterns is `public-text-patterns [--apply] [-C dir]`: it fetches ci's public-text files at the
// commit .github/workflows/public-text.yml calls and, with --apply, writes the copies and then the pin under
// gate/public-text, each through Writer.Replace. Both files are fetched, and none is empty, before anything is
// written; a fetch that fails leaves every copy and the pin as they were and the run red. Without --apply it
// writes nothing and ends on the line to run.
func runPublicTextPatterns(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	return publicTextRun(ctx, ghFetch(environ), args, stdout, stderr)
}

func publicTextRun(ctx context.Context, fetch publicTextFetch, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	out := &say.Speaker{W: stdout}
	fl := flag.NewFlagSet("public-text-patterns", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding gate/public-text")
	apply := fl.Bool("apply", false, "write the copies and the pin")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		return exitUsage
	}
	workflow, err := os.ReadFile(filepath.Join(*dir, ".github", "workflows", "public-text.yml"))
	if err != nil {
		talk.Text(fmt.Sprintf("public-text-patterns: %v\n", err))
		return exitFailed
	}
	called := publicTextCall().FindSubmatch(workflow)
	if called == nil {
		talk.Text("public-text-patterns: public-text.yml calls no ci commit\n")
		return exitFailed
	}
	sha := string(called[1])
	copies := map[string][]byte{}
	for _, name := range publicTextFiles() {
		b, err := fetch(ctx, sha, name)
		if err == nil && len(b) == 0 {
			err = errors.New("the answer is empty")
		}
		if err != nil {
			talk.Text(fmt.Sprintf("public-text-patterns: fetching %s failed, the copies and the pin are unchanged: %v\n", name, err))
			return exitFailed
		}
		copies[name] = b
	}
	if !*apply {
		out.Text("public-text-patterns: ci " + sha + " holds " + strings.Join(publicTextFiles(), " and ") + "; to write the copies and the pin, run it again with --apply\n")
		return exitDone
	}
	if err := publicTextWrite(*dir, sha, copies); err != nil {
		talk.Text(fmt.Sprintf("public-text-patterns: %v\n", err))
		return exitFailed
	}
	out.Text("public-text-patterns: wrote " + strings.Join(publicTextFiles(), ", ") + " and the pin at ci " + sha + "\n")
	return exitDone
}

// publicTextWrite writes the copies and then the pin under gate/public-text of root, through Writer.Replace.
func publicTextWrite(root, sha string, copies map[string][]byte) (err error) {
	tree := &hostfs.Tree{}
	defer func() { err = errors.Join(err, tree.Close()) }()
	dst, err := tree.Open(root)
	if err != nil {
		return fmt.Errorf("open %s: %w", root, err)
	}
	w := hostfs.Writer{Tree: tree}
	for _, name := range publicTextFiles() {
		if err := w.Replace(dst, "gate/public-text/"+name, copies[name]); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	if err := w.Replace(dst, "gate/public-text/pin", publicTextPin(sha, copies)); err != nil {
		return fmt.Errorf("write the pin: %w", err)
	}
	return nil
}
