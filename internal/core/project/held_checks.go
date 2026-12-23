package project

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// HeldChecksFormat is the checks file's own version.
const HeldChecksFormat = 1

const packageJSON = "package.json"

// wiredKind is what a wired file is, read from its name.
type wiredKind int

const (
	wiredUnknown wiredKind = iota
	wiredPackage
	wiredTaskfile
	wiredLefthook
	wiredHook
	wiredWorkflow
)

func kindOfWired(file string) wiredKind {
	switch base := path.Base(file); {
	case path.Dir(file) == ".github/workflows" && slices.Contains([]string{".yml", ".yaml"}, path.Ext(base)):
		return wiredWorkflow
	case base == packageJSON:
		return wiredPackage
	case slices.Contains([]string{"Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml"}, base):
		return wiredTaskfile
	case slices.Contains([]string{"lefthook.yml", "lefthook.yaml", ".lefthook.yml", ".lefthook.yaml"}, base):
		return wiredLefthook
	case slices.Contains([]string{".husky", ".githooks"}, path.Base(path.Dir(file))):
		return wiredHook
	default:
		return wiredUnknown
	}
}

// besideLefthook refuses a lefthook file that is not the only one at the root:
// lefthook lays a local file over it, and of two main files reads one.
func besideLefthook(read func(string) ([]byte, error), file string) error {
	for _, other := range lefthookFiles() {
		if other == file {
			continue
		}
		switch _, err := read(other); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return fmt.Errorf("%s stands beside %s and could not be read: %w", other, file, err)
		default:
			return fmt.Errorf("%s stands beside %s and can change what lefthook runs: keep one lefthook file", other, file)
		}
	}
	return nil
}

const npmrc = ".npmrc"

// leftOut refuses the root's prepare where an ordinary install of the project
// does not run it: pkg is that package.json. The .npmrc beside it can hold a
// token, so one key of it is read, and nothing of the file is told.
func leftOut(read func(string) ([]byte, error), pkg []byte) error {
	var p struct {
		PackageManager string `json:"packageManager"`
	}
	if err := json.Unmarshal(pkg, &p); err != nil {
		return fmt.Errorf("the packageManager of %s cannot be read", packageJSON)
	}
	if v, yarn := strings.CutPrefix(p.PackageManager, "yarn@"); yarn && !strings.HasPrefix(v, "1.") {
		return fmt.Errorf("the packageManager of %s is a Yarn after 1, and gragas takes it that its install does not run prepare", packageJSON)
	}
	data, err := read(npmrc)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("%s cannot be read, and it can keep an install from running prepare", npmrc)
	case ignoresScripts(string(data)):
		return fmt.Errorf("%s has the key ignore-scripts, not set to false, so an install does not run prepare", npmrc)
	}
	return nil
}

// ignoresScripts is whether a line of an .npmrc gives ignore-scripts a value
// other than false. A key with no value is true, and a line of any section
// counts.
func ignoresScripts(text string) bool {
	lineEnd := func(r rune) bool { return r == '\r' || r == '\n' }
	for _, line := range strings.FieldsFunc(strings.TrimPrefix(text, "\ufeff"), lineEnd) {
		key, value, set := strings.Cut(line, "=")
		if !set {
			// a comment may follow a key that stands alone
			if i := strings.IndexAny(key, ";#"); i >= 0 {
				key = key[:i]
			}
		}
		if strings.Trim(strings.TrimSpace(key), `"'`) != "ignore-scripts" {
			continue
		}
		if !set || strings.Trim(strings.TrimSpace(value), `"'`) != "false" {
			return true
		}
	}
	return false
}

// lefthookFiles is every file lefthook reads at a repository's root.
func lefthookFiles() []string {
	var out []string
	for _, stem := range []string{"lefthook", ".lefthook", ".config/lefthook"} {
		for _, local := range []string{"", "-local"} {
			for _, ext := range []string{".yml", ".yaml", ".toml", ".json", ".jsonc"} {
				out = append(out, stem+local+ext)
			}
		}
	}
	return out
}

// ParseHeldChecks reads a project's checks file. The list is required, each
// check needs its rule, its command and the file that runs it, and a name in
// every file but a hook script.
func ParseHeldChecks(file string, data []byte) (model.HeldChecks, error) {
	var out model.HeldChecks
	members, err := readFile(file, "the checks file", HeldChecksFormat, data, &out)
	if err != nil {
		return model.HeldChecks{}, err
	}
	c := &faults{file: file}
	if members["checks"] == nil {
		c.fail("", "has no checks: write it")
	}
	for i, h := range out.Checks {
		what := named("check of", h.Rule, i)
		c.str(what, "rule", h.Rule)
		c.str(what, "command", h.Command)
		c.str(what, "wired.file", h.Wired.File)
		c.path(what, "wired.file", h.Wired.File)
		switch kind := kindOfWired(h.Wired.File); {
		case kind == wiredUnknown:
			c.fail(what, "wired.file %s is not a package.json, a Taskfile, a lefthook file, a script in .husky or .githooks, or a workflow in the root's .github/workflows", h.Wired.File)
		case kind == wiredHook && h.Wired.Name != "":
			c.fail(what, "has a wired.name, and a hook script holds no named entry: take it out")
		case kind != wiredHook:
			c.str(what, "wired.name", h.Wired.Name)
		}
	}
	if c.err != nil {
		return model.HeldChecks{}, c.err
	}
	out.Checks = some(out.Checks)
	return out, nil
}

