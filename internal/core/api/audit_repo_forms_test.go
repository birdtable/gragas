package coreapi_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
)

// TestEachShippedIgnoreCommentIsCounted: every form of the shipped readers
// rows is a new directive where it is added, and what its tool does not read
// as one is none. Planted failures: a form left out of its row, a leader or a
// file left out, a word matched without its case where the tool keeps it.
func TestEachShippedIgnoreCommentIsCounted(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/audit/readers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	counting := coreapi.Countings(readersFrom(t, string(data)).Rows)
	for _, tc := range []struct {
		name, file, text string
		want             []string
	}{
		{"eslint line", "a.ts", "f() // eslint-disable-line no-x\n", []string{"eslint-disable"}},
		{"eslint next line", "a.vue", "// eslint-disable-next-line\n", []string{"eslint-disable"}},
		{"eslint block", "a.js", "/* eslint-disable */\n", []string{"eslint-disable"}},
		{"eslint block after a no-break space", "a.mjs", "/*\u00a0\n eslint-disable */\n", []string{"eslint-disable"}},
		{"two on one line", "a.js", "/* eslint-disable a */ f() /* eslint-disable b */\n", []string{"eslint-disable", "eslint-disable"}},
		{"eslint in a line comment is none", "a.js", "// eslint-disable\n", nil},
		{"eslint rule setting", "a.jsx", "/* eslint no-console: off */\n", []string{"eslint rule"}},
		{"eslint env is none", "a.js", "/* eslint-env node */\n", nil},
		{"ts-ignore", "a.ts", "// @ts-ignore\n", []string{"ts-ignore"}},
		{"ts-expect-error in a block's last line", "a.tsx", "/*\n why\n @ts-expect-error */\n", []string{"ts-ignore"}},
		{"ts-ignore in capitals is none", "a.ts", "// @TS-IGNORE\n", nil},
		{"ts-nocheck in any case", "a.ts", "// @TS-NoCheck\n", []string{"ts-nocheck"}},
		{"gitleaks in json", "x.json", "{\"k\": \"v\"} // gitleaks:" + "allow\n", []string{"gitleaks:" + "allow"}},
		{"gitleaks in a string", "a.go", "package a\n\nvar s = \"gitleaks:" + "allow\"\n", []string{"gitleaks:" + "allow"}},
		{"gitleaks in a file of no listed kind is none", "a.txt", "gitleaks:" + "allow\n", nil},
		{"ast-grep after digits", "a.go", "package a\n\n// 1. ast-grep-" + "ignore\n", []string{"ast-grep-ignore"}},
		{"ast-grep in html", "a.html", "<!-- ast-grep-" + "ignore -->\n", []string{"ast-grep-ignore"}},
		{"ast-grep in yaml", ".github/workflows/ci.yml", "# ast-grep-" + "ignore: a\n", []string{"ast-grep-ignore"}},
		{"ast-grep in prose is none", "a.ts", "// the ast-grep-ignore word\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before := "\n"
			if strings.HasSuffix(tc.file, ".go") {
				before = "package a\n"
			}
			a := pairAudit(t, map[string]string{tc.file: before}, map[string]string{tc.file: tc.text})
			a.Counting = counting
			var got []string
			for _, f := range coreapi.CheckRepo(context.Background(), a).Findings {
				if f.Key != audit.KeyDirective {
					continue
				}
				_, rest, _ := strings.Cut(f.Missing, "is a new ")
				kind, _, _ := strings.Cut(rest, " directive (")
				got = append(got, kind)
				if !strings.Contains(f.Missing, "counted as text") {
					t.Errorf("the message %q does not say the words are counted as text", f.Missing)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("directives %v, want %v", got, tc.want)
			}
		})
	}
}
