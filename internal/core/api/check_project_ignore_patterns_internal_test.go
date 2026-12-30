package coreapi

import (
	"context"
	"errors"
	"fmt"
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
	err   error
	// sent is the count of texts of each ExcludedEach, eachErr its error.
	sent    *[]int
	eachErr error
	// refuses makes every ask by exact case fail.
	refuses bool
}

// nameNotTaken is a History's error for a path git did not take.
type nameNotTaken struct{}

func (nameNotTaken) Error() string { return "git did not take a path" }

func (nameNotTaken) PathNotTaken() string { return "git~1" }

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

// ExcludedEach is Excluded for each text, Unwritable for one with a "[".
func (h patternHistory) ExcludedEach(ctx context.Context, root model.Root, folder string, texts [][]byte, fold bool) ([]model.Match, error) {
	if h.sent != nil {
		*h.sent = append(*h.sent, len(texts))
	}
	if h.eachErr != nil {
		return nil, h.eachErr
	}
	out := make([]model.Match, len(texts))
	for i, text := range texts {
		if strings.Contains(string(text), "[") {
			out[i].Unwritable = true
			continue
		}
		got, err := h.Excluded(ctx, root, folder, text, fold)
		if err != nil {
			return nil, err
		}
		out[i].Files = got
	}
	return out, nil
}

func (h patternHistory) Excluded(_ context.Context, _ model.Root, folder string, patterns []byte, fold bool) ([]string, error) {
	if h.asked != nil {
		*h.asked++
	}
	if h.err != nil {
		return nil, h.err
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

// Planted failure: the lines of an ignore file asked one by one of a History
// that takes them at once, an earlier line named over a later one, a line
// passed over that takes the others with it, a line named after an error, or
// a bound of lines not kept.
//
// boundary: maxAsked, maxAskedAll
func TestTheLinesOfAnIgnoreFileAreAskedAtOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text         string
		before, line int
		fail         error
		sent         []int
		unsought     bool
	}{
		"the last line that leaves it out": {"g/a\ng/a\ng/b\n", 0, 2, nil, []int{3}, false},
		"a line passed over":               {"g/a\n[x]\n", 0, 1, nil, []int{2}, false},
		"an error for all":                 {"g/a\n", 0, 0, errors.New("no answer"), []int{1}, false},
		"the lines the bound leaves":       {"g/b\ng/a\n", maxAskedAll - 1, 2, nil, []int{1}, false},
		"none past the bound":              {"g/a\n", maxAskedAll, 0, nil, nil, true},
		"a file at its bound of lines":     {strings.Repeat("g/a\n", maxAsked-1), 0, maxAsked - 1, nil, []int{maxAsked - 1}, false},
		"a file past it":                   {strings.Repeat("g/a\n", maxAsked), 0, 0, nil, nil, true},
	} {
		var sent []int
		lines := &ignoreLines{asks: c.before, binds: func(string) bool { return true }}
		lines.patterned(t.Context(), RepoAudit{
			Counting: []Counting{{Tool: "scan", Patterns: patternFiles{Files: []string{".prettierignore"}}}},
			History:  patternHistory{files: []string{".prettierignore", "g/a"}, sent: &sent, eachErr: c.fail},
			Src:      fstest.MapFS{".prettierignore": {Data: []byte(c.text)}},
		}, "base", nil)
		if len(lines.leftOut) != 1 || lines.leftOut[0].line != c.line || lines.leftOut[0].unsought != c.unsought || !slices.Equal(sent, c.sent) {
			t.Errorf("%s: left out %+v after calls of %v texts", name, lines.leftOut, sent)
			continue
		}
		said, _ := (suppressions{say: func(s string) string { return s }}).patternSaid(lines.leftOut[0], "sec.a.1", "")
		if strings.Contains(said, "the ask about the file's lines failed") != (c.fail != nil) {
			t.Errorf("%s: the finding says %q", name, said)
		}
	}
}

