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
	want := [][]any{
		{"app/client.gen.ts", "no-exemption", "typescript"},
		{"app/client.gen.ts", "two-scopes", "generated"},
		{"app/client.gen.ts", "two-scopes", "typescript"},
		{"app/view.ts", "exempt-by-file", "typescript"},
		{"app/view.ts", "no-exemption", "typescript"},
		{"app/view.ts", "one-exemption-holds", "typescript"},
		{"app/view.ts", "two-scopes", "typescript"},
		{"library/index.ts", "exempt-by-file", "typescript"},
		{"library/index.ts", "exempt-by-package", "typescript"},
		{"library/index.ts", "no-exemption", "typescript"},
		{"library/index.ts", "two-scopes", "typescript"},
		{"script.ts", "exempt-by-file", "typescript"},
		{"script.ts", "exempt-by-package", "typescript"},
		{"script.ts", "no-exemption", "typescript"},
		{"script.ts", "one-exemption-holds", "typescript"},
		{"script.ts", "two-scopes", "typescript"},
	}
	if !reflect.DeepEqual(view.Rows, want) {
		t.Errorf("the rules of each file are\n%v\nwant\n%v", view.Rows, want)
	}
	// A rule of a package is not exempt by a scope of files, though a file of
	// the package is in it: the view of packages reads package scopes alone.
	packages, err := scaletest.EveryPackageRule(t.Context(), rb)
	if want := [][]any{{int64(1), "judged-by-package", "app"}}; err != nil || !reflect.DeepEqual(packages.Rows, want) {
		t.Errorf("the rules of each package are %v, %v; want %v", packages.Rows, err, want)
	}
}
