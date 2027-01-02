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

	"mvdan.cc/sh/v3/syntax"

	"github.com/birdtable/gragas/internal/ordered"
)

// The race check asks, where a tracked Go file starts a goroutine, for a test
// run under the race detector in a task that holds the full or the release
// tier. It sees the go statement alone.

// GoFile is a tracked Go file as the race check keeps it: the line of its first
// go statement, 0 with none.
type GoFile struct {
	Path     string
	Line     int
	Unparsed bool
}

// ReadGoFile reads the Go file at p, whose text is not kept.
func ReadGoFile(p, text string) GoFile {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, p, text, parser.SkipObjectResolution)
	if err != nil {
		return GoFile{Path: p, Unparsed: true}
	}
	out := GoFile{Path: p}
	ast.Inspect(file, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok && out.Line == 0 {
			out.Line = set.Position(g.Pos()).Line
		}
		return out.Line == 0
	})
	return out
}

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
// would run them: a member it skips is none. A run whose failure the command
// throws away still counts here, since the tier contract finds that itself.
func ReadRace(in TierInput) RaceRead {
	i := slices.IndexFunc(in.Sources, func(s Source) bool { return s.Tool == TaskTool })
	if i < 0 {
		return RaceRead{Unread: noTaskRunner}
	}
	c := find(in.Repo, in.Sources[i])
	if !c.Present {
		return RaceRead{Unread: "there is no " + c.File}
	}
	v, err := ordered.ParseTaskfile(c.Data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return RaceRead{Unread: noMapping(c.File, err)}
	}
	t := &tierRun{in: in, file: c.File, data: c.Data, doc: doc, res: &Result{}}
	if v, ok := doc.Get("set"); ok && noexec(v) {
		t.fileNoexec = true
	}
	t.loadScopes()
	t.forceVars()
	var out RaceRead
	for _, name := range []string{"full", "release"} {
		tier := Tier{Name: name}
		if j := slices.IndexFunc(in.Tiers.Tiers, func(x Tier) bool { return x.Name == name }); j >= 0 {
			tier = in.Tiers.Tiers[j]
		}
		for _, cmd := range t.holding(tier) {
			raced, unread := raceCommand(cmd.text)
			if raced {
				return RaceRead{Raced: true}
			}
			if unread != "" {
				out.Unread = "a test command of " + name + " " + unread
			}
		}
	}
	switch {
	case t.varCall:
		out.Unread = "a task is called by a name that holds a variable, which is not expanded"
	case t.unseen:
		out.Unread = "an include of " + c.File + " is not read"
	}
	return out
}

// template is a go-task template; the shell reads it as a variable.
var template = regexp.MustCompile(`\{\{[^{}]*\}\}`)

// raceCommand says whether a command runs tests with -race, and why that could
// not be told. It reads the command as shell and runs nothing.
func raceCommand(text string) (raced bool, unread string) {
	text = toolPrefix.ReplaceAllString(exeExt.ReplaceAllString(text, "$1"), "")
	text = template.ReplaceAllLiteralString(text, "${TEMPLATE}")
	f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		if namesTests(text) || strings.Contains(text, "-race") {
			return false, "does not parse as shell"
		}
		return false, ""
	}
	syntax.Walk(f, func(n syntax.Node) bool {
		c, ok := n.(*syntax.CallExpr)
		if !ok || len(c.Args) == 0 {
			return true
		}
		r, why := raceCall(c)
		raced = raced || r
		if why != "" {
			unread = why
		}
		return true
	})
	return raced, unread
}

