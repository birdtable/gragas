package audit

import (
	"path"
	"slices"
	"strings"
)

// unread names a command that runs what the follower does not read, and says
// whether words is one.
func (f *follower) unread(words []string) bool {
	head, args := path.Base(words[0]), words[1:]
	has := func(names ...string) bool {
		return slices.ContainsFunc(args, func(a string) bool { return slices.Contains(names, a) })
	}
	switch {
	case slices.Contains([]string{"node", "python", "python3", "ruby", "deno"}, head):
		file := scriptArg(args)
		if file == "" || has("--test", "--check") {
			return false
		}
		f.lose(head + " runs " + file + ", a script in a language gragas does not read")
		f.out.Lost[len(f.out.Lost)-1].Foreign = true
	case head == "find" && has("-exec", "-execdir"):
		f.lose("find runs a program on the files it finds, which is not followed")
	case head == "docker" && has("run", "compose"):
		f.lose("docker runs a program in a container, which is not followed")
	case (head == "turbo" || head == "nx") && slices.ContainsFunc(args, namesLint):
		f.lose(head + " runs the lint tasks of the packages, which are not followed")
	case head == "bun" && has("run"):
		f.lose("bun run is not followed")
	default:
		return false
	}
	return true
}

// scriptArg is the first argument that names a script file, "" for none.
func scriptArg(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") && slices.Contains([]string{".js", ".mjs", ".cjs", ".ts", ".py", ".rb"}, path.Ext(a)) {
			return a
		}
	}
	return ""
}

func namesLint(arg string) bool {
	return slices.Contains(strings.Split(strings.TrimPrefix(arg, "--target="), ","), "lint")
}
