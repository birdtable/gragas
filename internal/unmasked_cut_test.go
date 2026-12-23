package internal

// A message is cut to a length only after the listed names are hidden in it,
// by the function the request carries (coreapi.SayBeforeCut). Left empty, it
// shows each word as it stands. This test type-checks every package of the
// module and finds each place that leaves it empty; each is in the list
// below with why. So is each function that calls model.CutWords and neither
// takes a say nor holds one, and each of handCuts that does not.

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"
)

// Why a place may leave the function empty.
const (
	whyNoMessage  = "the list is not read here, and no proof message is cut from this book"
	whyGivenLater = "the operation gives the request's to the book it has loaded"
	whyOnError    = "an empty report, answered beside an error"
	whyPinRead    = "a pin's name alone: readPinned gives it the request's before any read"
	whySchema     = "its Check is the run's schema, which holds the names list (coreapi.SaidSchema)"
	whyNoRelease  = "no release is read, so no word of one is cut"
	whyNotCut     = "a field read from another request, or one that cuts nothing"
	whyOwn        = "gragas's own values or its own files, not words of a rulebook or a project"
	whyRawLines   = "the plan's lines as they are compared: a screen draws the shown form beside them"
	whyKeys       = "the jobs are keyed from it, and its messages take the book's say"
	whyLast       = "the last release, read to be compared with through a schema that holds the names list"
	whyCutsSaid   = "its callers say the word before they call it, or give it gragas's own"
	whySchemaCut  = "it cuts a schema message built of words already said, or of the library's own"
	whyDevOnly    = "a developers' tool or a test's, which no release of gragas runs"
	whyOtherForm  = "the form for a test and a caller with no list; the commands use the other"
)

