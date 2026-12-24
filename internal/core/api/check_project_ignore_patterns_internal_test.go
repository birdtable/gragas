package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// patternHistory stands for git: a pattern leaves out the file it names from
// its folder, and every file below it where it ends in "/". A file named
// ".gitignore" in a folder "link" is a link. asked, where it is there, counts
// the asks. Any other call would panic.
type patternHistory struct {
	port.History
	files []string
	base  map[string]string
	asked *int
	fails bool
	// refuses makes every ask by exact case fail.
	refuses bool
}

func (h patternHistory) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	var out []model.Entry
	for _, f := range h.files {
		out = append(out, model.Entry{Path: f, Link: strings.HasSuffix(f, "link/.gitignore")})
	}
	return out, nil
}

func (h patternHistory) Blob(_ context.Context, _ model.Root, _, path string) ([]byte, error) {
	text, ok := h.base[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(text), nil
}

func (h patternHistory) Excluded(_ context.Context, _ model.Root, folder string, patterns []byte, fold bool) ([]string, error) {
	if h.asked != nil {
		*h.asked++
	}
	if h.fails {
		return nil, errors.New("no answer")
	}
	if h.refuses && !fold {
		return nil, errors.New("not by exact case")
	}
	if folder != "" {
		folder += "/"
	}
	same := func(a, b string) bool { return a == b || fold && strings.EqualFold(a, b) }
	var out []string
	for line := range strings.Lines(string(patterns)) {
		line = strings.TrimSpace(line)
		for _, f := range h.files {
			below := strings.HasSuffix(line, "/") && len(f) > len(folder+line) && same(f[:len(folder+line)], folder+line)
			if same(f, folder+line) || below {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// Planted failure: a yes at a folder above, at the ignore file or at the
// whole project clears what a pattern leaves out, one yes for one file of two
// clears a folder, or any yes clears an ignore file that cannot be read.
func TestAFileLeftOutByAPatternWantsAWaiverAtItsOwnPath(t *testing.T) {
	t.Parallel()
	waivers := func(paths ...string) (out []model.Waiver) {
		for _, p := range paths {
			out = append(out, model.Waiver{ID: "w-" + p, Rule: "sec.a.1", Path: p, Expiry: "2027-01-01", State: model.WaiverActive})
		}
		return out
	}
	s := suppressions{
		rules: []model.Rule{{ID: "sec.a.1", Strength: model.Must, Status: model.Active}},
		bound: []audit.Binding{{Rule: "sec.a.1", Tool: "prettier", Key: "key-a"}},
		today: "2026-12-24", say: func(s string) string { return s },
	}
	file := leftOutHit{tool: "prettier", path: "src/a.js", files: []string{"src/a.js"}, file: ".prettierignore", line: 1}
	alone := leftOutHit{tool: "prettier", path: "gen/x.js", under: "gen", files: []string{"gen/x.js"}, file: ".prettierignore", line: 2}
	folder := leftOutHit{tool: "prettier", path: "gen", folder: true, under: "gen", files: []string{"gen/x.js", "gen/y.js"}, file: ".prettierignore", line: 2}
	unread := leftOutHit{tool: "prettier", path: ".prettierignore", file: ".prettierignore", unread: "it is a link or cannot be read"}
	for name, c := range map[string]struct {
		hit     leftOutHit
		waivers []model.Waiver
		want    int
	}{
		"a file with no yes":          {file, nil, 1},
		"a yes at the file":           {file, waivers("src/a.js"), 0},
		"a yes at the folder above":   {file, waivers("src"), 1},
		"a yes at the ignore file":    {file, waivers(".prettierignore"), 1},
		"a yes for the whole project": {file, waivers("."), 1},
		"a lone file, its own yes":    {alone, waivers("gen/x.js"), 0},
		"a lone file, its folder's":   {alone, waivers("gen"), 0},
		"a yes at the folder":         {folder, waivers("gen"), 0},
		"a yes at each file of it":    {folder, waivers("gen/x.js", "gen/y.js"), 0},
		"a yes at one file of two":    {folder, waivers("gen/x.js"), 1},
		"an unread ignore file":       {unread, waivers(".prettierignore", "."), 1},
	} {
		with := s
		with.waivers = c.waivers
		got := suppressionChecks(with, &ignoreLines{leftOut: []leftOutHit{c.hit}}, model.ProjectCheck{})
		if len(got.Findings) != c.want {
			t.Errorf("%s: findings %v, want %d", name, got.Findings, c.want)
		}
	}
}

// Planted failure: a project whose only bound tool reads patterns or takes a
// flag, with no ignore comment, has neither looked for.
func TestAToolOfPatternsAloneIsJudged(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]Reader{
		"patterns": {Tool: "prettier", Patterns: patternFiles{Files: []string{".prettierignore"}}},
		"flags":    {Tool: "prettier", IgnoreFlags: []string{"--ignore-path"}},
	} {
		s := suppressions{rows: []Reader{row}, bound: []audit.Binding{{Rule: "sec.a.1", Tool: "prettier", Key: "key-a"}}}
		if !s.judges() || !s.binds("prettier") || s.binds("ast-grep") {
			t.Errorf("%s: judges %t, binds prettier %t and ast-grep %t", name, s.judges(), s.binds("prettier"), s.binds("ast-grep"))
		}
	}
}

// Planted failure: a file that an ignore file newly leaves out goes unsaid,
// one it left out before is asked for again, a folder is named for one file,
// or another project's ignore file is read.
func TestAFileAnIgnoreFileNewlyLeavesOutIsNoted(t *testing.T) {
	t.Parallel()
	flat := patternFiles{Files: []string{".prettierignore"}}
	nested := patternFiles{Nested: []string{".gitignore"}}
	said := func(file string, line int, at string) string { return at + " by " + file + ":" + strconv.Itoa(line) }
	for name, c := range map[string]struct {
		named      patternFiles
		refuses    bool
		folder     string
		files      []string
		base, head map[string]string
		want       []string
	}{
		"one new file and a folder of two": {
			named: flat,
			files: []string{".prettierignore", "a.js", "old.js", "gen/x.js", "gen/y.js", "sub/.prettierignore", "sub/c.js"},
			base:  map[string]string{".prettierignore": "old.js\n", "old.js": ""},
			head:  map[string]string{".prettierignore": "# made\nold.js\na.js\ngen/\n", "sub/.prettierignore": "c.js\n"},
			want:  []string{said(".prettierignore", 3, "a.js"), said(".prettierignore", 4, "gen")},
		},
		"unchanged files that name a file in another case": {
			named: flat,
			files: []string{".prettierignore", "readme"},
			base:  map[string]string{".prettierignore": "README\n", "readme": ""},
			head:  map[string]string{".prettierignore": "README\r\n"},
		},
		"a new file under an old pattern, the file unchanged": {
			named: flat,
			files: []string{".prettierignore", "gen/x.js", "gen/y.js", "b.js"},
			base:  map[string]string{".prettierignore": "gen/\n", "gen/x.js": ""},
			head:  map[string]string{".prettierignore": "gen/\n"},
			want:  []string{said(".prettierignore", 1, "gen/y.js")},
		},
		"a new name beside an old one in another case": {
			named: flat,
			files: []string{".prettierignore", "README", "readme"},
			base:  map[string]string{".prettierignore": "README\n", "readme": ""},
			head:  map[string]string{".prettierignore": "README\n"},
			want:  []string{said(".prettierignore", 1, "README")},
		},
		"the one file of a folder": {
			named: flat,
			files: []string{".prettierignore", "gen/x.js"},
			head:  map[string]string{".prettierignore": "gen/x.js\n"},
			want:  []string{said(".prettierignore", 1, "gen/x.js")},
		},
		"a pattern whose case changed": {
			named: flat,
			files: []string{".prettierignore", "src/a.js", "b.js"},
			base:  map[string]string{".prettierignore": "SRC/\n", "src/a.js": ""},
			head:  map[string]string{".prettierignore": "src/\n"},
			want:  []string{said(".prettierignore", 1, "src/a.js")},
		},
		"a nested file takes a line back no more": {
			named: nested,
			files: []string{".gitignore", "x/.gitignore", "x/dist/a.js", "b.js"},
			base:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "!dist/\n", "x/dist/a.js": ""},
			head:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "# none\n"},
			want:  []string{said(".gitignore", 1, "x/dist/a.js")},
		},
		"a nested file that still takes it back": {
			named: nested,
			files: []string{".gitignore", "x/.gitignore", "x/dist/a.js"},
			base:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "!dist/\n", "x/dist/a.js": ""},
			head:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "!dist/\n"},
		},
		"a later line leaves out again what a line took back": {
			named: nested,
			files: []string{".gitignore", "x/.gitignore", "x/dist/a.js"},
			base:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "!dist/\n", "x/dist/a.js": ""},
			head:  map[string]string{".gitignore": "!x/dist/a.js\nx/dist/\n!dist/\n", "x/.gitignore": "# none\n"},
			want:  []string{said(".gitignore", 2, "x/dist/a.js")},
		},
		"a deeper file leaves out again what a line took back": {
			named: nested,
			files: []string{".gitignore", "x/.gitignore", "x/y/.gitignore", "x/y/dist/a.js"},
			base:  map[string]string{".gitignore": "x/y/dist/\n", "x/.gitignore": "!y/dist/\n", "x/y/dist/a.js": ""},
			head:  map[string]string{".gitignore": "x/y/dist/\n", "x/.gitignore": "!y/dist/\n", "x/y/.gitignore": "dist/\n"},
			want:  []string{said("x/y/.gitignore", 1, "x/y/dist/a.js")},
		},
		"a new file that a nested line takes back is noted, as before": {
			named: nested,
			files: []string{".gitignore", "sub/.gitignore", "sub/keep.gen.ts"},
			base:  map[string]string{".gitignore": "sub/keep.gen.ts\n", "sub/.gitignore": "!keep.gen.ts\n"},
			head:  map[string]string{".gitignore": "sub/keep.gen.ts\n", "sub/.gitignore": "!keep.gen.ts\n"},
			want:  []string{said(".gitignore", 1, "sub/keep.gen.ts")},
		},
		"unchanged nested files ask nothing by exact case": {
			named: nested, refuses: true,
			files: []string{".gitignore", "x/.gitignore", "x/dist/a.js"},
			base:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "!dist/\n", "x/dist/a.js": ""},
			head:  map[string]string{".gitignore": "x/dist/\n", "x/.gitignore": "!dist/\n"},
		},
		"a file above the project": {
			named: nested, folder: "web",
			files: []string{".gitignore", "web/a.js", "other.js", "web/b.js"},
			head:  map[string]string{".gitignore": "web/a.js\nother.js\n"},
			want:  []string{said(".gitignore", 1, "web/a.js")},
		},
		"another project's ignore file": {
			named: nested, folder: "web",
			files: []string{"api/link/.gitignore", "web/a.js"},
		},
		"a link": {
			named: nested,
			files: []string{"link/.gitignore", "a.js"},
			want:  []string{"link/.gitignore unread"},
		},
	} {
		src, was := fstest.MapFS{}, []model.Entry{}
		for p, text := range c.head {
			src[p] = &fstest.MapFile{Data: []byte(text)}
		}
		for _, p := range slices.Sorted(maps.Keys(c.base)) {
			was = append(was, model.Entry{Path: p})
		}
		a := RepoAudit{
			Folder:   c.folder,
			Counting: []Counting{{Tool: "scan", Patterns: c.named}},
			History:  patternHistory{files: c.files, base: c.base, refuses: c.refuses},
			Src:      src,
		}
		lines := &ignoreLines{}
		lines.patterned(t.Context(), a, "base", was)
		var got []string
		for _, h := range lines.leftOut {
			if h.unread != "" {
				got = append(got, h.path+" unread")
				continue
			}
			got = append(got, said(h.file, h.line, h.path))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: left out %q, want %q", name, got, c.want)
		}
	}
}

