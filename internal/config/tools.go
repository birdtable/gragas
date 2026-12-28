package config

// The per-machine tools file, <config>/gragas/tools.json or the file the
// settings' tools key names: one JSON object a person writes, saying where
// each tool version lives on this machine. host/fs
// reads it after it checked who may write it, and Load parses it here.
// The tool adapter tries it last, after the settings and the adapter's paths.

import (
	"path/filepath"
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// ToolsVersion is the tools file's version, which this build reads. A file
// with a newer one ends the run not ready, naming both; an older one, or
// none, is refused (store.schemas.2). It goes up when a key's meaning
// changes.
const ToolsVersion = 1

// Machine is what the tools file says. The zero Machine is no file.
type Machine struct {
	Version int
	// Tools is each tool@version to the absolute path of its program.
	Tools map[string]string
}

// ToolsKeys are the keys of the tools file, in the order the doc lists them.
// Each is refused at its file and line when it is not of its shape, and a
// key that is none of them is refused (cli.config.2).
func ToolsKeys() []Key {
	k := toolsKeys()
	out := make([]Key, len(k))
	for i, x := range k {
		out[i] = Key{Name: x.name, Default: "none", Holds: x.holds, Refused: x.refused}
	}
	return out
}

// toolsKey is one key of the tools file and its reader.
type toolsKey struct {
	name, holds, refused string
	read                 func(m *Machine, p place, v any) *Problem
}

func toolsKeys() []toolsKey {
	return []toolsKey{
		{"version", "the tools file's version, 1", "missing, not a whole number, or below 1; a newer one is not ready, naming both versions", readToolsVersion},
		{"tools", "a table: tool@version to the absolute path of that tool's program on this machine",
			"not a table, a name that is not tool@version, or a path that is not absolute and clean", readMachineTools},
	}
}

// ParseTools reads the tools file's bytes. file is its path, for the
// refusals, which each name the file and the line. A key written twice is
// refused, as in the settings file.
func ParseTools(file string, data []byte) (Machine, error) {
	v, err := ordered.ParseJSONFile(data)
	if err != nil {
		return Machine{}, notJSON(file, err)
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		return Machine{}, at(file, 0, "is not a table of tools: write one JSON object, with \"version\": %d", ToolsVersion)
	}
	if _, ok := doc.Get("version"); !ok {
		return Machine{}, at(file, doc.Line, "has no version: write \"version\": %d in it", ToolsVersion)
	}
	known := toolsKeys()
	var m Machine
	// version first, so a newer file is not ready before any key of it is
	// judged by this build's rules.
	order := append([]string{"version"}, slices.DeleteFunc(slices.Clone(doc.Keys()), func(k string) bool { return k == "version" })...)
	for _, k := range order {
		p := place{file: file, line: doc.KeyLine(k), key: k}
		i := slices.IndexFunc(known, func(x toolsKey) bool { return x.name == k })
		if i < 0 {
			return Machine{}, unknown(p, toolsNames(known))
		}
		val, _ := doc.Get(k)
		if prob := known[i].read(&m, p, val); prob != nil {
			return Machine{}, prob
		}
		if k != "version" {
			continue
		}
		if prob := repeated(file, doc, ""); prob != nil {
			return Machine{}, prob
		}
	}
	return m, nil
}

func toolsNames(k []toolsKey) []string {
	out := make([]string, len(k))
	for i, x := range k {
		out[i] = x.name
	}
	return out
}

func readToolsVersion(m *Machine, p place, v any) *Problem {
	n, prob := p.version(v, ToolsVersion, "tools file", "the tools file")
	if prob == nil {
		m.Version = n
	}
	return prob
}

func readMachineTools(m *Machine, p place, v any) *Problem {
	tools, prob := table(p, v)
	if prob != nil {
		return prob
	}
	out := map[string]string{}
	for _, tool := range tools.Keys() {
		q := within(p, tools, tool)
		if !toolAt(tool) {
			return q.refuse("is not tool@version")
		}
		val, _ := tools.Get(tool)
		str, prob := pathAt(q, val)
		if prob != nil {
			return prob
		}
		out[tool] = filepath.ToSlash(str)
	}
	m.Tools = out
	return nil
}
