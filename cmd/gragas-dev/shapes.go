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
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/birdtable/go-gitrun/gitenv"

	"github.com/birdtable/gragas/internal/dev/gate"
	"github.com/birdtable/gragas/internal/dev/say"
)

// shapesGitEnv is what every git of the check adds to its environment: no system or global config (go-gitrun's
// gitenv.NoGlobalConfig) and no replace objects, so what it reads is what the push sends.
func shapesGitEnv() []string {
	return append(gitenv.NoGlobalConfig(), "GIT_CONFIG_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1")
}

// shapesGit runs git with the words in dir under environ with shapesGitEnv, and returns its stdout trimmed.
func shapesGit(ctx context.Context, environ []string, dir string, words ...string) (string, error) {
	out, err := output(ctx, environ, dir, shapesGitEnv(), "git", words...)
	return strings.TrimSpace(string(out)), err
}

// shapesGitRevs is shapesGit for a command that reads revisions, with revs given on standard input (--stdin), one a
// line: the remote's refs are any number, and a command line is not (Windows takes 32,767 characters). A rev that is
// left out is written ^<sha>. Git reads them as it reads arguments, and a run that fails is an error as any other.
func shapesGitRevs(ctx context.Context, environ []string, dir string, revs []string, words ...string) (string, error) {
	out, err := outputOf(ctx, progRun{name: "git", dir: dir, args: append(words, "--stdin"), env: overVars(environ, shapesGitEnv()), stdin: strings.NewReader(strings.Join(slices.Concat(revs, []string{""}), "\n")), timeout: outputTimeout})
	return strings.TrimSpace(string(out)), err
}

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
	remote := fl.String("remote", "origin", "the remote whose refs the push is counted against (git ls-remote of it)")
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
	pushed, err := shapesPushed(ctx, environ, *dir)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	baseSha, err := shapesGit(ctx, environ, *dir, "rev-parse", "--verify", "--quiet", *base+"^{commit}")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: the base %s is no commit, so no message was read: this check is red without it\n", *base))
		return exitFailed
	}
	// symbolic-ref ends 1 on a detached HEAD, which has no branch.
	head, err := shapesGit(ctx, environ, *dir, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		head = ""
	}
	// A detached HEAD with no pushed ref is no push: a run's checkout of a commit by its sha. In a run dispatched on a
	// branch the remote holds that branch's commits already, so leaving out what it holds would read nothing: they are
	// read from the base.
	not := []string{"^" + baseSha}
	if head != "" || len(shapesPushedLocals(environ)) > 0 {
		if not, err = shapesPublished(ctx, environ, stderr, *dir, *remote, baseSha); err != nil {
			talk.Text(fmt.Sprintf("shapes: %v, so no message was read\n", err))
			return exitFailed
		}
	}
	log, err := shapesGitRevs(ctx, environ, *dir, not, "log", "--format=%H%x00%B%x01", "HEAD")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: git log of the push failed, so no message was read: %v\n", err))
		return exitFailed
	}
	tags, err := shapesPushedTags(ctx, environ, *dir)
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: %v, so no message was read\n", err))
		return exitFailed
	}
	log += tags
	if head != "" {
		branches = append([]string{head}, branches...)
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
	if _, err := shapesGit(ctx, environ, *dir, "merge-base", "--is-ancestor", "HEAD", strings.TrimSpace(baseSha)); *check && len(texts) == 0 && err == nil {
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
		return shapesJudge(ctx, environ, shapesPush{dir: *dir, remote: *remote, tools: *tools, not: not}, texts, stderr)
	}
	if err := os.WriteFile(*outFile, shapesJSON(texts), 0o600); err != nil {
		talk.Text(fmt.Sprintf("shapes: %v\n", err))
		return exitFailed
	}
	return exitDone
}

// shapesJudge is --check: the seeds of the tree's fuzz targets and the push's
// texts, both read whatever the other says, so one push shows both.
func shapesJudge(ctx context.Context, environ []string, push shapesPush, texts []shapesText, stderr io.Writer) int {
	seeds := shapesSeeds(push.dir, &say.Speaker{W: stderr})
	if code := shapesCheck(ctx, environ, push, texts, stderr); code != exitDone {
		return code
	}
	return seeds
}