// Seat is where a rule named by a check stands in the project.
type Seat struct {
	// Gone says why the project has no such rule to hold (unknown, excluded,
	// retired), empty when it has one.
	Gone string
	// Outside is a rule of a part the project does not have in play.
	Outside bool
	// ByTool is a rule a tool already holds by a binding gragas reads, or
	// gragas itself by the tier contract, where that is in play.
	ByTool bool
}

// HeldFault is a check that holds nothing, and why.
type HeldFault struct{ Rule, Msg string }

// HeldVerdict is what the checks file comes to. Held is the rules the
// project's own checks hold and no tool does, each once, in file order.
type HeldVerdict struct {
	Held    []string
	Faults  []HeldFault
	Outside []string
	// NoEffect is the rules with a check that a tool holds already, each once:
	// the entry counts for nothing.
	NoEffect []string
}

// JudgeHeld reads where each check is wired and runs nothing. A rule is held
// only when every check it names is wired; a rule a tool holds is never
// counted here, though a check of it that is not wired is still a fault.
func JudgeHeld(read func(file string) ([]byte, error), checks []model.HeldCheck, seat func(rule string) Seat) HeldVerdict {
	var out HeldVerdict
	var order []string
	bad := map[string]bool{}
	for _, h := range checks {
		s := seat(h.Rule)
		switch {
		case s.Gone != "":
			out.Faults = append(out.Faults, HeldFault{h.Rule, s.Gone})
			continue
		case s.Outside:
			out.Outside = append(out.Outside, h.Rule)
			continue
		}
		switch {
		case !s.ByTool && !slices.Contains(order, h.Rule):
			order = append(order, h.Rule)
		case s.ByTool && !slices.Contains(out.NoEffect, h.Rule):
			out.NoEffect = append(out.NoEffect, h.Rule)
		}
		if _, err := ReadHeld(read, h); err != nil {
			out.Faults = append(out.Faults, HeldFault{h.Rule, err.Error()})
			bad[h.Rule] = true
		}
	}
	out.Held = some(slices.DeleteFunc(order, func(r string) bool { return bad[r] }))
	return out
}

func unread(file string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("there is no %s", file)
	}
	return fmt.Errorf("%s cannot be read: %w", file, err)
}

// isGitHook says whether name is a hook git starts in a clone that can refuse
// what is done.
func isGitHook(name string) bool {
	return slices.Contains([]string{"pre-commit", "pre-merge-commit", "commit-msg", "pre-push"}, name)
}

const gitHookNames = "pre-commit, pre-merge-commit, commit-msg or pre-push"

// conditioned is a run text that by can keep from running, or from running on
// the whole tree. moved is whether it runs in another folder than the root.
type conditioned struct {
	text, by string
	moved    bool
}

// entryTexts are the command texts that git runs at the entry w names in data,
// and apart from them those it runs only under a condition. A task and a
// package script are started by nothing, so an entry there is a fault, but for
// the root's prepare, which an install runs. A workflow is jobTexts' to read.
func entryTexts(w model.HeldWired, data []byte) (hookReading, error) {
	var r hookReading
	switch kindOfWired(w.File) {
	case wiredHook:
		if dir := path.Dir(w.File); (dir != ".husky" && dir != ".githooks") || !isGitHook(path.Base(w.File)) {
			return r, fmt.Errorf("%s is no hook git starts: name %s in .husky or .githooks at the root", w.File, gitHookNames)
		}
		r.texts = []string{string(data)}
		return r, nil
	case wiredPackage:
		return packageEntry(w, data)
	case wiredTaskfile, wiredLefthook:
	case wiredWorkflow, wiredUnknown:
		return r, fmt.Errorf("%s is no file gragas reads wiring in", w.File)
	}
	top, err := mapping(w.File, data)
	if err != nil {
		return r, err
	}
	if kindOfWired(w.File) == wiredTaskfile {
		if _, ok := sub(top, "tasks").Get(w.Name); !ok {
			return r, noTask(w.File, w.Name)
		}
		return r, notStarted("task", w)
	}
	if path.Dir(w.File) != "." {
		return r, fmt.Errorf("%s is below the root, and gragas does not read wiring there", w.File)
	}
	if !isGitHook(w.Name) {
		return r, fmt.Errorf("%s is no hook git starts: name %s", w.Name, gitHookNames)
	}
	for _, key := range []string{"extends", "remotes", "remote", "rc"} {
		if _, ok := top.Get(key); ok {
			return r, fmt.Errorf("%s has %s, which changes what lefthook runs, and gragas does not follow it", w.File, key)
		}
	}
	entry, ok := top.Get(w.Name)
	if !ok {
		return r, fmt.Errorf("%s has no hook %s", w.File, w.Name)
	}
	if m, ok := entry.(*ordered.Map); ok {
		r.group(m, "", false)
	}
	return r, nil
}

