package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/dev/take"
	"github.com/birdtable/gragas/internal/digest"
)

const takeUsage = `usage: gragas-dev take [-C dir] <ref>

  Merges ref into the branch it stands on and leaves the merge staged: it commits
  nothing and never fetches or pushes. The files a generator owns are read from
  ref's ` + take.File + `.
`

// takeTimeout ends a git call or a task gen that hangs.
const takeTimeout = 20 * time.Minute

// errTake is a take that stops: what it says names what is left to do.
var errTake = errors.New("stopped")

// taker is one take: the repository, the ref, and the commits it works from.
type taker struct {
	root, ref string
	environ   []string
	out       *say.Speaker
	list      take.List
	// base is the merge base, ours HEAD and theirs the ref's commit; read is
	// the commit the change that was read is measured from.
	base, ours, theirs, read string
}

// takeGen writes what a generator writes, in the tree at root.
type takeGen func(ctx context.Context, root string) error

// taskGen is task gen by the clone's own task.
func taskGen(environ []string, stdout, stderr io.Writer) takeGen {
	return func(ctx context.Context, root string) error {
		task, err := exec.LookPath(filepath.Join(root, ".tools", "bin", "task"))
		if err != nil {
			return fmt.Errorf("the clone's task: %w", err)
		}
		res, err := progRun{name: task, dir: root, args: []string{"gen"}, env: environ, timeout: takeTimeout, stdout: stdout, stderr: stderr}.do(ctx)
		if err != nil {
			return err
		}
		if res.Code != 0 {
			return fmt.Errorf("task gen: %s: %w", exitWords(res.Code), errTake)
		}
		return nil
	}
}

// runTake is the take command.
func runTake(ctx context.Context, args, environ []string, gen takeGen, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("take", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository that takes the ref")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 || strings.HasPrefix(fl.Arg(0), "-") {
		talk.Text(takeUsage)
		return exitUsage
	}
	t := &taker{root: *dir, ref: fl.Arg(0), environ: environ, out: &say.Speaker{W: stdout}}
	if err := t.run(ctx, gen); err != nil {
		talk.Text("gragas-dev take: " + err.Error() + "\n")
		return exitFailed
	}
	return exitDone
}

// git runs git in the repository and answers its stdout and exit code.
func (t *taker) git(ctx context.Context, args ...string) ([]byte, int, error) {
	args = append([]string{"-C", t.root, "-c", "core.quotepath=off", "-c", "rerere.enabled=false"}, args...)
	res, err := progRun{name: "git", args: args, env: t.environ, timeout: takeTimeout}.do(ctx)
	if err != nil {
		return nil, -1, err
	}
	if res.Code != 0 {
		return res.Stdout, res.Code, fmt.Errorf("git %s: %s: %s", strings.Join(args[6:], " "), exitWords(res.Code), bytes.TrimSpace(res.Stderr))
	}
	return res.Stdout, 0, nil
}

func (t *taker) do(ctx context.Context, args ...string) error {
	_, _, err := t.git(ctx, args...)
	return err
}

func (t *taker) line(ctx context.Context, args ...string) (string, error) {
	out, _, err := t.git(ctx, args...)
	return strings.TrimSpace(string(out)), err
}

// names are the paths of a git answer that ends each with a NUL.
func (t *taker) names(ctx context.Context, args ...string) ([]string, error) {
	out, _, err := t.git(ctx, args...)
	var all []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			all = append(all, p)
		}
	}
	return all, err
}

// changed are the paths that differ between two commits.
func (t *taker) changed(ctx context.Context, from, to string) ([]string, error) {
	return t.names(ctx, "diff", "--name-only", "--no-renames", "-z", from, to, "--")
}

// blob is file as rev holds it, and whether it holds it. An empty rev is the index.
func (t *taker) blob(ctx context.Context, rev, file string) ([]byte, bool, error) {
	out, code, err := t.git(ctx, "cat-file", "blob", rev+":"+file)
	if code > 0 {
		return nil, false, nil
	}
	return out, err == nil, err
}