// raceCall judges one simple command: go test, gotestsum and hatch tests are
// read, what a printer only says is none, and another command that names a test
// run is not judged.
func raceCall(c *syntax.CallExpr) (raced bool, unread string) {
	assigns, words := callWords(c)
	if len(words) == 0 || cannotFailWord(words[0]) {
		return false, ""
	}
	variable := func(w string) bool { return strings.Contains(w, unknownWord) }
	const held = "holds a variable, which is not expanded"
	switch head := path.Base(words[0]); {
	case variable(words[0]):
		if slices.ContainsFunc(words[1:], func(w string) bool { return w == "test" || w == "tests" || isRace(w) }) {
			return false, held
		}
		return false, ""
	case head == "go" || head == "gotestsum" || head == "hatch":
		if !runsTests(head, words[1:]) {
			if head == "go" && unknownSubcommand(words[1:]) {
				return false, held
			}
			return false, ""
		}
	default:
		if namesTests(strings.Join(words, " ")) {
			return false, "runs through a command that is not read"
		}
		return false, ""
	}
	args, ok := raceFlagWords(words)
	if !ok {
		return false, "runs through a command that is not read"
	}
	if slices.ContainsFunc(args, isRace) || slices.ContainsFunc(assigns, racedFlags) {
		return true, ""
	}
	if slices.ContainsFunc(words, variable) || slices.ContainsFunc(assigns, unknownFlags) {
		return false, held
	}
	return false, ""
}

// raceFlagWords is the words of a test run where -race puts the detector on the
// tests: those before -args, and under go run those after the tool's word, since
// a flag of go run builds the tool. ok is false for a go run of no tool that is read.
func raceFlagWords(words []string) (args []string, ok bool) {
	args = words
	if i := slices.IndexFunc(args, func(w string) bool { return w == "-args" || w == "--args" }); i >= 0 {
		args = args[:i]
	}
	if path.Base(words[0]) != "go" {
		return args, true
	}
	sub := afterChdir(args[1:])
	if len(sub) == 0 || sub[0] != "run" {
		return args, true
	}
	i := slices.IndexFunc(sub, isGotestsum)
	if i < 0 {
		return nil, false
	}
	return sub[i+1:], true
}

// unknownWord stands for a word, or a part of one, that the text does not give:
// a shell variable, or a go-task template.
const unknownWord = "${TEMPLATE}"

// callWords is the assignments and words of a command as wordText gives them,
// with a leading env or time taken off.
func callWords(c *syntax.CallExpr) (assigns, words []string) {
	for _, a := range c.Assigns {
		if a.Name != nil {
			assigns = append(assigns, a.Name.Value+"="+wordText(a.Value))
		}
	}
	for _, a := range c.Args {
		words = append(words, wordText(a))
	}
	for len(words) > 0 && (words[0] == "env" || words[0] == "time") {
		words = words[1:]
		for len(words) > 0 && strings.Contains(words[0], "=") {
			assigns, words = append(assigns, words[0]), words[1:]
		}
	}
	return assigns, words
}

// wordText is a word's text with unknownWord for each part the text does not
// give, so what stands beside a variable is still read. A nil word is "".
func wordText(w *syntax.Word) string {
	if w == nil {
		return ""
	}
	var b strings.Builder
	var add func(parts []syntax.WordPart)
	add = func(parts []syntax.WordPart) {
		for _, p := range parts {
			switch p := p.(type) {
			case *syntax.Lit:
				b.WriteString(p.Value)
			case *syntax.SglQuoted:
				b.WriteString(p.Value)
			case *syntax.DblQuoted:
				add(p.Parts)
			default:
				b.WriteString(unknownWord)
			}
		}
	}
	add(w.Parts)
	return b.String()
}

// afterChdir is the words after go, with -C and its folder taken off.
func afterChdir(args []string) []string {
	rest, _ := offFolder(args)
	return rest
}

// offFolder takes -C off the words after go, right after go or right after the
// subcommand, as "-C dir" or "-C=dir", with one dash or two.
func offFolder(args []string) (rest []string, dir string) {
	for i := range min(2, len(args)) {
		option, value, joined := strings.Cut(args[i], "=")
		switch {
		case option != "-C" && option != "--C":
		case joined:
			return slices.Concat(args[:i], args[i+1:]), value
		case len(args) > i+1:
			return slices.Concat(args[:i], args[i+2:]), args[i+1]
		}
	}
	return args, ""
}

// goDir is the folder a go command is told to run in, "" for none. gotestsum
// hands the words after -- to go test.
func goDir(words []string) string {
	if path.Base(words[0]) == "go" {
		if _, dir := offFolder(words[1:]); dir != "" {
			return dir
		}
	}
	if i := slices.Index(words, "--"); i >= 0 && slices.ContainsFunc(words[:i], isGotestsum) {
		_, dir := offFolder(words[i+1:])
		return dir
	}
	return ""
}