// shapesSeeds names each fuzz target of the tree at dir that has no checked-in
// seed: the one check of the push that reads the tree, since a missing seed is
// otherwise found by the full run alone (gate.FuzzTargets, which the tree's own
// test holds it to).
func shapesSeeds(dir string, talk *say.Speaker) int {
	_, problems := gate.FuzzTargets(os.DirFS(dir))
	for _, p := range problems {
		talk.Text("shapes: " + p + "\n")
	}
	if len(problems) > 0 {
		return exitFailed
	}
	return exitDone
}

// shapesJSON writes texts as a JSON list of {place, text}: quotes, backslashes and controls escaped, bytes that
// are no UTF-8 as U+FFFD, so what the reader parses is the text it was given and no file is ever unreadable.
func shapesJSON(texts []shapesText) []byte {
	str := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if r < 0x20 || r == '"' || r == '\\' {
				fmt.Fprintf(&b, "\\u%04x", r)
			} else {
				b.WriteRune(r)
			}
		}
		return `"` + b.String() + `"`
	}
	list := make([]string, len(texts))
	for i, t := range texts {
		list[i] = `{"place":` + str(t.Place) + `,"text":` + str(t.Text) + "}"
	}
	return []byte("[" + strings.Join(list, ",") + "]")
}

// shapesExceptions is the pinned copy of the recorded exceptions, from the repository's root: a file of one
// repository at one sha256 whose added lines check.mjs does not read.
const shapesExceptions = "gate/public-text/exceptions.json"

// shapesGitHubURL takes the owner/name from a url of a GitHub repository, in the forms git pushes to.
var shapesGitHubURL = regexp.MustCompile(`^(?:https://(?:[^/@]*@)?github\.com/|ssh://git@github\.com/|git@github\.com:)([\w.-]+/[\w.-]+?)(?:\.git)?/?$`)

// shapesRepoName is the owner/name of the repository the remote is pushed to, or "" when its push url names none:
// another host, a path, more than one url or no such remote. With no name no exception applies.
func shapesRepoName(ctx context.Context, environ []string, dir, remote string) string {
	url, err := shapesGit(ctx, environ, dir, "remote", "get-url", "--push", "--all", remote)
	if err != nil {
		return ""
	}
	if m := shapesGitHubURL.FindStringSubmatch(url); m != nil {
		return m[1]
	}
	return ""
}

// shapesPush is where a push is read: the repository, the remote it goes to, the folder of the pinned node and the
// rev-list lines that leave out what is public already (shapesPublished).
type shapesPush struct {
	dir, remote, tools string
	not                []string
}

// shapesCheck writes texts to a private temp file, runs the pinned node on gate/public-text/check.mjs in texts mode
// over it and removes the file. Node is the tools folder's alone, as runPnpm finds it, never PATH's. The reader
// names each hit by place, line and class and never prints the matched text; its exit is this one's, with a
// failed run, a usage error and a hit all red.
func shapesCheck(ctx context.Context, environ []string, push shapesPush, texts []shapesText, stderr io.Writer) int {
	dir, tools := push.dir, push.tools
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
		if rerr := removeTree(tmp); rerr != nil {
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
	head, err := shapesGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		talk.Text(fmt.Sprintf("shapes: HEAD is no commit, so no added line was read: %v\n", err))
		return exitFailed
	}
	// The reader decides what it is from its environment (Actions' variables make it fetch a pull request's revisions
	// and read its event file), so both runs get the caller's environment without those names, and the range is given
	// by BASE_SHA and HEAD_SHA alone.
	readEnv := shapesReaderEnv(environ)
	code := shapesReader(ctx, node, dir, readEnv, stderr, "--texts", file)
	if c := shapesPatches(ctx, environ, push, shapesRead{node: node, head: head, env: readEnv}, stderr); c > code {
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
	return slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		// Compared in upper case everywhere: a name may be held without case, and node reads it so.
		name = strings.ToUpper(name)
		return strings.HasPrefix(name, "GITHUB_") || strings.HasPrefix(name, "PR_") || name == "BASE_SHA" || name == "HEAD_SHA"
	})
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