func (t *taker) run(ctx context.Context, gen takeGen) error {
	resumed, err := t.open(ctx)
	if err != nil {
		return err
	}
	if t.theirs == t.base {
		t.out.Text("the branch holds " + t.ref + " already: nothing to take\n")
		return t.out.Err
	}
	held, err := t.squashed(ctx)
	if err != nil {
		return err
	}
	switch {
	case held != "" && !resumed:
		// The branch holds the ref's tree already: the ref is recorded, no file changes.
		if err := t.do(ctx, "merge", "-s", "ours", "--no-commit", "--no-ff", t.theirs); err != nil {
			return err
		}
		t.out.Text(t.ref + " is a squash of what the branch holds: recorded as merged, no file changed\n")
		t.read = held
		return t.report(ctx)
	case held != "":
		// Opened by hand: git merged it, and that is not the record of a squash.
		if err := t.untouched(ctx); err != nil {
			return err
		}
		t.read = held
		return t.report(ctx)
	case !resumed:
		if err := t.merge(ctx); err != nil {
			return err
		}
	}
	// Also on a merge that stands open already, however it was begun: the ref's
	// files are the ref's. A block is joined once, so what was solved there stays.
	if err := t.takeListed(ctx, !resumed); err != nil {
		return err
	}
	if err := t.byHand(ctx); err != nil {
		return err
	}
	if err := t.generate(ctx, gen); err != nil {
		return err
	}
	return t.report(ctx)
}

// open finds the repository, the commits and the ref's list, and whether a take
// of this ref already stands half done.
func (t *taker) open(ctx context.Context) (resumed bool, err error) {
	if t.root, err = t.line(ctx, "rev-parse", "--show-toplevel"); err != nil {
		return false, err
	}
	if t.theirs, err = t.line(ctx, "rev-parse", "--verify", t.ref+"^{commit}"); err != nil {
		return false, err
	}
	data, ok, err := t.blob(ctx, t.theirs, take.File)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("%s holds no %s, so nothing says which files a generator owns: %w", t.ref, take.File, errTake)
	}
	if t.list, err = take.Parse(data); err != nil {
		return false, fmt.Errorf("%s of %s: %w", take.File, t.ref, err)
	}
	if t.ours, err = t.line(ctx, "rev-parse", "HEAD"); err != nil {
		return false, err
	}
	if t.base, err = t.line(ctx, "merge-base", t.ours, t.theirs); err != nil {
		return false, err
	}
	t.read = t.base
	merging, code, err := t.git(ctx, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	if code < 0 {
		return false, err
	}
	if code == 0 {
		if strings.TrimSpace(string(merging)) != t.theirs {
			return false, fmt.Errorf("a merge of another commit is open: commit it or abort it: %w", errTake)
		}
		return true, nil
	}
	status, err := t.line(ctx, "status", "--porcelain", "--untracked-files=normal")
	if err == nil && status != "" {
		err = fmt.Errorf("the tree is not clean: %w", errTake)
	}
	return false, err
}

// untouched stops unless the open merge has changed no file.
func (t *taker) untouched(ctx context.Context) error {
	open, err := t.names(ctx, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return err
	}
	staged, err := t.names(ctx, "diff", "--cached", "--name-only", "--no-renames", "-z", t.ours, "--")
	if err == nil && len(open)+len(staged) > 0 {
		err = fmt.Errorf("%s is a squash of what the branch holds, and the open merge changed files: git merge --abort, then task take -- %s again: %w", t.ref, t.ref, errTake)
	}
	return err
}

// commits are the commits of a range, newest first, each with its tree.
func (t *taker) commits(ctx context.Context, span ...string) ([][2]string, error) {
	out, err := t.line(ctx, append(append([]string{"log", "--format=%H %T"}, span...), "--")...)
	var all [][2]string
	for l := range strings.Lines(out) {
		if f := strings.Fields(l); len(f) == 2 {
			all = append(all, [2]string{f[0], f[1]})
		}
	}
	return all, err
}

