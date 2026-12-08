package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/dev/say"
)

// shardList is the list, in the tree, that splits the ubuntu leg's go test across jobs.
const shardList = "gate/test-shards.txt"

// The shards of the test workflow's ubuntu leg, each a job; rest, which with crash is the
// Windows leg's two jobs; and all, the one go test of each macOS leg. base runs every package but
// the root internal, internal/journeys and the race job's package; crash runs the listed crash journeys of internal/journeys,
// journeys-b the journeys the list marks journeys-b and journeys the rest of them; race one small
// package (shardRacePackage), so the race job's counts judge a plain run beside its -race run,
// which is the job's work (race-packages); internal-a runs the listed tests of the root internal, and
// internal-b the rest of it; rest runs every package less the crash journeys. So a test the list
// does not name, a new one included, runs in base, journeys or internal-b on ubuntu and in rest
// on Windows. light-a and light-b are the two jobs of a builder's pull request's ubuntu leg
// (LIGHT): light-b runs the packages of lightBPackages, light-a every other package, a new
// one included, and neither runs -race.
const (
	shardLightA      = "light-a"
	shardLightB      = "light-b"
	shardAll         = "all"
	shardBase        = "base"
	shardCrash       = "crash"
	shardJourneyJobs = "journeys"
	shardJourneysB   = "journeys-b"
	shardRace        = "race"
	shardInternalA   = "internal-a"
	shardInternalB   = "internal-b"
	shardRest        = "rest"
)

// shardParts is the ubuntu leg's shards, in the workflow matrix's order.
func shardParts() []string {
	return []string{shardBase, shardCrash, shardJourneyJobs, shardJourneysB, shardInternalA, shardInternalB, shardRace}
}

// lightParts is the shards of a builder's pull request's ubuntu leg, in the workflow matrix's order.
func lightParts() []string {
	return []string{shardLightA, shardLightB}
}

// lightBPackages is the packages, by folder below the module, that light-b runs, cut by one ubuntu
// all job's go test -json times (8 Dec, seconds of each package's run): the journeys 248, cmd/gragas-new 98
// and internal/repo/tools 40, about 386 of the 860 the tree's packages took. light-a runs the rest, the
// root internal's 280 among them, so the two jobs end together; recut it from a run's events when they drift.
func lightBPackages() []string {
	return []string{shardJourneys, "cmd/gragas-new", "internal/repo/tools"}
}

// windowsParts is the Windows leg's shards: rest, its base job's, and crash. The crash journeys
// wait past go test's 15 minutes behind the rest of internal/journeys on a Windows runner
// (gragas#2655), so they run in a job of their own there too.
func windowsParts() []string {
	return []string{shardRest, shardCrash}
}

// shardRacePackage is the one package, by folder below the module, whose plain go test the race
// job runs. The job's work is the -race run, minutes long; the plain run of a package of seconds
// gives its counts a run to judge, as every job's have, and no other job runs that package.
const shardRacePackage = "internal/canon"

// The two packages, by folder below the module, whose tests the list names.
const (
	shardJourneys = "internal/journeys"
	shardInternal = "internal"
)

// shardTests is the tests the list names, by the shard each runs in.
type shardTests struct {
	crash, journeysB, internalA []string
}

// shardName is a name go test runs at the top level: a test, a fuzz target's seeds or an example.
var shardName = regexp.MustCompile(`^(Test|Fuzz|Example)[A-Za-z0-9_]*$`)

// parseShards reads the list: one test a line, its package's folder below the module and its
// name, and for a journey the word journeys-b when it runs in that job and not the crash job's,
// anything after a # a comment and blank lines skipped. It is an error when a line is not
// a folder and a name, when the folder is not internal/journeys or the root internal, when a word
// after the name is not journeys-b or follows a test of the root internal, when the
// name is not one go test runs at the top level, when a test is named twice, and when any of
// the three lists has no test named, since a shard that runs none runs nothing, or everything.
func parseShards(data string) (shardTests, error) {
	var l shardTests
	seen := map[string]bool{}
	n := 0
	for line := range strings.Lines(data) {
		n++
		entry, _, _ := strings.Cut(line, "#")
		f := strings.Fields(entry)
		if len(f) == 0 {
			continue
		}
		if err := checkShardLine(n, f, seen); err != nil {
			return shardTests{}, err
		}
		dir, name := f[0], f[1]
		switch {
		case dir == shardInternal:
			l.internalA = append(l.internalA, name)
		case len(f) == 3:
			l.journeysB = append(l.journeysB, name)
		default:
			l.crash = append(l.crash, name)
		}
	}
	if len(l.crash) == 0 || len(l.journeysB) == 0 || len(l.internalA) == 0 {
		return shardTests{}, fmt.Errorf("the list names %d crash journeys and %d %s journeys of %s and %d tests of %s: a shard with none runs nothing, or everything", len(l.crash), len(l.journeysB), shardJourneysB, shardJourneys, len(l.internalA), shardInternal)
	}
	return l, nil
}

