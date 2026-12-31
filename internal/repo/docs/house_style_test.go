package docs

import (
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/birdtable/gragas/internal/repo/repotest"
)

// The docs write British English and sentence-case headings. Code spans,
// fences, quoted words and addresses are another's words and are left out.
var (
	// A word after "-" or "_" is part of a flag or a variable's name.
	american = regexp.MustCompile(`(?i)(^|[^-_\w])(colors?|colored|behaviors?|flavors?|favors?|favorite|honors?|neighbors?|labor|` +
		`(organi|recogni|initiali|normali|seriali|summari|authori|customi|optimi)z\w*|centers?|centered|canceled|canceling|labeled|labeling|modeled|modeling|gray|fulfills?)\b`)
	notProse  = regexp.MustCompile("`[^`\n]*`" + `|"[^"\n]*"|\]\([^)\n]*\)|https?://\S+`)
	fenceMark = regexp.MustCompile("^(```|~~~)")
	// A proper name keeps its capital inside a heading. A word with no small
	// letter, as CI, needs no place here.
	properName = regexp.MustCompile(`^(Astro|ESLint|Go|Postgres|React|Taskfile('s)?|TypeScript)$`)
	heading    = regexp.MustCompile(`^#{1,6}\s+(?:[A-Z]?\d+(?:\.\d+)*[.)]?\s+)?(.*)$`)
)

// styleFindings are the lines of a Markdown text that break either rule, as
// "line: word".
func styleFindings(text string) []string {
	var out []string
	fence := "" // the mark that opened the fence, which alone ends it
	for i, l := range strings.Split(text, "\n") {
		mark := fenceMark.FindString(strings.TrimSpace(l))
		switch {
		case fence == "" && mark != "":
			fence = mark
			continue
		case mark == fence && mark != "":
			fence = ""
			continue
		case fence != "":
			continue
		}
		at := strconv.Itoa(i+1) + ": "
		said := notProse.ReplaceAllString(l, "")
		if m := american.FindStringSubmatch(said); m != nil {
			out = append(out, at+m[2])
		}
		if m := heading.FindStringSubmatch(said); m != nil {
			for _, w := range titled(m[1]) {
				out = append(out, at+w)
			}
		}
	}
	return out
}

// titled are the words of a heading that have a capital sentence case does not
// give them. The first word has one, and so has a word after ".", ":" or "?".
func titled(said string) []string {
	var out []string
	starts := true
	for f := range strings.FieldsSeq(said) {
		w := strings.Trim(f, `()[]*,.:;?!`)
		if !starts && w != "" && unicode.IsUpper([]rune(w)[0]) && strings.ContainsFunc(w, unicode.IsLower) && !properName.MatchString(w) {
			out = append(out, w)
		}
		starts = strings.HasSuffix(f, ".") || strings.HasSuffix(f, ":") || strings.HasSuffix(f, "?")
	}
	return out
}

// TestTheDocsWriteBritishEnglishAndSentenceCase reads docs/, the handbook and
// the README. docs/surface.md is generated from the code's own names. Risk: a
// page drifts into another spelling or into title case and no one reads it.
func TestTheDocsWriteBritishEnglishAndSentenceCase(t *testing.T) {
	t.Parallel()
	read := []string{filepath.Join(root, "README.md")}
	for _, dir := range []string{"docs", "internal/host/assets/handbook"} {
		top := filepath.Join(root, dir)
		for _, e := range repotest.List(t, top, "") {
			if !e.Dir && strings.HasSuffix(e.Path, ".md") && path.Base(e.Path) != "surface.md" {
				read = append(read, filepath.Join(top, filepath.FromSlash(e.Path)))
			}
		}
	}
	for _, path := range read {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range styleFindings(string(b)) {
			t.Errorf("%s:%s: write British English, and a heading in sentence case", path, f)
		}
	}
}

// TestTheStyleCheckSeesAPlantedBreach plants each breach and each thing left
// out. Risk: the scan passes because it reads nothing.
func TestTheStyleCheckSeesAPlantedBreach(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"an American spelling":             {"The color of it.", []string{"1: color"}},
		"a spelling with z":                {"a\nIt is initialized.", []string{"2: initialized"}},
		"a heading in title case":          {"## The Release Page", []string{"1: Release", "1: Page"}},
		"a numbered heading":               {"### 7.3 The release page", nil},
		"a proper name and capitals":       {"## Why Go runs in CI", nil},
		"a word after a colon":             {"## Ports: The list", nil},
		"code, a quotation and an address": {"`color` \"behavior\" [x](a/color.md)", nil},
		"a flag and a variable":            {"--no-color and NO_COLOR", nil},
		"a fence ends at its own mark":     {"```\n~~~\ncolor\n```\ncolor", []string{"5: color"}},
		"a fence":                          {"```\ncolor\n## A Title\n```", nil},
	} {
		if got := styleFindings(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
