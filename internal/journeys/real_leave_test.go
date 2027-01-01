package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// A project set up with the real plugins and linters that leaves gragas again,
// doing by hand only what the run prints.

// TestRealPluginsATypeScriptProjectBuildsAsBeforeOnceItLeft: a TypeScript
// project with a linter file of its own is set up and leaves.
// Risk: a project that left lints or builds otherwise than before gragas.
func TestRealPluginsATypeScriptProjectBuildsAsBeforeOnceItLeft(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	leavesAsBefore(t, typeScriptLeaver(t, plugins))
}

// TestRealPluginsATypeScriptProjectKeepingItsSettingsStillLints: the same
// project leaves with --keep-settings.
// Risk: the kept files do not load without gragas, or need a package the run
// does not name.
func TestRealPluginsATypeScriptProjectKeepingItsSettingsStillLints(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	leavesKeeping(t, typeScriptLeaver(t, plugins))
}

// TestRealPluginsAGoProjectBuildsAsBeforeOnceItLeft: a Go program with a
// golangci-lint file of its own is set up and leaves.
// Risk: the lines init had the program move stay in a file only gragas reads.
func TestRealPluginsAGoProjectBuildsAsBeforeOnceItLeft(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	leavesAsBefore(t, goLeaver(t, plugins))
}

// TestRealPluginsAGoProjectKeepingItsSettingsStillLints: the same program
// leaves with --keep-settings.
// Risk: the kept file does not load without gragas.
func TestRealPluginsAGoProjectKeepingItsSettingsStillLints(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	leavesKeeping(t, goLeaver(t, plugins))
}

// leaver is a project with its build, the way it is set up and the breaches the
// kept files must still report.
type leaver struct {
	a     *adopter
	build []string
	setUp func()
	// breaches are files that break a rule of the release, and what each
	// linter line then says of them.
	breaches map[string]string
	reports  map[string]string
}

func typeScriptLeaver(t *testing.T, plugins string) leaver {
	t.Helper()
	a := typeScriptProject(t, plugins)
	// a line the project's own ESLint file only warns of, so its run has a finding to compare
	put(t, a.dir, map[string]string{"src/w.ts": "export function f(x: any) {\n  return x;\n}\n"})
	commitAll(t, a.dir, a.env)
	return leaver{
		a:     a,
		build: []string{"node_modules/.bin/eslint .", "node_modules/.bin/tsc --noEmit"},
		setUp: func() { a.adopt(t, "ts") },
		breaches: map[string]string{
			"src/p.ts": "export var p = 1;\n",
			"src/q.ts": "export function g(x: number) {\n  if (x) {\n    return 1;\n  }\n}\n",
		},
		reports: map[string]string{"node_modules/.bin/eslint .": `no-var`, "node_modules/.bin/tsc --noEmit": `TS7030`},
	}
}

func goLeaver(t *testing.T, plugins string) leaver {
	t.Helper()
	const own = "version: \"2\"\nlinters:\n  disable: [unused]\n"
	a := goProject(t, plugins, own, goProgram+"\nfunc gone() {}\n")
	return leaver{
		a:     a,
		build: []string{"golangci-lint run"},
		setUp: func() {
			a.adopt(t, "go")
			a.moveOwn(t, own)
			ends(t, "upgrade --apply", run(t, a.dir, a.env, "upgrade", "--apply"), 0, "done")
			commitAll(t, a.dir, a.env)
		},
		breaches: map[string]string{"left.go": "package main\n\nimport \"os\"\n\nfunc left() { os.Remove(\"left\") }\n"},
		reports:  map[string]string{"golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml": `errcheck`},
	}
}

// built is what each line of the project's build says: how it ended and all it
// wrote.
func built(t *testing.T, a *adopter, lines []string) string {
	t.Helper()
	var got strings.Builder
	for _, line := range lines {
		out, err := pasted(t, a.dir, a.host, line)
		t.Logf("%q: %v\n%s", line, err, out)
		got.WriteString(line + ": " + strconv.FormatBool(err == nil) + "\n" + out + "\n")
	}
	return got.String()
}