// shapesHookEntries is the entries of the hook's refs variable, the last one set, as a process reads it.
func shapesHookEntries(environ []string) []string {
	var raw string
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, shapesRefsVar+"="); ok {
			raw = v
		}
	}
	return strings.Split(raw, ",")
}

// shapesPushed is shapesPushedRefs for a push of HEAD. The added lines are read from HEAD's history alone, so a push of
// any other commit is an error, before anything is read.
func shapesPushed(ctx context.Context, environ []string, dir string) ([]shapesText, error) {
	out, err := shapesPushedRefs(environ)
	if err != nil {
		return nil, err
	}
	if other := shapesNotHead(ctx, environ, dir); other != "" {
		return nil, fmt.Errorf("the push sends a commit that is not HEAD, so nothing was read: run git switch --detach %s and push again", other)
	}
	return out, nil
}

// shapesPushedRefs turns the hook's refs into one text each, placed "pushed ref name": a push may name any remote ref
// (git push origin HEAD:<name>), whatever the checked-out branch is called. A run without the variable (by hand)
// reads none; an entry that is not three fields with a hex name of valid UTF-8 is an error, so a push the check
// cannot read is red.
func shapesPushedRefs(environ []string) ([]shapesText, error) {
	var out []shapesText
	for _, entry := range shapesHookEntries(environ) {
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

// shapesNotHead is the commit of the first pushed local sha that is not HEAD, or "" when there is none. An annotated tag
// counts by the commit it points at. A sha that is no commit of this clone is skipped: a deleted ref's all zeros, a
// tag of a tree or a blob, and one the clone lacks, which git cannot push.
func shapesNotHead(ctx context.Context, environ []string, dir string) string {
	// An unborn HEAD is "", which no pushed commit equals.
	head, err := shapesGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		head = ""
	}
	for _, local := range shapesPushedLocals(environ) {
		if commit, err := shapesGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", local+"^{commit}"); err == nil && commit != head {
			return commit
		}
	}
	return ""
}