// isGotestsum says a word names gotestsum, at a version or not.
func isGotestsum(w string) bool {
	tool, _, _ := strings.Cut(w, "@")
	return path.Base(tool) == "gotestsum"
}

// isRace says a word is the race flag, with one dash or two.
func isRace(w string) bool {
	return slices.Contains([]string{"-race", "--race", "-race=true", "--race=true"}, w)
}

// racedFlags says an assignment is a GOFLAGS that holds -race.
func racedFlags(a string) bool {
	v, ok := strings.CutPrefix(a, "GOFLAGS=")
	return ok && slices.ContainsFunc(strings.Fields(v), isRace)
}

// unknownFlags says an assignment is a GOFLAGS whose value the text does not give
// whole, so -race may be in it.
func unknownFlags(a string) bool {
	v, ok := strings.CutPrefix(a, "GOFLAGS=")
	return ok && strings.Contains(v, unknownWord)
}

// unknownSubcommand says the words after go ask for the detector under a
// subcommand the text does not give.
func unknownSubcommand(args []string) bool {
	args = afterChdir(args)
	return len(args) > 0 && strings.Contains(args[0], unknownWord) && slices.ContainsFunc(args[1:], isRace)
}

// runsTests says the words after go, gotestsum or hatch run tests.
func runsTests(head string, args []string) bool {
	switch head {
	case "gotestsum":
		return true
	case "hatch":
		return slices.Contains(args, "tests") || namesTests(strings.Join(args, " "))
	}
	args = afterChdir(args)
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "test":
		return true
	case "tool", "run":
		return slices.ContainsFunc(args[1:], isGotestsum) || namesTests(strings.Join(args[1:], " "))
	}
	return false
}

// namesTests says a text holds the name of a test run.
func namesTests(text string) bool {
	return strings.Contains(text, "go test") || strings.Contains(text, "gotestsum") || strings.Contains(text, "hatch tests")
}

// holding is the commands of a tier's task that go-task runs.
func (t *tierRun) holding(tier Tier) []command {
	tasks := t.doc.Sub("tasks")
	if tasks == nil || tasks.Sub(tier.Name) == nil {
		return nil
	}
	task := tasks.Sub(tier.Name)
	t.whole, t.forced, t.staged = tier.Whole, tier.Whole && forceHeld(task), tier.Staged
	t.unsafeAll = map[string]bool{}
	t.reachUnsafe("", tier.Name, map[string]bool{}, t.unsafeAll)
	cmds := t.taskLevel(tier, task)
	t.pool(tier, task, cmds)
	return slices.DeleteFunc(cmds, func(c command) bool { return c.skip != "" })
}

// The starts of the rows that say a check found nothing to ask about.
const (
	noGo    = "no go statement was found in the files that were read, so no race run was asked for"
	fewNode = "fewer than two declarations of a Node version were read"
)

// NothingAsked says whether rows say a check found nothing to ask about. Where
// a file was also left unread, the check was not made.
func NothingAsked(rows []NotChecked) bool {
	return slices.ContainsFunc(rows, func(n NotChecked) bool { return strings.Contains(n.Why, noGo) || strings.Contains(n.Why, fewNode) })
}

// CheckRace asks for a test run under the race detector where one of the files
// starts a goroutine. A file that does not parse is a row, never a pass.
func CheckRace(rules RepoRules, files []GoFile, read RaceRead) ([]Finding, []NotChecked) {
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b GoFile) int { return cmp.Compare(a.Path, b.Path) })
	var rows []NotChecked
	first := -1
	for i, f := range files {
		switch {
		case f.Unparsed:
			rows = append(rows, Unjudged(KeyRace, f.Path+" cannot be parsed, so it was not read for a go statement"))
		case f.Line != 0 && first < 0:
			first = i
		}
	}
	if first >= 0 {
		f := files[first]
		switch {
		case read.Raced:
			return nil, rows
		case read.Unread != "":
			return nil, append(rows, Unjudged(KeyRace, noRace+read.Unread))
		}
		return []Finding{found(rules, KeyRace, f.Path, f.Line, "a goroutine starts here, and no test command of the task full or release runs with -race "+
			"(errgroup.Go, WaitGroup.Go and AfterFunc are not seen)")}, rows
	}
	return nil, append(rows, Unjudged(KeyRace, noGo))
}