// wholeTree is every file and folder of dir by its path, a folder with a slash
// at its end, without git's own folder and the packages a package manager
// installs.
func wholeTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range repotest.ListOrNone(t, dir, "") {
		parts := strings.Split(e.Path, "/")
		if slices.Contains(parts, ".git") || slices.Contains(parts, "node_modules") {
			continue
		}
		if e.Dir {
			out[e.Path+"/"] = ""
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Path] = string(data)
	}
	return out
}

// differs is what is not in now as it was: each line names one file or folder.
// pnpm writes pnpm-lock.yaml itself and rewrites package.json, so the first is
// not compared and the second is compared as the document it holds.
func differs(t *testing.T, was, now map[string]string) []string {
	t.Helper()
	var out []string
	for _, p := range slices.Sorted(maps.Keys(now)) {
		before, there := was[p]
		switch {
		case !there:
			out = append(out, "left behind: "+p)
		case p == "pnpm-lock.yaml":
		case p == "package.json" && sameJSON(t, before, now[p]):
		case before != now[p]:
			out = append(out, "changed: "+p+"\nwas:\n"+before+"\nis:\n"+now[p])
		}
	}
	for _, p := range slices.Sorted(maps.Keys(was)) {
		if _, there := now[p]; !there {
			out = append(out, "gone: "+p)
		}
	}
	return out
}

func sameJSON(t *testing.T, one, two string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal([]byte(one), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(two), &b); err != nil {
		t.Fatal(err)
	}
	x, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	y, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(x) == string(y)
}

// leaveSections are the sections of leave's plan, by their title.
func leaveSections(t *testing.T, doc string) map[string][]string {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatalf("leave --json gave no JSON document: %v\n%s", err, doc)
	}
	out := map[string][]string{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			title, ok := v["title"].(string)
			if lines, has := v["lines"].([]any); ok && has {
				for _, l := range lines {
					s, _ := l.(string)
					out[title] = append(out[title], s)
				}
				return
			}
			for _, k := range slices.Sorted(maps.Keys(v)) {
				walk(v[k])
			}
		case []any:
			for _, below := range v {
				walk(below)
			}
		}
	}
	walk(v)
	if len(out) == 0 {
		t.Fatalf("leave --json holds no section\n%s", doc)
	}
	return out
}

// leaves runs leave with flags: its plan, which is logged, then the yes. It
// gives the plan's sections.
func leaves(t *testing.T, a *adopter, flags ...string) map[string][]string {
	t.Helper()
	args := append([]string{"leave"}, flags...)
	said := run(t, a.dir, a.env, args...)
	t.Logf("%q ended %d\n%s%s", args, said.code, said.stdout, said.stderr)
	sections := leaveSections(t, run(t, a.dir, a.env, append(slices.Clone(args), "--json")...).stdout)
	applied := run(t, a.dir, a.env, append(slices.Clone(args), "--apply")...)
	t.Logf("%q --apply ended %d\n%s%s", args, applied.code, applied.stdout, applied.stderr)
	ends(t, "leave --apply", applied, 0, "done")
	return sections
}

var (
	takeOutLine = regexp.MustCompile(`(?s)^(install|import|setting|ci|hook|run|pointer|env)( [^:]+)?: (.*)(?:, in |, which init puts in )(.*)$`)
	valuePlace  = regexp.MustCompile(`(?:the value|an entry of the list) at (/\S+) in ([^ ,;:]+)`)
	wholeFile   = regexp.MustCompile(`^ci: the whole file (.*), whose one job, gragas, runs gragas$`)
	atLine      = regexp.MustCompile(`^([^ :]+):[0-9]+: (.*)$`)
	emptiedLeft = regexp.MustCompile(`^nothing is left in (.*): delete what you do not want to keep of these by hand$`)
)

const (
	workflow = ".github/workflows/ci.yml"
	// stepHead opens each step the set-up wrote: one printed line is one step
	stepHead = "      - run: |\n"
)

