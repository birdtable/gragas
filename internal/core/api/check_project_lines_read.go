package coreapi

// What one config says of a placed file.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// namesNone says whether each of the configs others was read and names nothing
// at the line's place, nor at that place below config. A program is not read.
func namesNone(toml TOML, repo fs.FS, others []string, l plugin.AddLine, placed string) bool {
	for _, other := range others {
		switch path.Ext(other) {
		case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
			return false
		}
		top, _ := readLineAt(toml, repo, other, l, l.At, placed)
		below, _ := readLineAt(toml, repo, other, l, "/config"+l.At, placed)
		if top != lineEmpty || below != lineEmpty {
			return false
		}
	}
	return true
}

// readLineAt is what the config file says at the pointer at of placed, and why
// where it may load it all the same.
func readLineAt(toml TOML, repo fs.FS, file string, l plugin.AddLine, at, placed string) (lineState, string) {
	may := func(why string) (lineState, string) { return lineMayLoad, file + why }
	text, err := readCapped(repo, file)
	switch {
	case err != nil && linked(repo, file):
		return may(" is a link or is reached through one, which check does not follow")
	case err != nil && (underAFile(repo, file) || missing(repo, file)):
		return lineGone, ""
	case err != nil:
		return may(" could not be read: " + err.Error())
	}
	v, err := parseConfig(toml, file, text)
	if err != nil {
		return may(" could not be read: " + err.Error())
	}
	if onlyRefers(v) {
		return may(onlyRefersSaid)
	}
	if path.Ext(file) == ".toml" && at == "/extend/path" && takesDefault(v) {
		return lineLoads, ""
	}
	for step := range strings.SplitSeq(strings.TrimPrefix(at, "/"), "/") {
		if path.Ext(file) == ".toml" {
			step = strings.ToLower(step)
		}
		doc, ok := v.(*ordered.Map)
		if v == nil {
			return lineEmpty, ""
		}
		if !ok {
			return may(" holds no mapping above " + plugin.Shown(at))
		}
		v, _ = doc.Get(strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~"))
		if v == nil {
			return lineEmpty, ""
		}
	}
	items, ok := pathsOf(v)
	if !ok {
		return may(" at " + plugin.Shown(at) + " is neither a path nor a list of them")
	}
	state, why := judgeItems(path.Dir(file), items, l, at, placed)
	if state == lineMayLoad {
		return may(why)
	}
	return state, ""
}

// parseConfig is the config file's text read as what its name says it is. TOML
// goes through the reader the run was given, and is walked as the rest are, its
// keys in lower case, since the tool reads them in any.
func parseConfig(toml TOML, file, text string) (any, error) {
	switch path.Ext(file) {
	case ".json", ".jsonc":
		text = blankComments(text)
	case ".toml":
		if toml == nil {
			return nil, errors.New("this run reads no TOML")
		}
		doc, err := toml([]byte(text))
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(lowerKeys(doc))
		if err != nil {
			return nil, fmt.Errorf("as JSON: %w", err)
		}
		text = string(data)
	}
	v, err := ordered.ParseAliased([]byte(text))
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return v, nil
}

// lowerKeys is v with every key of its tables in lower case. Of two keys that
// differ in case alone, the last in byte order stands.
func lowerKeys(v any) any {
	table, ok := v.(map[string]any)
	if !ok {
		return v
	}
	out := make(map[string]any, len(table))
	for _, key := range slices.Sorted(maps.Keys(table)) {
		out[strings.ToLower(key)] = lowerKeys(table[key])
	}
	return out
}

// takesDefault says whether the TOML config v takes its tool's own default
// rules, which the tool refuses beside a path to extend, so none is asked of it.
func takesDefault(v any) bool {
	top, ok := v.(*ordered.Map)
	if !ok {
		return false
	}
	got, _ := top.Get("extend")
	extend, ok := got.(*ordered.Map)
	if !ok {
		return false
	}
	on, _ := extend.Get("usedefault")
	return on == true
}

// onlyRefers says whether the config v compiles no file of its own and only
// points at others, so that a line in it puts nothing in force.
func onlyRefers(v any) bool {
	top, ok := v.(*ordered.Map)
	if !ok {
		return false
	}
	files, has := top.Get("files")
	if !has {
		files, _ = top.Get("include")
	}
	list, ok := files.([]any)
	_, refers := top.Get("references")
	return ok && len(list) == 0 && refers
}

// pathsOf are the paths of a value that is one or a list of them.
func pathsOf(v any) ([]string, bool) {
	switch got := v.(type) {
	case nil:
		return nil, true
	case string:
		return []string{got}, true
	case []any:
		var out []string
		for _, item := range got {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out, true
	default:
		return nil, false
	}
}

// judgeItems says what the paths items, written in the folder dir, do about
// placed.
func judgeItems(dir string, items []string, l plugin.AddLine, at, placed string) (lineState, string) {
	state, why := lineEmpty, ""
	for _, item := range items {
		switch {
		case holdsPlaced(dir, item, placed):
			return lineLoads, ""
		case mayReach(dir, item, placed) && strings.ContainsAny(item, "*?["):
			state, why = lineMayLoad, " at "+plugin.Shown(at)+" has a pattern that may reach "+placed
		// a list of folders loads no other folder. A file or a package named
		// may be the project's own and extend ours.
		case l.Form != plugin.LineFormList && item != "":
			state, why = lineMayLoad, " at "+plugin.Shown(at)+" names "+item+", which may load "+placed
		}
	}
	return state, why
}