// squashed is the commit of the branch whose tree the ref's commit has, "" when
// there is none. Only a commit made on top of the merge base counts: an older
// tree on the ref, or one the branch had before it took the base, is a revert. A commit further back on the ref that is such a squash is asked for
// first.
func (t *taker) squashed(ctx context.Context) (string, error) {
	mine, err := t.commits(ctx, "--ancestry-path", t.base+".."+t.ours)
	if err != nil {
		return "", err
	}
	unchanged, err := t.line(ctx, "rev-parse", t.base+"^{tree}")
	if err != nil {
		return "", err
	}
	held := map[string]string{}
	for _, c := range mine {
		if c[1] != unchanged {
			held[c[1]] = c[0]
		}
	}
	theirs, err := t.commits(ctx, t.base+".."+t.theirs)
	if err != nil {
		return "", err
	}
	for _, c := range theirs {
		switch {
		case held[c[1]] == "":
		case c[0] == t.theirs:
			return held[c[1]], nil
		default:
			return "", fmt.Errorf("%s of %s is a squash of what the branch holds: take %s first, then %s: %w", c[0], t.ref, c[0], t.ref, errTake)
		}
	}
	return "", nil
}

// merge opens the merge of the ref.
func (t *taker) merge(ctx context.Context) error {
	_, code, err := t.git(ctx, "merge", "--no-commit", "--no-ff", "-X", "no-renames", t.theirs)
	if code != 0 && code != 1 {
		return err
	}
	if _, _, err := t.git(ctx, "rev-parse", "-q", "--verify", "MERGE_HEAD"); err != nil {
		return fmt.Errorf("git began no merge: %w", err)
	}
	return nil
}

