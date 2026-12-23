package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// toolName is the program a word starts, whatever its folder, its case and its
// ending: npm.cmd and NPM start npm where a system tells them not apart.
func toolName(word string) string {
	name := strings.ToLower(path.Base(word))
	return strings.TrimSuffix(name, path.Ext(name))
}

// isFile is whether a word with an ending names a file of the project, seen
// from dir: yarn.lock and ./task.sh are files, and no call of yarn or task.
func isFile(read func(string) ([]byte, error), dir, word string) bool {
	file := path.Join(dir, word)
	if dir == "" || path.Ext(word) == "" || !fs.ValidPath(file) {
		return false
	}
	_, err := read(file)
	return err == nil
}

// calls is whether a program runs a script or a task that follow reads.
func calls(name string) bool {
	return slices.Contains([]string{"npm", "pnpm", "yarn", "bun", "task"}, toolName(name))
}

// follow holds each script and task h's command calls to be there and to be
// able to fail, one step down, in the folder the command calls it from.
func follow(read func(string) ([]byte, error), h model.HeldCheck) ([]string, error) {
	var out []string
	dir := "." // git starts a hook at the root, and the CI a step
	parts, _ := shellLine(h.Command)
	for _, p := range parts {
		words := shellWords(p.text)
		name, _ := program(words)
		var texts []string
		var err error
		switch base := toolName(name); {
		case name == "cd", name == "pushd", name == "popd":
			dir = folderAfter(dir, words)
		case !calls(name), strings.Contains(name, "/") && isFile(read, dir, name):
			err = refused(h, through(words, func(w string) bool { return isFile(read, dir, w) }))
		case dir == "":
			err = refused(h, fmt.Sprintf("calls %s after a cd gragas does not follow: write its folder as a plain path inside the project", base))
		case base == "task":
			texts, err = tasksCalled(read, h, dir, words[1:])
		default:
			texts, err = scriptCalled(read, h, dir, words)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, texts...)
	}
	return out, nil
}

// refused is the fault of h's command for why, none where why is empty.
func refused(h model.HeldCheck, why string) error {
	if why == "" {
		return nil
	}
	return fmt.Errorf("the command %q %s", h.Command, why)
}

// folderAfter is the folder a cd with these words leads to from dir, empty
// where gragas cannot say it or it is outside the project.
func folderAfter(dir string, words []string) string {
	if dir == "" || len(words) != 2 || !nameable(words[1]) {
		return ""
	}
	to := unquoted(words[1])
	if to == "" || strings.ContainsRune("-+~/", rune(to[0])) {
		return ""
	}
	if to = path.Join(dir, to); to == ".." || strings.HasPrefix(to, "../") {
		return ""
	}
	return to
}

// through is why a command hides a call that follow would read: another
// program makes it, or a shell is handed its text. A search only names it, and
// so does a word that file knows for a file.
func through(words []string, file func(string) bool) string {
	name, _ := program(words)
	base := toolName(name)
	if len(words) == 0 || slices.Contains([]string{"grep", "rg"}, path.Base(name)) {
		return ""
	}
	if path.Base(name) == "git" {
		if holdsWords(words, "submodule", "foreach") || holdsWords(words, "bisect", "run") || rebaseRuns(words) || setsAlias(words) {
			return "hands git a command to run, which gragas does not read: write it by itself"
		}
		return ""
	}
	for _, w := range words[1:] {
		w = unquoted(w)
		if (isShell(name) || base == "zsh") && strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && strings.Contains(w, "c") {
			return fmt.Sprintf("hands %s a text with -c, which gragas does not read: write its commands themselves", base)
		}
		if called, _, _ := strings.Cut(w, " "); calls(called) && !file(called) {
			return fmt.Sprintf("calls %s through %s, and gragas does not read what that runs: call it by itself", toolName(called), base)
		}
	}
	return ""
}

// holdsWords is whether both are among words, as the shell takes them.
func holdsWords(words []string, first, second string) bool {
	is := func(want string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return unquoted(w) == want })
	}
	return is(first) && is(second)
}

// rebaseRuns is whether a git rebase is given a command to run after each
// commit: -x, alone or in a bundle of short options, or --exec, which git also
// takes as --ex and --exe.
func rebaseRuns(words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return unquoted(w) == "rebase" }) &&
		slices.ContainsFunc(words, func(w string) bool {
			option, _, _ := strings.Cut(unquoted(w), "=")
			if strings.HasPrefix(option, "--") {
				return len(option) >= len("--ex") && strings.HasPrefix("--exec", option)
			}
			return strings.HasPrefix(option, "-") && strings.Contains(option, "x")
		})
}

// setsAlias is whether git is handed an alias with -c: its value can be any
// command, after a ! a shell's.
func setsAlias(words []string) bool {
	for i := 1; i < len(words); i++ {
		if unquoted(words[i-1]) == "-c" && strings.HasPrefix(strings.ToLower(unquoted(words[i])), "alias.") {
			return true
		}
	}
	return false
}

// calledFile is the first of names that is there in dir. npm and task go on in
// the folders above, each by names and rules of its own; gragas does not.
func calledFile(read func(string) ([]byte, error), dir string, names ...string) (file string, data []byte, err error) {
	for _, name := range names {
		file = path.Join(dir, name)
		if data, err = read(file); !errors.Is(err, fs.ErrNotExist) {
			return file, data, err
		}
	}
	return file, nil, err
}