// unmasked is each place that leaves it empty, with why.
func unmaskedPlaces() map[string]string {
	return map[string]string{
		"internal/core/api.ListConflicts: nil for the say of readBook":             whyNoMessage,
		"internal/core/api.ListCoverage: nil for the say of readBook":              whyNoMessage,
		"internal/core/api.ListTools: nil for the say of readBook":                 whyNoMessage,
		"internal/core/api.ReadUpstreamLists: nil for the say of readBook":         whyNoMessage,
		"internal/core/api.presetFiles: nil for the say of readBook":               whyNoMessage,
		"internal/core/api.ResolveChain: nil for the say of rulebookHere":          whyNoMessage,
		"internal/core/api.bookStandingFiles: loads a book with no names list":     whyNoMessage,
		"internal/core/api.parentToFetch: loads a book with no names list":         whyNoMessage,
		"internal/core/api.pinnedBook: coreapi.BookReport with no say":             whyNoMessage,
		"internal/core/api.projectBook: coreapi.BookReport with no say":            whyNoMessage,
		"internal/core/api.LoadBook: loads a book with no names list":              whyGivenLater,
		"internal/core/api.readBook: loads a book with no names list":              whyGivenLater,
		"internal/core/api.AssembleBundle: loads a book with no names list":        whyGivenLater,
		"internal/core/api.PlanRelease: loads a book with no names list":           whyNoMessage,
		"internal/core/api.bookAsRead: coreapi.BookReport with no say":             whyGivenLater,
		"internal/core/api.loadTableBook: coreapi.BookReport with no say":          whyGivenLater,
		"cmd/gragas.callsOf: main.hostCalls with no say":                           whyGivenLater,
		"cmd/gragas-names.load: coreapi.BookReport with no say":                    whyOnError,
		"internal/core/api.proveBook: coreapi.BookReport with no say":              whyOnError,
		"internal/core/api.validated: coreapi.BookReport with no say":              whyOnError,
		"internal/core/api.heldAtLock: coreapi.pinned with no say":                 whyPinRead,
		"internal/core/api.heldRulebook: coreapi.pinned with no say":               whyPinRead,
		"internal/core/api.importPins: coreapi.pinned with no say":                 whyPinRead,
		"internal/core/api.parentPin: coreapi.pinned with no say":                  whyPinRead,
		"internal/core/api.parentToFetch: coreapi.pinned with no say":              whyPinRead,
		"internal/core/api.pinFor: coreapi.pinned with no say":                     whyPinRead,
		"internal/core/api.readRelease: coreapi.pinned with no say":                whyPinRead,
		"internal/core/api.readSwitch: coreapi.pinned with no say":                 whyPinRead,
		"internal/core/api.sourceOf: coreapi.pinned with no say":                   whyPinRead,
		"internal/core/api.upgradeRead.locked: coreapi.pinned with no say":         whyPinRead,
		"internal/core/api.upgradeRead.target: coreapi.pinned with no say":         whyPinRead,
		"internal/core/api.ContractValidate: contract.Schemas with no say":         whySchema,
		"internal/core/api.EncodeBundle: contract.Schemas with no say":             whySchema,
		"internal/core/api.ReadRenderingManifest: contract.Schemas with no say":    whySchema,
		"internal/core/api.bundleDerivationOf: contract.Schemas with no say":       whySchema,
		"internal/core/api.gridDecoder: contract.Schemas with no say":              whySchema,
		"internal/core/api.previousTrials: contract.Schemas with no say":           whySchema,
		"internal/core/api.readPinned: contract.Schemas with no say":               whySchema,
		"internal/core/api.readPrevious: contract.Schemas with no say":             whySchema,
		"internal/core/api.readUpstream: contract.Schemas with no say":             whySchema,
		"internal/core/api.releaseTrials: contract.Schemas with no say":            whySchema,
		"internal/core/api.upgradeRead.changelog: contract.Schemas with no say":    whySchema,
		"internal/core/api.Validate: coreapi.Releases with no say":                 whyNoRelease,
		"internal/cli/root.session.answers: coreapi.ProjectInit with no say":       whyNoRelease,
		"internal/cli/root.session.askKinds: coreapi.ProjectInit with no say":      whyNoRelease,
		"internal/cli/root.session.initProject: coreapi.ProjectInit with no say":   whyNoRelease,
		"internal/cli/root.session.newestVersion: coreapi.ProjectInit with no say": whyNoRelease,
		"internal/core/api.MaskRelease: coreapi.ReleaseShown with no say":          whyNotCut,
		"internal/core/contract.EncodeUpstream: contract.Schemas with no say":      whyOwn,
		"internal/core/proof.breaches: nil for the say of clip":                    whyOwn,
		"internal/host/git.helperOK: nil for the say of helperLine":                whyOwn,
		"internal/host/git.sshOK: nil for the say of sshLine":                      whyOwn,
		"internal/host/git.slotURL: nil for the say of parseURL":                   whyOwn,
		"internal/host/git.newWork: nil for the say of parsePath":                  whyOwn,
		"internal/host/git.placedTree: nil for the say of versionOf":               whyOwn,
		"internal/host/git.versionsFolder: nil for the say of versionOf":           whyOwn,
		"internal/core/api.projectPlan: nil for the say of replacedLines":          whyRawLines,
		"internal/core/api.inputsNow: coreapi.ProveAsk with no say":                whyKeys,
		"internal/core/api.readPrevious: coreapi.BundleAsk with no say":            whyLast,
		"cmd/gragas-crash.pluginHost: plugin.Config with no say":                   whyDevOnly,
		"cmd/gragas-crash.runTree: tool.Config with no say":                        whyDevOnly,
		"cmd/gragas-dev.pinPlace: git.Config with no say":                          whyDevOnly,
		"internal/dev/pinned.Release.Stated: contract.Schemas with no say":         whyDevOnly,
		"internal/port/contracttest.Schema: nil for the say of Check":              whyDevOnly,
		"internal/host/jsonschema.Set.Validate: nil for the say of validate":       whyDevOnly,
		"internal/core/proof.Finding.String: nil for the say of Said":              whyOtherForm,
		"internal/host/plugin.run: plugin.capped with no say":                      whyOtherForm,
		"internal/core/api.verifyJobs: nil for the say of Jobs":                    whyOtherForm,
		"internal/core/audit.short: cuts words and holds no say":                   whyCutsSaid,
		"internal/core/contract.clip: cuts words and holds no say":                 whyCutsSaid,
		"internal/core/plugintest.clip: cuts words and holds no say":               whyCutsSaid,
		"internal/core/release.clip: cuts words and holds no say":                  whyCutsSaid,
		"internal/host/jsonschema.truncate: cuts words and holds no say":           whySchemaCut,
	}
}

