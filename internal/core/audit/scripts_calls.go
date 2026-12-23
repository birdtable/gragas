package audit

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// The script check follows no call it can't read as written: each gives a row,
// and then no script is judged.

// started marks where a variable or a substitution that only said where a path
// starts was taken off a word.
const started = "\x01"

// atTop is a way a shell writes the repository's root.
const atTop = "$(git rev-parse --show-toplevel)"

var shebang = regexp.MustCompile(`^#![^\n]*`)

// isShell says whether the file at p, holding text, is read as a shell reads
// it, so that a call of a runner in it is followed.
func isShell(p, text string) bool {
	if line := shebang.FindString(text); line != "" {
		return strings.Contains(line+" ", "sh ")
	}
	// any other ending is read as a shell: a call followed too many only makes
	// more scripts live
	return !slices.Contains([]string{".js", ".mjs", ".cjs", ".ts", ".py", ".rb", ".go"}, path.Ext(p))
}

func isRunner(name string) bool {
	return slices.Contains([]string{"task", "npm", "pnpm", "yarn", "bun", "make"}, name)
}

// wrapped says whether the words before a command give it to another to run:
// env, time, sudo, timeout, nice, nohup or a shell's -c.
func wrapped(before []string) bool {
	i := slices.IndexFunc(before, func(w string) bool {
		return !strings.Contains(w, "=") && !slices.Contains([]string{"then", "do", "else", "if", "!"}, w)
	})
	if i < 0 {
		return false
	}
	switch path.Base(before[i]) {
	case "env", "time", "sudo", "timeout", "nice", "nohup":
		return true
	case "sh", "bash", "zsh":
		return slices.ContainsFunc(before[i+1:], func(w string) bool { return strings.HasPrefix(w, "-") && strings.Contains(w, "c") })
	}
	return false
}

// cd is the folder a command of these words moves to, if it is one that moves.
func cd(words []string) (string, bool) {
	for i, w := range words[:max(len(words)-1, 0)] {
		if (w == "cd" || w == "pushd") && (starts(words[:i]) || wrapped(words[:i])) {
			return words[i+1], true
		}
	}
	return "", false
}

// optioned says whether a package manager is given more before what it runs
// than the check reads: it is, unless what is run is its own install.
func optioned(after []string) bool {
	if !strings.HasPrefix(after[0], "-") && after[0] != "workspace" && after[0] != "workspaces" {
		return false
	}
	return slices.ContainsFunc(after, func(a string) bool { return !strings.HasPrefix(a, "-") }) &&
		!slices.ContainsFunc(after, func(a string) bool { return a == "install" || a == "ci" || a == "i" })
}

// runsScript says whether a package manager's arguments may run a script.
func (r *reach) runsScript(after []string) bool {
	return slices.ContainsFunc(after, func(a string) bool {
		_, ok := r.scripts[a]
		return ok || slices.Contains([]string{"run", "run-script", "test", "t"}, a)
	})
}

// cdLeaves says whether a cd to target leaves the root, from the folder from.
func cdLeaves(target, from string) bool {
	if strings.Contains(target, started) {
		target = strings.ReplaceAll(target, started, "")
	} else if path.Join(target) == "." {
		return false
	}
	if strings.Contains(target, "$") {
		return true
	}
	return path.Join(from, target) != "." && path.Join(target) != "."
}

// calls says whether the words of one command call a runner or a script.
func (r *reach) calls(words []string) bool {
	for i, w := range words {
		w = strings.ReplaceAll(w, started, "")
		if isScript(w) || (strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../")) && !strings.HasSuffix(w, "/...") {
			return true
		}
		name := path.Base(w)
		if !isRunner(name) || !starts(words[:i]) {
			continue
		}
		if name == "task" || name == "make" || r.runsScript(words[i+1:]) {
			return true
		}
	}
	return false
}