// checkShardLine is the refusals of one line of the list, f its fields: a folder and a name, and
// perhaps the journeys-b word, n its number. seen holds the tests the lines before it named.
func checkShardLine(n int, f []string, seen map[string]bool) error {
	if len(f) != 2 && len(f) != 3 {
		return fmt.Errorf("line %d: %q is not a folder and a test's name", n, strings.Join(f, " "))
	}
	dir, name := f[0], f[1]
	if dir != shardJourneys && dir != shardInternal {
		return fmt.Errorf("line %d: %s is not a folder the list splits (%s or %s)", n, dir, shardJourneys, shardInternal)
	}
	if !shardName.MatchString(name) {
		return fmt.Errorf("line %d: %s is not a name go test runs at the top level", n, name)
	}
	if seen[dir+" "+name] {
		return fmt.Errorf("line %d: %s %s is listed twice", n, dir, name)
	}
	seen[dir+" "+name] = true
	if len(f) == 3 && (dir != shardJourneys || f[2] != shardJourneysB) {
		return fmt.Errorf("line %d: %q after a test's name is not %s, or it follows a test of %s", n, f[2], shardJourneysB, shardInternal)
	}
	return nil
}

// shardSelection is what one shard hands go test: its packages, by folder below the module, or
// every package but those of not, and its -run and -skip patterns, either of which may be empty.
type shardSelection struct {
	dirs      []string
	every     bool
	not       []string
	run, skip string
}

// exactly is the go test pattern that matches exactly the names, at the top level.
func exactly(names []string) string {
	return "^(" + strings.Join(names, "|") + ")$"
}

// of is what the shard part runs, by l. An unknown shard is an error.
func (l shardTests) of(part string) (shardSelection, error) {
	switch part {
	case shardAll:
		return shardSelection{every: true}, nil
	case shardLightA:
		return shardSelection{every: true, not: lightBPackages()}, nil
	case shardLightB:
		return shardSelection{dirs: lightBPackages()}, nil
	case shardBase:
		return shardSelection{every: true, not: []string{shardInternal, shardJourneys, shardRacePackage}}, nil
	case shardRace:
		return shardSelection{dirs: []string{shardRacePackage}}, nil
	case shardCrash:
		return shardSelection{dirs: []string{shardJourneys}, run: exactly(l.crash)}, nil
	case shardJourneyJobs:
		return shardSelection{dirs: []string{shardJourneys}, skip: exactly(slices.Concat(l.crash, l.journeysB))}, nil
	case shardJourneysB:
		return shardSelection{dirs: []string{shardJourneys}, run: exactly(l.journeysB)}, nil
	case shardInternalA:
		return shardSelection{dirs: []string{shardInternal}, run: exactly(l.internalA)}, nil
	case shardInternalB:
		return shardSelection{dirs: []string{shardInternal}, skip: exactly(l.internalA)}, nil
	case shardRest:
		return shardSelection{every: true, skip: exactly(l.crash)}, nil
	}
	return shardSelection{}, fmt.Errorf("%q is not a shard (%s, %s, %s, or %s)", part, strings.Join(shardParts(), ", "), strings.Join(lightParts(), ", "), shardRest, shardAll)
}

// runs says whether s runs the top-level test name of the package in folder dir, as go test reads
// its -run and -skip at the top level.
func (s shardSelection) runs(dir, name string) bool {
	if s.every {
		if slices.Contains(s.not, dir) {
			return false
		}
	} else if !slices.Contains(s.dirs, dir) {
		return false
	}
	if s.run != "" && !regexp.MustCompile(s.run).MatchString(name) {
		return false
	}
	return s.skip == "" || !regexp.MustCompile(s.skip).MatchString(name)
}

