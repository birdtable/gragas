package internal

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

var (
	// goToolsVar is the Taskfile's GO_TOOLS line, its id=package words captured.
	goToolsVar = regexp.MustCompile(`(?m)^  GO_TOOLS: \[(.*)\]$`)
	// goBuilds is a command that builds or runs a package.
	goBuilds = regexp.MustCompile(`\bgo\b.*\s(build|run|install)\s`)
	// goToolOfHatch is go tool of hatch's module, the program it runs captured.
	goToolOfHatch = regexp.MustCompile(`\bgo tool -modfile=(?:tools/)?go\.mod (\S+)`)
)

// goTools is the go tools the Taskfile builds: id to package.
func goTools(t *testing.T) map[string]string {
	t.Helper()
	m := goToolsVar.FindStringSubmatch(read(t, "Taskfile.yml"))
	if m == nil {
		t.Fatal("the Taskfile has no GO_TOOLS line")
	}
	out := map[string]string{}
	for word := range strings.SplitSeq(m[1], ",") {
		id, pkg, ok := strings.Cut(strings.TrimSpace(word), "=")
		if !ok {
			t.Fatalf("GO_TOOLS word %q is not id=package", word)
		}
		out[id] = pkg
	}
	return out
}

// toolModuleFile is the module file of the go tool id in tools.
func toolModuleFile(id string) string {
	switch id {
	case "hatch":
		return "tools/go.mod"
	case "gitleaks":
		return "tools/gitleaks.mod"
	}
	return "tools/" + id + "/go.mod"
}

// toolSumName is the sum file of the go tool id in tools.
func toolSumName(id string) string {
	return strings.TrimSuffix(toolModuleFile(id), ".mod") + ".sum"
}

// withToolSums is files with the sum file of every go tool, each its own text,
// or all the text of same when same is not empty.
func withToolSums(t *testing.T, files map[string]string, same string) map[string]string {
	t.Helper()
	for id := range goTools(t) {
		if same != "" {
			files[toolSumName(id)] = same
		} else {
			files[toolSumName(id)] = read(t, toolSumName(id))
		}
	}
	return files
}

// isToolModule reports whether name is a module file of tools, in either shape:
// tools/<id>.mod or tools/<id>/go.mod, tools/go.mod among them.
func isToolModule(name string) bool {
	return path.Dir(name) == "tools" && path.Ext(name) == ".mod" || path.Base(name) == "go.mod" && path.Dir(path.Dir(name)) == "tools"
}

// toolModuleProblems is what is wrong with the modules of tools: each go tool of
// tools has a module of its own whose one tool line is its package, and no
// module file of mods holds two tool lines.
func toolModuleProblems(tools, mods map[string]string) []string {
	var out []string
	held := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(mods)) {
		f, err := modfile.Parse(name, []byte(mods[name]), nil)
		if err != nil {
			out = append(out, name+" does not parse: "+err.Error())
			continue
		}
		for _, tool := range f.Tool {
			held[name] = append(held[name], tool.Path)
		}
		if len(held[name]) != 1 {
			out = append(out, name+" holds the tools "+strings.Join(held[name], " and ")+", not one")
		}
	}
	for _, id := range slices.Sorted(maps.Keys(tools)) {
		if name := toolModuleFile(id); !slices.Equal(held[name], []string{tools[id]}) {
			out = append(out, id+" has no module of its own: "+name+" does not hold "+tools[id]+" as its one tool")
		}
	}
	return out
}

// toolBuildProblems is each line of text that builds or runs a go tool other
// than hatch from hatch's module, tools/go.mod, or from another tool's: the line
// names neither the folder of the tool's own module nor, for gitleaks, its
// -modfile.
func toolBuildProblems(name, text string, tools map[string]string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if m := goToolOfHatch.FindStringSubmatch(line); m != nil && m[1] != "hatch" {
			out = append(out, name+" runs "+m[1]+" from hatch's module: "+strings.TrimSpace(line))
		}
		if !goBuilds.MatchString(line) {
			continue
		}
		words := strings.Fields(line)
		for _, id := range slices.Sorted(maps.Keys(tools)) {
			if id == "hatch" || !slices.Contains(words, tools[id]) {
				continue
			}
			file := toolModuleFile(id)
			own := strings.Contains(line, "-C "+path.Dir(file)+" ")
			if path.Base(file) != "go.mod" {
				own = slices.Contains(words, "-modfile="+path.Base(file)) || slices.Contains(words, "-modfile="+file)
			}
			if !own {
				out = append(out, name+" builds "+id+" without its module, "+file+": "+strings.TrimSpace(line))
			}
		}
	}
	return out
}

// TestEachGoToolHasAModuleOfItsOwn: a bump of one tool's dependency cannot move
// another tool's build while no module holds two. Planted: a second tool in one
// module, and a tool left with no module, are red.
func TestEachGoToolHasAModuleOfItsOwn(t *testing.T) {
	t.Parallel()
	tools := goTools(t)
	mods := map[string]string{}
	for _, name := range trackedIn(t, root) {
		if isToolModule(name) {
			mods[name] = read(t, name)
		}
	}
	for _, p := range toolModuleProblems(tools, mods) {
		t.Error(p)
	}
	two := maps.Clone(mods)
	two["tools/dupl/go.mod"] += "\ntool example.com/second\n"
	gone := maps.Clone(mods)
	delete(gone, "tools/task/go.mod")
	for name, planted := range map[string]map[string]string{"two tools in one module": two, "a tool with no module": gone} {
		if len(toolModuleProblems(tools, planted)) == 0 {
			t.Errorf("%s is judged sound", name)
		}
	}
}

