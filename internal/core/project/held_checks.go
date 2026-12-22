package project

import (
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
)

func kindOfWired(file string) wiredKind {
	switch base := path.Base(file); {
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
			c.fail(what, "wired.file %s is not a package.json, a Taskfile, a lefthook file or a script in .husky or .githooks", h.Wired.File)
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
	// ByTool is a rule a tool already holds by a binding gragas reads.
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
		if err := wired(read, h); err != nil {
			out.Faults = append(out.Faults, HeldFault{h.Rule, err.Error()})
			bad[h.Rule] = true
		}
	}
	out.Held = some(slices.DeleteFunc(order, func(r string) bool { return bad[r] }))
	return out
}

// wired is nil when the entry h names runs its command, and the script that
// command calls is there.
func wired(read func(string) ([]byte, error), h model.HeldCheck) error {
	data, err := read(h.Wired.File)
	if err != nil {
		return unread(h.Wired.File, err)
	}
	texts, err := entryTexts(h.Wired, data)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(texts, func(t string) bool { return runs(t, h.Command) }) {
		where := h.Wired.File
		if h.Wired.Name != "" {
			where = h.Wired.Name + " in " + where
		}
		return fmt.Errorf("%s does not run %q", where, h.Command)
	}
	return scriptThere(read, h)
}

func unread(file string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("there is no %s", file)
	}
	return fmt.Errorf("%s cannot be read: %w", file, err)
}

// entryTexts are the command texts of the entry w names in data.
func entryTexts(w model.HeldWired, data []byte) ([]string, error) {
	switch kindOfWired(w.File) {
	case wiredHook:
		return []string{string(data)}, nil
	case wiredPackage:
		scripts, err := packageScripts(w.File, data)
		if err != nil {
			return nil, err
		}
		text, ok := scripts[w.Name]
		if !ok {
			return nil, fmt.Errorf("%s has no script %s", w.File, w.Name)
		}
		return []string{text}, nil
	case wiredTaskfile, wiredLefthook:
	case wiredUnknown:
		return nil, fmt.Errorf("%s is no file gragas reads wiring in", w.File)
	}
	v, err := ordered.ParseAliased(data)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", w.File, err)
	}
	top, ok := v.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("%s is not a mapping", w.File)
	}
	if kindOfWired(w.File) == wiredTaskfile {
		entry, ok := sub(top, "tasks").Get(w.Name)
		if !ok {
			return nil, fmt.Errorf("%s has no task %s", w.File, w.Name)
		}
		return taskTexts(entry), nil
	}
	entry, ok := top.Get(w.Name)
	if !ok {
		return nil, fmt.Errorf("%s has no hook %s", w.File, w.Name)
	}
	return runTexts(entry), nil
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

// runTexts are every run of a lefthook hook, in commands or in jobs.
func runTexts(v any) []string {
	var out []string
	switch t := v.(type) {
	case []any:
		for _, c := range t {
			out = append(out, runTexts(c)...)
		}
	case *ordered.Map:
		for _, k := range t.Keys() {
			if s, ok := t.Val(k).(string); ok {
				if k == "run" {
					out = append(out, s)
				}
				continue
			}
			out = append(out, runTexts(t.Val(k))...)
		}
	}
	return out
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

// runs says whether a line of text, its comment dropped, holds command as
// whole words: "npm run check" is not run by "npm run check:all".
func runs(text, command string) bool {
	const edge = " \t;&|()'\""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		for at := 0; ; {
			i := strings.Index(line[at:], command)
			if i < 0 {
				break
			}
			start, end := at+i, at+i+len(command)
			if (start == 0 || strings.IndexByte(edge, line[start-1]) >= 0) && (end == len(line) || strings.IndexByte(edge, line[end]) >= 0) {
				return true
			}
			at = start + 1
		}
	}
	return false
}

// scriptThere holds a command of the form "npm run x" (or pnpm, yarn, bun) to
// a script x in the package.json beside the wired file, else the root's.
func scriptThere(read func(string) ([]byte, error), h model.HeldCheck) error {
	words := strings.Fields(h.Command)
	if len(words) < 3 || !slices.Contains([]string{"npm", "pnpm", "yarn", "bun"}, words[0]) || words[1] != "run" {
		return nil
	}
	at := slices.IndexFunc(words[2:], func(w string) bool { return !strings.HasPrefix(w, "-") })
	if at < 0 {
		return nil
	}
	name, file := words[2+at], path.Join(path.Dir(h.Wired.File), packageJSON)
	data, err := read(file)
	if errors.Is(err, fs.ErrNotExist) && file != packageJSON {
		file = packageJSON
		data, err = read(file)
	}
	if err != nil {
		return unread(file, err)
	}
	scripts, err := packageScripts(file, data)
	if err != nil {
		return err
	}
	if _, ok := scripts[name]; !ok {
		return fmt.Errorf("%s has no script %s, which %q runs", file, name, h.Command)
	}
	return nil
}