// handCuts is each function that cuts a file's own text by a slice, since the
// text has no white space for model.CutWords to cut at. The walk reads each as
// it reads a call of model.CutWords.
func handCuts() []string {
	return []string{"internal/core/api.nameOf"}
}

// unmaskedWalk is what the walk needs: the module's packages and their
// export data.
type unmaskedWalk struct {
	module string
	fset   *token.FileSet
	pkgs   map[string]exportedPkg
	imp    types.Importer
}

// sayShaped is whether t is a func from a string to a string.
func sayShaped(t types.Type) bool {
	sig, ok := t.Underlying().(*types.Signature)
	if !ok || sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}
	str := types.Typ[types.String]
	return types.Identical(sig.Params().At(0).Type(), str) && types.Identical(sig.Results().At(0).Type(), str)
}

func sayNamed(v *types.Var) bool {
	return strings.EqualFold(v.Name(), "say") && sayShaped(v.Type())
}

// isNil is whether e is nil, in parentheses or converted to a type too.
func isNil(info *types.Info, e ast.Expr) bool {
	for {
		e = ast.Unparen(e)
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !info.Types[call.Fun].IsType() {
			return info.Types[e].IsNil()
		}
		e = call.Args[0]
	}
}

// holdsSay is whether d takes a say, or its receiver or a parameter holds one
// in a field or in a field's field.
func holdsSay(info *types.Info, d *ast.FuncDecl) bool {
	fn, ok := info.Defs[d.Name].(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Signature()
	vars := slices.Collect(sig.Params().Variables())
	if r := sig.Recv(); r != nil {
		vars = append(vars, r)
	}
	return slices.ContainsFunc(vars, func(v *types.Var) bool { return sayNamed(v) || fieldSay(v.Type(), 2) })
}

func fieldSay(t types.Type, deep int) bool {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok || deep == 0 {
		return false
	}
	for f := range s.Fields() {
		if sayNamed(f) || fieldSay(f.Type(), deep-1) {
			return true
		}
	}
	return false
}

// cutsWords is whether n calls model.CutWords.
func (w *unmaskedWalk) cutsWords(info *types.Info, n *ast.CallExpr) bool {
	var id *ast.Ident
	switch fun := ast.Unparen(n.Fun).(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	default:
		return false
	}
	f, ok := info.Uses[id].(*types.Func)
	return ok && f.Name() == "CutWords" && f.Pkg().Path() == w.module+"/internal/model"
}

// noSayField is the type of the literal n when it has a say field and n does
// not set it, else "".
func noSayField(info *types.Info, n *ast.CompositeLit) string {
	t := info.TypeOf(n)
	if t == nil {
		return ""
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	for field := range s.Fields() {
		if !sayNamed(field) {
			continue
		}
		for _, e := range n.Elts {
			kv, ok := e.(*ast.KeyValueExpr)
			if !ok {
				return ""
			}
			if k, ok := kv.Key.(*ast.Ident); ok && k.Name == field.Name() && !isNil(info, kv.Value) {
				return ""
			}
		}
		return types.TypeString(t, func(p *types.Package) string { return p.Name() })
	}
	return ""
}

// emptyCall is what the call n leaves empty: a say argument given as nil, or
// a book loaded with no names list.
func emptyCall(info *types.Info, n *ast.CallExpr) []string {
	var id *ast.Ident
	switch f := ast.Unparen(n.Fun).(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	}
	var name string
	if id != nil {
		name = id.Name
		if f, ok := info.Uses[id].(*types.Func); ok && f.Pkg() != nil && f.Pkg().Name() == "coreapi" {
			last := n.Args[max(len(n.Args)-1, 0):]
			if name == "LoadBook" || name == "LoadBookNamed" && len(last) == 1 && emptyString(info, last[0]) {
				return []string{"loads a book with no names list"}
			}
		}
	}
	if info.Types[n.Fun].IsType() {
		return nil
	}
	t := info.TypeOf(n.Fun)
	if t == nil {
		return nil
	}
	sig, ok := t.Underlying().(*types.Signature)
	if !ok {
		return nil
	}
	var out []string
	for i, a := range n.Args {
		if i < sig.Params().Len() && sayNamed(sig.Params().At(i)) && isNil(info, a) {
			out = append(out, "nil for the say of "+name)
		}
	}
	return out
}

func emptyString(info *types.Info, e ast.Expr) bool {
	v := info.Types[e].Value
	return v != nil && v.ExactString() == `""`
}

// empties is each place in files, type-checked as the package rel, that
// leaves the function empty, as "package.function: what".
func (w *unmaskedWalk) empties(rel string, files []*ast.File) ([]string, error) {
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: w.imp}
	if _, err := conf.Check(w.module+"/"+rel, w.fset, files, info); err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		for _, d := range f.Decls {
			in := rel + "." + declName(d) + ": "
			fn, isFunc := d.(*ast.FuncDecl)
			said := isFunc && holdsSay(info, fn)
			if isFunc && !said && slices.Contains(handCuts(), rel+"."+declName(d)) {
				out = append(out, in+"cuts by hand and holds no say")
			}
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if typ := noSayField(info, n); typ != "" {
						out = append(out, in+typ+" with no say")
					}
				case *ast.CallExpr:
					if !said && w.cutsWords(info, n) {
						out = append(out, in+"cuts words and holds no say")
					}
					for _, what := range emptyCall(info, n) {
						out = append(out, in+what)
					}
				}
				return true
			})
		}
	}
	return out, nil
}