// Planted failure: git is asked about a line once for every file it leaves
// out, or for a tool no rule binds, or past the run's bound, or a finding
// past that bound does not say its line was not looked for.
//
// boundary: maxAskedAll
func TestEachLineOfAnIgnoreFileIsAskedOnce(t *testing.T) {
	t.Parallel()
	flat := patternFiles{Files: []string{".prettierignore"}}
	for name, c := range map[string]struct {
		before, asks, line int
		unsought           bool
	}{
		"the file's ask, then each line's": {0, 4, 3, false},
		"only the file's past the bound":   {maxAskedAll, 1, 0, true},
		"the last line up to the bound":    {maxAskedAll - 1, 2, 3, false},
	} {
		asked := 0
		lines := &ignoreLines{asks: c.before, binds: func(tool string) bool { return tool == "scan" }}
		lines.patterned(t.Context(), RepoAudit{
			Counting: []Counting{{Tool: "scan", Patterns: flat}, {Tool: "unbound", Patterns: flat}},
			History:  patternHistory{files: []string{".prettierignore", "g/a", "g/b", "g/c", "g/d"}, asked: &asked},
			Src:      fstest.MapFS{".prettierignore": {Data: []byte("g/a\ng/b\ng/c\n")}},
		}, "base", nil)
		last := lines.leftOut[len(lines.leftOut)-1]
		if len(lines.leftOut) != 3 || asked != c.asks || last.line != c.line || last.unsought != c.unsought {
			t.Errorf("%s: %d hits after %d asks, the last at line %d (unsought %t)", name, len(lines.leftOut), asked, last.line, last.unsought)
		}
	}
}

