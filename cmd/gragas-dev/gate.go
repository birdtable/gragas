package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/dev/gate"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/host/jsonschema"
)

// reportMark starts a line that says what a check counted and fails nothing.
const reportMark = "report: "

// errGate is the gate check finding something wrong.
var errGate = errors.New("the gate registry does not hold")

// baseRef is the revision the head's change record of the surface is held to.
// It is the remote branch named in full: git resolves a bare
// origin/main as a tag of that name before the remote branch, so anyone who
// can push a tag could choose the base.
const baseRef = "refs/remotes/origin/main"

// schemaNames are the schemas of gate/schema, by file.
func schemaNames() []string {
	return []string{"crash", "entries", "exemptions", "modules", "subsets"}
}

// machine is what the check reads from the machine: the go tool's view of
// the shipped binary, and git's view of the base's surface marks. A test
// hands in its own.
type machine struct {
	// environ is the environment gragas-dev was started with, whole, which
	// main reads and the steps it starts are given (cli.config.3).
	environ []string
	modules func(ctx context.Context, dir string) ([]string, error)
	// baseMarks is the surface marks file at the base revision, nil when the
	// base has none: the head keeps its change record's base line.
	baseMarks func(ctx context.Context, dir, ref string) ([]byte, error)
	// baseFile is a file of the repository as the base revision has it, nil
	// when the base holds none: the subset list only shrinks against it.
	// Nil is no base.
	baseFile func(ctx context.Context, dir, ref, name string) ([]byte, error)
	// bases are the revisions the head is held to, each a ref the two readers
	// above take (basesFor); nil is main alone.
	bases func(ctx context.Context, dir string) []string
	// today is the day an exemption's expiry is judged on, YYYY-MM-DD: the
	// host's clock (clockToday). Nil gives no day, which is a finding, never
	// a pass.
	today func() string
	// book is the rulebook folder of the release the repository at dir pins
	// (pinnedBook); nil, or an error, reads no rule, which is a finding.
	book func(dir string) (rulesOf, error)
}

// realMachine reads the go tool and git, each started with environ, the
// environment main read.
func realMachine(environ []string) machine {
	return machine{
		environ: environ,
		modules: func(ctx context.Context, dir string) ([]string, error) { return goLinkedModules(ctx, environ, dir) },
		baseMarks: func(ctx context.Context, dir, ref string) ([]byte, error) {
			return gitBaseMarks(ctx, environ, dir, ref)
		},
		baseFile: func(ctx context.Context, dir, ref, name string) ([]byte, error) {
			return gitBaseFile(ctx, environ, dir, ref, name)
		},
		bases: func(ctx context.Context, dir string) []string { return basesFor(ctx, environ, dir, "HEAD") },
		today: clockToday,
		book:  func(dir string) (rulesOf, error) { return pinnedBook(dir, environ) },
	}
}

// rulesOf reads the rules of one release.
type rulesOf func() ([]gate.Rule, error)

// pinnedBook is the rules of the release the repository at dir pins, read from
// its releases folder (pinned.Book of environ, gragas-dev's own) by the release's
// fingerprint, which task tools places: those of its rule files, where the
// release is a package, and else those of its rulebook folder.
func pinnedBook(dir string, environ []string) (rulesOf, error) {
	rel, err := pinned.Book(dir, environ)
	if err != nil {
		return nil, fmt.Errorf("read the pinned release: %w", err)
	}
	stated, bundled, err := rel.Stated()
	if err != nil {
		return nil, fmt.Errorf("read the pinned release: %w", err)
	}
	source := os.DirFS(filepath.Join(rel.Dir, "rulebook"))
	return func() ([]gate.Rule, error) { return gate.Rules(stated, bundled, source) }, nil
}

// runGate is the gate command with its flags.
func runGate(ctx context.Context, m machine, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	if len(args) == 0 || args[0] != "check" {
		talk.Text(usage)
		return exitUsage
	}
	fl := flag.NewFlagSet("gate check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository holding gate/")
	if err := fl.Parse(args[1:]); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	if err := gateCommand(ctx, m, *dir, &say.Speaker{W: stdout}); err != nil {
		talk.Text("gragas-dev gate: " + err.Error() + "\n")
		return exitFailed
	}
	return exitDone
}

