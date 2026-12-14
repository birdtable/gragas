package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/dev/say"
)

// shapesText is one text the push check reads: where it comes from, and the text. The place names a commit by
// its short hash, or a branch; it never holds a value read from the text.
type shapesText struct {
	Place string `json:"place"`
	Text  string `json:"text"`
}

// shapesGather turns what a push carries into the texts to read: each commit's whole message past the base (log is
// git log --format=%H%x00%B%x01, so a message may hold any line), and each pushed branch name. It reads no diff: the files of a push are read by the leak tier's other members, and
// what this holds is the text a diff does not carry (shapesCheck reads each commit's added lines on its own).
func shapesGather(log string, branches []string) ([]shapesText, error) {
	var out []shapesText
	seen := map[string]bool{}
	for rec := range strings.SplitSeq(log, "\x01") {
		rec = strings.TrimLeft(rec, "\n")
		if rec == "" {
			continue
		}
		hash, msg, ok := strings.Cut(rec, "\x00")
		if !ok || len(hash) < 7 {
			return nil, errors.New("a line of git log is not a commit and its message")
		}
		if seen[hash] {
			continue
		}
		seen[hash] = true
		if tag, ok := strings.CutPrefix(hash, "tag "); ok && len(tag) >= 7 {
			out = append(out, shapesText{Place: "tag " + tag[:7] + " message", Text: msg})
			continue
		}
		out = append(out, shapesText{Place: "commit " + hash[:7] + " message", Text: msg})
	}
	for _, b := range branches {
		if b != "" {
			out = append(out, shapesText{Place: "branch name", Text: b})
		}
	}
	return out, nil
}

// runShapes is `shapes --out file [--base ref] [--branch name]... [-C dir]`: it writes what the diff does not carry
// as JSON, a list of {place, text}: the commit messages past the base, the pushed branch names (the checked-out one
// and each --branch) and nothing else: a pull request's title is public-text.yml's to read, ci's one implementation. It judges nothing and prints no text.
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
	baseSha, err := secretsGit(ctx, environ, *dir, "rev-parse", "--verify", "--quiet", *base+"^{commit}")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: the base %s is no commit, so no message was read: this check is red without it\n", *base))
		return exitFailed
	}
	log, err := secretsGit(ctx, environ, *dir, "log", "--format=%H%x00%B%x01", *base+"..HEAD")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: git log of the push failed, so no message was read: %v\n", err))
		return exitFailed
	}
	// A pushed ref whose commit is not HEAD still runs this task when its tree is HEAD's, so its own messages are read
	// too: base..<local sha> for each such entry (git pushes only commits it holds, so a sha this clone lacks is no push and is skipped).
	more, err := shapesPushedLog(ctx, environ, *dir, *base)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v, so no message was read\n", err))
		return exitFailed
	}
	log += more
	if head, err := secretsGit(ctx, environ, *dir, "symbolic-ref", "--short", "-q", "HEAD"); err == nil && head != "" {
		branches = append([]string{head}, branches...)
	}
	pushed, err := shapesPushedRefs(environ)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	texts, err := shapesGather(log, branches)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	texts = append(texts, pushed...)
	// A detached HEAD at the base, or behind it (a nightly run checks out main's head by its sha, and main may have taken a
	// landing since the job fetched), holds no commit past the base, no branch and no pushed ref: nothing is published, so
	// nothing is read and the check passes (--check alone). An ancestor test holds both, as a commit is its own ancestor.
	if _, err := secretsGit(ctx, environ, *dir, "merge-base", "--is-ancestor", "HEAD", strings.TrimSpace(baseSha)); *check && len(texts) == 0 && err == nil {
		return exitDone
	}
	if len(texts) == 0 {
		talk.Text("shapes: the push holds no commit or branch to read: this check is red, since nothing was read" + "\n")
		return exitFailed
	}
	if *check == (*outFile != "") {
		talk.Text("shapes: give --out file or --check, one of the two\n")
		return exitUsage
	}
	if *check {
		return shapesCheck(ctx, environ, shapesPush{dir: *dir, tools: *tools, base: strings.TrimSpace(baseSha)}, texts, stderr)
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

// shapesPush is where a push is read: the repository, the folder of the pinned node and the sha its range starts at.
type shapesPush struct{ dir, tools, base string }

// shapesCheck writes texts to a private temp file, runs the pinned node on gate/public-text/check.mjs in texts mode
// over it and removes the file. Node is the tools folder's alone, as runPnpm finds it, never PATH's. The reader
// names each hit by place, line and class and never prints the matched text; its exit is this one's, with a
// failed run, a usage error and a hit all red.
func shapesCheck(ctx context.Context, environ []string, push shapesPush, texts []shapesText, stderr io.Writer) int {
	dir, tools, baseSha := push.dir, push.tools, push.base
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
	// Two runs of the one reader, both always made so each reports: the texts, then the repository's own mode over
	// the pushed range, which reads the lines each commit's patch adds (a line a later commit removes is still
	// public on the commit that added it) and the head diff. The repository mode is given the range and no branch,
	// title or body (the texts hold the branch), no names list and no gitleaks (the leak step reads both).
	headSha, err := secretsGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: HEAD is no commit, so no added line was read: %v\n", err))
		return exitFailed
	}
	head := strings.TrimSpace(headSha)
	// The reader decides what it is from its environment (Actions' variables make it fetch a pull request's revisions
	// and read its event file), so both runs get the caller's environment without those names, and the range is given
	// by BASE_SHA and HEAD_SHA alone.
	readEnv := shapesReaderEnv(environ)
	repoEnv := append(slices.Clone(readEnv), "BASE_SHA="+shapesNewSince(ctx, environ, dir, head, baseSha), "HEAD_SHA="+head)
	code := shapesReader(ctx, node, dir, readEnv, stderr, "--texts", file)
	if c := shapesReader(ctx, node, dir, repoEnv, stderr, "--repo", "."); c > code {
		code = c
	}
	if code != exitDone {
		talk.Text("shapes: a commit message, branch name or added line holds a shape the public text refuses, or the check did not run\n")
	}
	return code
}

