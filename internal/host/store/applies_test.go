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
	l := limits()
	l.Timeout = unhurriedTime
	rb, err := b.Load(t.Context(), newStore(scaletest.TableFiles(), nil, l))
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
	// A glob of files lifts a rule from the files it matches, and leaves the
	// package's other files to it. judged-by-package has no glob to hold in,
	// so it is every file's of its package but the exempt one.
	want := [][]any{
		{"app/client.gen.ts", "ts.exempt-by-folder", "typescript"},
		{"app/client.gen.ts", "ts.no-exemption", "typescript"},
		{"app/client.gen.ts", "ts.two-scopes", "generated"},
		{"app/client.gen.ts", "ts.two-scopes", "typescript"},
		{"app/view.ts", "ts.exempt-by-file", "typescript"},
		{"app/view.ts", "ts.exempt-by-folder", "typescript"},
		{"app/view.ts", "ts.judged-by-package", "app"},
		{"app/view.ts", "ts.no-exemption", "typescript"},
		{"app/view.ts", "ts.one-exemption-holds", "typescript"},
		{"app/view.ts", "ts.two-scopes", "generated"},
		{"app/view.ts", "ts.two-scopes", "typescript"},
		{"library/index.ts", "ts.exempt-by-file", "typescript"},
		{"library/index.ts", "ts.exempt-by-package", "typescript"},
		{"library/index.ts", "ts.no-exemption", "typescript"},
		{"library/index.ts", "ts.two-scopes", "generated"},
		{"library/index.ts", "ts.two-scopes", "typescript"},
		{"script.ts", "ts.exempt-by-file", "typescript"},
		{"script.ts", "ts.exempt-by-folder", "typescript"},
		{"script.ts", "ts.exempt-by-package", "typescript"},
		{"script.ts", "ts.no-exemption", "typescript"},
		{"script.ts", "ts.one-exemption-holds", "typescript"},
		{"script.ts", "ts.two-scopes", "generated"},
		{"script.ts", "ts.two-scopes", "typescript"},
	}
	if !reflect.DeepEqual(view.Rows, want) {
		t.Errorf("the rules of each file are\n%v\nwant\n%v", view.Rows, want)
	}
}