// shapesPushedTags is the git-log form (shapesGather's) of each pushed annotated tag's own message, the part of the tag
// object after its headers, which a push publishes too. Its commit is HEAD (shapesNotHead), so HEAD's log holds the rest.
func shapesPushedTags(ctx context.Context, environ []string, dir string) (string, error) {
	var log strings.Builder
	for _, local := range shapesPushedLocals(environ) {
		if _, err := shapesGit(ctx, environ, dir, "rev-parse", "--verify", "--quiet", local+"^{commit}"); err != nil {
			continue
		}
		if kind, err := shapesGit(ctx, environ, dir, "cat-file", "-t", local); err == nil && kind == "tag" {
			obj, err := shapesGit(ctx, environ, dir, "cat-file", "tag", local)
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
	for _, entry := range shapesHookEntries(environ) {
		if f := strings.Split(entry, ":"); len(f) == 3 && shapesFullSha(f[0]) && !slices.Contains(out, f[0]) {
			out = append(out, f[0])
		}
	}
	return out
}

// shapesFullSha is a whole object id: 40 or 64 lower-case hex digits, all zeros (a ref the remote does not hold) included.
func shapesFullSha(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// shapesPublished is the rev-list lines (^<sha>, for shapesGitRevs) that leave out what the remote holds now, so a push
// is read for what it publishes and nothing else. "Held by the remote" means held by a ref the remote holds at push
// time: git ls-remote of the remote (heads and tags), and the remote sha of each pushed ref the hook hands on
// (HATCH_HOOK_REFS, read by shapesPushedRefs first, so each is well formed), each kept when this clone holds the
// commit, with all its ancestors. The clone's own remote-tracking refs are never trusted: a fetch that does not prune
// leaves one for a branch the remote deleted, or one fetched from an earlier url of the remote. A commit is read again
// once no ref of the remote holds it, so the range relies on the remote's refs staying (the landers hold a branch's
// deletion until the order is done). No refs/pull is read, and nothing is fetched, pruned or written. It fails closed:
// when ls-remote fails or lists nothing, the push is read from the base alone, as before the remote was asked, and
// stderr says so. A new ref (an all-zero remote sha) leaves out nothing of its own.
func shapesPublished(ctx context.Context, environ []string, stderr io.Writer, dir, remote, base string) ([]string, error) {
	var live []string
	add := func(sha string) {
		if shapesFullSha(sha) && strings.Trim(sha, "0") != "" && !slices.Contains(live, sha) {
			live = append(live, sha)
		}
	}
	for _, entry := range shapesHookEntries(environ) {
		if f := strings.Split(entry, ":"); len(f) == 3 {
			add(f[1])
		}
	}
	listed, why := shapesLsRemote(ctx, environ, dir, remote)
	var not []string
	if why != "" {
		talk := &say.Speaker{W: stderr}
		talk.Text(fmt.Sprintf("shapes: the refs of %s were not read (%s): the push is read from %s, the base, as the remote's own refs are unknown\n", remote, why, base))
		not = append(not, "^"+base)
	}
	for _, sha := range listed {
		add(sha)
	}
	if len(live) == 0 {
		return not, nil
	}
	// --missing=print lists a sha this clone lacks as ?<sha>, and each commit it holds as itself, so the kept ones are
	// the lines without the mark (a tag is peeled to its commit).
	held, err := shapesGitRevs(ctx, environ, dir, live, "rev-list", "--no-walk", "--missing=print")
	if err != nil {
		return nil, fmt.Errorf("git rev-list of the remote's refs failed: %w", err)
	}
	for line := range strings.FieldsSeq(held) {
		if !strings.HasPrefix(line, "?") && !slices.Contains(not, "^"+line) {
			not = append(not, "^"+line)
		}
	}
	return not, nil
}

// shapesLsRemote is the shas the remote lists for its heads and tags, or why they could not be read: the listing
// failed, or it was empty. It asks with the caller's own git configuration (a credential helper among it) and never
// prompts, and writes nothing to the clone.
func shapesLsRemote(ctx context.Context, environ []string, dir, remote string) ([]string, string) {
	res, err := progRun{name: "git", dir: dir, args: []string{"ls-remote", "--heads", "--tags", remote}, env: overVars(environ, []string{"GIT_TERMINAL_PROMPT=0"}), timeout: shapesLsRemoteWait}.do(ctx)
	if err != nil || res.Code != 0 {
		return nil, "ls-remote failed"
	}
	var out []string
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if sha, _, ok := strings.Cut(line, "\t"); ok && shapesFullSha(sha) {
			out = append(out, sha)
		}
	}
	if len(out) == 0 {
		return nil, "ls-remote listed nothing"
	}
	return out, ""
}

// shapesLsRemoteWait is how long the remote has to list its refs: the push itself goes to the same remote.
const shapesLsRemoteWait = 30 * time.Second

// shapesRead is the reader of a push: the pinned node, HEAD's sha and the environment the reader gets.
type shapesRead struct {
	node, head string
	env        []string
}

// shapesPatches reads the lines each unpublished commit of HEAD adds, with the reader's repository mode, one run a
// commit. The reader takes a base sha and reads merge-base..head, and no range of it can leave out a merged branch's
// commits that are public already, so each commit is given as a pair of made commits in a scratch object store (the
// repository's own is not written): the base holds the tree the commit's parents make on their own (a merge's
// automatic merge, so a merge reads what it changes from that, as the reader's remerge diff does, and none of the
// merged branch's lines), the head holds the commit's tree and its author and committer. The reader's range is that one
// commit, and its patch is the commit's own. The message is read in the texts run, and is empty here.
//
// The reader is also given the recorded exceptions and, as GITHUB_REPOSITORY, the name the push url holds, as CI
// gives them; without a name or without the file it is given neither, and reads every line.
func shapesPatches(ctx context.Context, environ []string, push shapesPush, read shapesRead, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	dir := push.dir
	fail := func(err error) int {
		talk.Text(fmt.Sprintf("shapes: the unpublished commits could not be read: %v\n", err))
		return exitFailed
	}
	list, err := shapesGitRevs(ctx, environ, dir, push.not, "rev-list", "--reverse", "--topo-order", read.head)
	if err != nil {
		return fail(err)
	}
	if list == "" {
		return exitDone
	}
	tmp, err := os.MkdirTemp("", "shapes-objects-")
	if err != nil {
		return fail(err)
	}
	defer func() {
		if rerr := removeTree(tmp); rerr != nil {
			talk.Text(fmt.Sprintf("shapes: the temp folder was not removed: %v\n", rerr))
		}
	}()
	real, err := shapesGit(ctx, environ, dir, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return fail(err)
	}
	store := []string{"GIT_OBJECT_DIRECTORY=" + tmp, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + real}
	// An empty file is the empty tree's source for a root commit.
	empty := filepath.Join(tmp, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		return fail(err)
	}
	mode, named := []string{"--repo", "."}, []string(nil)
	if name := shapesRepoName(ctx, environ, dir, push.remote); name != "" {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(shapesExceptions))); err == nil {
			mode = append(mode, "--exceptions", shapesExceptions)
			named = []string{"GITHUB_REPOSITORY=" + name}
		}
	}
	code := exitDone
	for sha := range strings.FieldsSeq(list) {
		base, tip, err := shapesPatchPair(ctx, environ, store, dir, empty, sha)
		if err != nil {
			return fail(err)
		}
		env := append(slices.Clone(read.env), store...)
		env = append(append(env, named...), "BASE_SHA="+base, "HEAD_SHA="+tip)
		if c := shapesReader(ctx, read.node, dir, env, stderr, mode...); c > code {
			code = c
		}
	}
	return code
}