// shapesReaderEnv is environ without the names check.mjs reads to decide what it is: every GITHUB_ name (Actions, the
// event file, the token), the PR_ names and BASE_SHA and HEAD_SHA, which shapesCheck sets itself.
func shapesReaderEnv(environ []string) []string {
	var out []string
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		// Compared in upper case everywhere: a name may be held without case, and node reads it so.
		name = strings.ToUpper(name)
		if strings.HasPrefix(name, "GITHUB_") || strings.HasPrefix(name, "PR_") || name == "BASE_SHA" || name == "HEAD_SHA" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// shapesReader runs check.mjs once, with the pinned patterns and the given mode's flag and value (mode), and returns its
// exit as the gate reads it: a failed run, a usage error and a hit are each red.
func shapesReader(ctx context.Context, node, dir string, env []string, stderr io.Writer, mode ...string) int {
	talk := &say.Speaker{W: stderr}
	args := []string{"gate/public-text/check.mjs", "--patterns", "gate/public-text/patterns.json"}
	args = append(args, mode...)
	res, err := progRun{name: node, dir: dir, args: args, env: env, timeout: outputTimeout, stdout: stderr, stderr: stderr}.do(ctx)
	code, why := taskEnd(res.Code, err)
	if why != "" {
		talk.Text("shapes: node " + why + "\n")
	}
	if code != exitDone && code < exitFailed {
		code = exitFailed
	}
	return code
}

// shapesRefsVar is the variable hatch hook pre-push gives the task: the refs the push publishes, as
// <local sha>:<remote sha>:<remote ref name> entries joined by commas, the name as lower-case hex of its bytes.
// The hook is the one reader of git's stdin; this reads what it hands on, and never git's lines itself.
const shapesRefsVar = "HATCH_HOOK_REFS"

// shapesPushedRefs turns the hook's refs into one text each, placed "pushed ref name": a push may name any remote ref
// (git push origin HEAD:<name>), whatever the checked-out branch is called. A run without the variable (by hand)
// reads none; an entry that is not three fields with a hex name of valid UTF-8 is an error, so a push the check
// cannot read is red.
func shapesPushedRefs(environ []string) ([]shapesText, error) {
	var raw string
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, shapesRefsVar+"="); ok {
			raw = v
		}
	}
	var out []shapesText
	for entry := range strings.SplitSeq(raw, ",") {
		if entry == "" {
			continue
		}
		f := strings.Split(entry, ":")
		if len(f) != 3 {
			return nil, errors.New(shapesRefsVar + " holds an entry that is not <local sha>:<remote sha>:<name>")
		}
		if !shapesFullSha(f[0]) || !shapesFullSha(f[1]) {
			return nil, errors.New(shapesRefsVar + " holds an entry whose sha is not 40 or 64 lower-case hex")
		}
		name, err := hex.DecodeString(f[2])
		if err != nil || f[2] != hex.EncodeToString(name) || len(name) == 0 || !utf8.Valid(name) || slices.Contains(name, 0) {
			return nil, errors.New(shapesRefsVar + " holds a ref name that is not lower-case hex of a non-empty UTF-8 name")
		}
		out = append(out, shapesText{Place: "pushed ref name", Text: string(name)})
	}
	return out, nil
}

