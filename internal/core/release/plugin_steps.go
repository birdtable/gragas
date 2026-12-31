package release

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// PluginStep is how one plugin a release ships differs from the last
// release's: the size it asks of the release, and the words for it.
type PluginStep struct {
	Line  string
	Level Level
}

// PluginSteps is how the plugins of now differ from those of before, each the
// files a release ships, at <dir>/<name>/<version>/<file>, by name and then
// version. One version that took another's place is the step between them: a
// patch, a minor or a major, as the plugin's own number moved. A plugin that
// is new is a minor, one no longer shipped a major, and one version with
// other contents a patch.
func PluginSteps(before, now []model.File) []PluginStep {
	was, is := shippedPlugins(before), shippedPlugins(now)
	var out []PluginStep
	for _, name := range bothKeys(was, is) {
		var gone, came []string
		for _, v := range canon.SortedKeys(was[name]) {
			switch now, kept := is[name][v]; {
			case !kept:
				gone = append(gone, v)
			case !sameBytes(was[name][v], now):
				out = append(out, PluginStep{"the plugin " + name + " " + v + " has other contents", LevelPatch})
			}
		}
		for _, v := range canon.SortedKeys(is[name]) {
			if _, held := was[name][v]; !held {
				came = append(came, v)
			}
		}
		if len(gone) == 1 && len(came) == 1 {
			out = append(out, PluginStep{"the plugin " + name + " " + gone[0] + " to " + came[0], stepBetween(gone[0], came[0])})
			continue
		}
		for _, v := range gone {
			out = append(out, PluginStep{"the plugin " + name + " " + v + " is no longer shipped", LevelMajor})
		}
		for _, v := range came {
			out = append(out, PluginStep{"the plugin " + name + " " + v + " is new", LevelMinor})
		}
	}
	return out
}

// shippedPlugins is each file of files by its plugin's name, version and name.
// A file elsewhere than <dir>/<name>/<version>/ is none of a plugin's.
func shippedPlugins(files []model.File) map[string]map[string]map[string][]byte {
	out := map[string]map[string]map[string][]byte{}
	for _, f := range files {
		p := strings.Split(f.Path, "/")
		if len(p) != 4 {
			continue
		}
		if out[p[1]] == nil {
			out[p[1]] = map[string]map[string][]byte{}
		}
		if out[p[1]][p[2]] == nil {
			out[p[1]][p[2]] = map[string][]byte{}
		}
		out[p[1]][p[2]][p[3]] = f.Data
	}
	return out
}

// stepBetween is the size of a plugin's step from one version to another. A
// version that is not major.minor.patch says no size, so it is a patch.
func stepBetween(was, is string) Level {
	a, aerr := model.ParseReleaseVersion(was)
	b, berr := model.ParseReleaseVersion(is)
	switch {
	case aerr != nil || berr != nil:
		return LevelPatch
	case a.Major != b.Major:
		return LevelMajor
	case a.Minor != b.Minor:
		return LevelMinor
	}
	return LevelPatch
}

// atLeast is b raised to the largest of steps, counted from previous.
func atLeast(b Bumped, previous string, steps []PluginStep) (Bumped, error) {
	level := b.Level
	for _, s := range steps {
		level = max(level, s.Level)
	}
	if level == b.Level {
		return b, nil
	}
	v, err := model.ParseReleaseVersion(previous)
	if err != nil {
		return Bumped{}, fmt.Errorf("working out the bump from the last tag's version: %w", err)
	}
	// no rule stands behind a size a plugin set
	return Bumped{Version: next(v, level), Level: level}, nil
}

// releaseNote is the note a plan proposes. With no step of what the release
// ships it is that of b. With steps the sentence on the rules is picked by
// their own size, rules, so that a size a plugin set says nothing of them;
// it promises nothing about what passes today, as a plugin can find more; and
// the steps follow it, or stand alone where the release has no entry.
func releaseNote(b Bumped, rules Level, entries int, steps []PluginStep) string {
	if len(steps) == 0 {
		return proposedNote(b, entries)
	}
	lines := make([]string, len(steps))
	for i, s := range steps {
		lines[i] = s.Line
	}
	said := "Of what this release ships: " + strings.Join(lines, "; ") + "."
	if entries == 0 {
		return said
	}
	note := proposedNote(Bumped{Level: rules}, entries)
	if cut, promised := strings.CutSuffix(note, "; nothing you pass today fails."); promised {
		note = cut + "."
	}
	return note + " " + said
}

