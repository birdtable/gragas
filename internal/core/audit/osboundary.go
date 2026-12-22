package audit

import (
	"context"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// boundarySystems is the systems a platform library is built for, in the
// order its findings name them.
func boundarySystems() []string { return []string{"linux", "darwin", "windows"} }

// boundaryArches is the architectures a file counts as built on: a file built
// for a system on one of them is built for that system.
func boundaryArches() []string { return []string{"amd64", "arm64"} }

// boundaryItem is one thing os-boundary finds, and the files it names: a live
// exemption row of each of them, or a unit that does not judge the rule at
// the first, takes it away.
type boundaryItem struct {
	files []string
	text  string
}

// boundaryFile is one non-test Go file of a package as os-boundary reads it:
// its package's name, whether it names a system (NamesAnOS), the systems of
// the list it is built for with cgo off, whether it is built for one of them
// with cgo on, its top-level identifiers (Name, or Type.Method) with the text
// of what each exports, its exported identifiers whose type names syscall
// or golang.org/x/sys, what each other exported identifier and each type
// shows an importer (typeUse), and whether it imports one of those packages
// with a dot.
type boundaryFile struct {
	path    string
	pkg     string
	names   bool
	systems []string
	withCgo bool
	decls   map[string]string
	sysAPI  []string
	uses    map[string]typeUse
	types   map[string]typeUse
	dotSys  bool
}

// readOSBoundary is the platform-library half of arch.ports: each package of
// the repository read statically, with no build tool and no build tags of
// gragas's own, for a build with cgo off on amd64 or arm64.
//   - A package with a file built for a system of the list and none for
//     another does not compile there.
//   - A non-test file built for at least one of them that names a system needs
//     each of its top-level identifiers defined, in its package, for each
//     system of the list, by itself or another file: a file for that system, or
//     an _other or !<os> fallback.
//   - Outside a folder named internal and package main, no exported
//     identifier's type names syscall or golang.org/x/sys, in a file built with
//     cgo off or on, and one declared in two files has the same type, or
//     signature, in each.
//
// A _test.go file is never read. A file that does not parse is a finding,
// never a pass. Only the units that judge the rule are reported, less the
// files a live exemption row names. A slot of the Source left at its default
// when a unit declares SlotKind is a finding too, and so is each folder or
// file a slot spares in a unit that does not declare it (sparedOutside): this
// reader judges only the units of the kind, so what a slot spares elsewhere
// would be read by neither half.
func readOSBoundary(_ context.Context, in Input, c config) (verdict, string) {
	settings, why := settingsOf(c)
	if why != "" {
		return nil, why
	}
	items, unknown, err := boundaryItems(in.Repo)
	if err != nil {
		return nil, "the repository's Go files could not be listed: " + err.Error()
	}
	var mismatch string
	if c.SlotKind != "" && slices.Contains(in.Kinds, c.SlotKind) {
		if left := atDefaultSlots(settings, c.Slots); len(left) > 0 {
			mismatch = "a unit declares the kind " + c.SlotKind + ", and " + strings.Join(left, ", ") +
				plural(left, " is", " are") + ` still ["$all"]: a ` + c.SlotKind +
				" spares its own folders there, so spare them, or drop the kind"
		}
	}
	if c.SlotKind != "" {
		outside, err := sparedOutside(in, settings, c.Slots, c.SlotKind)
		if err != nil {
			return nil, "the repository's Go files could not be listed: " + err.Error()
		}
		mismatch = joinFindings(mismatch, outside)
	}
	return func(b Binding) string {
		if b.Key != KindOSBoundary {
			return "the " + KindOSBoundary + " reader holds no key " + b.Key
		}
		return joinFindings(boundaryFinding(in, b.Rule, items, unknown), mismatch)
	}, ""
}

// boundaryFinding is what os-boundary finds for rule: the items whose first
// file's unit judges it and whose files no live row all names, and the files
// that do not parse.
func boundaryFinding(in Input, rule string, items []boundaryItem, unknown []string) string {
	var parts []string
	for _, it := range items {
		if unitOf(in, rule, it.files[0]) == UnitJudged && len(unwaived(in, rule, it.files)) > 0 {
			parts = append(parts, it.text)
		}
	}
	judged := slices.DeleteFunc(slices.Clone(unknown), func(f string) bool { return unitOf(in, rule, f) != UnitJudged })
	if left := unwaived(in, rule, judged); len(left) > 0 {
		parts = append(parts, strings.Join(left, ", ")+plural(left, " does", " do")+
			" not parse, so what it defines for each system is not known")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + ": a platform library holds what differs between systems behind one API that names no system, " +
		"so define each identifier for linux, darwin and windows, or give each file a row of gate/exemptions.yaml"
}

// atDefaultSlots is the slots whose list of files is "$all" alone, or that
// the config does not set, in the order given.
func atDefaultSlots(settings folded, slots []string) []string {
	var out []string
	for _, s := range slots {
		if v, ok := settings[strings.ToLower(s)]; !ok || atDefault(v) {
			out = append(out, s)
		}
	}
	return out
}

// boundaryItems reads each package of repo, skipping the folders and files go
// build skips as osFiles does, and gives what it finds in folder order and
// the files that do not parse.
func boundaryItems(repo fs.FS) ([]boundaryItem, []string, error) {
	pkgs := map[string][]boundaryFile{}
	var unknown []string
	err := fs.WalkDir(repo, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && skipped(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !boundaryRead(d.Name()) {
			return nil
		}
		body, err := fs.ReadFile(repo, p)
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		if f, ok := readBoundaryFile(p, body); ok {
			pkgs[path.Dir(p)] = append(pkgs[path.Dir(p)], f)
		} else {
			unknown = append(unknown, p)
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("walk the repository: %w", err)
	}
	dirs := make([]string, 0, len(pkgs))
	for d := range pkgs {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	slices.Sort(unknown)
	var items []boundaryItem
	for _, dir := range dirs {
		items = append(items, packageItems(dir, pkgs[dir])...)
	}
	return items, unknown, nil
}

// boundaryRead is whether os-boundary reads a file of that name: a Go file
// that is not a test and that go build does not skip.
func boundaryRead(n string) bool {
	return strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") &&
		!strings.HasPrefix(n, ".") && !strings.HasPrefix(n, "_")
}

// packageItems is what os-boundary finds in the package of one folder.
func packageItems(dir string, files []boundaryFile) []boundaryItem {
	built := map[string][]boundaryFile{}
	for _, f := range files {
		for _, s := range f.systems {
			built[s] = append(built[s], f)
		}
	}
	var items []boundaryItem
	if it, ok := compileItem(dir, files, built); ok {
		items = append(items, it)
	}
	for _, f := range files {
		if it, ok := siblingItem(f, built); ok {
			items = append(items, it)
		}
	}
	if apiPackage(dir, files) {
		items = append(items, apiItems(files)...)
	}
	return items
}

// compileItem is the systems of the list a package has no file built for,
// when it has one built for another: a package built for none of them, a
// generator's or another system's, is not the library's.
func compileItem(dir string, files []boundaryFile, built map[string][]boundaryFile) (boundaryItem, bool) {
	var none []string
	for _, s := range boundarySystems() {
		if len(built[s]) == 0 {
			none = append(none, s)
		}
	}
	if len(none) == 0 || len(none) == len(boundarySystems()) {
		return boundaryItem{}, false
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.path)
	}
	return boundaryItem{paths, "the package of " + dir + " has no file built for " + strings.Join(none, ", ") + ", so it does not compile there"}, true
}

// siblingItem is the identifiers of a file that names a system and is built
// for one of the list, for each system of the list its package builds
// something for but defines them in no file built for it.
func siblingItem(f boundaryFile, built map[string][]boundaryFile) (boundaryItem, bool) {
	if !f.names || len(f.systems) == 0 {
		return boundaryItem{}, false
	}
	var lacking []string
	for _, s := range boundarySystems() {
		if len(built[s]) == 0 {
			continue
		}
		var missing []string
		for _, id := range sortedKeys(f.decls) {
			if !slices.ContainsFunc(built[s], func(g boundaryFile) bool { _, ok := g.decls[id]; return ok }) {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			lacking = append(lacking, strings.Join(missing, ", ")+" for "+s)
		}
	}
	if len(lacking) == 0 {
		return boundaryItem{}, false
	}
	return boundaryItem{[]string{f.path}, f.path + " names a system, and its package has no definition of " + strings.Join(lacking, "; ")}, true
}

// apiPackage is whether a package's exported identifiers are an API: not
// package main, and no element of its folder is internal.
func apiPackage(dir string, files []boundaryFile) bool {
	if slices.Contains(strings.Split(dir, "/"), "internal") {
		return false
	}
	return !slices.ContainsFunc(files, func(f boundaryFile) bool { return f.pkg == "main" })
}

// apiItems is the exported identifiers of a package whose type names or
// carries syscall or golang.org/x/sys (sysItems), in a file built for a
// system of the list with cgo off or on, since an importer builds with cgo
// on by default; and those declared in two files built for a system of the
// list with a different type or signature. The types compared are the text
// of each declaration: a var or const declared with no type is compared by
// that empty text, so var X = int32(0) and var X = int64(0) compare equal,
// and its value's type is not followed, as a static read infers no type.
func apiItems(files []boundaryFile) []boundaryItem {
	var items []boundaryItem
	shapes := map[string][]boundaryFile{}
	carried := carriedTypes(files)
	for _, f := range files {
		if len(f.systems) > 0 || f.withCgo {
			items = append(items, sysItems(f, carried)...)
		}
		if len(f.systems) == 0 {
			continue
		}
		for id := range f.decls {
			if exportedDecl(id) {
				shapes[id] = append(shapes[id], f)
			}
		}
	}
	ids := make([]string, 0, len(shapes))
	for id := range shapes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if it, ok := differsItem(id, shapes[id]); ok {
			items = append(items, it)
		}
	}
	return items
}

// differsItem is an exported identifier the files declare with more than one
// type or signature.
func differsItem(id string, decl []boundaryFile) (boundaryItem, bool) {
	if !slices.ContainsFunc(decl[1:], func(g boundaryFile) bool { return g.decls[id] != decl[0].decls[id] }) {
		return boundaryItem{}, false
	}
	var paths []string
	for _, f := range decl {
		paths = append(paths, f.path)
	}
	return boundaryItem{paths, id + " has a type that differs by system in " + strings.Join(paths, ", ")}, true
}

// exportedDecl is whether a declared name, Name or Type.Method, is exported:
// a method only when its type and its own name both are.
func exportedDecl(id string) bool {
	for part := range strings.SplitSeq(id, ".") {
		if !ast.IsExported(part) {
			return false
		}
	}
	return true
}

// sortedKeys is m's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// readBoundaryFile parses one non-test file into a boundaryFile. ok is false
// when it does not parse, or carries a //go:build line go build refuses.
func readBoundaryFile(p string, body []byte) (boundaryFile, bool) {
	name := path.Base(p)
	names, err := NamesAnOS(name, body)
	if err != nil {
		return boundaryFile{}, false
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, body, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return boundaryFile{}, false
	}
	expr, ok := buildExpr(file)
	if !ok {
		return boundaryFile{}, false
	}
	cgo := slices.ContainsFunc(file.Imports, func(im *ast.ImportSpec) bool { return strings.Trim(im.Path.Value, "`\"") == "C" })
	f := boundaryFile{path: p, pkg: file.Name.Name, names: names, decls: map[string]string{},
		uses: map[string]typeUse{}, types: map[string]typeUse{}}
	for _, s := range boundarySystems() {
		if slices.ContainsFunc(boundaryArches(), func(arch string) bool { return builtFor(name, expr, cgo, s, arch) }) {
			f.systems = append(f.systems, s)
		}
		if slices.ContainsFunc(boundaryArches(), func(arch string) bool { return buildsFor(name, expr, true, s, arch) }) {
			f.withCgo = true
		}
	}
	sys, dot := sysImports(file)
	f.dotSys = dot
	d := declReader{f: &f, sys: sys, text: func(n ast.Node) string {
		if n == nil {
			return ""
		}
		return spaced(body[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset])
	}}
	for _, decl := range file.Decls {
		d.decl(decl)
	}
	return f, true
}

// spaced is the text of b with each run of white space one space.
func spaced(b []byte) string { return strings.Join(strings.Fields(string(b)), " ") }

// declReader puts a file's top-level declarations into a boundaryFile: sys is
// the names the file gives syscall's and x/sys's packages, and text the
// source text of a node, its white space folded.
type declReader struct {
	f    *boundaryFile
	sys  map[string]bool
	text func(ast.Node) string
}

// decl reads one top-level declaration.
func (d declReader) decl(decl ast.Decl) {
	switch x := decl.(type) {
	case *ast.FuncDecl:
		id := x.Name.Name
		if x.Recv != nil && len(x.Recv.List) > 0 {
			recv := recvName(x.Recv.List[0].Type)
			id = recv + "." + id
			if x.Name.IsExported() {
				d.addType(recv, x.Type)
			}
		}
		sig := d.text(x.Type.Params) + " "
		if x.Type.Results != nil {
			sig += d.text(x.Type.Results)
		}
		if x.Type.TypeParams != nil {
			sig = d.text(x.Type.TypeParams) + sig
		}
		d.add(id, sig, x.Type)
	case *ast.GenDecl:
		for _, sp := range x.Specs {
			d.spec(sp)
		}
	}
}

// spec reads one spec of a type, var or const declaration.
func (d declReader) spec(sp ast.Spec) {
	switch sp := sp.(type) {
	case *ast.TypeSpec:
		d.add(sp.Name.Name, typeShape(sp, d.text), exportedParts(sp.Type)...)
		d.addType(sp.Name.Name, exportedParts(sp.Type)...)
	case *ast.ValueSpec:
		var nodes []ast.Node
		if sp.Type != nil {
			nodes = append(nodes, sp.Type)
		}
		for _, v := range sp.Values {
			nodes = append(nodes, v)
		}
		for _, n := range sp.Names {
			d.add(n.Name, d.text(sp.Type), nodes...)
		}
	}
}

// add records one identifier and the text of what it exports, and whether
// one of typ, the parts of it an importer sees, names syscall or x/sys.
func (d declReader) add(id, shape string, typ ...ast.Node) {
	if id == "_" || id == "init" {
		return
	}
	d.f.decls[id] = shape
	if !exportedDecl(id) {
		return
	}
	if u := d.use(typ...); u.sys {
		d.f.sysAPI = append(d.f.sysAPI, id)
	} else {
		d.f.uses[id] = u
	}
}

// typeShape is the text of what a type spec exports: its type parameters,
// whether it is an alias, and its type, of which a struct shows its exported
// and embedded fields and an interface its exported methods and embedded
// types alone.
func typeShape(sp *ast.TypeSpec, text func(ast.Node) string) string {
	var b strings.Builder
	if sp.TypeParams != nil {
		b.WriteString(text(sp.TypeParams))
	}
	if sp.Assign.IsValid() {
		b.WriteString("= ")
	}
	switch sp.Type.(type) {
	case *ast.StructType, *ast.InterfaceType:
		b.WriteString(strings.SplitN(text(sp.Type), "{", 2)[0] + "{")
		for _, n := range exportedParts(sp.Type) {
			b.WriteString(text(n) + ";")
		}
		b.WriteString("}")
	default:
		b.WriteString(text(sp.Type))
	}
	return b.String()
}

// exportedParts is the parts of a type an importer sees: of a struct its
// exported and embedded fields, of an interface its exported methods and
// embedded types, else the type itself.
func exportedParts(t ast.Expr) []ast.Node {
	var list *ast.FieldList
	switch t := t.(type) {
	case *ast.StructType:
		list = t.Fields
	case *ast.InterfaceType:
		list = t.Methods
	default:
		return []ast.Node{t}
	}
	var out []ast.Node
	for _, fl := range list.List {
		if len(fl.Names) == 0 || slices.ContainsFunc(fl.Names, func(n *ast.Ident) bool { return n.IsExported() }) {
			out = append(out, fl)
		}
	}
	return out
}

// recvName is the type name of a method's receiver: T of T, *T, T[P] or *T[P].
func recvName(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return "?"
		}
	}
}

// sysImports is the names a file gives syscall's and golang.org/x/sys's
// packages: the import's own name, else its path's last element; and dot,
// whether it imports one of them with a dot, which gives its names no
// package name to be told by.
func sysImports(file *ast.File) (out map[string]bool, dot bool) {
	out = map[string]bool{}
	for _, im := range file.Imports {
		p := strings.Trim(im.Path.Value, "`\"")
		if p != "syscall" && p != "golang.org/x/sys" && !strings.HasPrefix(p, "golang.org/x/sys/") {
			continue
		}
		n := path.Base(p)
		if im.Name != nil {
			n = im.Name.Name
		}
		dot = dot || n == "."
		if n != "_" && n != "." {
			out[n] = true
		}
	}
	return out, dot
}

// namesPackage is whether n refers to a name of one of the packages in sys:
// a selector pkg.Name whose left side is one of them.
func namesPackage(n ast.Node, sys map[string]bool) bool {
	if len(sys) == 0 || n == nil {
		return false
	}
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && sys[id.Name] {
				found = true
			}
		}
		return !found
	})
	return found
}