// shapesPatchPair makes the two commits shapesPatches describes for the commit sha, in the scratch store; empty is an
// empty file.
func shapesPatchPair(ctx context.Context, environ, store []string, dir, empty, sha string) (string, string, error) {
	ids, err := shapesGit(ctx, environ, dir, "log", "-1", "--format=%an%x00%ae%x00%aI%x00%cn%x00%ce%x00%cI%x00%T", sha)
	if err != nil {
		return "", "", err
	}
	f := strings.Split(ids, "\x00")
	if len(f) != 7 {
		return "", "", errors.New("git log wrote a record the check cannot read")
	}
	who := append(slices.Clone(store),
		"GIT_AUTHOR_NAME="+f[0], "GIT_AUTHOR_EMAIL="+f[1], "GIT_AUTHOR_DATE="+f[2],
		"GIT_COMMITTER_NAME="+f[3], "GIT_COMMITTER_EMAIL="+f[4], "GIT_COMMITTER_DATE="+f[5])
	line, err := shapesGit(ctx, environ, dir, "rev-list", "--parents", "-n", "1", sha)
	if err != nil {
		return "", "", err
	}
	parents := strings.Fields(line)[1:]
	var auto string
	switch {
	case len(parents) == 0:
		auto, err = shapesGit(ctx, environ, dir, "hash-object", "-t", "tree", empty)
	case len(parents) == 1 || len(parents) > 2:
		// An octopus is read against its first parent, which is stricter.
		auto, err = shapesGit(ctx, environ, dir, "rev-parse", parents[0]+"^{tree}")
	default:
		// A conflicted merge ends 1 and still writes the tree it made, with the markers in it: that is the tree read.
		res, rerr := progRun{name: "git", dir: dir, args: []string{"merge-tree", "--write-tree", "--no-messages", parents[0], parents[1]}, env: overVars(overVars(environ, shapesGitEnv()), who), timeout: outputTimeout}.do(ctx)
		if rerr != nil || res.Code > 1 {
			return "", "", fmt.Errorf("git merge-tree of a merge failed (%d): %w", res.Code, rerr)
		}
		auto, _, _ = strings.Cut(strings.TrimSpace(string(res.Stdout)), "\n")
	}
	if err != nil {
		return "", "", err
	}
	mk := func(tree string, parent ...string) (string, error) {
		args := []string{"commit-tree", tree, "-m", "x"}
		for _, p := range parent {
			args = append(args, "-p", p)
		}
		out, err := output(ctx, environ, dir, append(shapesGitEnv(), who...), "git", args...)
		return strings.TrimSpace(string(out)), err
	}
	base, err := mk(auto)
	if err != nil {
		return "", "", err
	}
	tip, err := mk(f[6], base)
	if err != nil {
		return "", "", err
	}
	return base, tip, nil
}