// Planted failure: an ignore file at the bound of lines is not asked line by
// line, or one past it is.
//
// boundary: maxAsked
func TestAnIgnoreFileIsAskedLineByLineUpToItsBound(t *testing.T) {
	t.Parallel()
	flat := patternFiles{Files: []string{".prettierignore"}}
	for name, c := range map[string]struct {
		lines, asks int
		unsought    bool
	}{
		"at the bound":       {maxAsked, maxAsked + 1, false},
		"one past the bound": {maxAsked + 1, 1, true},
	} {
		asked := 0
		lines := &ignoreLines{binds: func(string) bool { return true }}
		lines.patterned(t.Context(), RepoAudit{
			Counting: []Counting{{Tool: "scan", Patterns: flat}},
			History:  patternHistory{files: []string{".prettierignore", "g/a"}, asked: &asked},
			Src:      fstest.MapFS{".prettierignore": {Data: []byte(strings.Join(slices.Repeat([]string{"g/a"}, c.lines), "\n"))}},
		}, "base", nil)
		if len(lines.leftOut) != 1 || asked != c.asks || lines.leftOut[0].unsought != c.unsought {
			t.Errorf("%s: left out %+v after %d asks", name, lines.leftOut, asked)
		}
	}
}

// Planted failure: a file that cannot be read and a question git does not
// answer are given one way out.
func TestWhatIsNotKnownNamesItsOwnWayOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files []string
		way   string
	}{
		"a link":    {[]string{"link/.gitignore", "a.js"}, "put a plain file"},
		"no answer": {[]string{".gitignore", "a.js"}, "as [A-Za-z] for [A-z]"},
	} {
		lines := &ignoreLines{}
		lines.patterned(t.Context(), RepoAudit{
			Counting: []Counting{{Tool: "scan", Patterns: patternFiles{Nested: []string{".gitignore"}}}},
			History:  patternHistory{files: c.files, fails: true},
			Src:      fstest.MapFS{".gitignore": {Data: []byte("a.js\n")}},
		}, "base", nil)
		if len(lines.leftOut) != 1 {
			t.Fatalf("%s: left out %+v, want one", name, lines.leftOut)
		}
		if _, way := (suppressions{}).patternSaid(lines.leftOut[0], "sec.a.1", ""); !strings.Contains(way, c.way) {
			t.Errorf("%s: the way out is %q, want %q", name, way, c.way)
		}
	}
}
