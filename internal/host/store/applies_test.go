package store

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/scaletest"
)

// TestTheRulesOfAFileAreThoseOfThePlainQuery holds the view of which rules
// apply to a file to the plain query it stands for, over small tables with a
// rule for each way to apply or be exempt. Risk: the window the view uses for
// speed drops a rule that applies, or keeps one that is exempt.
func TestTheRulesOfAFileAreThoseOfThePlainQuery(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Cases()
	if err != nil {
		t.Fatal(err)
	}
	rb, err := b.Load(t.Context(), New(scaletest.TableFiles(), nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	view, plain, err := scaletest.EveryFileRule(t.Context(), rb)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(view, plain) {
		t.Errorf("the view answers\n%v\nand the plain query\n%v", view.Rows, plain.Rows)
	}
	// An exemption by path goes by the folder of the package, so a glob of
	// files (**/*.ts, **/*.gen.ts) lifts no rule, and the folder library does.
	want := [][]any{
		{"app/client.gen.ts", "ts.exempt-by-file", "typescript"},
		{"app/client.gen.ts", "ts.exempt-by-folder", "typescript"},
		{"app/client.gen.ts", "ts.exempt-where-it-applies", "typescript"},
		{"app/client.gen.ts", "ts.no-exemption", "typescript"},
		{"app/client.gen.ts", "ts.one-exemption-holds", "typescript"},
		{"app/client.gen.ts", "ts.two-scopes", "generated"},
		{"app/client.gen.ts", "ts.two-scopes", "typescript"},
		{"app/view.ts", "ts.exempt-by-file", "typescript"},
		{"app/view.ts", "ts.exempt-by-folder", "typescript"},
		{"app/view.ts", "ts.exempt-where-it-applies", "typescript"},
		{"app/view.ts", "ts.no-exemption", "typescript"},
		{"app/view.ts", "ts.one-exemption-holds", "typescript"},
		{"app/view.ts", "ts.two-scopes", "typescript"},
		{"library/index.ts", "ts.exempt-by-file", "typescript"},
		{"library/index.ts", "ts.exempt-by-package", "typescript"},
		{"library/index.ts", "ts.exempt-where-it-applies", "typescript"},
		{"library/index.ts", "ts.no-exemption", "typescript"},
		{"library/index.ts", "ts.two-scopes", "typescript"},
		{"script.ts", "ts.exempt-by-file", "typescript"},
		{"script.ts", "ts.exempt-by-folder", "typescript"},
		{"script.ts", "ts.exempt-by-package", "typescript"},
		{"script.ts", "ts.exempt-where-it-applies", "typescript"},
		{"script.ts", "ts.no-exemption", "typescript"},
		{"script.ts", "ts.one-exemption-holds", "typescript"},
		{"script.ts", "ts.two-scopes", "typescript"},
	}
	if !reflect.DeepEqual(view.Rows, want) {
		t.Errorf("the rules of each file are\n%v\nwant\n%v", view.Rows, want)
	}
	// A rule of a package is not exempt by a scope of files, though a file of
	// the package is in it: the view of packages reads package scopes alone.
	packages, err := scaletest.EveryPackageRule(t.Context(), rb)
	if want := [][]any{{int64(1), "ts.judged-by-package", "app"}}; err != nil || !reflect.DeepEqual(packages.Rows, want) {
		t.Errorf("the rules of each package are %v, %v; want %v", packages.Rows, err, want)
	}
}