// args is the go test arguments of s, flags before packages, each package as ./ and its folder,
// with dirs the folders of every package of the tree for a selection of every package. A
// selection of every package that leaves none out is ./... itself.
func (s shardSelection) args(dirs []string) []string {
	var out []string
	if s.run != "" {
		out = append(out, "-run", s.run)
	}
	if s.skip != "" {
		out = append(out, "-skip", s.skip)
	}
	if s.every && len(s.not) == 0 {
		return append(out, "./...")
	}
	pkgs := s.dirs
	if s.every {
		pkgs = nil
		for _, d := range dirs {
			if !slices.Contains(s.not, d) {
				pkgs = append(pkgs, d)
			}
		}
	}
	for _, d := range pkgs {
		out = append(out, "./"+d)
	}
	return out
}

// treeTests is the top-level tests of every package of the module at the root of fsys, by
// package folder below the module ("." for the root's own): every function of a _test.go file
// that go test runs as a test, a fuzz target or an example. It reads the module's folders as
// go's ./... does, leaving out testdata, folders whose name begins with . or _, and folders that
// hold a module of their own, and node_modules, which no Go file of the tree is in. A file is
// read whatever its build constraint, so a test of one system alone is still a test of the tree.
func treeTests(fsys fs.FS) (map[string][]string, error) {
	tests := map[string][]string{}
	fset := token.NewFileSet()
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != "." && goSkipsDir(fsys, p, name) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil
		}
		names, err := fileTests(fset, fsys, p)
		if len(names) > 0 {
			tests[path.Dir(p)] = append(tests[path.Dir(p)], names...)
		}
		return err
	})
	if err != nil {
		return tests, fmt.Errorf("walk dir: %w", err)
	}
	return tests, nil
}

// goSkipsDir says whether ./... leaves out the folder p, named name: testdata, a folder whose
// name begins with . or _, one that holds a module of its own, and node_modules.
func goSkipsDir(fsys fs.FS, p, name string) bool {
	if name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	_, err := fs.Stat(fsys, path.Join(p, "go.mod"))
	return err == nil
}

// fileTests is the top-level tests of the test file p, in the order it declares them.
func fileTests(fset *token.FileSet, fsys fs.FS, p string) ([]string, error) {
	src, err := fs.ReadFile(fsys, p)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	f, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parser parse file: %w", err)
	}
	var names []string
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && goTestFunc(fn) {
			names = append(names, fn.Name.Name)
		}
	}
	return names, nil
}

// goTestFunc says whether fn is one go test runs at the top level, as go test's own reading of a
// test file does: a function with no receiver or type parameters, named Test, Fuzz or Example
// alone or followed by a name that does not begin with a lower-case letter, with one parameter
// for a test or a fuzz target and none for an example, and no result. TestMain is no test.
func goTestFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Type.TypeParams != nil || fn.Type.Results != nil || fn.Name.Name == "TestMain" {
		return false
	}
	params := fn.Type.Params.NumFields()
	for _, p := range []struct {
		prefix string
		params int
	}{{"Test", 1}, {"Fuzz", 1}, {"Example", 0}} {
		rest, ok := strings.CutPrefix(fn.Name.Name, p.prefix)
		if !ok {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(rest); rest != "" && unicode.IsLower(r) {
			return false
		}
		return params == p.params
	}
	return false
}

// shardProblems is what keeps the shards of either split leg, ubuntu's or Windows', from running
// every test of tests exactly once: a test no shard of the leg runs or more than one does, a
// listed test the tree does not have, and a test of the mount namespace's rerun (DiskIs in its
// name) listed in internal-a, whose job has no such rerun.
func shardProblems(tests map[string][]string, l shardTests) []string {
	var out []string
	for _, parts := range [][]string{shardParts(), lightParts(), windowsParts()} {
		var sels []shardSelection
		for _, part := range parts {
			s, err := l.of(part)
			if err != nil {
				return []string{err.Error()}
			}
			sels = append(sels, s)
		}
		out = append(out, placementProblems(tests, parts, sels)...)
	}
	return append(out, listProblems(tests, l)...)
}