func newUnmaskedWalk(t *testing.T) (*unmaskedWalk, []string) {
	t.Helper()
	module := table(t).Module
	var all []string
	err := golist(func(dec *json.Decoder) error {
		var l struct {
			ImportPath string
			GoFiles    []string
		}
		if err := dec.Decode(&l); err != nil {
			return err
		}
		if len(l.GoFiles) > 0 {
			all = append(all, strings.TrimPrefix(l.ImportPath, module+"/"))
		}
		return nil
	}, "-json=ImportPath,GoFiles", "./...")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := exported(module, all)
	if err != nil {
		t.Fatal(err)
	}
	w := &unmaskedWalk{module: module, fset: token.NewFileSet(), pkgs: pkgs}
	w.imp = fromExports(w.fset, pkgs)
	return w, all
}

// TestTheNamesAreHiddenBeforeACutButInTheListedPlaces: each place of the
// module that leaves the function empty is one of the list, and each row of
// the list is still found. Risk: a new caller shows a part of a listed name.
func TestTheNamesAreHiddenBeforeACutButInTheListedPlaces(t *testing.T) {
	t.Parallel()
	w, all := newUnmaskedWalk(t)
	unmasked := unmaskedPlaces()
	var found, declared []string
	for _, rel := range all {
		var files []*ast.File
		for _, name := range w.pkgs[w.module+"/"+rel].GoFiles {
			f, err := parser.ParseFile(w.fset, w.pkgs[w.module+"/"+rel].Dir+"/"+name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		got, err := w.empties(rel, files)
		if err != nil {
			t.Fatalf("%s does not type-check, so it is not read: %v", rel, err)
		}
		found = append(found, got...)
		for _, f := range files {
			for _, d := range f.Decls {
				declared = append(declared, rel+"."+declName(d))
			}
		}
	}
	for _, at := range handCuts() {
		if !slices.Contains(declared, at) {
			t.Errorf("%s is one of handCuts and no longer found: take it out", at)
		}
	}
	slices.Sort(found)
	found = slices.Compact(found)
	for _, at := range found {
		if unmasked[at] == "" {
			t.Errorf("%s: a listed name cut here would be shown; give it the request's function, or list the place with why", at)
		}
	}
	for at := range unmasked {
		if !slices.Contains(found, at) {
			t.Errorf("%s is listed and no longer found: take its row out", at)
		}
	}
}

// TestAPlantedEmptyFunctionIsFound: each way of leaving it empty, planted, is
// found, and a function given, or a nil converted to its type, is not. Risk: a
// walk that reads one spelling.
func TestAPlantedEmptyFunctionIsFound(t *testing.T) {
	t.Parallel()
	w := &unmaskedWalk{module: table(t).Module, fset: token.NewFileSet()}
	const head = "package coreapi\n\ntype c struct{ Say func(string) string }\n\ntype said func(string) string\n\n" +
		"func take(say func(string) string) {}\n\nfunc LoadBook() {}\n\nfunc same(s string) string { return s }\n\n"
	for _, p := range []struct {
		name, body string
		want       int
	}{
		{"a literal without it", "var v = c{}", 1},
		{"a literal that sets it to nil", "var v = c{Say: nil}", 1},
		{"nil for the argument", "func f() { take(nil) }", 1},
		{"a book loaded with no list", "func f() { LoadBook() }", 1},
		{"a function given", "var v = c{Say: same}\n\nfunc f() { take(same) }", 0},
		{"a converted nil for the argument", "func f() { take(said(nil)) }", 1},
		{"a converted nil in parentheses in a field", "var v = c{Say: (func(string) string)((said(nil)))}", 1},
		{"a conversion of nil that nothing takes", "var v = said(nil)", 0},
	} {
		f, err := parser.ParseFile(w.fset, "planted.go", head+p.body, 0)
		if err != nil {
			t.Fatalf("%s: the plant does not parse: %v", p.name, err)
		}
		got, err := w.empties("internal/planted", []*ast.File{f})
		if err != nil {
			t.Fatalf("%s: the plant does not type-check: %v", p.name, err)
		}
		if len(got) != p.want {
			t.Errorf("%s: found %q; want %d", p.name, got, p.want)
		}
	}
	const cuts = "package model\n\ntype c struct{ say func(string) string }\n\ntype d struct{ in c }\n\n" +
		"func CutWords(s string) string { return s }\n\n"
	for _, p := range []struct {
		name, body string
		want       int
	}{
		{"a function that cuts with no say", "func f(s string) string { return CutWords(s) }", 1},
		{"one that takes a say", "func f(say func(string) string) string { return CutWords(say(\"\")) }", 0},
		{"one whose receiver holds a say in a field's field", "func (v *d) f() string { return CutWords(v.in.say(\"\")) }", 0},
	} {
		f, err := parser.ParseFile(w.fset, "planted.go", cuts+p.body, 0)
		if err != nil {
			t.Fatalf("%s: the plant does not parse: %v", p.name, err)
		}
		got, err := w.empties("internal/model", []*ast.File{f})
		if err != nil {
			t.Fatalf("%s: the plant does not type-check: %v", p.name, err)
		}
		if len(got) != p.want {
			t.Errorf("%s: found %q; want %d", p.name, got, p.want)
		}
	}
	for body, want := range map[string]int{
		"func nameOf(s string) string { return s[:1] }":                               1,
		"func nameOf(s string, say func(string) string) string { return say(s)[:1] }": 0,
		"func other(s string) string { return s[:1] }":                                0,
	} {
		f, err := parser.ParseFile(w.fset, "planted.go", "package coreapi\n\n"+body, 0)
		if err != nil {
			t.Fatalf("%s: the plant does not parse: %v", body, err)
		}
		if got, err := w.empties("internal/core/api", []*ast.File{f}); err != nil || len(got) != want {
			t.Errorf("%s: found %q, %v; want %d", body, got, err, want)
		}
	}
}