// CodeSteps is how the checker code of now differs from that of before, by
// name, publisher and digest: each artifact that does is a patch.
func CodeSteps(before, now []model.CheckerRecord) []PluginStep {
	codes := func(code []model.CheckerRecord) (digests, publishers map[string]string) {
		digests, publishers = map[string]string{}, map[string]string{}
		for _, c := range code {
			digests[c.Name], publishers[c.Name] = c.Digest, c.Publisher
		}
		return digests, publishers
	}
	was, wasBy := codes(before)
	is, isBy := codes(now)
	var out []PluginStep
	for _, name := range bothKeys(was, is) {
		how := differs(was, is, name, "has other contents")
		if how == "" && wasBy[name] != isBy[name] {
			how = "has another publisher"
		}
		if how != "" {
			out = append(out, PluginStep{"the checker code " + name + " " + how, LevelPatch})
		}
	}
	return out
}

// GuideSteps is how the guides of now differ from those of before, each file
// at its path below the rulebook's folder: each that does is a patch.
func GuideSteps(before, now []model.File) []PluginStep {
	words := func(files []model.File) map[string]string {
		out := map[string]string{}
		for _, f := range files {
			out[f.Path] = string(f.Data)
		}
		return out
	}
	was, is := words(before), words(now)

	var out []PluginStep
	for _, p := range bothKeys(was, is) {
		if how := differs(was, is, p, "has other words"); how != "" {
			out = append(out, PluginStep{"the guide " + p + " " + how, LevelPatch})
		}
	}
	return out
}

// InputSteps is how the preset inputs of now differ from those of before, each
// file at its path in a release folder: each that does is a minor. An input
// says nothing of which way it moved, so it is never a patch, which would pass
// unread.
func InputSteps(before, now []model.File) []PluginStep {
	bytesOf := func(files []model.File) map[string]string {
		out := map[string]string{}
		for _, f := range files {
			out[f.Path] = string(f.Data)
		}
		return out
	}
	was, is := bytesOf(before), bytesOf(now)
	var out []PluginStep
	for _, p := range bothKeys(was, is) {
		if how := differs(was, is, p, "has other contents"); how != "" {
			// a path of the last release's folder goes into the plan and the note
			out = append(out, PluginStep{"the preset input " + plugin.Shown(p) + " " + how, LevelMinor})
		}
	}
	return out
}

// RuleMapSteps is how the rule maps a release of book writes, one toward each
// rulebook of toward that book declares one for, differ from those of before,
// each file at its path in the folder of the last release: each that does is a
// patch. The files are compared as a release writes them: the marks are
// computed, so a map can differ though no row of the rulebook's own was changed.
func RuleMapSteps(before []model.File, book model.Book, toward []Toward) ([]PluginStep, error) {
	_, now, _, err := ruleMapsOf(model.Bundle{Book: book}, Derivation{Toward: toward}, nil)
	if err != nil {
		return nil, err
	}
	was, is := map[string]string{}, map[string]string{}
	for _, f := range before {
		was[f.Path] = string(f.Data)
	}
	for _, m := range now {
		data, err := m.Encode()
		if err != nil {
			return nil, err
		}
		is[m.Path()] = string(data)
	}
	var out []PluginStep
	for _, p := range bothKeys(was, is) {
		if how := differs(was, is, p, "has other contents"); how != "" {
			// a path of the last release's folder goes into the plan and the note
			out = append(out, PluginStep{"the rule map " + plugin.Shown(p) + " " + how, LevelPatch})
		}
	}
	return out, nil
}

// differs is how is[key] differs from was[key], in words: "" where it does not.
func differs(was, is map[string]string, key, changed string) string {
	before, held := was[key]
	now, kept := is[key]
	switch {
	case !held:
		return "is new"
	case !kept:
		return "is no longer shipped"
	case before != now:
		return changed
	}
	return ""
}

// bothKeys is each key of a or of b, once, in canon's order.
func bothKeys[V any](a, b map[string]V) []string {
	all := map[string]bool{}
	for k := range a {
		all[k] = true
	}
	for k := range b {
		all[k] = true
	}
	return canon.SortedKeys(all)
}

// sameBytes is whether a and b hold the same files with the same bytes.
func sameBytes(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for name, data := range a {
		if other, held := b[name]; !held || !bytes.Equal(data, other) {
			return false
		}
	}
	return true
}
