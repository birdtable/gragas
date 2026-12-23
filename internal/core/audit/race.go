package audit

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// The race check asks, where a tracked Go file starts a goroutine, for a test
// run under the race detector in a task that holds the full or the release
// tier. It sees the go statement alone.

// GoFile is a tracked Go file that may start a goroutine.
type GoFile struct{ Path, Text string }

// RaceFile says whether the tracked path p is Go code of the project's own that
// is not a test.
func RaceFile(p string) bool {
	if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
		return false
	}
	dirs := strings.Split(path.Dir(p), "/")
	return !slices.Contains(dirs, "vendor") && !slices.Contains(dirs, "testdata")
}

// RaceRead is what the task runner says of the race detector: whether a test
// command of those tasks runs under it, and why that could not be told.
type RaceRead struct {
	Raced  bool
	Unread string
}

// toolPrefix is a template that only says where a tool is.
var toolPrefix = regexp.MustCompile(`\{\{[^{}]*\}\}/`)

// ReadRace reads the test commands of the full and release tasks as go-task
// would run them: a member it skips, or whose failure does not count, is none.
func ReadRace(in TierInput) RaceRead {
	i := slices.IndexFunc(in.Sources, func(s Source) bool { return s.Tool == TaskTool })
	if i < 0 {
		return RaceRead{Unread: "no task runner is read"}
	}
	c := find(in.Repo, in.Sources[i])
	if !c.Present {
		return RaceRead{Unread: "there is no " + c.File}
	}
	v, err := ordered.ParseAliased(c.Data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return RaceRead{Unread: c.File + " cannot be read as a mapping"}
	}
	t := &tierRun{in: in, file: c.File, data: c.Data, doc: doc, res: &Result{}}
	if v, ok := doc.Get("set"); ok && noexec(v) {
		t.fileNoexec = true
	}
	t.loadScopes()
	t.forceVars()
	var out RaceRead
	for _, name := range []string{"full", "release"} {
		for _, cmd := range t.holding(Tier{Name: name}) {
			text := toolPrefix.ReplaceAllString(exeExt.ReplaceAllString(cmd.text, "$1"), "")
			if !strings.Contains(text, "go test") && !strings.Contains(text, "gotestsum") && !strings.Contains(text, "hatch tests") {
				continue
			}
			switch {
			case slices.Contains(strings.Fields(text), "-race"):
				return RaceRead{Raced: true}
			case strings.Contains(text, "{{") || strings.Contains(text, "$"):
				out.Unread = "a test command of " + name + " holds a variable, which is not expanded"
			}
		}
	}
	return out
}

// holding is the commands of a tier's task that go-task runs.
func (t *tierRun) holding(tier Tier) []command {
	tasks := t.doc.Sub("tasks")
	if tasks == nil || tasks.Sub(tier.Name) == nil {
		return nil
	}
	task := tasks.Sub(tier.Name)
	t.unsafeAll = map[string]bool{}
	t.reachUnsafe("", tier.Name, map[string]bool{}, t.unsafeAll)
	cmds := t.taskLevel(tier, task)
	t.pool(tier, task, cmds)
	return slices.DeleteFunc(cmds, func(c command) bool { return c.skip != "" })
}

// CheckRace asks for a test run under the race detector where one of the files
// starts a goroutine. A file that does not parse is a row, never a pass.
func CheckRace(rules RepoRules, files []GoFile, read RaceRead) ([]Finding, []NotChecked) {
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b GoFile) int { return cmp.Compare(a.Path, b.Path) })
	var rows []NotChecked
	for _, f := range files {
		line, ok := goStatement(f)
		if !ok {
			rows = append(rows, Unjudged(KeyRace, f.Path+" cannot be parsed, so it was not read for a go statement"))
			continue
		}
		if line == 0 {
			continue
		}
		switch {
		case read.Raced:
			return nil, rows
		case read.Unread != "":
			return nil, append(rows, Unjudged(KeyRace, "a race run was not checked: "+read.Unread))
		}
		return []Finding{found(rules, KeyRace, f.Path, line, "a goroutine starts here, and no test command of the task full or release runs with -race "+
			"(errgroup.Go, WaitGroup.Go and AfterFunc are not seen)")}, rows
	}
	return nil, append(rows, Unjudged(KeyRace, "no go statement was found, so no race run was asked for"))
}

// goStatement is the line of f's first go statement, 0 with none, and false
// where f does not parse.
func goStatement(f GoFile) (int, bool) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, f.Path, f.Text, parser.SkipObjectResolution)
	if err != nil {
		return 0, false
	}
	line := 0
	ast.Inspect(file, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok && line == 0 {
			line = set.Position(g.Pos()).Line
		}
		return line == 0
	})
	return line, true
}