// notInFolder is the fault of h's command for a file that is not in dir.
func notInFolder(h model.HeldCheck, what, dir string) error {
	where := "in " + dir
	if dir == "." {
		where = "at the root"
	}
	return fmt.Errorf("there is no %s %s, where %q calls it, and gragas looks in no folder above", what, where, h.Command)
}

// scriptCalled is the text of the package.json script that words run in dir,
// none where they run no script.
func scriptCalled(read func(string) ([]byte, error), h model.HeldCheck, dir string, words []string) ([]string, error) {
	name, must, why := scriptName(words, func(w string) bool { return isFile(read, dir, w) })
	if why != "" || name == "" {
		return nil, refused(h, why)
	}
	file, data, err := calledFile(read, dir, packageJSON)
	if errors.Is(err, fs.ErrNotExist) {
		// pnpm reads these two where there is no package.json
		_, _, other := calledFile(read, dir, "package.json5", "package.yaml")
		if !must && dir == "." && errors.Is(other, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, notInFolder(h, packageJSON, dir)
	}
	if err != nil {
		return nil, unread(file, err)
	}
	scripts, err := packageScripts(file, data)
	if err != nil {
		return nil, err
	}
	text, ok := scripts[name]
	if !ok {
		if !must {
			return nil, nil
		}
		return nil, fmt.Errorf("%s has no script %s, which %q runs", file, name, h.Command)
	}
	if why := calledPasses(text); why != "" {
		return nil, fmt.Errorf("the script %s in %s, which %q runs, %s", name, file, h.Command, why)
	}
	return []string{text}, nil
}

// scriptName is the script a package manager's words run, empty where they run
// none, and why gragas cannot say which. must is false where the name may be a
// program's as well ("yarn lint").
func scriptName(words []string, file func(string) bool) (name string, must bool, why string) {
	manager := toolName(unquoted(words[0]))
	verb, rest, why := nextWord(manager, words[1:])
	if verb == "" {
		return "", false, why
	}
	npm := manager == "npm"
	switch script := fixedScript(verb); {
	case verb == "run", verb == "run-script", (npm || manager == "pnpm") && (verb == "rum" || verb == "urn"):
		if name, rest, why = nextWord(manager, rest); name == "" {
			return "", false, first(why, "names no script")
		}
		must = true
	case (npm || manager == "pnpm") && script != "":
		name, must = script, true
	case slices.Contains([]string{"recursive", "multi", "m", "workspace", "workspaces"}, verb):
		return "", false, fmt.Sprintf("calls %s with %s, and gragas does not read which folders that runs in", manager, verb)
	case slices.Contains([]string{"exec", "x", "dlx", "explore"}, verb):
		return "", false, through(words, file)
	case npm && shortened(verb):
		return "", false, fmt.Sprintf("calls npm with %s, which npm may read as another word: write npm's verb in full", verb)
	case npm, manager == "bun" && verb == "test":
		return "", false, ""
	default:
		name = verb
	}
	if npm {
		why = npmReads(rest)
	}
	return name, must, why
}

// nextWord is the first of args that is no option, and what follows it; empty
// where there is none or gragas cannot say. An option can name another folder,
// or take the word after it.
func nextWord(manager string, args []string) (word string, rest []string, why string) {
	for i, a := range args {
		if !nameable(a) {
			return "", nil, fmt.Sprintf("calls %s with a word gragas cannot name", manager)
		}
		if word = unquoted(a); !strings.HasPrefix(word, "-") {
			return word, args[i+1:], ""
		}
		if !quiet(word) {
			return "", nil, unknownOption(manager, word)
		}
	}
	return "", nil, ""
}

func quiet(option string) bool { return option == "-s" || option == "--silent" }

func unknownOption(manager, option string) string {
	return fmt.Sprintf("calls %s with the option %s, and gragas reads none there but -s and --silent", manager, option)
}

// npmReads is why the words after a script's name can change what npm runs: it
// takes an option there too, up to a --.
func npmReads(args []string) string {
	for _, a := range args {
		word := unquoted(a)
		switch {
		case word == "--":
			return ""
		case strings.ContainsAny(a, "$`{}*?["):
			return "calls npm with a word gragas cannot name: write -- before what the script is given"
		case strings.HasPrefix(word, "-") && !quiet(word):
			return unknownOption("npm", word)
		}
	}
	return ""
}

// fixedScript is the script a verb of npm and pnpm runs by its own name.
func fixedScript(verb string) string {
	switch verb {
	case "test", "t", "tst", "install-test", "it", "install-ci-test", "cit", "sit", "clean-install-test":
		return "test"
	case "start", "stop", "restart":
		return verb
	default:
		return ""
	}
}

// shortened is whether npm may take verb for one that runs a script or a
// program: npm reads the start of a verb, and capitals for its hyphens. The
// second list is the starts that are verbs of their own.
func shortened(verb string) bool {
	if strings.ToLower(verb) != verb {
		return true
	}
	full := []string{"run-script", "rum", "urn", "test", "tst", "start", "stop", "restart", "install-test", "install-ci-test", "clean-install-test", "sit", "cit", "exec", "explore"}
	own := []string{"r", "u", "c", "ci", "s", "i", "in", "ins", "inst", "insta", "instal", "install", "clean-install", "star"}
	return !slices.Contains(own, verb) && slices.ContainsFunc(full, func(f string) bool { return strings.HasPrefix(f, verb) })
}