// placementProblems is each test of tests that the shards sels, named by parts in the same
// order, run in no shard or in more than one.
func placementProblems(tests map[string][]string, parts []string, sels []shardSelection) []string {
	var out []string
	dirs := slices.Sorted(maps.Keys(tests))
	for _, d := range dirs {
		for _, name := range tests[d] {
			var in []string
			for i, s := range sels {
				if s.runs(d, name) {
					in = append(in, parts[i])
				}
			}
			if len(in) != 1 {
				out = append(out, fmt.Sprintf("%s %s runs in %d shards, not one: %v", d, name, len(in), in))
			}
		}
	}
	return out
}

// listProblems is each test of the list l that the tree's tests lack, and each DiskIs test listed
// in internal-a.
func listProblems(tests map[string][]string, l shardTests) []string {
	var out []string
	for _, c := range []struct {
		dir   string
		names []string
	}{{shardJourneys, l.crash}, {shardJourneys, l.journeysB}, {shardInternal, l.internalA}} {
		for _, name := range c.names {
			if !slices.Contains(tests[c.dir], name) {
				out = append(out, fmt.Sprintf("%s %s is listed but the tree has no such test: take it out of %s", c.dir, name, shardList))
			}
		}
	}
	for _, name := range l.internalA {
		if strings.Contains(name, "DiskIs") {
			out = append(out, fmt.Sprintf("%s %s mounts a disk, so it reruns in a mount namespace, which internal-b's job has and internal-a's has not: take it out of %s", shardInternal, name, shardList))
		}
	}
	return out
}

// runTestShard is the test-shard command: the go test arguments of one shard over the tree in
// -C, one a line, read from gate/test-shards.txt, with how many top-level tests the shard runs
// said on stderr. It is red, and prints nothing, when the list cannot be read, when the tree's
// tests cannot be, and when the shards would not run every test of the tree exactly once.
func runTestShard(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("test-shard", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the root of the tree")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 {
		talk.Text(usage)
		return exitUsage
	}
	part := fl.Arg(0)
	fail := func(err error) int {
		talk.Text("gragas-dev test-shard: " + err.Error() + "\n")
		return exitFailed
	}
	data, err := os.ReadFile(filepath.Join(*dir, filepath.FromSlash(shardList)))
	if err != nil {
		return fail(err)
	}
	l, err := parseShards(string(data))
	if err != nil {
		return fail(fmt.Errorf("%s: %w", shardList, err))
	}
	sel, err := l.of(part)
	if err != nil {
		return fail(err)
	}
	tests, err := treeTests(os.DirFS(*dir))
	if err != nil {
		return fail(err)
	}
	if p := shardProblems(tests, l); len(p) > 0 {
		return fail(errors.New(strings.Join(p, "\n")))
	}
	out, err := goOver(ctx, environ, *dir, "list", "./...")
	if err != nil {
		return fail(err)
	}
	dirs, err := packageDirs(string(out))
	if err != nil {
		return fail(err)
	}
	n, pkgs := sel.count(tests)
	(&say.Speaker{W: stdout}).Text(strings.Join(sel.args(dirs), "\n") + "\n")
	talk.Text(fmt.Sprintf("%sshard %s runs its top-level tests in %d packages\n%s\n", reportMark, part, pkgs, countLine(n, "tests")))
	return exitDone
}

// packageDirs is the folder below the module of each import path go list printed ("." for the
// module's own package).
func packageDirs(listed string) ([]string, error) {
	var dirs []string
	for pkg := range strings.FieldsSeq(listed) {
		if pkg == module {
			dirs = append(dirs, ".")
			continue
		}
		rel, ok := strings.CutPrefix(pkg, module+"/")
		if !ok {
			return nil, fmt.Errorf("go list named %s, a package outside %s", pkg, module)
		}
		dirs = append(dirs, rel)
	}
	return dirs, nil
}

// count is how many of tests the selection runs, and in how many packages.
func (s shardSelection) count(tests map[string][]string) (n, pkgs int) {
	for d, names := range tests {
		had := n
		for _, name := range names {
			if s.runs(d, name) {
				n++
			}
		}
		if n > had {
			pkgs++
		}
	}
	return n, pkgs
}