// TestEveryBuildOfAGoToolNamesItsModule: no tracked script, hook, workflow,
// action or Taskfile line builds a tool of tools, other than hatch, outside the
// tool's own module. Planted: the build from hatch's, from another tool's, and
// go tool of hatch's module, are red.
func TestEveryBuildOfAGoToolNamesItsModule(t *testing.T) {
	t.Parallel()
	tools := goTools(t)
	held := 0
	for _, name := range trackedIn(t, root) {
		script := strings.HasSuffix(name, ".sh") || strings.HasPrefix(name, "hooks/") || strings.HasPrefix(name, ".github/") || name == "Taskfile.yml"
		if !script || strings.Contains(name, "testdata/") {
			continue
		}
		held++
		for _, p := range toolBuildProblems(name, read(t, name), tools) {
			t.Error(p)
		}
	}
	if held == 0 {
		t.Fatal("no script, workflow or Taskfile is tracked, so nothing was read")
	}
	const pkg = "github.com/go-task/task/v3/cmd/task"
	for _, planted := range []string{
		`  CGO_ENABLED=0 go build -C tools -o "../.tools/bin/task$exe" ` + pkg,
		"  go build -C tools/dupl " + pkg,
		"  go build -C tools -modfile=gitleaks.mod " + pkg,
		"  go run " + pkg + " tools",
		"  go tool -modfile=tools/go.mod task tools",
	} {
		if len(toolBuildProblems("planted.sh", planted, tools)) == 0 {
			t.Errorf("the planted line %q is judged sound", planted)
		}
	}
}

// toolVerifyLoop is a for: line of the Taskfile and the command it runs for each item.
var toolVerifyLoop = regexp.MustCompile(`(?m)^      - for: \[([^\]]*)\]\n        cmd: (.*)$`)

// toolVerifyProblems is each go tool of tools whose module section, task tools,
// does not hold to its sum file with go mod verify before it calls tools-go.
func toolVerifyProblems(section string, tools map[string]string) []string {
	before, _, ok := strings.Cut(section, "\n      - task: tools-go\n")
	if !ok {
		return []string{"task tools does not call tools-go"}
	}
	verified := map[string]bool{}
	cd := regexp.MustCompile(`^cd (\S+) && .*\bgo mod verify(?: -modfile=(\S+))?$`)
	for _, loop := range toolVerifyLoop.FindAllStringSubmatch(before, -1) {
		for item := range strings.SplitSeq(loop[1], ",") {
			m := cd.FindStringSubmatch(strings.ReplaceAll(loop[2], "{{.ITEM}}", strings.TrimSpace(item)))
			if m == nil {
				continue
			}
			file := m[2]
			if file == "" {
				file = "go.mod"
			}
			verified[path.Join(m[1], file)] = true
		}
	}
	var out []string
	for _, id := range slices.Sorted(maps.Keys(tools)) {
		if name := toolModuleFile(id); !verified[name] {
			out = append(out, "task tools builds "+id+" without go mod verify of "+name+" before tools-go")
		}
	}
	return out
}

// TestTaskToolsVerifiesEveryToolsModuleBeforeItBuilds: go build holds a module's
// zip to its sum file, but reads the unpacked folders, which only go mod verify
// holds. Planted: a module left out of either loop, a loop that does not verify,
// and the build moved before the loops, are red.
func TestTaskToolsVerifiesEveryToolsModuleBeforeItBuilds(t *testing.T) {
	t.Parallel()
	tools, section := goTools(t), taskSection(t, "tools")
	for _, p := range toolVerifyProblems(section, tools) {
		t.Error(p)
	}
	const build = "\n      - task: tools-go\n"
	for _, plant := range []struct{ name, old, new string }{
		{"a module of its own folder left out", "go-licenses, dupl]", "go-licenses]"},
		{"a module beside hatch's left out", "for: [go, gitleaks]", "for: [go]"},
		{"a loop that only downloads", " && GOFLAGS=-mod=readonly go mod verify\n", "\n"},
		{"the build before the loops", "\n      - for: [go, gitleaks]", build + "      - for: [go, gitleaks]"},
	} {
		if !strings.Contains(section, plant.old) {
			t.Errorf("plant %q: task tools holds no %q", plant.name, plant.old)
			continue
		}
		if len(toolVerifyProblems(strings.Replace(section, plant.old, plant.new, 1), tools)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// TestTheCommitsGoInputsNameEveryToolsModuleFile stages each tools module file alone, in a scratch
// repository, and asks git the question the commit's members ask before they skip.
func TestTheCommitsGoInputsNameEveryToolsModuleFile(t *testing.T) {
	t.Parallel()
	var inputs []string
	for word := range strings.FieldsSeq(taskVar(t, "STAGED_GO_INPUTS")) {
		inputs = append(inputs, strings.Trim(word, "'"))
	}
	for _, name := range []string{"tools/gitleaks.mod", "tools/gitleaks.sum", "tools/go.mod", "tools/dupl/go.sum"} {
		dir := writeModule(t, map[string]string{name: "staged\n"})
		gitOut(t, dir, "init", "-q")
		gitOut(t, dir, "add", name)
		if got := gitOut(t, dir, append([]string{"diff", "--cached", "--name-only", "--"}, inputs...)...); got != name {
			t.Errorf("with %s staged alone the commit's Go members read %q: they would skip", name, got)
		}
	}
}