// followLeave does what each printed line says, and nothing more. A line it cannot
// follow fails the case.
func followLeave(t *testing.T, a *adopter, sections map[string][]string) {
	t.Helper()
	trailer := []string{"take out a line only where", "lines of your own that you took out", "where you set "}
	for _, line := range sections["lines to take out by hand"] {
		if slices.ContainsFunc(trailer, func(p string) bool { return strings.HasPrefix(line, p) }) {
			continue
		}
		if m := wholeFile.FindStringSubmatch(line); m != nil {
			remove(t, a, m[1])
			continue
		}
		if m := atLine.FindStringSubmatch(line); m != nil {
			takeOutText(t, a, m[1], m[2], line)
			continue
		}
		m := takeOutLine.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("no way to follow the printed line %q", line)
			continue
		}
		kind, text, where := m[1], m[3], m[4]
		if bare, err := strconv.Unquote(text); err == nil {
			text = bare
		}
		switch {
		case kind == "install":
			uninstall(t, a, text)
		case kind == "ci":
			takeOutStep(t, a, text, strings.Contains(where, "with the steps before it"), line)
		case valuePlace.MatchString(where):
			place := valuePlace.FindStringSubmatch(where)
			takeOutValue(t, a, place[2], place[1], text)
		default:
			takeOutText(t, a, "", text, line)
		}
	}
	// "delete a file that then holds nothing of yours": a workflow with no step left
	if strings.HasSuffix(placedText(t, a.dir, workflow), "steps:\n") {
		remove(t, a, workflow)
	}
	for _, dir := range []string{".github/workflows", ".github"} {
		if left, err := os.ReadDir(filepath.Join(a.dir, filepath.FromSlash(dir))); err == nil && len(left) == 0 {
			remove(t, a, dir)
		}
	}
	for _, line := range sections["recorded lines of yours that are no longer in your files, to put back by hand"] {
		t.Errorf("no way to put back %q", line)
	}
	for _, line := range sections["folders left empty"] {
		m := emptiedLeft.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("no way to follow the printed line %q", line)
			continue
		}
		for dir := range strings.SplitSeq(m[1], ", ") {
			remove(t, a, strings.TrimSuffix(dir, "/"))
		}
	}
}

// takeOutStep takes the step that runs text out of the workflow, and with
// before the steps above it that name gragas.
func takeOutStep(t *testing.T, a *adopter, text string, before bool, said string) {
	t.Helper()
	was := placedText(t, a.dir, workflow)
	head, tail, found := strings.Cut(was, stepHead+"          "+text+"\n")
	if !found {
		t.Logf("no step of the workflow, so nothing to take out: %q", said)
		return
	}
	if before {
		steps := strings.Split(head, stepHead)
		kept := steps[:1]
		for _, s := range steps[1:] {
			if !strings.Contains(s, "gragas") {
				kept = append(kept, s)
			}
		}
		head = strings.Join(kept, stepHead)
	}
	put(t, a.dir, map[string]string{workflow: head + tail})
}

// takeOutText takes the one line that reads text out of file, or, where file is
// "", out of the ESLint file.
func takeOutText(t *testing.T, a *adopter, file, text, said string) {
	t.Helper()
	if file == workflow {
		takeOutStep(t, a, text, false, said)
		return
	}
	if file == "" {
		file = "eslint.config.mjs"
	}
	var now strings.Builder
	found := false
	for l := range strings.Lines(placedText(t, a.dir, file)) {
		if s := strings.TrimSpace(l); !found && (s == text || s == text+",") {
			found = true
			continue
		}
		now.WriteString(l)
	}
	if !found {
		// a line init printed and this project never added
		t.Logf("not in %s, so nothing to take out: %q", file, said)
		return
	}
	put(t, a.dir, map[string]string{file: now.String()})
}

