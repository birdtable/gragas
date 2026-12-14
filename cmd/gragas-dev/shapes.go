package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

// shapesText is one text the push check reads: where it comes from, and the text. The place names a commit by
// its short hash, a branch or the pull request title; it never holds a value read from the text.
type shapesText struct {
	Place string `json:"place"`
	Text  string `json:"text"`
}

// shapesGather turns what a push carries into the texts to read: each commit's whole message past the base (log is
// git log --format=%H%x00%B%x01, so a message may hold any line), each pushed branch name and the pull request
// title when one is set. It reads no diff: the files of a push are read by the leak tier's other members, and
// what this holds is the text a diff does not carry.
func shapesGather(log string, branches []string, title string) ([]shapesText, error) {
	var out []shapesText
	for rec := range strings.SplitSeq(log, "\x01") {
		rec = strings.TrimLeft(rec, "\n")
		if rec == "" {
			continue
		}
		hash, msg, ok := strings.Cut(rec, "\x00")
		if !ok || len(hash) < 7 {
			return nil, errors.New("a line of git log is not a commit and its message")
		}
		out = append(out, shapesText{Place: "commit " + hash[:7] + " message", Text: msg})
	}
	for _, b := range branches {
		if b != "" {
			out = append(out, shapesText{Place: "branch name", Text: b})
		}
	}
	if title != "" {
		out = append(out, shapesText{Place: "pull request title", Text: title})
	}
	return out, nil
}

// runShapes is `shapes --out file [--base ref] [--branch name]... [-C dir]`: it writes what the diff does not carry
// as JSON, a list of {place, text}: the commit messages past the base, the pushed branch names (the checked-out one
// and each --branch) and the pull request title (PR_TITLE). It judges nothing and prints no text.
func runShapes(ctx context.Context, environ, args []string, _, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("shapes", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository the push is read from")
	base := fl.String("base", "refs/remotes/origin/main", "the ref the pushed commits are counted from")
	outFile := fl.String("out", "", "write the texts as JSON to this file")
	check := fl.Bool("check", false, "read the texts with gate/public-text/check.mjs, run by the pinned node, and end with its exit")
	tools := fl.String("tools", ".tools/bin", "the folder of the pinned node (with --check)")
	var branches []string
	fl.Func("branch", "a pushed branch name, besides the checked-out one (repeatable)", func(s string) error {
		branches = append(branches, s)
		return nil
	})
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		return exitUsage
	}
	if *base == "" {
		talk.Text("shapes: --base is empty: the commits of the push cannot be told" + "\n")
		return exitUsage
	}
	if _, err := secretsGit(ctx, environ, *dir, "rev-parse", "--verify", "--quiet", *base+"^{commit}"); err != nil {
		talk.Text(fmt.Sprintf("shapes: the base %s is no commit, so no message was read: this check is red without it\n", *base))
		return exitFailed
	}
	log, err := secretsGit(ctx, environ, *dir, "log", "--format=%H%x00%B%x01", *base+"..HEAD")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: git log of the push failed, so no message was read: %v\n", err))
		return exitFailed
	}
	if head, err := secretsGit(ctx, environ, *dir, "symbolic-ref", "--short", "-q", "HEAD"); err == nil && head != "" {
		branches = append([]string{head}, branches...)
	}
	title := ""
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "PR_TITLE="); ok {
			title = v
		}
	}
	texts, err := shapesGather(log, branches, title)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	if len(texts) == 0 {
		talk.Text("shapes: the push holds no commit, branch or title to read: this check is red, since nothing was read" + "\n")
		return exitFailed
	}
	if *check == (*outFile != "") {
		talk.Text("shapes: give --out file or --check, one of the two\n")
		return exitUsage
	}
	if *check {
		return shapesCheck(ctx, environ, *dir, *tools, texts, stderr)
	}
	if err := os.WriteFile(*outFile, shapesJSON(texts), 0o600); err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	return exitDone
}

// shapesJSON writes texts as a JSON list of {place, text}: quotes, backslashes and controls escaped, bytes that
// are no UTF-8 as U+FFFD, so what the reader parses is the text it was given and no file is ever unreadable.
func shapesJSON(texts []shapesText) []byte {
	var b strings.Builder
	str := func(s string) {
		b.WriteByte('"')
		for _, r := range s {
			switch {
			case r == '"' || r == '\\':
				b.WriteByte('\\')
				b.WriteRune(r)
			case r < 0x20:
				fmt.Fprintf(&b, "\\u%04x", r)
			default:
				b.WriteRune(r)
			}
		}
		b.WriteByte('"')
	}
	b.WriteByte('[')
	for i, t := range texts {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"place":`)
		str(t.Place)
		b.WriteString(`,"text":`)
		str(t.Text)
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return []byte(b.String())
}

// shapesCheck writes texts to a private temp file, runs the pinned node on gate/public-text/check.mjs in texts mode
// over it and removes the file. Node is the tools folder's alone, as runPnpm finds it, never PATH's. The reader
// names each hit by place, line and class and never prints the matched text; its exit is this one's, with a
// failed run, a usage error and a hit all red.
func shapesCheck(ctx context.Context, environ []string, dir, tools string, texts []shapesText, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	bin, err := filepath.Abs(tools)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	node, err := exec.LookPath(filepath.Join(bin, "node"))
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: no pinned node in %s: run task tools\n", tools))
		return exitFailed
	}
	tmp, err := os.MkdirTemp("", "shapes-")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	defer func() {
		if rerr := os.RemoveAll(tmp); rerr != nil {
			talk.Text(fmt.Sprintf("shapes: the temp folder was not removed: %v\n", rerr))
		}
	}()
	file := filepath.Join(tmp, "texts.json")
	if err := os.WriteFile(file, shapesJSON(texts), 0o600); err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	args := []string{"gate/public-text/check.mjs", "--patterns", "gate/public-text/patterns.json", "--texts", file}
	res, err := progRun{name: node, dir: dir, args: args, env: environ, timeout: outputTimeout, stdout: stderr, stderr: stderr}.do(ctx)
	code, why := taskEnd(res.Code, err)
	if why != "" {
		talk.Text("shapes: node " + why + "\n")
	}
	if code != exitDone {
		talk.Text("shapes: a commit message, branch name or pull request title holds a shape the public text refuses, or the check did not run\n")
		if code < exitFailed {
			code = exitFailed
		}
	}
	return code
}
