package audit

import (
	"path"
	"slices"
	"strings"
)

// unread names a command that runs what the follower does not read, and says
// whether words is one.
func (f *follower) unread(words []string) bool {
	// call follows the file at a path, or says it is not there
	if pathOfProject(words[0]) {
		return false
	}
	head, args := path.Base(words[0]), words[1:]
	has := func(names ...string) bool {
		return slices.ContainsFunc(args, func(a string) bool { return slices.Contains(names, a) })
	}
	run := unwrappedRunner(words)
	switch {
	case f.interpreter(head):
		if head == "node" && has("--test", "--check") || onlyAsks(args) {
			return false
		}
		f.foreign(head, args)
	case len(run) > 0 && strings.Contains(run[0], unknownWord):
		f.lose("the program's name holds a variable")
	case len(run) > 0 && f.interpreter(path.Base(run[0])):
		f.foreign(path.Base(run[0]), run[1:])
	case head == "eval":
		f.lose("eval runs text, which is not followed")
	case head == "just":
		f.lose("just runs recipes, which are not followed")
	case head == "go" && runsAnything(afterChdir(args), f.in.GoCheckers, f.module()):
		f.lose("go " + afterChdir(args)[0] + " runs a program, which is not followed")
	case head == "find" && has("-exec", "-execdir"):
		f.lose("find runs a program on the files it finds, which is not followed")
	case head == "docker" && has("run", "compose"):
		f.lose("docker runs a program in a container, which is not followed")
	case (head == "turbo" || head == "nx") && slices.ContainsFunc(args, namesLint):
		f.lose(head + " runs the lint tasks of the packages, which are not followed")
	case head == "bun" && (has("run") || scriptFile(operand(args))):
		f.lose("bun runs a script, which is not followed")
	default:
		return false
	}
	return true
}

// interpreter says a program runs scripts of a language gragas does not read.
func (f *follower) interpreter(name string) bool { return isInterpreter(name, f.in.Interpreters) }

func isInterpreter(name string, interpreters []string) bool {
	// python3.12 is python
	return slices.Contains(interpreters, strings.TrimRight(name, "0123456789."))
}

// shellReads says whether the file at p, holding text, is read as a shell reads
// it: its first line names no interpreter, as fish, which ends as sh does.
func shellReads(p, text string, interpreters []string) bool {
	named := strings.Fields(strings.TrimPrefix(shebang.FindString(text), "#!"))
	return isShell(p, text) && !slices.ContainsFunc(named, func(word string) bool { return isInterpreter(path.Base(word), interpreters) })
}

// operand is the first word that is no option, "" for none.
func operand(args []string) string {
	if i := slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") }); i >= 0 {
		return args[i]
	}
	return ""
}

func scriptFile(arg string) bool {
	return slices.Contains([]string{".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".jsx", ".tsx"}, path.Ext(arg))
}

// module is the path of the project's Go module, "" where none is read.
func (f *follower) module() string {
	if f.goModule == nil {
		name := f.parseModule()
		f.goModule = &name
	}
	return *f.goModule
}

func (f *follower) parseModule() string {
	text, err := f.file("go.mod")
	if err != nil {
		return ""
	}
	f.out.Parsed++
	for line := range strings.Lines(text) {
		if words := strings.Fields(line); len(words) > 1 && words[0] == "module" {
			return strings.Trim(words[1], `"`)
		}
	}
	return ""
}

// onlyAsks says a call asks a program about itself, and runs nothing.
func onlyAsks(args []string) bool {
	return len(args) > 0 && !slices.ContainsFunc(args, func(a string) bool {
		return a != "-v" && a != "-V" && a != "--version" && a != "--help"
	})
}

// foreign names a step in another language.
func (f *follower) foreign(head string, args []string) {
	what := "what it is given"
	if i := slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") }); i >= 0 {
		what = args[i]
	}
	if slices.Contains(args, "-e") || slices.Contains(args, "-c") {
		what = "inline code"
	}
	f.lose(head + " runs " + what + ", a script in a language gragas does not read")
	f.out.Lost[len(f.out.Lost)-1].Foreign = true
}

// runsAnything says the words after go run a program that gragas does not know:
// go run, or go tool, of what is neither a checker, the test runner nor one of
// go's own tools. A package of the project itself, whose module is module, is
// never a known program.
func runsAnything(args, checkers []string, module string) bool {
	if len(args) < 2 || args[0] != "run" && args[0] != "tool" {
		return false
	}
	i := slices.IndexFunc(args[1:], func(a string) bool { return !strings.HasPrefix(a, "-") })
	if i < 0 {
		return false
	}
	name, _, _ := strings.Cut(args[1+i], "@")
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") || module != "" && (name == module || strings.HasPrefix(name, module+"/")) {
		return true
	}
	if isGotestsum(args[1+i]) || slices.Contains(checkers, path.Base(name)) {
		return false
	}
	var known []string
	if args[0] == "tool" {
		known = append(known, "addr2line", "buildid", "covdata", "cover", "fix", "nm", "objdump", "pprof", "test2json", "trace", "vet")
	}
	return !slices.Contains(known, path.Base(name))
}

func namesLint(arg string) bool {
	return slices.Contains(strings.Split(strings.TrimPrefix(arg, "--target="), ","), "lint")
}
