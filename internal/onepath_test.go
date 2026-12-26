package internal

// One path to a pinned release: every command that reads the parent
// or an import a rulebook pins reads it through one function, coreapi's
// readPinned. It alone fetches a release (release.Fetch), reads the cache
// alone (release.Held) and reads what the release's files say (tableContent),
// so each read is held to the pin's content hash and the release's digest list
// the same way. A project's installed package is looked at in one place too:
// coreapi's looking, the medium explain and query read a project's release
// through where no copy was fetched, alone takes a filled copy (release.Filled) or fills one
// (release.Fill), so no reader has an order of looking of its own. This test
// type-checks every non-test package of the module that depends on the release
// or the contract package, and fails on each use of those five outside its one
// place; then, in coreapi, it follows the calls from each command that
// reads a pinned release and fails on one that does not reach readPinned.

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	// pinnedPkg is the package of the one function, coreapi.
	pinnedPkg = "internal/core/api"
	// pinnedFunc is that function.
	pinnedFunc = "readPinned"
	// pinnedReader is pinnedFunc as a use names it.
	pinnedReader = pinnedPkg + "." + pinnedFunc
	// lookingReader is the one place that looks at a project's installed
	// package and its filled copy, as a use names it.
	lookingReader = pinnedPkg + ".looking.Held"
	// contentReader is coreapi's reader of what a held release's files say.
	contentReader = "tableContent"
)

// pinnedSinks is the functions of other packages only readPinned, or looking
// for the last two, may use, by package.
func pinnedSinks() map[string][]string {
	return map[string][]string{
		"internal/core/release": {"Fetch", "Held", "Filled", "Fill"},
	}
}

// pinnedUses is each function its one place has to use, as a use names it.
func pinnedUses() []string {
	return []string{"(release.Fetch)", "(release.Held)", "(coreapi." + contentReader + ")", "(release.Filled)", "(release.Fill)"}
}

// placeOf is the one place the use at may be in.
func placeOf(at string) string {
	if strings.HasSuffix(at, "(release.Filled)") || strings.HasSuffix(at, "(release.Fill)") {
		return lookingReader
	}
	return pinnedReader
}

// bundleReaders is coreapi's operations of the commands that read a pinned
// release: rule exclude and include, bind, rebind and unbind, resolve,
// validate and check.
func bundleReaders() []string {
	return []string{"ResolveChain", "ValidateReleased", "CheckRulebook"}
}

// pinnedWalk is what the walk needs: the export data of the packages read.
type pinnedWalk struct {
	module string
	fset   *token.FileSet
	pkgs   map[string]exportedPkg
	imp    types.Importer
	// is says which functions' uses read answers: sink, unless a test sets
	// another.
	is func(*types.Func) bool
}

// pinnedRead is what the walk finds in a package: each use of a sink, as the
// function it is in and where, and, by function, the package's own
// functions each one names.
type pinnedRead struct {
	uses  []string
	calls map[*types.Func][]*types.Func
	pkg   *types.Package
}

// sinkUsers is each package of the module, relative to it, that depends on
// a sink's package, the sinks' own packages left out.
func sinkUsers(module string) ([]string, error) {
	var out []string
	err := golist(func(dec *json.Decoder) error {
		var l struct {
			ImportPath string
			Deps       []string
		}
		if err := dec.Decode(&l); err != nil {
			return err
		}
		rel := strings.TrimPrefix(l.ImportPath, module+"/")
		if _, own := pinnedSinks()[rel]; own {
			return nil
		}
		for p := range pinnedSinks() {
			if slices.Contains(l.Deps, module+"/"+p) {
				out = append(out, rel)
				return nil
			}
		}
		return nil
	}, "-json=ImportPath,Deps", "./...")
	return out, err
}