// takeOutValue takes text out of the JSON file: the value at the path at, or
// the entry of the list there.
func takeOutValue(t *testing.T, a *adopter, file, at, text string) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(read(t, a.dir, file)), &doc); err != nil {
		t.Fatalf("%s is no JSON object: %v", file, err)
	}
	steps := strings.Split(strings.TrimPrefix(at, "/"), "/")
	in := doc
	for _, step := range steps[:len(steps)-1] {
		next, ok := in[step].(map[string]any)
		if !ok {
			t.Errorf("%s holds nothing at %s to take %q out of", file, at, text)
			return
		}
		in = next
	}
	last := steps[len(steps)-1]
	list, isList := in[last].([]any)
	switch {
	case isList:
		list = slices.DeleteFunc(list, func(v any) bool { return v == text })
		in[last] = list
		if len(list) == 0 {
			delete(in, last)
		}
	case in[last] == text:
		delete(in, last)
	default:
		t.Errorf("%s holds no %q at %s to take out", file, text, at)
		return
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	put(t, a.dir, map[string]string{file: string(data) + "\n"})
}

func remove(t *testing.T, a *adopter, name string) {
	t.Helper()
	if err := confine.Remove(configtest.Root(t, a.dir), filepath.FromSlash(name)); err != nil {
		t.Fatal(err)
	}
}

// uninstall takes out what an install line of pnpm put in. A line that installs
// outside the project leaves nothing in it to take out.
func uninstall(t *testing.T, a *adopter, line string) {
	t.Helper()
	words, ok := strings.CutPrefix(line, "pnpm add ")
	if !ok || strings.Contains(line, outsideThe) {
		t.Logf("nothing in the project to take out for %q", line)
		return
	}
	var names []string
	for w := range strings.FieldsSeq(words) {
		if strings.HasPrefix(w, "-") {
			continue
		}
		w = strings.Trim(w, `'"`)
		if at := strings.LastIndex(w, "@"); at > 0 {
			w = w[:at]
		}
		names = append(names, w)
	}
	a.shell(t, "corepack pnpm remove "+strings.Join(names, " "))
}

// leavesAsBefore notes the project, sets it up, leaves and does the printed
// lines: the build says what it said, and every file is as it was.
func leavesAsBefore(t *testing.T, l leaver) {
	t.Helper()
	was, before := wholeTree(t, l.a.dir), built(t, l.a, l.build)
	l.setUp()
	followLeave(t, l.a, leaves(t, l.a))
	if diff := differs(t, was, wholeTree(t, l.a.dir)); len(diff) > 0 {
		t.Errorf("the project after leaving is not as it was:\n%s", strings.Join(diff, "\n"))
	}
	if after := built(t, l.a, l.build); after != before {
		t.Errorf("the build before gragas:\n%safter leaving:\n%s", before, after)
	}
}

// leavesKeeping leaves with --keep-settings: the run that follows has no gragas
// and no plugin, every file that stayed is one the run names, and the linters
// still report a breach.
func leavesKeeping(t *testing.T, l leaver) {
	t.Helper()
	was := wholeTree(t, l.a.dir)
	l.setUp()
	sections := leaves(t, l.a, "--keep-settings")
	followLeave(t, l.a, sections)
	if out, err := pasted(t, l.a.dir, l.a.host, "command -v gragas"); err == nil {
		t.Fatalf("gragas is on the path of the run afterwards: %s", out)
	}
	stays := strings.Join(sections["what stays"], "\n")
	for p := range wholeTree(t, l.a.dir) {
		_, there := was[p]
		if there || strings.HasSuffix(p, "/") || p == ".github/workflows/ci.yml" {
			continue
		}
		if !strings.Contains(stays, p+" ") {
			t.Errorf("%s is left behind and the run does not say it stays\n%s", p, stays)
		}
	}
	for name, text := range l.breaches {
		put(t, l.a.dir, map[string]string{name: text})
	}
	for line, want := range l.reports {
		out, err := pasted(t, l.a.dir, l.a.host, line)
		t.Logf("%q: %v\n%s", line, err, out)
		if err == nil || !regexp.MustCompile(want).MatchString(out) {
			t.Errorf("%q does not report the planted breach %q: %v\n%s", line, want, err, out)
		}
	}
}
