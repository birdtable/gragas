package audit_test

import (
	"context"
	"io/fs"
	"maps"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// folderSources is a tool whose config names folders of files, which the check
// reads as one file of documents. The stand-in plugin reads a line as an entry
// and a line that opens with "-" as one that is off.
func folderSources() []audit.Source {
	return []audit.Source{{
		Tool: "standin", Files: []string{"standin.yml", "standin.yaml"}, Kind: audit.KindEntryFolders,
		Folders: "ruleDirs", Extensions: []string{".yml", ".yaml"}, ReadAs: "rules.yml", Refused: []string{"customLanguages"},
	}}
}

// documents is the seam of s for a file of documents: the stand-in plugin is
// given the text with the lines that open a document taken out, and s keeps
// that request.
func documents(s *seam) audit.Entries {
	return func(tool string) (audit.EntriesCall, string, string) {
		call, version, why := s.entries(tool)
		if why != "" {
			return nil, "", why
		}
		return func(ctx context.Context, in plugin.PlanRequest) (plugin.EntriesResponse, error) {
			if len(in.Config) == 1 {
				whole := *in.Config[0].Data.Text
				text := strings.ReplaceAll(whole, "\n---\n", "\n")
				in.Config = []plugin.Config{{Path: in.Config[0].Path, Data: &plugin.Bytes{Text: &text}}}
				got, err := call(ctx, in)
				s.whole = append(s.whole, whole)
				return got, err
			}
			return call(ctx, in)
		}, version, ""
	}
}

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func bound(key string) []audit.Binding {
	return []audit.Binding{{Rule: "s.lint.1", Tool: "standin", Key: key}}
}

// TestTheFilesOfTheFoldersAreReadAsOneFile: the config's folders lead to the
// files the tool would load, in all folders below them: a hidden file is one, a
// hidden folder, another extension and an upper-case one are not. A file that
// names a util the config's other folders hold is read as any other. Planted
// failure: the walk that stops at the folder's own files misses the one below.
// Risk: a rule file the tool loads is not seen, or one it does not load holds a
// rule.
func TestTheFilesOfTheFoldersAreReadAsOneFile(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"standin.yml":         file("ruleDirs: [./rules, more]\nutilDirs: [utils]\n"),
		"rules/a.yml":         file("\ufeffone"),
		"rules/below/b.yaml":  file("two\n"),
		"rules/.hidden.yml":   file("three"),
		"rules/.folder/c.yml": file("no1"),
		"rules/d.YML":         file("no2"),
		"rules/e.json":        file("no3"),
		"more/f.yml":          file("uses-a-util"),
		"utils/g.yml":         file("no4"),
	}
	s := &seam{}
	got := audit.Check(t.Context(), audit.Input{Sources: folderSources(), Repo: repo, Bindings: bound("two"), Entries: documents(s)})
	if len(got.Findings)+len(got.NotChecked) != 0 {
		t.Fatalf("got %+v, want two held", got)
	}
	if len(s.asked) != 1 || len(s.asked[0].Config) != 1 {
		t.Fatalf("asked %+v, want one request with one config", s.asked)
	}
	c := s.asked[0].Config[0]
	want := "three\n---\none\n---\ntwo\n\n---\nuses-a-util"
	if c.Path != "rules.yml" || len(s.whole) != 1 || s.whole[0] != want {
		t.Errorf("sent %s %q, want rules.yml %q", c.Path, s.whole, want)
	}
}