// takeListed takes the ref's version of each file a generator owns: each that
// task gen writes, and each other one that both sides changed. blocks says
// whether a file written in part is joined too.
func (t *taker) takeListed(ctx context.Context, blocks bool) error {
	differ, err := t.changed(ctx, t.ours, t.theirs)
	if err != nil {
		return err
	}
	both, err := t.both(ctx)
	if err != nil {
		return err
	}
	for _, file := range differ {
		switch kind := t.list.Kind(file); {
		case kind == take.Gen:
			err = t.takeTheirs(ctx, file)
		case kind == take.Block && blocks && slices.Contains(both, file):
			err = t.block(ctx, file)
		case kind != take.Hand && kind != take.Block && slices.Contains(both, file):
			err = t.takeTheirs(ctx, file)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// both are the files both sides changed, each to its own content.
func (t *taker) both(ctx context.Context) ([]string, error) {
	mine, err := t.changed(ctx, t.base, t.ours)
	if err != nil {
		return nil, err
	}
	theirs, err := t.changed(ctx, t.base, t.theirs)
	if err != nil {
		return nil, err
	}
	differ, err := t.changed(ctx, t.ours, t.theirs)
	return slices.DeleteFunc(differ, func(f string) bool { return !slices.Contains(mine, f) || !slices.Contains(theirs, f) }), err
}

// takeTheirs puts the ref's file in the tree and the index. A file the ref
// removed goes; one only the branch has stays.
func (t *taker) takeTheirs(ctx context.Context, file string) error {
	_, ok, err := t.blob(ctx, t.theirs, file)
	if err != nil {
		return err
	}
	if ok {
		return t.do(ctx, "checkout", "-q", t.theirs, "--", file)
	}
	_, before, err := t.blob(ctx, t.base, file)
	if err != nil || !before {
		return err
	}
	return t.do(ctx, "rm", "-q", "-f", "--ignore-unmatch", "--", file)
}

// block joins the lines written by hand of a file a generator writes in part,
// the ref's block in all three versions so it never clashes. Where the hand
// lines clash, git's own conflict stays.
func (t *taker) block(ctx context.Context, file string) error {
	theirs, ok, err := t.blob(ctx, t.theirs, file)
	if err != nil || !ok {
		return err
	}
	var at [3]string
	for i, rev := range []string{t.ours, t.base, t.theirs} {
		data, _, err := t.blob(ctx, rev, file)
		if err != nil {
			return err
		}
		data, _ = take.WithBlock(data, theirs)
		if at[i], err = t.keep(ctx, data); err != nil {
			return err
		}
	}
	joined, code, err := t.git(ctx, "merge-file", "-p", "--object-id", at[0], at[1], at[2])
	if code < 0 {
		return err
	}
	if code != 0 {
		return nil
	}
	root, err := os.OpenRoot(t.root)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	if err := errors.Join(replaceIn(root, file, joined), root.Close()); err != nil {
		return err
	}
	return t.do(ctx, "add", "--", file)
}

// keep writes data into the repository's objects and answers its name.
func (t *taker) keep(ctx context.Context, data []byte) (string, error) {
	res, err := progRun{name: "git", args: []string{"-C", t.root, "hash-object", "-w", "--stdin"}, env: t.environ, timeout: takeTimeout, stdin: bytes.NewReader(data)}.do(ctx)
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("git hash-object: %s: %w", exitWords(res.Code), errTake)
	}
	return strings.TrimSpace(string(res.Stdout)), err
}

// byHand stops while a conflict is left, or judgedAs holds another number than
// the two sides give it.
func (t *taker) byHand(ctx context.Context) error {
	open, err := t.names(ctx, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return err
	}
	var left []string
	for _, f := range open {
		left = append(left, "conflict to solve by hand: "+f)
	}
	judged, err := t.judged(ctx, slices.Contains(open, take.JudgedFile))
	if err != nil {
		return err
	}
	if judged != "" {
		left = append(left, judged)
	}
	if len(left) == 0 {
		return nil
	}
	t.out.Text(strings.Join(left, "\n") + "\nsolve these, git add them, then task take -- " + t.ref + " again\n")
	return errors.Join(errTake, t.out.Err)
}

// judged says what judgedAs has to hold, "" when nothing is left to do about it.
func (t *taker) judged(ctx context.Context, open bool) (string, error) {
	var numbers [3]int
	var lines [3]string
	for i, rev := range []string{t.base, t.ours, t.theirs} {
		data, _, err := t.blob(ctx, rev, take.JudgedFile)
		if err != nil {
			return "", err
		}
		var ok bool
		if numbers[i], lines[i], ok = take.Judged(data); !ok {
			return "", nil
		}
	}
	if lines[1] == lines[0] || lines[2] == lines[0] {
		return "", nil
	}
	want := take.Holding(numbers[0], numbers[1], numbers[2])
	if !open {
		data, _, err := t.blob(ctx, "", take.JudgedFile)
		if err != nil {
			return "", err
		}
		if have, _, ok := take.Judged(data); ok && have == want {
			return "", nil
		}
	}
	return fmt.Sprintf("judgedAs of %s is written by hand: the number that holds is judging-%d (proof.Judging too)", take.JudgedFile, want), nil
}

// unstaged are the files of the tree that the index does not hold as they are.
func (t *taker) unstaged(ctx context.Context) ([]string, error) {
	changed, err := t.names(ctx, "diff", "--name-only", "--no-renames", "-z")
	if err != nil {
		return nil, err
	}
	made, err := t.names(ctx, "ls-files", "--others", "--exclude-standard", "-z")
	return append(changed, made...), err
}

// generate runs the generators and holds what they changed to the list.
func (t *taker) generate(ctx context.Context, gen takeGen) error {
	left, err := t.unstaged(ctx)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return fmt.Errorf("git add or restore these first, so that what task gen changes is seen: %s: %w", strings.Join(left, ", "), errTake)
	}
	if err := t.generateFromHead(ctx); err != nil {
		return err
	}
	if err := gen(ctx, t.root); err != nil {
		return err
	}
	changed, err := t.unstaged(ctx)
	if err != nil {
		return err
	}
	var wrong []string
	for _, file := range changed {
		kind := t.list.Kind(file)
		_, theirs, err := t.blob(ctx, t.theirs, file)
		if err != nil {
			return err
		}
		ok := kind != take.Hand && kind != take.Block
		if kind == take.Block {
			if ok, err = t.onlyBlock(ctx, file); err != nil {
				return err
			}
		}
		switch {
		case !ok && theirs:
			wrong = append(wrong, file)
			continue
		case !ok:
			t.out.Text("task gen changed " + file + ", which " + t.ref + " has not\n")
		}
		if err := t.do(ctx, "add", "-A", "--", file); err != nil {
			return err
		}
	}
	if len(wrong) > 0 {
		return fmt.Errorf("task gen changed %s, which %s has and its %s does not list, so it may have undone what was written by hand: look at each, git add it, then task take -- %s again: %w", strings.Join(wrong, ", "), t.ref, take.File, t.ref, errTake)
	}
	return nil
}

// onlyBlock says whether the tree's file differs from the index's in its
// generated block alone.
func (t *taker) onlyBlock(ctx context.Context, file string) (bool, error) {
	staged, _, err := t.blob(ctx, "", file)
	if err != nil {
		return false, err
	}
	now, err := fs.ReadFile(os.DirFS(t.root), file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return take.ByHandAlike(staged, now), err
}

// report names what was taken whole though both changed it, and prints the sums.
func (t *taker) report(ctx context.Context) error {
	if t.read == t.base {
		both, err := t.both(ctx)
		if err != nil {
			return err
		}
		for _, file := range both {
			if how := howWritten(t.list.Kind(file), file); how != "" {
				t.out.Text("taken from " + t.ref + ", both changed it: " + file + "\n  " + how + "\n")
			}
		}
	}
	old, err := t.sum(ctx, t.read, t.ours)
	if err != nil {
		return err
	}
	now, err := t.sum(ctx, t.theirs, "")
	if err != nil {
		return err
	}
	agree := "they differ"
	if old == now {
		agree = "they agree"
	}
	t.out.Text("the change against " + t.read + ": " + old + "\nthe change against " + t.theirs + ": " + now + "\n" + agree + "\nthe merge is staged: commit it\n")
	return t.out.Err
}

// howWritten says how a file taken whole is written, "" for one the take wrote.
func howWritten(kind take.Kind, file string) string {
	switch kind {
	case take.Golden:
		pkg, _, _ := strings.Cut(file, "/testdata/")
		return "written on GitHub: gh workflow run golden-update.yml -f branch=<branch> -f package=./" + pkg + " -f pattern=<its test>"
	case take.Preset:
		return "no workflow writes a preset; the full run's generated-presets says whether it is current"
	case take.Other:
		return "written by the tool that owns it, not by task gen"
	case take.Hand, take.Gen, take.Block:
	}
	return ""
}

// sum is the digest of the change from a commit to another, or to the index for
// "", the listed files left out.
func (t *taker) sum(ctx context.Context, from, to string) (string, error) {
	rng := []string{from, to}
	if to == "" {
		rng = []string{"--cached", from}
	}
	files, err := t.names(ctx, append(append([]string{"diff", "--name-only", "--no-renames", "-z"}, rng...), "--")...)
	if err != nil {
		return "", err
	}
	files = slices.DeleteFunc(files, func(f string) bool {
		k := t.list.Kind(f)
		return k != take.Hand && k != take.Block
	})
	var diff []byte
	if len(files) > 0 {
		args := append([]string{"diff", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color", "--binary", "--diff-algorithm=myers", "-U3", "--src-prefix=a/", "--dst-prefix=b/"}, rng...)
		if diff, _, err = t.git(ctx, append(append(args, "--"), files...)...); err != nil {
			return "", err
		}
	}
	return digest.Hex(take.Unplaced(diff)), nil
}
