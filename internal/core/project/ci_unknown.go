package project

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// CIUnknown is a call of a workflow that gragas does not follow and the file
// it goes to, which names the tool: whether CI runs the tool cannot be told.
// Nothing here counts as held.
type CIUnknown struct {
	Call, File string
	// CallLine and FileLine are the lines of the call in the workflow and of
	// the tool's name in File, counted from 1.
	CallLine, FileLine int
}

// callFiles are the files a call of program goes to, at the project's root,
// the first that is there; nil for any other program.
func callFiles(program string) []string {
	switch program {
	case "task":
		return []string{
			"Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
			"Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml",
		}
	case "make":
		return []string{"GNUmakefile", "makefile", "Makefile"}
	case "npm", "pnpm", "yarn":
		return []string{packageJSON}
	}
	return nil
}

// ReadCIUnknown is the first call of a step of the workflow data that is one
// gragas never follows, task, yarn or a name a ${{ }} value gives, and goes to
// a file that names word; false where there is none. It reads no key of that
// file: it looks for a word. A call a condition or an env stops is not one,
// nor is one whose failing does not count.
func (ws Words) ReadCIUnknown(read func(string) ([]byte, error), folder string, data []byte, word string) (CIUnknown, bool) {
	if ws.Missing() != "" {
		return CIUnknown{}, false
	}
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok || writtenTwice(top) != "" || !startedByAChange(top.Val("on")) || ws.namesShellSettings(top) {
		return CIUnknown{}, false
	}
	scripts := rootScripts(read, folder)
	seen := map[string]CIUnknown{}
	for _, line := range ws.runLines(top, first(folder, ".")) {
		files := unfollowed(line.read, word, scripts)
		if files == nil {
			continue
		}
		found, ok := seen[files[0]]
		if !ok {
			if file, text, err := calledFile(read, folder, files...); err == nil {
				found = CIUnknown{File: file, FileLine: namedAt(file, text, word)}
			}
			seen[files[0]] = found
		}
		if found.FileLine > 0 {
			found.Call, found.CallLine = line.text, lineHolding(data, line.text)
			return found, true
		}
	}
	return CIUnknown{}, false
}

// rootScripts are the scripts of the root's package.json, none where it cannot
// be read.
func rootScripts(read func(string) ([]byte, error), folder string) map[string]string {
	file, data, err := calledFile(read, folder, packageJSON)
	if err != nil {
		return nil
	}
	scripts, err := packageScripts(file, data)
	if err != nil {
		return nil
	}
	return scripts
}

// ciLine is a line of a step: as it is written, and as it is read, with a plain
// word for each ${{ }}.
type ciLine struct{ text, read string }

// ciValue starts the plain word that stands for a ${{ }}.
const ciValue = "ciValue"

var ciExpression = regexp.MustCompile(`\$\{\{.*?\}\}`)

// runLines are the lines, in order, whose failing counts, of each step of top
// that runs in folder and that no condition, env or earlier step's write stops.
func (ws Words) runLines(top *ordered.Map, folder string) []ciLine {
	var out []ciLine
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job != nil && jobPasses(top, jobs, job, folder) == "" {
			out = append(out, ws.stepLines(top, job, folder)...)
		}
	}
	return out
}

// stepLines are those lines of one job.
func (ws Words) stepLines(top, job *ordered.Map, folder string) []ciLine {
	var out []ciLine
	moved, wrote := ws.movesGoPath(top, job), false
	for _, step := range ordered.Maps(job.List("steps")) {
		stopped := wrote || first(onCondition(step), carried(step, "its step has ", "continue-on-error")) != "" ||
			first(elsewhere(top, job, step, folder), first(stepShell(top, job, step), shellEnv(step))) != ""
		wrote = wrote || ws.writesEnv(step, moved) != ""
		if !stopped {
			out = append(out, countedLines(step.Str("run"), ws.goPath(!moved))...)
		}
	}
	return out
}

// countedLines are the lines of a step's text whose failing counts, up to one
// that changes how make, a shell or a package manager runs.
func countedLines(text string, goPath []string) []ciLine {
	var values []string
	text = ciExpression.ReplaceAllStringFunc(text, func(v string) string {
		values = append(values, v)
		return ciValue + strconv.Itoa(len(values)-1) + "_"
	})
	if noShell(text) != "" {
		return nil
	}
	var out []ciLine
	for _, l := range readLines(heldText{text: text, ends: true, goPath: goPath}) {
		line := ciLine{text: strings.TrimSpace(l.text), read: strings.TrimSpace(l.text)}
		if setsAnother.MatchString(line.read) {
			break
		}
		for i, v := range values {
			line.text = strings.ReplaceAll(line.text, ciValue+strconv.Itoa(i)+"_", v)
		}
		if l.counts {
			out = append(out, line)
		}
	}
	return out
}

// unfollowed are the files line may go to where it is a call gragas never
// follows, nil where it is not.
func unfollowed(line, word string, scripts map[string]string) []string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return nil
	}
	switch program := words[0]; program {
	case "task":
		if plainTask(words[1:]) {
			return callFiles(program)
		}
	case "yarn":
		name, _, why := scriptName(words, func(string) bool { return false })
		_, script := scripts[name]
		if why == "" && name != "" && (script || name == word || strings.HasPrefix(name, ciValue)) {
			return callFiles(program)
		}
	default:
		at := 1
		if len(words) > 2 && words[1] == "run" {
			at = 2
		}
		if len(words) > at && strings.HasPrefix(strings.Trim(words[at], `"'`), ciValue) {
			return callFiles(program)
		}
	}
	return nil
}

// plainTask is whether task's words hold no option that can keep it from
// running a task or send it to another file.
func plainTask(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "-") && !quiet(a) {
			return false
		}
	}
	return true
}

// namedAt is the first line of file that names word and is no comment, 0 where
// none does. Of package.json only the values of scripts count.
func namedAt(file string, data []byte, word string) int {
	if !strings.Contains(string(data), word) {
		return 0
	}
	if path.Base(file) == packageJSON {
		// the line is looked for from "scripts" on: the name can stand above it
		from := lineHolding(data, `"scripts"`) - 1
		below := []byte(strings.Join(strings.Split(string(data), "\n")[from:], "\n"))
		scripts, err := packageScripts(file, data)
		if err != nil {
			return 0
		}
		at := 0
		for name, text := range scripts {
			if !NamesTool(text, word) {
				continue
			}
			if n := from + lineHolding(below, `"`+name+`"`); at == 0 || n < at {
				at = n
			}
		}
		return at
	}
	lines := strings.Split(string(data), "\n")
	return 1 + slices.IndexFunc(lines, func(l string) bool {
		return !strings.HasPrefix(strings.TrimSpace(l), "#") && NamesTool(l, word)
	})
}

// lineHolding is the number of the first line of data that holds text, 1 where
// no line holds it as it is written.
func lineHolding(data []byte, text string) int {
	lines := strings.Split(string(data), "\n")
	return max(1, 1+slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, text) }))
}