// gateCommand reads the registry in dir and the tree it holds, and says each
// finding.
func gateCommand(ctx context.Context, m machine, dir string, out *say.Speaker) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the repository: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	in, err := gateInputs(ctx, m, root)
	if err != nil {
		return fmt.Errorf("gather the gate inputs: %w", err)
	}
	read := countReads(&in)
	bases := []string{baseRef}
	if m.bases != nil {
		bases = m.bases(ctx, root.Name())
	}
	// The head is held to each base it carries, and a loss against any is a
	// finding, said once.
	var rep gate.Report
	seen := map[string]bool{}
	for i, ref := range bases {
		if m.baseFile != nil {
			in.Base = func(p string) ([]byte, error) { return m.baseFile(ctx, root.Name(), ref, p) }
		}
		kept, err := marksKept(ctx, m, root, ref)
		if err != nil {
			return err
		}
		one := gate.Check(in)
		if i == 0 {
			rep.Lengths = one.Lengths
		}
		for _, f := range append(one.Findings, kept...) {
			if !seen[f] {
				seen[f] = true
				rep.Findings = append(rep.Findings, f)
			}
		}
	}
	today := ""
	if m.today != nil {
		today = m.today()
	}
	book, berr := rulesOf(nil), errors.New("gragas-dev was made with no reader of the pinned rulebook")
	if m.book != nil {
		book, berr = m.book(root.Name())
	}
	ex := holdExemptions(root.FS(), book, berr, today)
	rep.Findings = append(rep.Findings, ex.findings...)
	rep.Findings = append(rep.Findings, holdPathMatchers(book, berr)...)
	for _, l := range append(rep.Lengths, ex.line) {
		out.Text(reportMark + l + "\n")
	}
	for _, f := range rep.Findings {
		out.Text(f + "\n")
	}
	if len(rep.Findings) != 0 {
		return errors.Join(fmt.Errorf("%w: %d findings", errGate, len(rep.Findings)), out.Err)
	}
	out.Text("the gate registry holds\n")
	out.Text(countLine(len(read), "files") + "\n")
	return out.Err
}

// countReads makes in's reads counted: the set it returns holds each path a
// read gave content for, once. The gate's count line is its size,
// the files of the registry and the tree the checks read. Check reads on one
// goroutine, so the set needs no lock.
func countReads(in *gate.Inputs) map[string]bool {
	read := map[string]bool{}
	inner := in.Read
	in.Read = func(p string) ([]byte, error) {
		data, err := inner(p)
		if err == nil {
			read[p] = true
		}
		return data, err
	}
	return read
}

// gateInputs gathers what the checks read. Every read of a path the registry
// names goes through root, so no row reaches a file outside the repository,
// by a path that climbs out, starts at a root or follows a link out of it: a
// count or an existence a finding prints would tell a head about a file of
// the machine that runs the gate.
func gateInputs(ctx context.Context, m machine, root *os.Root) (gate.Inputs, error) {
	dir, fsys := root.Name(), root.FS()
	set, err := jsonschema.Compile(fsys, gate.SchemaDir, withExt(schemaNames())...)
	if err != nil {
		return gate.Inputs{}, fmt.Errorf("the schemas of %s: %w", gate.SchemaDir, err)
	}
	mods, err := m.modules(ctx, dir)
	if err != nil {
		return gate.Inputs{}, err
	}
	in := gate.Inputs{
		Read: func(p string) ([]byte, error) { return fs.ReadFile(fsys, p) },
		Validate: func(schema string, doc any) []string {
			var out []string
			for _, p := range set.Validate(schema+".schema.json", doc) {
				if p.Line > 0 {
					out = append(out, fmt.Sprintf("line %d: %s", p.Line, p.Msg))
				} else {
					out = append(out, p.Msg)
				}
			}
			return out
		},
		Closure: mods,
		Names: func(d string) ([]string, error) {
			ents, err := fs.ReadDir(fsys, d)
			names := make([]string, 0, len(ents))
			for _, e := range ents {
				if e.Type().IsRegular() { // a folder or a link named like a record is none
					names = append(names, e.Name())
				}
			}
			if err != nil {
				return names, fmt.Errorf("read the folder %s: %w", d, err)
			}
			return names, nil
		},
	}
	return in, nil
}

func withExt(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n + ".schema.json"
	}
	return out
}

// outputTimeout ends a command output runs that hangs. It is a
// backstop: the longest is a go build of a tool with an empty build cache,
// minutes under load; a read of git or go takes seconds.
const outputTimeout = 30 * time.Minute

// output runs the program name with args in dir, with environ (the
// environment main read, cli.config.3) and env over it, and returns what it
// wrote to stdout; an error names the command, how it failed and its stderr.
func output(ctx context.Context, environ []string, dir string, env []string, name string, args ...string) ([]byte, error) {
	return outputIn(ctx, dir, overVars(environ, env), name, args...)
}

