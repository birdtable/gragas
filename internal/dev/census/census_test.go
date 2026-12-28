package census_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	stdcensus "github.com/birdtable/go-testkit/census"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/dev/census"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// The fake go tool's ports: two systems on the arch x, and one of them on
// y too, which the other lacks, so y is left out.
const dist = `[
 {"GOOS": "aos", "GOARCH": "x", "FirstClass": true},
 {"GOOS": "bos", "GOARCH": "x", "FirstClass": true},
 {"GOOS": "aos", "GOARCH": "y", "FirstClass": true},
 {"GOOS": "cos", "GOARCH": "x", "FirstClass": false}
]`

// fakeGo is a go tool that answers the dist list with dist and go list std
// with listing[GOOS]; it starts no program.
func fakeGo(dist string, listing map[string]string) stdcensus.Go {
	return func(_ context.Context, env []string, args ...string) ([]byte, error) {
		if slices.Equal(args, stdcensus.DistArgs()) {
			return []byte(dist), nil
		}
		if !slices.Equal(args, stdcensus.ListArgs()) {
			return nil, errors.New("the fake go tool was asked " + strings.Join(args, " "))
		}
		for _, e := range env {
			if goos, ok := strings.CutPrefix(e, "GOOS="); ok {
				return []byte(listing[goos]), nil
			}
		}
		return nil, errors.New("the fake go tool was given no GOOS")
	}
}

// goroot is a GOROOT that plants one identifier of each reason in package
// p, one that differs in nothing, a package of internal no program may
// import, and runtime. Each reach plant is red when its rule goes: TwoHop
// without the fixed point (it sorts before mid), Inner and Other without
// internal packages or a value's names, CallsMethod without the dot of a
// method's name, ViaMethod without exported methods, and runtime.Caller
// without the stop at runtime's helpers.
func goroot() fstest.MapFS {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"src/p/common.go": file(`package p

import (
	"internal/q"
	"syscall"
)

// Same is the same everywhere.
func Same() {}

// Helped calls a helper each system has its own of.
func Helped() { helper() }

// TwoHop calls a helper that calls one each system has its own of.
func TwoHop() { mid() }

func mid() { helper() }

// Inner calls an internal package's helper each system has its own of.
func Inner() { q.PerSys() }

// Other is another package's constant, which each system has its own of.
const Other = q.Sep

// T holds methods.
type T struct{}

// helper is a method named as the per-system func is.
func (T) helper() {}

// CallsMethod calls the method, which is the same everywhere.
func CallsMethod() { T{}.helper() }

// Exported calls the per-system helper.
func (T) Exported() { helper() }

// ViaMethod reaches the helper through the exported method.
func ViaMethod() { T{}.Exported() }

// Sys reaches syscall.
func Sys() error { return syscall.EINVAL }

// Wraps reaches Sys through settle, a root.
func Wraps() error { return settle() }

func settle() error { return Sys() }

// Doc says one thing. It works on aos alone.
func Doc() {}
`),
		"src/p/p_a.go":             file("package p\n\nfunc helper() {}\n\n// Only is one system's.\nfunc Only() {}\n\nconst Sep = '/'\n\nvar Var = 1\n"),
		"src/p/p_b.go":             file("package p\n\nfunc helper() {}\n\nconst Sep = '\\\\'\n\nvar Var = 2\n"),
		"src/internal/q/q.go":      file("package q\n\nfunc Hidden() {}\n"),
		"src/internal/q/q_a.go":    file("package q\n\nfunc PerSys() {}\n\nconst Sep = 1\n"),
		"src/internal/q/q_b.go":    file("package q\n\nfunc PerSys() {}\n\nconst Sep = 2\n"),
		"src/runtime/common.go":    file("package runtime\n\n// Caller is judged on its own declaration.\nfunc Caller() { callers() }\n"),
		"src/runtime/runtime_a.go": file("package runtime\n\nfunc callers() {}\n"),
		"src/runtime/runtime_b.go": file("package runtime\n\nfunc callers() {}\n"),
	}
}