// shapesPushedLog is the git-log form (shapesGather's) of what each pushed local sha adds past the base: the messages of its
// commits, and for an annotated tag its own message, the part of the tag object after its headers, which a push publishes too.
func shapesPushedLog(ctx context.Context, environ []string, dir, base string) (string, error) {
	var log strings.Builder
	for _, local := range shapesPushedLocals(environ) {
		if _, err := secretsGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", local+"^{commit}"); err != nil {
			continue
		}
		more, err := secretsGit(ctx, environ, dir, "log", "--format=%H%x00%B%x01", base+".."+local)
		if err != nil {
			return "", fmt.Errorf("git log of a pushed commit failed: %w", err)
		}
		log.WriteString("\x01" + more)
		if kind, err := secretsGit(ctx, environ, dir, "cat-file", "-t", local); err == nil && kind == "tag" {
			obj, err := secretsGit(ctx, environ, dir, "cat-file", "tag", local)
			if err != nil {
				return "", fmt.Errorf("reading a pushed tag failed: %w", err)
			}
			_, msg, _ := strings.Cut(obj, "\n\n")
			log.WriteString("\x01tag " + local + "\x00" + msg)
		}
	}
	return log.String(), nil
}

// shapesPushedLocals is the local shas of the hook's entries, each once. The entries are read by shapesPushedRefs
// first, so each is well formed; a run without the variable has none.
func shapesPushedLocals(environ []string) []string {
	var out []string
	for _, kv := range environ {
		raw, ok := strings.CutPrefix(kv, shapesRefsVar+"=")
		if !ok {
			continue
		}
		for entry := range strings.SplitSeq(raw, ",") {
			if f := strings.Split(entry, ":"); len(f) == 3 && shapesFullSha(f[0]) && !slices.Contains(out, f[0]) {
				out = append(out, f[0])
			}
		}
	}
	return out
}

// shapesFullSha is a whole object id: 40 or 64 lower-case hex digits, all zeros (a ref the remote does not hold) included.
func shapesFullSha(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// shapesNewSince is the sha the added lines are read from: what the push newly publishes. It is the first remote sha
// of a pushed ref whose local sha is head that this clone holds (the HATCH_HOOK_REFS entries, read by
// shapesPushedRefs first, so each is well formed): the commits up to it are on the remote and public already, and a
// push is not refused for them. A new ref (an all-zero remote sha), a run with no entry for head and a run with no
// held remote sha read from base, the origin/main sha, which is stricter. So does a push whose range past the remote
// sha holds commits of the base's own history (the branch merged origin/main): the reader's range is one sha to head
// and cannot leave those out, and what the branch adds over main was read when it was first pushed.
func shapesNewSince(ctx context.Context, environ []string, dir, head, base string) string {
	var raw string
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, shapesRefsVar+"="); ok {
			raw = v
		}
	}
	since := ""
	for entry := range strings.SplitSeq(raw, ",") {
		f := strings.Split(entry, ":")
		if len(f) != 3 || f[0] != head {
			continue
		}
		if strings.Trim(f[1], "0") == "" {
			return base
		}
		if since == "" {
			if sha, err := secretsGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", f[1]+"^{commit}"); err == nil {
				since = strings.TrimSpace(sha)
			}
		}
	}
	if since == "" {
		return base
	}
	// Every merge base of head and base must be at or before since, or since..head holds commits of the base's history.
	bases, err := secretsGit(ctx, environ, dir, "merge-base", "--all", base, head)
	if err != nil || bases == "" {
		return base
	}
	for mb := range strings.FieldsSeq(bases) {
		if _, err := secretsGit(ctx, environ, dir, "merge-base", "--is-ancestor", mb, since); err != nil {
			return base
		}
	}
	return since
}
