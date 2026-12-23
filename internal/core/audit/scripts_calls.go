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

var (
	pyImport = regexp.MustCompile(`(?m)^[ \t]*(?:from[ \t]+([\w.]+)[ \t]+)?import[ \t]+([\w., \t]+)`)
	shebang  = regexp.MustCompile(`^#![^\n]*`)
)

// isShell says whether the file at p, holding text, is read as a shell reads
// it, so that a call of a runner in it is followed.
func isShell(p, text string) bool {
	if line := shebang.FindString(text); line != "" {
		return strings.Contains(line+" ", "sh ")
	}
	switch path.Ext(p) {
	case "", ".sh", ".bash":
		return true
	}
	return false
}

func isRunner(name string) bool {
	return slices.Contains([]string{"task", "npm", "pnpm", "yarn", "bun", "make"}, name)
}

// wrapped says whether the words before a runner give it to another command to
// run: env, time or a shell's -c.
func wrapped(before []string) bool {
	i := slices.IndexFunc(before, func(w string) bool { return !strings.Contains(w, "=") })
	if i < 0 {
		return false
	}
	switch path.Base(before[i]) {
	case "env", "time":
		return true
	case "sh", "bash", "zsh":
		return slices.ContainsFunc(before[i+1:], func(w string) bool { return strings.HasPrefix(w, "-") && strings.Contains(w, "c") })
	}
	return false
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

// imports gives a row where the Python file p imports a file of the project.
func (r *reach) imports(p, text string) {
	for _, m := range pyImport.FindAllStringSubmatch(text, -1) {
		from := strings.Trim(m[1], ".")
		names := []string{from}
		for n := range strings.SplitSeq(m[2], ",") {
			if f := strings.Fields(n); len(f) > 0 {
				names = append(names, path.Join(from, strings.Trim(f[0], ".")))
			}
		}
		for _, n := range names {
			n = strings.ReplaceAll(n, ".", "/")
			for _, c := range []string{n + ".py", path.Join(path.Dir(p), n+".py")} {
				if n != "" && r.tracked[c] {
					r.cannot(p + " imports a file of the project, which is not followed")
					return
				}
			}
		}
	}
}

// typed gives a row where c names a JavaScript file and the file is TypeScript.
func (r *reach) typed(c string) {
	ext := path.Ext(c)
	if !slices.Contains([]string{".js", ".jsx", ".mjs", ".cjs"}, ext) {
		return
	}
	for _, e := range []string{".ts", ".tsx", ".mts", ".cts"} {
		if r.tracked[strings.TrimSuffix(c, ext)+e] {
			r.cannot("a line names a " + ext + " file and the file is " + e + ", which is not followed")
		}
	}
}