func listing() map[string]string {
	return map[string]string{
		"aos": "p common.go p_a.go\ninternal/q q.go q_a.go\nruntime common.go runtime_a.go\n",
		"bos": "p common.go p_b.go\ninternal/q q.go q_b.go\nruntime common.go runtime_b.go\n",
	}
}

// theCensus is a census of three identifiers, two of one package.
func theCensus() *stdcensus.Census {
	return &stdcensus.Census{Differ: []stdcensus.Ident{
		{Name: "os.Exit", Why: []string{stdcensus.WhySyscall}},
		{Name: "os/exec.Cmd.Run", Why: []string{stdcensus.WhyDoc}},
		{Name: "syscall.Kill", Why: []string{stdcensus.WhyPartial}},
	}}
}

// theLint holds a row for each ban of theList.
func theLint() census.Lint {
	return census.Lint{
		Forbid: []census.Forbid{{Pattern: `^os\.Exit$`, Msg: "go.errors.4: only main exits"}},
		Deny:   []census.Deny{{Pkg: "syscall", Desc: "arch.ports.24: no syscall", Files: []string{"$all"}}},
	}
}

const theList = `# a comment and a blank line say nothing

os.Exit ban go.errors.4
os/exec.Cmd.Run later the move to a platform call
syscall.* ban arch.ports.24
`

func TestTheListIsHeldToTheCensusAndTheLint(t *testing.T) {
	t.Parallel()
	ds, bad := census.ParseDecisions(theList)
	if len(bad) != 0 || len(ds) != 3 {
		t.Fatalf("the list read as %v, with %v", ds, bad)
	}
	if got := census.Hold(theCensus(), ds, theLint()); len(got) != 0 {
		t.Errorf("the list with its census and lint is refused: %v", got)
	}
	exact := census.Lint{Forbid: theLint().Forbid, Deny: []census.Deny{{Pkg: "syscall$", Desc: "arch.ports.24: no syscall", Files: []string{"$all"}}}}
	if got := census.Hold(theCensus(), ds, exact); len(got) != 0 {
		t.Errorf("a package ban held to a deny of that package alone, syscall$, is refused: %v", got)
	}
	for _, tc := range []struct {
		name string
		c    *stdcensus.Census
		list string
		lint census.Lint
		want string
	}{
		{"an undecided identifier", &stdcensus.Census{Differ: append(theCensus().Differ, stdcensus.Ident{Name: "os.Getpid", Why: []string{stdcensus.WhySyscall}})}, theList, theLint(),
			"os.Getpid differs by system (reaches syscall) and has no line in gate/os-api.txt"},
		{"a line the census does not find", &stdcensus.Census{Differ: theCensus().Differ[1:]}, theList, theLint(),
			"os.Exit names nothing the census found"},
		{"a package line the census finds nothing of", &stdcensus.Census{Differ: theCensus().Differ[:2]}, theList, theLint(),
			"syscall.* names nothing the census found"},
		{"an identifier decided twice", theCensus(), theList + "syscall.Kill allow a reason\n", theLint(),
			"syscall.Kill is decided by its own line and by line"},
		{"a ban with no forbidigo row", theCensus(), theList, census.Lint{Deny: theLint().Deny},
			"os.Exit is banned under go.errors.4 and no forbidigo row matches os.Exit"},
		{"a ban whose row is another rule's", theCensus(), theList, census.Lint{Forbid: []census.Forbid{{Pattern: `^os\.Exit$`, Msg: "cli.config.3: no"}}, Deny: theLint().Deny},
			"no forbidigo row matches os.Exit with a message that opens with go.errors.4"},
		{"a ban whose row is another package's", theCensus(), theList, census.Lint{Forbid: []census.Forbid{{Pattern: `^os\.Exit$`, Pkg: `^other/os$`, Msg: "go.errors.4: no"}}, Deny: theLint().Deny},
			"no forbidigo row matches os.Exit"},
		{"a package ban with no depguard deny", theCensus(), theList, census.Lint{Forbid: theLint().Forbid},
			"no depguard rule on every file denies syscall"},
		{"a package ban whose deny holds some files only", theCensus(), theList, census.Lint{Forbid: theLint().Forbid, Deny: []census.Deny{{Pkg: "syscall", Desc: "arch.ports.24: no", Files: []string{"**/a/**"}}}},
			"no depguard rule on every file denies syscall"},
		{"a package ban whose deny is another package alone", theCensus(), theList, census.Lint{Forbid: theLint().Forbid, Deny: []census.Deny{{Pkg: "syscall/js$", Desc: "arch.ports.24: no", Files: []string{"$all"}}}},
			"no depguard rule on every file denies syscall"},
		{"a package ban whose deny ends in more than one $", theCensus(), theList, census.Lint{Forbid: theLint().Forbid, Deny: []census.Deny{{Pkg: "syscall$$", Desc: "arch.ports.24: no", Files: []string{"$all"}}}},
			"no depguard rule on every file denies syscall"},
		{"a census that read nothing", &stdcensus.Census{}, theList, theLint(),
			stdcensus.ErrNoIdent.Error()},
		{"no census", nil, theList, theLint(),
			stdcensus.ErrNoIdent.Error()},
	} {
		ds, bad := census.ParseDecisions(tc.list)
		if len(bad) != 0 {
			t.Fatalf("%s: the list does not read: %v", tc.name, bad)
		}
		got := census.Hold(tc.c, ds, tc.lint)
		if !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, tc.want) }) {
			t.Errorf("%s: want a problem that says %q, got %v", tc.name, tc.want, got)
		}
	}
}