// overVars is environ with each variable of env in place of its own, so each
// name is given once and env's value wins, as os/exec gave a later one (proc
// hands the environment on as it is given).
func overVars(environ, env []string) []string {
	keys := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		keys = append(keys, k)
	}
	return append(withoutVars(environ, keys), env...)
}

// outputIn is output with environ the program's whole environment.
func outputIn(ctx context.Context, dir string, environ []string, name string, args ...string) ([]byte, error) {
	return outputOf(ctx, progRun{name: name, dir: dir, args: args, env: environ, timeout: outputTimeout})
}

// outputOf is the stdout of the run r, and an error when the program was not run to its end or did not exit 0.
func outputOf(ctx context.Context, r progRun) ([]byte, error) {
	res, err := r.do(ctx)
	what := strings.Join(append([]string{r.name}, r.args...), " ")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("%s: %s: %s", what, exitWords(res.Code), strings.TrimSpace(string(res.Stderr)))
	}
	return res.Stdout, nil
}

// goOver runs go with args over the tree in dir under goEnv over environ, for
// the host's own platform.
func goOver(ctx context.Context, environ []string, dir string, args ...string) ([]byte, error) {
	return output(ctx, environ, dir, goEnv(), "go", args...)
}

// closureHosts are the platforms the shipped binary's modules are read for:
// gate.ShippedPlatforms, every system the binary is built for. The list joins
// what each platform reads, so it is the same whichever host writes or checks
// it, and a module only one system links is on it for every host.
func closureHosts() ([]host, error) {
	return hostsOf("gate.ShippedPlatforms", gate.ShippedPlatforms())
}

// hostsOf is each GOOS/GOARCH of platforms, the list named name, as a host.
func hostsOf(name string, platforms []string) ([]host, error) {
	var out []host
	for _, p := range platforms {
		goos, goarch, ok := strings.Cut(p, "/")
		if !ok || goos == "" || goarch == "" || strings.Contains(goarch, "/") {
			return nil, fmt.Errorf("%s names %q, which is not a system and an architecture", name, p)
		}
		out = append(out, host{goos: goos, goarch: goarch})
	}
	if len(out) == 0 {
		return nil, errors.New(name + " names no platform, so no closure can be read")
	}
	return out, nil
}

// goLinkedModules is the external modules the shipped binary links, as go
// list reads them for each platform of closureHosts with cgo on, joined, with
// the host's toolchain. A platform that cannot be read fails the whole read.
func goLinkedModules(ctx context.Context, environ []string, dir string) ([]string, error) {
	hosts, err := closureHosts()
	if err != nil {
		return nil, err
	}
	var mods []string
	for _, h := range hosts {
		// cgo on, as the release builds the binary: a module the program reaches only through cgo
		// (DuckDB's) is linked, and with cgo off its package has no Go file to list.
		out, err := output(ctx, environ, dir, append(goEnv(), "GOOS="+h.goos, "GOARCH="+h.goarch, "CGO_ENABLED=1"), "go", "list", "-deps", "-f", "{{if and (not .Standard) .Module (not .Module.Main)}}{{.Module.Path}}{{end}}", "./cmd/gragas")
		if err != nil {
			return nil, fmt.Errorf("the linked modules for %s: %w", h.platform(), err)
		}
		for l := range strings.SplitSeq(string(out), "\n") {
			if l = strings.TrimSpace(l); l != "" && !slices.Contains(mods, l) {
				mods = append(mods, l)
			}
		}
	}
	slices.Sort(mods)
	return mods, nil
}

// goEnv is how every go command gragas-dev runs over the tree is run: with
// cgo on, since the store links DuckDB through cgo and a run with cgo off
// cannot list or build it, with the host's own toolchain, and with no workspace. A go.mod
// that asks for a newer Go fails by name instead of having go fetch and run a
// toolchain, and a go.work in a folder above is never read.
func goEnv() []string {
	return []string{"GOTOOLCHAIN=local", "GOWORK=off", "CGO_ENABLED=1"}
}

// gitBaseFile is the file at name as the revision ref has it, or nil when
// ref holds no file there.
func gitBaseFile(ctx context.Context, environ []string, dir, ref, name string) ([]byte, error) {
	held, err := output(ctx, environ, dir, nil, "git", "ls-tree", "--name-only", ref, "--", name)
	if err != nil || len(held) == 0 {
		return nil, err
	}
	return output(ctx, environ, dir, nil, "git", "show", ref+":"+name)
}