// packageEntry is entryTexts of a package.json's script.
func packageEntry(w model.HeldWired, data []byte) (hookReading, error) {
	var r hookReading
	scripts, err := packageScripts(w.File, data)
	if err != nil {
		return r, err
	}
	text, ok := scripts[w.Name]
	switch {
	case !ok:
		return r, fmt.Errorf("%s has no script %s", w.File, w.Name)
	case w.File != packageJSON || w.Name != "prepare":
		return r, notStarted("script", w)
	}
	r.texts = []string{text}
	return r, nil
}

func notStarted(what string, w model.HeldWired) error {
	return fmt.Errorf("nothing starts %s %s in %s: name the hook or the CI job that runs it", what, w.Name, w.File)
}

func mapping(file string, data []byte) (*ordered.Map, error) {
	v, err := ordered.ParseAliased(data)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", file, err)
	}
	top, ok := v.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("%s is not a mapping", file)
	}
	return top, nil
}

// sub is the mapping at k, an empty one when m holds none.
func sub(m *ordered.Map, k string) *ordered.Map {
	if s := m.Sub(k); s != nil {
		return s
	}
	return ordered.NewMap(0)
}

// taskTexts are the commands a task runs itself: the task written short, its
// cmd and its cmds. A call of another task runs no text of this one.
func taskTexts(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, c := range t {
			out = append(out, taskTexts(c)...)
		}
		return out
	case *ordered.Map:
		return append(taskTexts(t.Val("cmd")), taskTexts(t.Val("cmds"))...)
	default:
		return nil
	}
}

// taskCondition is the first member of task v, or of a cmd of it, that can
// keep a command from running where it is called, or its failure from
// counting. It is empty when there is none.
func taskCondition(v any) string {
	switch t := v.(type) {
	case []any:
		for _, c := range t {
			if by := taskCondition(c); by != "" {
				return by
			}
		}
	case *ordered.Map:
		if by := firstKey(t, []string{"status", "preconditions", "sources", "platforms", "if", "for", "dir", "ignore_error"}); by != "" {
			return by
		}
		if by := taskCondition(t.Val("cmd")); by != "" {
			return by
		}
		return taskCondition(t.Val("cmds"))
	}
	return ""
}

func firstKey(m *ordered.Map, keys []string) string {
	for _, k := range keys {
		if _, ok := m.Get(k); ok {
			return k
		}
	}
	return ""
}

// hookCondition is the first member of a lefthook hook, command or job that
// skips it or narrows what it sees, empty when there is none.
func hookCondition(m *ordered.Map) string {
	return firstKey(m, []string{"skip", "only", "exclude_tags", "glob", "files", "file_types", "exclude", "root"})
}

// runCondition is what keeps run text s from seeing the whole tree.
func runCondition(s string) string {
	for _, files := range []string{"{staged_files}", "{push_files}", "{files}"} {
		if strings.Contains(s, files) {
			return files
		}
	}
	return ""
}

// hookReading gathers the runs of a lefthook hook, those under a condition
// apart. scripts is whether it runs a script file too, which is not followed.
type hookReading struct {
	texts   []string
	under   []conditioned
	scripts bool
}

// job reads one command or job, under the condition by of what holds it, which
// is moved when it has a root.
func (r *hookReading) job(v any, by string, moved bool) {
	m, ok := v.(*ordered.Map)
	if !ok {
		return
	}
	by, moved = cmp.Or(by, hookCondition(m)), moved || firstKey(m, []string{"root"}) != ""
	r.scripts = r.scripts || firstKey(m, []string{"script"}) != ""
	if s, ok := m.Val("run").(string); ok {
		// lefthook puts args after run, so the two are one line
		if v, ok := m.Get("args"); ok {
			if args, isText := v.(string); !isText {
				by = cmp.Or(by, "args that are no string")
			} else if args != "" {
				s += " " + args
			}
		}
		if at := cmp.Or(by, runCondition(s)); at != "" {
			r.under = append(r.under, conditioned{s, at, moved})
		} else {
			r.texts = append(r.texts, s)
		}
	}
	if g := m.Sub("group"); g != nil {
		r.group(g, by, moved)
	}
}

// group reads the commands and jobs of a hook or of a group. No other member
// is read, so a condition's own run is not taken for one.
func (r *hookReading) group(m *ordered.Map, by string, moved bool) {
	by, moved = cmp.Or(by, hookCondition(m)), moved || firstKey(m, []string{"root"}) != ""
	r.scripts = r.scripts || firstKey(m, []string{"scripts"}) != ""
	if commands := m.Sub("commands"); commands != nil {
		for _, k := range commands.Keys() {
			r.job(commands.Val(k), by, moved)
		}
	}
	if jobs, ok := m.Val("jobs").([]any); ok {
		for _, j := range jobs {
			r.job(j, by, moved)
		}
	}
}

func packageScripts(file string, data []byte) (map[string]string, error) {
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", file, err)
	}
	return pkg.Scripts, nil
}