// buildExpr is a file's build constraint: its //go:build line before the
// package clause, else its +build lines there joined by and, else none (nil).
// ok is false when that //go:build line does not parse, which go build
// refuses; a +build line that does not parse is skipped, as go build skips it.
// NamesAnOS reads no line of a file whose name names a system, so this is
// where such a file's broken line is caught.
func buildExpr(file *ast.File) (constraint.Expr, bool) {
	var plus constraint.Expr
	for _, g := range file.Comments {
		for _, c := range g.List {
			if c.End() > file.Package || !constraint.IsGoBuild(c.Text) && !constraint.IsPlusBuild(c.Text) {
				continue
			}
			e, err := constraint.Parse(c.Text)
			switch {
			case constraint.IsGoBuild(c.Text):
				return e, err == nil
			case err != nil:
			case plus == nil:
				plus = e
			default:
				plus = &constraint.AndExpr{X: plus, Y: e}
			}
		}
	}
	return plus, true
}

// builtFor is whether go build builds a file of that name and constraint for
// goos and goarch, with cgo off: the file does not import "C" (cgo), which
// with cgo off go build leaves out on every system, and buildsFor holds.
func builtFor(name string, expr constraint.Expr, cgo bool, goos, goarch string) bool {
	return !cgo && buildsFor(name, expr, false, goos, goarch)
}

