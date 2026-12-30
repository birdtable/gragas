package coreapi

import (
	"testing"
)

// TestAPackageIsNamedByItsScopeUnlessAnotherFollows: a text names a package
// where a path in it goes to the package or stops at its scope, however the path
// is written, and not where it names another scope or another package.
//
// Risk: a job starts a file of the package by a path gragas does not see, or a
// project that uses another package of the scope is asked for this one.
// Planted, each red in its cases: the whole name looked for alone, / the one
// separator, either prefix left out, and every package of the scope taken.
func TestAPackageIsNamedByItsScopeUnlessAnotherFollows(t *testing.T) {
	t.Parallel()
	for claim, c := range map[string]struct {
		text, published string
		want            bool
	}{
		"the whole name":                          {text: "npx @example/rulebook", published: "@example/rulebook", want: true},
		"the name in a path with \\":              {text: `node_modules\@example\rulebook\checks`, published: "@example/rulebook", want: true},
		"the name with / escaped, as in JSON":     {text: `"@example\/rulebook"`, published: "@example/rulebook", want: true},
		"the scope at the end of the text":        {text: "cd node_modules/@example", published: "@example/rulebook", want: true},
		"the scope before a change of folder":     {text: "cd node_modules/@example && x rulebook/a", published: "@example/rulebook", want: true},
		"a glob in the scope":                     {text: "x node_modules/@example/*/a", published: "@example/rulebook", want: true},
		"a glob after a part of the name":         {text: "x node_modules/@example/rule*/a", published: "@example/rulebook", want: true},
		"a name that goes on after the package's": {text: "@example/rulebook-old", published: "@example/rulebook", want: true},
		"another package before it":               {text: "@example/icons @example/rulebook", published: "@example/rulebook", want: true},
		"a package with no scope":                 {text: "npx rulebook", published: "rulebook", want: true},
		"another package of the scope":            {text: "@example/icons", published: "@example/rulebook"},
		"another package in a path with \\":       {text: `node_modules\@example\icons`, published: "@example/rulebook"},
		"another scope that begins the same":      {text: "@example-ui/rulebook me@example.com", published: "@example/rulebook"},
		"the name without its scope":              {text: "the rulebook", published: "@example/rulebook"},
	} {
		if got := namesPackage(c.text, c.published); got != c.want {
			t.Errorf("%s: %q names %s: %t, want %t", claim, c.text, c.published, got, c.want)
		}
	}
}