// rootedList decides what differs by its own declarations in goroot, and
// allows the two roots of internal/q and p.helper, which the rest reaches.
const rootedList = `internal/q.PerSys allow a reason
internal/q.Sep allow a reason
p.Doc allow a reason
p.Only later the move to a platform call
p.Sep later the move to a platform call
p.Sys allow a reason
p.Var allow a reason
p.helper allow a reason
`

func TestAnAllowedRootSettlesWhatReachesItAlone(t *testing.T) {
	t.Parallel()
	c, err := stdcensus.Take(t.Context(), fakeGo(dist, listing()), goroot())
	if err != nil {
		t.Fatal(err)
	}
	ds, bad := census.ParseDecisions(rootedList)
	if len(bad) != 0 {
		t.Fatalf("the list does not read: %v", bad)
	}
	if got := census.Hold(c, ds, census.Lint{}); len(got) != 0 {
		t.Errorf("an allow on each root settles what reaches it alone, yet the list is refused: %v", got)
	}
	without := strings.Replace(rootedList, "p.helper allow a reason\n", "", 1)
	ds, _ = census.ParseDecisions(without)
	got := census.Hold(c, ds, census.Lint{})
	for _, name := range []string{"p.Helped", "p.T.Exported", "p.TwoHop", "p.ViaMethod"} {
		if !slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, name+" differs by system") }) {
			t.Errorf("with p.helper undecided, %s reaches it and wants a line; the problems are %v", name, got)
		}
	}
	if slices.ContainsFunc(got, func(p string) bool { return strings.HasPrefix(p, "p.Inner ") }) {
		t.Errorf("p.Inner reaches only internal/q.PerSys, which is decided, yet wants a line: %v", got)
	}
	ds, _ = census.ParseDecisions("internal/q.Hidden allow a reason\n" + rootedList)
	if got := census.Hold(c, ds, census.Lint{}); !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, "internal/q.Hidden names nothing the census found") }) {
		t.Errorf("a root line on a name that differs in nothing is held: %v", got)
	}
	ds, _ = census.ParseDecisions("crypto/internal/entropy/v1.0.0.Seed allow a reason\n")
	if len(ds) != 1 || ds[0].Path() != "crypto/internal/entropy/v1.0.0" {
		t.Errorf("a versioned element read as %v: its dots that a digit follows are the path's", ds)
	}
}