func newPinnedWalk(t *testing.T, module string, scope []string) *pinnedWalk {
	t.Helper()
	want := slices.Clone(scope)
	for p := range pinnedSinks() {
		want = append(want, p)
	}
	pkgs, err := exported(module, want)
	if err != nil {
		t.Fatal(err)
	}
	w := &pinnedWalk{module: module, fset: token.NewFileSet(), pkgs: pkgs}
	w.is = w.sink
	w.imp = fromExports(w.fset, pkgs)
	for p, names := range pinnedSinks() {
		pkg, err := w.imp.Import(module + "/" + p)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if _, ok := pkg.Scope().Lookup(n).(*types.Func); !ok {
				t.Fatalf("%s has no func %s: the walk would hold nothing; name the sink again", p, n)
			}
		}
	}
	return w
}

// parsedFiles is the non-test files of the package rel.
func (w *pinnedWalk) parsedFiles(rel string) ([]*ast.File, error) {
	l := w.pkgs[w.module+"/"+rel]
	var files []*ast.File
	for _, name := range l.GoFiles {
		f, err := parser.ParseFile(w.fset, filepath.Join(root, rel, name), nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// sink is whether fn is one of the sinks: a func, no method, of a sink's
// package, by its name, or coreapi's contentReader.
func (w *pinnedWalk) sink(fn *types.Func) bool {
	if fn.Pkg() == nil || fn.Signature().Recv() != nil {
		return false
	}
	rel := strings.TrimPrefix(fn.Pkg().Path(), w.module+"/")
	return rel == pinnedPkg && fn.Name() == contentReader || slices.Contains(pinnedSinks()[rel], fn.Name())
}

// read type-checks files as the package rel and answers each use of a sink,
// and the calls between its own functions.
func (w *pinnedWalk) read(rel string, files []*ast.File) (pinnedRead, error) {
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: w.imp}
	pkg, err := conf.Check(w.module+"/"+rel, w.fset, files, info)
	if err != nil {
		return pinnedRead{}, err
	}
	out := pinnedRead{calls: map[*types.Func][]*types.Func{}, pkg: pkg}
	for _, f := range files {
		for _, d := range f.Decls {
			in := rel + "." + declName(d)
			var from *types.Func
			if fd, ok := d.(*ast.FuncDecl); ok {
				from, _ = info.Defs[fd.Name].(*types.Func)
			}
			ast.Inspect(d, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				fn, ok := info.Uses[id].(*types.Func)
				if !ok {
					return true
				}
				fn = fn.Origin()
				if w.is(fn) {
					out.uses = append(out.uses, fmt.Sprintf("%s at %s (%s.%s)", in, w.fset.Position(id.Pos()), fn.Pkg().Name(), fn.Name()))
				}
				if from != nil && fn.Pkg() == pkg {
					out.calls[from] = append(out.calls[from], fn)
				}
				return true
			})
		}
	}
	return out, nil
}

// callsReach is whether from reaches to by the calls.
func callsReach(calls map[*types.Func][]*types.Func, from, to *types.Func) bool {
	seen := map[*types.Func]bool{from: true}
	next := []*types.Func{from}
	for len(next) > 0 {
		fn := next[0]
		next = next[1:]
		if fn == to {
			return true
		}
		for _, c := range calls[fn] {
			if !seen[c] {
				seen[c] = true
				next = append(next, c)
			}
		}
	}
	return false
}

// strayUses is each use that is not in its one place, as the error that says so.
func strayUses(uses []string) []string {
	var out []string
	for _, at := range uses {
		if one := placeOf(at); !strings.HasPrefix(at, one+" at ") {
			out = append(out, at+" reads a pinned release outside "+one+", so it is not held to the pin's hash and the digest list the one path holds it to")
		}
	}
	return out
}

// TestOnePathReadsAPinnedRelease: across the module, release.Fetch,
// release.Held and tableContent are used in coreapi's readPinned and nowhere
// else, release.Filled and release.Fill in its looking and nowhere else, each
// of them at least once there; and every command that reads a pinned release reaches
// readPinned. Risk: a command that reads a
// parent or an import some other way, unheld to its content hash, or one
// that fetches where it should read the cache alone.
func TestOnePathReadsAPinnedRelease(t *testing.T) {
	t.Parallel()
	module := table(t).Module
	scope, err := sinkUsers(module)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(scope, pinnedPkg) {
		t.Fatalf("%s depends on no sink's package: the walk holds nothing", pinnedPkg)
	}
	w := newPinnedWalk(t, module, scope)
	var uses []string
	var api pinnedRead
	for _, rel := range scope {
		files, err := w.parsedFiles(rel)
		if err != nil {
			t.Fatal(err)
		}
		r, err := w.read(rel, files)
		if err != nil {
			t.Fatalf("%s does not type-check, so its reads of a release are not read: %v", rel, err)
		}
		uses = append(uses, r.uses...)
		if rel == pinnedPkg {
			api = r
		}
	}
	for _, e := range strayUses(uses) {
		t.Error(e)
	}
	for _, at := range pinnedUses() {
		if !slices.ContainsFunc(uses, func(u string) bool { return strings.HasPrefix(u, placeOf(at)+" at ") && strings.HasSuffix(u, at) }) {
			t.Errorf("%s does not use %s: the guard holds nothing; name the one path again", placeOf(at), at)
		}
	}
	one, ok := api.pkg.Scope().Lookup(pinnedFunc).(*types.Func)
	if !ok {
		t.Fatalf("%s has no func %s", pinnedPkg, pinnedFunc)
	}
	for _, name := range bundleReaders() {
		op, ok := api.pkg.Scope().Lookup(name).(*types.Func)
		if !ok {
			t.Errorf("%s has no operation %s: a command that reads a pinned release was renamed; name it again here", pinnedPkg, name)
			continue
		}
		if !callsReach(api.calls, op, one) {
			t.Errorf("%s.%s does not reach %s: the command reads its pinned release some other way, or not at all", pinnedPkg, name, pinnedFunc)
		}
	}
	t.Logf("read %d packages that depend on the release or the contract package; the sinks are used %d times", len(scope), len(uses))
}

// TestAPlantedReadOfAReleaseIsFound: a use of each sink outside its one place,
// as a call, as a value, and from another coreapi function, is found; the
// same uses in that place are not, and neither place may do the other's. Risk: a walk that reads only one
// spelling.
func TestAPlantedReadOfAReleaseIsFound(t *testing.T) {
	t.Parallel()
	module := table(t).Module
	w := newPinnedWalk(t, module, []string{"internal/port", "internal/model/contract"})
	head := "package planted\n\nimport (\n\t\"context\"\n\n\t\"" + module + "/internal/core/release\"\n\t\"" + module + "/internal/port\"\n)\n\nvar _ context.Context\nvar _ port.Ports\ntype Release struct{}\ntype looking struct{}\nvar _ = release.Fetch\nfunc tableContent() {}\n\n"
	body := "func f(ctx context.Context, p port.Ports) {\n\t_, _ = release.Fetch(ctx, port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, \"\", release.Want{}, nil)\n\t_, _ = release.Held(ctx, p.Medium, p.Remote, p.Tree, \"\", release.Want{})\n\ttableContent()\n\t_, _ = release.Filled(ctx, p.Medium, release.Want{})\n\t_, _ = release.Fill(ctx, p.Medium, p.Tree, \"\", release.Want{})\n}\n"
	for _, c := range []struct {
		name, path, fn string
		want, uses     int
	}{
		{"another package", "internal/planted", "f", 4, 4},
		{"another coreapi function", pinnedPkg, "f", 5, 5},
		{"readPinned itself", pinnedPkg, pinnedFunc, 2, 5},
		{"looking itself", pinnedPkg, "(looking) Held", 3, 5},
	} {
		src := head + strings.Replace(body, "func f(", "func "+c.fn+"(", 1)
		f, err := parser.ParseFile(w.fset, "planted.go", src, 0)
		if err != nil {
			t.Fatalf("%s: the plant does not parse: %v", c.name, err)
		}
		r, err := w.read(c.path, []*ast.File{f})
		if err != nil {
			t.Fatalf("%s: the plant does not type-check: %v", c.name, err)
		}
		// the package-level vars of the head are uses outside any function
		got := strayUses(r.uses)
		if len(got) != c.want+1 || len(r.uses) != c.uses+1 {
			t.Errorf("%s: found %v of %v; want %d strays in %s and the head's 1", c.name, got, r.uses, c.want, c.fn)
		}
	}
}
