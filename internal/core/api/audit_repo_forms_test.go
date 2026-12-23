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
		{"ast-grep after digits", "a.go", "package a\n\n// 1. ast-grep-" + "ignore\n", []string{"ast-grep-ignore"}},
		{"ast-grep in html", "a.html", "<!-- ast-grep-" + "ignore -->\n", []string{"ast-grep-ignore"}},
		{"ast-grep in yaml", ".github/workflows/ci.yml", "# ast-grep-" + "ignore: a\n", []string{"ast-grep-ignore"}},
		{"ast-grep in prose is none", "a.ts", "// the ast-grep-ignore word\n", nil},
		{"eslint-disabled is none", "a.js", "/* eslint-disabled */\n", nil},
		{"eslint after a doc star is none", "a.js", "/**\n * eslint-disable\n */\n", nil},
		{"eslint in a line's next line is none", "a.js", "//\neslint-disable-line\n", nil},
		{"ts-ignore before a block's last line is none", "a.ts", "/*\n @ts-ignore\n why\n */\n", nil},
		{"ts-ignore after words is none", "a.ts", "// no @ts-ignore\n", nil},
		{"ts-nocheck after code is none", "a.ts", "f()\n// @ts-nocheck\n", nil},
		{"ts-nocheck after first comments", "a.ts", "#!node\n/* a */\n\n// @ts-nocheck\n", []string{"ts-nocheck"}},
		{"ts-ignore in a go file is none", "a.go", "// @ts-ignore\n", nil},
		{"gitleaks in an env file", ".env", "A=1 # gitleaks:" + "allow\n", []string{"gitleaks:" + "allow"}},
		{"gitleaks in a text file", "a/notes.txt", "gitleaks:" + "allow\n", []string{"gitleaks:" + "allow"}},
		{"gitleaks in a file with a NUL", "a.bin", "\x00\ngitleaks:" + "allow\n", []string{"gitleaks:" + "allow"}},
		{"gitleaks in a file gitleaks passes over is none", "a.pdf", "%PDF-1.7\ngitleaks:" + "allow\n", nil},
		{"a NUL hides no eslint comment", "a.js", "/* eslint-disable */\n\"\x00\"\n", []string{"eslint-disable"}},
		{"ts-nocheck of a longer word is none", "a.ts", "// @ts-nocheck-x\n", nil},
		{"ts-nocheck with its why", "a.ts", "// @ts-nocheck: generated\n", []string{"ts-nocheck"}},
		{"eslint in a vue template", "a.vue", "<!--eslint-disable-->\n", []string{"eslint-disable"}},
		{"ast-grep on the line after a line comment is none", "a.ts", "//\nast-grep-" + "ignore\n", nil},
		{"ast-grep after a block's end is none", "a.ts", "/* */ ast-grep-" + "ignore\n", nil},
		{"ast-grep down a block", "a.ts", "/*\n * ast-grep-" + "ignore\n */\n", []string{"ast-grep-ignore"}},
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
