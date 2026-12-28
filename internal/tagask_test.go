package internal

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/types"
	"slices"
	"strings"
	"testing"
)

// tagAsker is the one function that may call port.Medium's Tag.
const tagAsker = "internal/core/release.AskTag"

// tagConfirmer is the one function that may use release.AskTag to hold a
// package to its source.
const tagConfirmer = "internal/core/release.ConfirmTag"

// tagVoucher is the one function that may use release.AskTag to say what a
// package is to be held to, for a release no lock holds yet.
const tagVoucher = "internal/core/release.VouchTag"

// tagAskers is the functions that may use release.AskTag: a tag's message is a
// call to the source, and most commands read what is on this machine.
func tagAskers() []string { return []string{tagConfirmer, tagVoucher} }

// tagConfirmers is the functions that may use release.ConfirmTag, each a part
// of a command that may ask: check's own reader of its project's release,
// upgrade's of the release its lock holds, and plugin approve's of a release
// named by its source, version and hash.
func tagConfirmers() []string {
	return []string{"internal/core/api.checkRoad.confirmed", "internal/core/api.confirmedCopy", "internal/core/api.upgradePackages.confirmed"}
}

// tagVouchers is the functions that may use release.VouchTag: the one place that
// keeps what a tag said for one run of a command.
func tagVouchers() []string { return []string{"internal/core/api.InitPackage.vouched"} }

// asksTag is whether fn is release.AskTag, release.ConfirmTag or
// release.VouchTag, or the Tag of the Medium port or of the git medium.
func asksTag(module string) func(*types.Func) bool {
	names := []string{
		module + "/internal/core/release.AskTag",
		module + "/internal/core/release.ConfirmTag",
		module + "/internal/core/release.VouchTag",
		"(" + module + "/internal/port.Medium).Tag",
		"(*" + module + "/internal/host/git.Git).Tag",
	}
	return func(fn *types.Func) bool { return slices.Contains(names, fn.FullName()) }
}

// strayAsks is each use in uses that is not in its place.
func strayAsks(uses []string) []string {
	var out []string
	for _, at := range uses {
		in, _, _ := strings.Cut(at, " at ")
		switch {
		case strings.HasSuffix(at, "(release.AskTag)") && slices.Contains(tagAskers(), in),
			strings.HasSuffix(at, "(release.ConfirmTag)") && slices.Contains(tagConfirmers(), in),
			strings.HasSuffix(at, "(release.VouchTag)") && slices.Contains(tagVouchers(), in),
			strings.HasSuffix(at, ".Tag)") && in == tagAsker:
			continue
		}
		out = append(out, at+" asks a source for a tag's message, which check, init, upgrade and plugin approve alone do, through "+tagConfirmer+" or "+tagVoucher)
	}
	return out
}

// mediumUsers is each package of the module, relative to it, that depends on
// the ports.
func mediumUsers(module string) ([]string, error) {
	var out []string
	err := golist(func(dec *json.Decoder) error {
		var l struct {
			ImportPath string
			Deps       []string
		}
		if err := dec.Decode(&l); err != nil {
			return err
		}
		if slices.Contains(l.Deps, module+"/internal/port") {
			out = append(out, strings.TrimPrefix(l.ImportPath, module+"/"))
		}
		return nil
	}, "-json=ImportPath,Deps", "./...")
	return out, err
}

// TestOnlyNamedFunctionsAskForATagsMessage: across the module, the Medium's
// Tag is called in release.AskTag and nowhere else, and AskTag, ConfirmTag and
// VouchTag are used by the functions tagAskers, tagConfirmers and tagVouchers
// name and no other.
// Risk: a status, an explain or a fetch that reaches for the source at each
// run, or takes an installed package by it.
func TestOnlyNamedFunctionsAskForATagsMessage(t *testing.T) {
	t.Parallel()
	module := table(t).Module
	scope, err := mediumUsers(module)
	if err != nil {
		t.Fatal(err)
	}
	w := newPinnedWalk(t, module, scope)
	w.is = asksTag(module)
	var uses []string
	for _, rel := range scope {
		files, err := w.parsedFiles(rel)
		if err != nil {
			t.Fatal(err)
		}
		r, err := w.read(rel, files)
		if err != nil {
			t.Fatalf("%s does not type-check, so its calls are not read: %v", rel, err)
		}
		uses = append(uses, r.uses...)
	}
	for _, e := range strayAsks(uses) {
		t.Error(e)
	}
	for _, in := range slices.Concat(tagConfirmers(), tagVouchers(), tagAskers(), []string{tagAsker}) {
		if !slices.ContainsFunc(uses, func(u string) bool { return strings.HasPrefix(u, in+" at ") }) {
			t.Errorf("%s asks for no tag: the guard holds nothing; name the function again", in)
		}
	}
}

// TestAPlantedAskForATagIsFound: a call of AskTag, one of ConfirmTag, one of
// VouchTag, a call of the port's Tag and the port's Tag taken as a value, in a
// function of coreapi that is no asker, are each found.
func TestAPlantedAskForATagIsFound(t *testing.T) {
	t.Parallel()
	module := table(t).Module
	w := newPinnedWalk(t, module, []string{"internal/port"})
	w.is = asksTag(module)
	src := "package planted\n\nimport (\n\t\"context\"\n\n\t\"" + module + "/internal/core/release\"\n\t\"" + module + "/internal/port\"\n)\n\n" +
		"type wrapped struct{ port.Medium }\n\n" +
		"func CheckProject(ctx context.Context, m port.Medium) {\n\t_, _, _ = release.AskTag(ctx, m, release.Want{})\n\t_, _ = release.ConfirmTag(ctx, m, release.Want{})\n\t_, _ = release.VouchTag(ctx, m, release.Want{})\n\t_, _ = wrapped{m}.Tag(ctx, \"\", \"\")\n\t_ = m.Tag\n}\n"
	f, err := parser.ParseFile(w.fset, "planted.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := w.read(pinnedPkg, []*ast.File{f})
	if err != nil {
		t.Fatal(err)
	}
	if got := strayAsks(r.uses); len(got) != 5 {
		t.Errorf("found %v; want the 5 planted", got)
	}
}