// TestAnEntryNoFileHoldsIsAFindingNamingTheConfig: a bound entry no file of
// the folders holds, one that is off, and one in a project with no config are
// each a finding at the config's name; with a list of no folders, or none, no
// entry is held. Planted failure: an empty list read as not checked passes.
// Risk: a project with no rules passes.
func TestAnEntryNoFileHoldsIsAFindingNamingTheConfig(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		repo       fstest.MapFS
		file, want string
	}{
		"no file has it":  {fstest.MapFS{"standin.yml": file("ruleDirs: [r]\n"), "r/a.yml": file("other")}, "standin.yml", "no file in the ruleDirs of standin.yml holds the entry gosec"},
		"it is off":       {fstest.MapFS{"standin.yml": file("ruleDirs: [r]\n"), "r/a.yml": file("-gosec")}, "standin.yml", "gosec is off"},
		"an empty list":   {fstest.MapFS{"standin.yml": file("ruleDirs: []\n"), "r/a.yml": file("gosec")}, "standin.yml", "no file in the ruleDirs of standin.yml holds the entry gosec"},
		"no list":         {fstest.MapFS{"standin.yml": file("testConfigs: []\n"), "r/a.yml": file("gosec")}, "standin.yml", "no file in the ruleDirs of standin.yml holds the entry gosec"},
		"the second name": {fstest.MapFS{"standin.yaml": file("ruleDirs: [r]\n"), "r/a.yml": file("other")}, "standin.yaml", "no file in the ruleDirs of standin.yaml holds the entry gosec"},
		"no config":       {fstest.MapFS{}, "standin.yml", "there is no standin.yml, so gosec is not set"},
	} {
		s := &seam{}
		got := audit.Check(t.Context(), audit.Input{Sources: folderSources(), Repo: tc.repo, Bindings: bound("gosec"), Entries: documents(s)})
		if len(got.Findings) != 1 || got.Findings[0].File != tc.file || got.Findings[0].Missing != tc.want {
			t.Errorf("%s: got %+v, want %s: %q", name, got, tc.file, tc.want)
		}
	}
}

// TestWithNoConfigNoFileOfTheRootIsReadForTheTool: with no config the plugin
// is given an empty file under the name it reads, so a file of that name at
// the root, which the tool does not load, holds nothing. Planted failure: a
// request with no config has the plugin read that file.
func TestWithNoConfigNoFileOfTheRootIsReadForTheTool(t *testing.T) {
	t.Parallel()
	s := &seam{}
	got := audit.Check(t.Context(), audit.Input{Sources: folderSources(), Repo: fstest.MapFS{"rules.yml": file("gosec")}, Bindings: bound("gosec"), Entries: documents(s)})
	if len(got.Findings) != 1 || len(s.asked) != 1 || len(s.asked[0].Config) != 1 || s.asked[0].Config[0].Path != "rules.yml" || *s.asked[0].Config[0].Data.Text != "" {
		t.Errorf("got %+v, asked %+v, want a finding and one empty rules.yml", got, s.asked)
	}
}