// buildsFor is whether go build builds a file of that name and constraint for
// goos and goarch, with cgo on when cgoOn, whatever the file imports: its
// name's _GOOS, _GOARCH or _GOOS_GOARCH match (goodOSArchFile); and its
// constraint holds with goos, goarch, unix on a unix system, gc, each go1.N
// release and cgo when cgoOn true, and every other tag false.
func buildsFor(name string, expr constraint.Expr, cgoOn bool, goos, goarch string) bool {
	if !nameBuiltFor(name, goos, goarch) {
		return false
	}
	if expr == nil {
		return true
	}
	return expr.Eval(func(tag string) bool {
		switch {
		case tag == goos, tag == goarch, tag == "gc", strings.HasPrefix(tag, "go1."):
			return true
		case tag == "cgo":
			return cgoOn
		case tag == "unix":
			return goos != "windows" && goos != "plan9" && goos != "js" && goos != "wasip1"
		}
		return false
	})
}

// nameBuiltFor is goodOSArchFile: the name cut at its first dot, past its
// first element and before _test, ends in _GOOS_GOARCH, _GOOS or _GOARCH, and
// each named matches. unix and other are no system in a file's name.
func nameBuiltFor(name, goos, goarch string) bool {
	stem, _, _ := strings.Cut(name, ".")
	l := strings.Split(stem, "_")
	if n := len(l); n > 0 && l[n-1] == "test" {
		l = l[:n-1]
	}
	l = l[min(1, len(l)):]
	n := len(l)
	isGOOS := func(t string) bool { return isOSTag(t) && t != "unix" && t != "wasm" }
	switch {
	case n >= 2 && isGOOS(l[n-2]) && isArch(l[n-1]):
		return l[n-2] == goos && l[n-1] == goarch
	case n >= 1 && isGOOS(l[n-1]):
		return l[n-1] == goos
	case n >= 1 && isArch(l[n-1]):
		return l[n-1] == goarch
	}
	return true
}