// TestALineOnAnExportedNameIsNoRoot: the census's Reaches says yes to an
// exported func, const or var that differs, and a line on one is still held
// to the census's own entry for it, not taken as a root's. Planted: the
// entry of each gone, with its line left.
func TestALineOnAnExportedNameIsNoRoot(t *testing.T) {
	t.Parallel()
	ds, bad := census.ParseDecisions(rootedList)
	if len(bad) != 0 {
		t.Fatalf("the list does not read: %v", bad)
	}
	for _, name := range []string{"p.Only", "p.Sep", "p.Var"} {
		c, err := stdcensus.Take(t.Context(), fakeGo(dist, listing()), goroot())
		if err != nil {
			t.Fatal(err)
		}
		if !c.Reaches(name) {
			t.Fatalf("the census does not reach %s, so the plant plants nothing", name)
		}
		read := len(c.Differ)
		c.Differ = slices.DeleteFunc(c.Differ, func(id stdcensus.Ident) bool { return id.Name == name })
		if len(c.Differ) != read-1 {
			t.Fatalf("the census has %d entries for %s, want one", read-len(c.Differ), name)
		}
		got := census.Hold(c, ds, census.Lint{})
		if len(got) != 1 || !strings.Contains(got[0], name+" names nothing the census found") {
			t.Errorf("a line on %s, which has no entry, is taken as a root's: want one problem that says it names nothing the census found, got %v", name, got)
		}
	}
}

// TestABanSettlesNoWrapperButAnAllowedRootDoes plants the two sides of
// the rule for a root. A ban says the difference is wrong,
// so a name that reaches a banned one is banned too, or allowed with its own
// reason, and with no line it is red. An allow says the difference is fine,
// so the same wrapper, reaching the banned name only through an allowed
// root, is green.
func TestABanSettlesNoWrapperButAnAllowedRootDoes(t *testing.T) {
	t.Parallel()
	c, err := stdcensus.Take(t.Context(), fakeGo(dist, listing()), goroot())
	if err != nil {
		t.Fatal(err)
	}
	banned := strings.Replace(rootedList, "p.Sys allow a reason\n", "p.Sys ban go.errors.4\n", 1)
	lint := census.Lint{Forbid: []census.Forbid{{Pattern: `^p\.Sys$`, Msg: "go.errors.4: a stand-in row"}}}
	wraps := func(p string) bool { return strings.HasPrefix(p, "p.Wraps differs by system") }
	for _, tc := range []struct {
		name, list string
		red        bool
	}{
		{"a wrapper of a banned name with no line", banned, true},
		{"the same wrapper through an allowed root", banned + "p.settle allow a reason\n", false},
	} {
		ds, bad := census.ParseDecisions(tc.list)
		if len(bad) != 0 {
			t.Fatalf("%s: the list does not read: %v", tc.name, bad)
		}
		got := census.Hold(c, ds, lint)
		if slices.ContainsFunc(got, wraps) != tc.red {
			t.Errorf("%s: want p.Wraps red %v, got the problems %v", tc.name, tc.red, got)
		}
		if others := slices.DeleteFunc(slices.Clone(got), wraps); len(others) != 0 {
			t.Errorf("%s: want no problem but p.Wraps's, got %v", tc.name, others)
		}
	}
}

func TestAListThatDoesNotReadIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, list, want string }{
		{"a line with no rest", "os.Exit ban\n", "is not <name> <kind> <rest>"},
		{"an unknown kind", "os.Exit refuse go.errors.4\n", `has the kind "refuse"`},
		{"a ban that names no rule id", "os.Exit ban only main exits\n", "a ban names one rule id"},
		{"an allowed package", "syscall.* allow it is fine\n", "a whole package is banned or later, never allowed"},
		{"a name with no identifier", "os ban go.errors.4\n", "is not <import path>.<Name>"},
		{"a name of no shape", "os.Exit-now ban go.errors.4\n", "is not <import path>.<Name>"},
		{"a banned root", "os.exit ban go.errors.4\n", "is a root, which only allow decides"},
		{"a banned root of internal", "internal/poll.FD ban go.errors.4\n", "is a root, which only allow decides"},
		{"a later root", "net..listenUnix later the move to a platform call\n", "is a root, which only allow decides"},
		{"a package of internal", "internal/poll.* later the move to a platform call\n", "names a package no program outside std may import"},
		{"a name decided twice", "os.Exit ban go.errors.4\nos.Exit allow a reason\n", "os.Exit is decided twice (line 1 too)"},
		{"a line out of order", "os/exec.Cmd ban cli.process.1\nos.Exit ban go.errors.4\n", "os.Exit comes before os/exec.Cmd (line 1) in byte order"},
	} {
		_, bad := census.ParseDecisions(tc.list)
		if !slices.ContainsFunc(bad, func(p string) bool { return strings.Contains(p, tc.want) }) {
			t.Errorf("%s: want a problem that says %q, got %v", tc.name, tc.want, bad)
		}
	}
}

func TestTheLaterLinesOnlyShrink(t *testing.T) {
	t.Parallel()
	read := func(s string) []census.Decision {
		ds, bad := census.ParseDecisions(s)
		if len(bad) != 0 {
			t.Fatalf("%q does not read: %v", s, bad)
		}
		return ds
	}
	const a, b = "os.Chmod later the move to a platform call\n", "os.Chown later the move to a platform call\n"
	if got := census.LaterGrown(read(a), read(a+b)); len(got) != 0 {
		t.Errorf("a later line that went is refused: %v", got)
	}
	if got := census.LaterGrown(read("os.Chmod ban cli.process.1\n"+b), read(a+b)); len(got) != 0 {
		t.Errorf("a later line that became a ban is refused: %v", got)
	}
	for _, tc := range []struct{ name, head, base string }{
		{"an added later line", a + b, a},
		{"an allowed identifier made later", a + b, a + "os.Chown allow a reason\n"},
		{"a later line on a base with none", a, "os.Chmod allow a reason\n"},
	} {
		got := census.LaterGrown(read(tc.head), read(tc.base))
		if len(got) != 1 || !strings.Contains(got[0], "was not later at the merge base") {
			t.Errorf("%s: want one problem that says it was not later at the merge base, got %v", tc.name, got)
		}
	}
}

// TestALaterLineSaysWhatItWaitsForInWords: a later line that cites an
// issue's or a plan row's number is refused, and one in words passes.
func TestALaterLineSaysWhatItWaitsForInWords(t *testing.T) {
	t.Parallel()
	c := &stdcensus.Census{Differ: []stdcensus.Ident{{Name: "os.Chmod"}}}
	for _, tc := range []struct {
		rest    string
		refused bool
	}{
		{"#1750 L6", true},
		{"the move in #12", true},
		{"row L11a of the plan", true},
		{"the tests' move to a mode helper", false},
	} {
		ds, bad := census.ParseDecisions("os.Chmod later " + tc.rest + "\n")
		if len(bad) != 0 {
			t.Fatalf("%q does not read: %v", tc.rest, bad)
		}
		got := census.Hold(c, ds, census.Lint{})
		if refused := len(got) == 1 && strings.Contains(got[0], "cites a number"); refused != tc.refused || (!tc.refused && len(got) != 0) {
			t.Errorf("later %q: refused is %v, want %v; the problems are %v", tc.rest, refused, tc.refused, got)
		}
	}
}