// TestFoldersTheCheckCannotReadAsTheToolDoesAreNotChecked: what the check
// cannot follow as the tool does is not checked, with the reason, and the
// plugin is not asked: never a finding and never a pass. Planted failure: a
// refused key, a link or an ignore file passed over reads the other files and
// finds the entry held.
// Risk: a rule passes on a file the tool does not load, or a config that loads
// code is read.
func TestFoldersTheCheckCannotReadAsTheToolDoesAreNotChecked(t *testing.T) {
	t.Parallel()
	link := &fstest.MapFile{Data: []byte("elsewhere"), Mode: fs.ModeSymlink}
	with := func(config string, more map[string]*fstest.MapFile) fstest.MapFS {
		out := fstest.MapFS{"standin.yml": file(config), "r/a.yml": file("gosec")}
		maps.Copy(out, more)
		return out
	}
	many := map[string]*fstest.MapFile{}
	for i := range plugin.MaxReadFiles {
		many["r/n"+strconv.Itoa(i)+".yml"] = file("x")
	}
	large := map[string]*fstest.MapFile{}
	for i := range plugin.MaxFiles/plugin.MaxFile + 1 {
		large["r/n"+strconv.Itoa(i)+".yml"] = file(strings.Repeat("x", plugin.MaxFile))
	}
	for name, tc := range map[string]struct {
		repo fstest.MapFS
		want string
	}{
		"a refused key":      {with("ruleDirs: [r]\ncustomLanguages: {m: {libraryPath: m.so}}\n", nil), "sets customLanguages"},
		"no mapping":         {with("- ruleDirs\n", nil), "is not a mapping"},
		"not YAML":           {with("ruleDirs: [\n", nil), "cannot be read as a mapping"},
		"not a list":         {with("ruleDirs: r\n", nil), "ruleDirs of standin.yml is not a list of folders"},
		"not a text":         {with("ruleDirs: [3]\n", nil), "ruleDirs of standin.yml is not a list of folders"},
		"outside":            {with("ruleDirs: [../r]\n", nil), "not a folder inside the repository"},
		"absolute":           {with("ruleDirs: [/r]\n", nil), "not a folder inside the repository"},
		"a missing folder":   {with("ruleDirs: [r, gone]\n", nil), "there is no folder gone"},
		"a file as a folder": {with("ruleDirs: [r/a.yml]\n", nil), "r/a.yml is no folder"},
		"a linked folder":    {with("ruleDirs: [l]\n", map[string]*fstest.MapFile{"l": link}), "l is a symbolic link"},
		"a linked file":      {with("ruleDirs: [r]\n", map[string]*fstest.MapFile{"r/b.yml": link}), "r/b.yml is a symbolic link"},
		"a gitignore":        {with("ruleDirs: [r]\n", map[string]*fstest.MapFile{"r/.gitignore": file("a.yml\n")}), "r/.gitignore"},
		"an ignore file":     {with("ruleDirs: [r]\n", map[string]*fstest.MapFile{"r/s/.ignore": file("*\n")}), "r/s/.ignore"},
		"too many files":     {with("ruleDirs: [r]\n", many), "more than 256 files"},
		"a file too large":   {with("ruleDirs: [r]\n", map[string]*fstest.MapFile{"r/b.yml": file(strings.Repeat("x", plugin.MaxFile+1))}), "r/b.yml is over 1048576 bytes"},
		"too much in all":    {with("ruleDirs: [r]\n", large), "over 8388608 bytes in all"},
		"not text":           {with("ruleDirs: [r]\n", map[string]*fstest.MapFile{"r/b.yml": file("\xff")}), "r/b.yml is not UTF-8"},
	} {
		s := &seam{}
		got := audit.Check(t.Context(), audit.Input{Sources: folderSources(), Repo: tc.repo, Bindings: bound("gosec"), Entries: documents(s)})
		if len(got.Findings) != 0 || len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Why, tc.want) || len(s.asked) != 0 {
			t.Errorf("%s: got %+v, asked %d, want one not checked with %q", name, got, len(s.asked), tc.want)
		}
	}
	// A comment or a blank line in an ignore file leaves no file out.
	s := &seam{}
	got := audit.Check(t.Context(), audit.Input{Sources: folderSources(), Repo: with("ruleDirs: [r]\n", map[string]*fstest.MapFile{"r/.gitignore": file("# none\n\n")}), Bindings: bound("gosec"), Entries: documents(s)})
	if len(got.Findings)+len(got.NotChecked) != 0 {
		t.Errorf("an ignore file of comments: %+v, want the entry held", got)
	}
}

// TestAPluginThatRefusesTheFolderFilesSaysWhatItWasGiven: the plugin's words
// name the file it was given, which is in no project, so the reason says where
// that text came from.
func TestAPluginThatRefusesTheFolderFilesSaysWhatItWasGiven(t *testing.T) {
	t.Parallel()
	s := &seam{err: &plugin.AnswerError{Path: "rules.yml", Why: "the key x is in two documents of rules.yml"}}
	got := audit.Check(t.Context(), audit.Input{Sources: folderSources(), Repo: fstest.MapFS{"standin.yml": file("ruleDirs: [r]\n"), "r/a.yml": file("x")}, Bindings: bound("x"), Entries: documents(s)})
	if len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Why, "two documents") || !strings.HasSuffix(got.NotChecked[0].Why, "(the files in the ruleDirs of standin.yml are read as one file, rules.yml)") {
		t.Errorf("got %+v", got)
	}
}
