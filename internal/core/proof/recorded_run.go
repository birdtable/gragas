package proof

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// RecordedRun is what run.json says.
type RecordedRun struct {
	// Tree is git's id of the tree the commands ran on; empty where the file leaves it out, which the caller has to
	// refuse anywhere but in a committed example.
	Tree     string
	OS       string
	Commands []RecordedCommand
}

// RecordedCommand is one program that ran.
type RecordedCommand struct {
	Tool    string
	Version string
	Args    []string
	Exit    int64
	Env     map[string]string
	Outputs []RecordedOutput
}

// RecordedOutput is one file beside run.json, as the command wrote it. Size and SHA256 are what run.json claims of it: the
// caller has to count both again.
type RecordedOutput struct {
	Name   string
	Size   int64
	SHA256 string
}

// runFile is the file that is read itself, which no output may be.
const runFile = "run.json"

// envWords is the words a variable of a command's environment may have.
func envWords(name string) []string {
	if name == "TERM" {
		return []string{"dumb", "xterm"}
	}
	return []string{"1"}
}

// ReadRecordedRun reads run.json of the run whose folder is named name.
func ReadRecordedRun(name string, b []byte) (*RecordedRun, error) {
	p := spot{name: name}
	if !RecordedRunName(name) {
		return nil, p.refuse("not a run's name")
	}
	if len(b) > maxRunBytes {
		return nil, p.refuse(runFile + " is over 1 MiB")
	}
	o, err := p.object(b)
	if err != nil {
		return nil, err
	}
	if err := p.keys(o, []string{"format", "os", "commands"}, []string{"tree"}); err != nil {
		return nil, err
	}
	if n, err := p.in("format").whole(o["format"]); err != nil || n != 1 {
		return nil, p.in("format").refuse("not 1")
	}
	r := &RecordedRun{}
	if v, ok := o["tree"]; ok {
		if r.Tree, err = p.in("tree").text(v); err != nil {
			return nil, err
		}
		if !hexID(r.Tree) {
			return nil, p.in("tree").refuse("not 40 or 64 small hex digits")
		}
	}
	if r.OS, err = p.in("os").text(o["os"]); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"linux", "darwin", "windows"}, r.OS) {
		return nil, p.in("os").refuse("not linux, darwin or windows")
	}
	if r.Commands, err = p.in("commands").commands(o["commands"]); err != nil {
		return nil, err
	}
	return r, nil
}

// commands reads the list of them. One folder holds every output of the run: the names, their number and their
// weight are counted over all.
func (p spot) commands(v canon.Value) ([]RecordedCommand, error) {
	list, err := p.list(v, maxEach)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, p.refuse("no command")
	}
	var commands []RecordedCommand
	seen, total := map[string]bool{}, int64(0)
	for i, e := range list {
		at := p.nth(i)
		c, err := at.command(e)
		if err != nil {
			return nil, err
		}
		for j, out := range c.Outputs {
			at := at.in("outputs").nth(j)
			if seen[out.Name] {
				return nil, at.in("name").refuse("a second output of this name")
			}
			seen[out.Name] = true
			total += out.Size
			if len(seen) > maxEach {
				return nil, at.refuse("more than 64 outputs in the run")
			}
			if total > maxTotalBytes {
				return nil, at.in("size").refuse("the outputs are over 64 MiB together")
			}
		}
		commands = append(commands, c)
	}
	return commands, nil
}

func (p spot) command(v canon.Value) (c RecordedCommand, err error) {
	o, ok := v.(canon.Object)
	if !ok {
		return c, p.refuse("not an object")
	}
	if err := p.keys(o, []string{"tool", "version", "args", "exit", "env", "outputs"}, nil); err != nil {
		return c, err
	}
	if c.Tool, err = p.in("tool").text(o["tool"]); err != nil {
		return c, err
	}
	if c.Tool == "" {
		return c, p.in("tool").refuse("empty")
	}
	if c.Version, err = p.in("version").text(o["version"]); err != nil {
		return c, err
	}
	if c.Version == "" || len(c.Version) > 64 || strings.ContainsFunc(c.Version, func(r rune) bool { return !versionRune(r) }) {
		return c, p.in("version").refuse("not 1 to 64 letters, digits and . _ + -")
	}
	if c.Args, err = p.in("args").texts(o["args"], maxEach); err != nil {
		return c, err
	}
	if c.Exit, err = p.in("exit").whole(o["exit"]); err != nil {
		return c, err
	}
	if c.Env, err = p.in("env").env(o["env"]); err != nil {
		return c, err
	}
	list, err := p.in("outputs").list(o["outputs"], maxEach)
	if err != nil {
		return c, err
	}
	for i, e := range list {
		out, err := p.in("outputs").nth(i).output(e)
		if err != nil {
			return c, err
		}
		c.Outputs = append(c.Outputs, out)
	}
	return c, nil
}

func (p spot) env(v canon.Value) (map[string]string, error) {
	o, ok := v.(canon.Object)
	if !ok {
		return nil, p.refuse("not an object")
	}
	if err := p.keys(o, nil, []string{"NO_COLOR", "TERM"}); err != nil {
		return nil, err
	}
	env := map[string]string{}
	for _, k := range canon.SortedKeys(o) {
		s, err := p.in(k).text(o[k])
		if err != nil {
			return nil, err
		}
		if !slices.Contains(envWords(k), s) {
			return nil, p.in(k).refuse("not one of " + strings.Join(envWords(k), ", "))
		}
		env[k] = s
	}
	return env, nil
}

func (p spot) output(v canon.Value) (out RecordedOutput, err error) {
	o, ok := v.(canon.Object)
	if !ok {
		return out, p.refuse("not an object")
	}
	if err := p.keys(o, []string{"name", "size", "sha256"}, nil); err != nil {
		return out, err
	}
	if out.Name, err = p.in("name").text(o["name"]); err != nil {
		return out, err
	}
	if !outputName(out.Name) {
		return out, p.in("name").refuse("not an output's name")
	}
	if out.Size, err = p.in("size").whole(o["size"]); err != nil {
		return out, err
	}
	if out.Size > maxOutputBytes {
		return out, p.in("size").refuse("an output over 16 MiB")
	}
	if out.SHA256, err = p.in("sha256").text(o["sha256"]); err != nil {
		return out, err
	}
	if len(out.SHA256) != 64 || !hexID(out.SHA256) {
		return out, p.in("sha256").refuse("not 64 small hex digits")
	}
	return out, nil
}

func versionRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._+-", r)
}

// RecordedRunName says whether s may name a run's folder: at most 64
// small letters, digits and hyphens, and no device's name.
func RecordedRunName(s string) bool {
	return s != "" && len(s) <= maxEach && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == "" && !device(s)
}

// outputName says whether s may name an output: a run's name, with at most one dot and an ending.
func outputName(s string) bool {
	stem, ending, dot := strings.Cut(s, ".")
	if !RecordedRunName(stem) || s == runFile {
		return false
	}
	return !dot || ending != "" && len(s) <= maxEach && strings.Trim(ending, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

// device says whether one system takes s for a device, with any ending.
func device(s string) bool {
	switch s {
	case "con", "prn", "aux", "nul":
		return true
	}
	n, ok := strings.CutPrefix(s, "com")
	if !ok {
		n, ok = strings.CutPrefix(s, "lpt")
	}
	return ok && len(n) == 1 && n >= "0" && n <= "9"
}