// Planted failure: a yes at a folder above, at the ignore file or at the
// whole project clears what a pattern leaves out, one yes for one file of two
// clears a folder, or any yes clears an ignore file that cannot be read.
func TestAFileLeftOutByAPatternWantsAWaiverAtItsOwnPath(t *testing.T) {
	t.Parallel()
	waivers := func(paths ...string) (out []model.Skip) {
		for _, p := range paths {
			out = append(out, skipAt("sec.a.1", p, "2027-01-01"))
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
		waivers []model.Skip
		want    int
	}{
		"a file with no yes":          {file, nil, 1},
		"a yes at the file":           {file, waivers("src/a.js"), 0},
		"a line with no until":        {file, []model.Skip{forGood(skipAt("sec.a.1", "src/a.js", "2027-01-01"))}, 1},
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
		with.skips = c.waivers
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
// answer are given one way out, or the asks at the head and the merge base
// each note the same path git did not take.
func TestWhatIsNotKnownNamesItsOwnWayOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files []string
		base  map[string]string
		err   error
		way   string
	}{
		"a link":    {[]string{"link/.gitignore", "a.js"}, nil, nil, "put a plain file"},
		"no answer": {[]string{".gitignore", "a.js"}, nil, nil, "as [A-Za-z] for [A-z]"},
		"a path git did not take": {[]string{".gitignore", "a.js"}, map[string]string{".gitignore": "a.js\n!b.js\n"},
			fmt.Errorf("asked: %w", nameNotTaken{}), "rename that file"},
	} {
		was := []model.Entry{}
		for p := range c.base {
			was = append(was, model.Entry{Path: p})
		}
		lines := &ignoreLines{}
		lines.patterned(t.Context(), RepoAudit{
			Counting: []Counting{{Tool: "scan", Patterns: patternFiles{Nested: []string{".gitignore"}}}},
			History:  patternHistory{files: c.files, base: c.base, fails: true, err: c.err},
			Src:      fstest.MapFS{".gitignore": {Data: []byte("a.js\n")}},
		}, "base", was)
		if len(lines.leftOut) != 1 {
			t.Fatalf("%s: left out %+v, want one", name, lines.leftOut)
		}
		if _, way := (suppressions{}).patternSaid(lines.leftOut[0], "sec.a.1", ""); !strings.Contains(way, c.way) {
			t.Errorf("%s: the way out is %q, want %q", name, way, c.way)
		}
	}
}

// TestAnIgnoreFileThatCannotBeReadEndsNotReadyOverAMustRule: what such a file
// leaves out is not known, so a must rule under it is not judged: the run ends
// not ready, naming the rule, the file and the step. A should or a may rule
// stays listed.
// Planted failure: the file is only listed, and the run ends done.
func TestAnIgnoreFileThatCannotBeReadEndsNotReadyOverAMustRule(t *testing.T) {
	t.Parallel()
	unread := leftOutHit{tool: "prettier", path: ".prettierignore", file: ".prettierignore", unread: "it is a link or cannot be read"}
	for strength, want := range map[model.Strength]model.Word{model.Must: model.NotReady, model.Should: model.Done, model.May: model.Done} {
		s := suppressions{
			rules: []model.Rule{{ID: "sec.a.1", Strength: strength, Status: model.Active}},
			bound: []audit.Binding{{Rule: "sec.a.1", Tool: "prettier", Key: "key-a"}},
			today: "2026-12-24", say: func(s string) string { return s },
		}
		got := suppressionChecks(s, &ignoreLines{leftOut: []leftOutHit{unread}}, model.ProjectCheck{})
		if got.Word() != want {
			t.Errorf("%s: ends %q, want %q", strength, got.Word(), want)
		}
		if want != model.NotReady {
			continue
		}
		rows := got.Unjudged()
		if len(rows) != 1 || rows[0].Tool != "prettier" || !strings.Contains(rows[0].Msg, "sec.a.1") ||
			!strings.Contains(rows[0].Msg, ".prettierignore") || !strings.Contains(rows[0].Msg, "put a plain file") {
			t.Errorf("rows %+v, want one naming the rule, the file and the step", rows)
		}
	}
}

// tempRefused is a History's refusal, known by its methods alone.
type tempRefused struct{ model.Refusal }

func (e tempRefused) Error() string { return e.Observed() }

// Planted failure: a match that is not ready tells the person to mend the
// ignore file, any other failure of the match loses its words, a waiver of the
// whole project clears either, or the finding stays with another temp folder.
func TestAMatchThatIsNotReadySaysItsOwnWayOut(t *testing.T) {
	t.Parallel()
	refusal := func(w model.Word) error {
		r, err := model.NewRefusal(w, "the temp folder of Ada holds ':'", nil, "set TMPDIR to another folder", "run Ada's check again")
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Errorf("asked: %w", tempRefused{r})
	}
	const unknown = "sec.a.1 (scan): what the ignore file leaves out is not known: "
	const gitsWords, gitsWay = "git could not say what it leaves out", "write a range or a class of the ignore file apart"
	for name, c := range map[string]struct {
		err       error
		said, way string
	}{
		"a temp folder with a colon":                  {refusal(model.NotReady), "the temp folder of [name] holds ':'", "set TMPDIR to another folder; then run [name]'s check again"},
		"the same project, a temp folder without one": {},
		"a refusal that is no not ready":              {refusal(model.Refused), gitsWords, gitsWay},
		"any other failure":                           {errors.New("no answer"), gitsWords, gitsWay},
	} {
		lines := &ignoreLines{}
		lines.patterned(t.Context(), RepoAudit{
			Counting: []Counting{{Tool: "scan", Patterns: patternFiles{Files: []string{".scanignore"}}}},
			History:  patternHistory{files: []string{".scanignore", "a.js"}, base: map[string]string{".scanignore": "b.js\n"}, err: c.err},
			Src:      fstest.MapFS{".scanignore": {Data: []byte("b.js\n")}},
		}, "base", []model.Entry{{Path: ".scanignore"}, {Path: "a.js"}})
		got := suppressionChecks(suppressions{
			rules: []model.Rule{{ID: "sec.a.1", Strength: model.Must, Status: model.Active}},
			bound: []audit.Binding{{Rule: "sec.a.1", Tool: "scan", Key: "key-a"}},
			skips: []model.Skip{skipAt("sec.a.1", ".", "2027-01-01")},
			today: "2026-12-24",
			say:   func(text string) string { return strings.ReplaceAll(text, "Ada", "[name]") },
		}, lines, model.ProjectCheck{}).Findings
		if c.err == nil {
			if len(got) != 0 {
				t.Errorf("%s: findings %+v, want none", name, got)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: findings %+v, want one", name, got)
			continue
		}
		if want := unknown + c.said + ", which no waiver clears"; got[0].Msg != want || !strings.HasPrefix(got[0].Fix, c.way) || got[0].Advisory {
			t.Errorf("%s: says %q, to do %q (advisory %t); want %q and %q", name, got[0].Msg, got[0].Fix, got[0].Advisory, want, c.way)
		}
	}
}
