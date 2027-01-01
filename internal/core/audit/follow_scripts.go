package audit

import (
	"path"
	"slices"
	"strings"
)

// ownScripts are the project's own shell and JavaScript scripts: not a gate
// file, a tool's config, a test's own file or a copy of another's.
type ownScripts struct{ shell, js []string }

func ownScriptsOf(tracked []string, read func(string) (string, error)) ownScripts {
	var out ownScripts
	for _, p := range slices.Sorted(slices.Values(tracked)) {
		parts := strings.Split(p, "/")
		name := parts[len(parts)-1]
		skip := slices.ContainsFunc(parts[:len(parts)-1], func(d string) bool {
			return slices.Contains([]string{"test", "tests", "testdata", "pairs", "vendor", "third_party", "node_modules", "hooks", ".husky", ".githooks"}, d)
		})
		if skip || strings.HasSuffix(name, ".config.mjs") || strings.HasSuffix(name, ".config.cjs") {
			continue
		}
		switch path.Ext(name) {
		case ".mjs", ".cjs":
			out.js = append(out.js, p)
		case ".sh", ".bash":
			out.shell = append(out.shell, p)
		case "":
			if text, err := read(p); err == nil && shebang.FindString(text) != "" && isShell(p, text) {
				out.shell = append(out.shell, p)
			}
		}
	}
	return out
}

// testFile says a file of the tree is a test by its name or folder.
func testFile(p string) bool {
	dir, name := path.Split(p)
	stem := strings.TrimSuffix(name, path.Ext(name))
	return stem == "test" || strings.HasSuffix(stem, "-test") || strings.HasSuffix(stem, "_test") || strings.HasSuffix(stem, ".test") ||
		slices.ContainsFunc(strings.Split(dir, "/"), func(d string) bool { return d == "test" || d == "tests" })
}

// kinds of step the own scripts are held to
const (
	shellLint = "a lint of the shell scripts (shellcheck)"
	jsLint    = "a lint of the JavaScript scripts"
	aTest     = "a test of the scripts"
)

// kindsOf is what a step does for the scripts; linters lint JavaScript, and js
// says the project has such scripts, which go test does not run.
func kindsOf(s GateStep, linters []string, js bool) []string {
	words := unwrappedRunner(s.Words)
	if len(words) == 0 {
		return nil
	}
	head, args := path.Base(words[0]), words[1:]
	asks := slices.ContainsFunc(args, func(a string) bool { return a == "-V" || a == "--version" || a == "--help" })
	var out []string
	switch {
	case asks:
		return nil
	case head == "shellcheck":
		out = []string{shellLint}
	case slices.Contains(linters, head) || head == "node" && slices.Contains(args, "--check"):
		out = []string{jsLint}
	case head == "bats" || head == "node" && slices.Contains(args, "--test"):
		out = []string{aTest}
	}
	if run, ok := testRunOf(s); ok && (run.runner != "go" || !js) {
		out = append(out, aTest)
	}
	return out
}

// CheckOwnScripts asks, where a rule binds the key, that the push hook lints
// and tests the project's own scripts.
func CheckOwnScripts(rules RepoRules, linters, tracked []string, read func(string) (string, error), gates []GateText, f Followed) (out []Finding, rows []NotChecked) {
	if !rules.Has(KeyOwnScripts) {
		return nil, nil
	}
	scripts := ownScriptsOf(tracked, read)
	if len(scripts.shell)+len(scripts.js) == 0 {
		return nil, nil
	}
	unjudged := func(why string) ([]Finding, []NotChecked) { return nil, []NotChecked{Unjudged(KeyOwnScripts, why)} }
	if len(scripts.js) > 0 && len(linters) == 0 {
		return unjudged("the words that name the linters of scripts are not read")
	}
	push := slices.IndexFunc(gates, func(g GateText) bool { return g.Hook == "pre-push" })
	if push < 0 {
		lost := LostFor(KeyOwnScripts, f.Lost)
		switch manager := hookManager(tracked, read); {
		case len(lost) > 0:
			return unjudged(lostWhy(lost))
		case manager != "":
			return unjudged(manager + " sets the hooks and no hook file is tracked")
		}
		return []Finding{found(rules, KeyOwnScripts, "", 0, "there are scripts and no push hook lints or tests them")}, nil
	}
	lost := LostFor(KeyOwnScripts, f.Lost)
	counted, swallowed, elsewhere := reachedKinds(f, linters, len(scripts.js) > 0)
	var missing []string
	for _, want := range []struct {
		kind   string
		needed bool
	}{{shellLint, len(scripts.shell) > 0}, {jsLint, len(scripts.js) > 0}, {aTest, true}} {
		switch {
		case !want.needed || counted[want.kind]:
		case swallowed[want.kind] && len(lost) == 0:
			return unjudged(want.kind + " runs, and its failing stops nothing: write it on a line of its own, with nothing after it that goes on past its failure")
		default:
			missing = append(missing, want.kind)
		}
	}
	switch {
	case len(missing) == 0 && !f.Over:
		return nil, nil
	case len(lost) > 0:
		return unjudged(lostWhy(lost))
	}
	for _, m := range missing {
		if away := elsewhere[m]; away != "" {
			return unjudged(m + " is run " + away + ", in another folder: run it from the root")
		}
	}
	for _, m := range missing {
		out = append(out, found(rules, KeyOwnScripts, gates[push].File, 1, "the push hook reaches no "+strings.TrimPrefix(m, "a ")+", and the project has scripts of its own"))
	}
	return sorted(out), nil
}

// reachedKinds is what the push hook reaches, by whether its failing counts.
func reachedKinds(f Followed, linters []string, js bool) (counted, swallowed map[string]bool, elsewhere map[string]string) {
	counted, swallowed, elsewhere = map[string]bool{}, map[string]bool{}, map[string]string{}
	note := func(s GateStep, kinds []string) {
		for _, k := range kinds {
			if s.Away != "" {
				elsewhere[k] = s.Away
			} else if s.Counts {
				counted[k] = true
			} else {
				swallowed[k] = true
			}
		}
	}
	for _, s := range f.Steps {
		if s.Hook == "pre-push" {
			note(s, kindsOf(s, linters, js))
		}
	}
	for _, s := range f.Scripts {
		if s.Hook == "pre-push" && testFile(s.Words[0]) {
			note(s, []string{aTest})
		}
	}
	return counted, swallowed, elsewhere
}

// hookManager is the manager that sets the project's hooks from a file, "" for
// none.
func hookManager(tracked []string, read func(string) (string, error)) string {
	if slices.Contains(tracked, ".pre-commit-config.yaml") {
		return "pre-commit"
	}
	text, err := read("package.json")
	switch {
	case err != nil:
	case strings.Contains(text, `"husky"`):
		return "husky"
	case strings.Contains(text, `"simple-git-hooks"`):
		return "simple-git-hooks"
	}
	return ""
}
