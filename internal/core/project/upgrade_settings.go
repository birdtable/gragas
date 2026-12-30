package project

// The settings an upgrade's plan names: the entries of the tools that a rule of
// the project holds otherwise in the release moved to, though its status and its
// strength may be as they were.

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// longestSaid is the most bytes of a value a line says; a longer one is named
// and not cut, since a cut can hide a part of a name from the names list.
const longestSaid = 60

// settingChanges are the lines on the entries of r that differ from those of
// was, the same rule in the release From: one that is new, one that is gone, and
// one whose severity, value, options or fills differ. A rule that is neither in force
// nor on trial sets nothing, and a review question is no tool's entry. The second
// answer is how many are of a tool of OtherTools, which have no line.
func (in UpgradeInput) settingChanges(was, r model.Rule, say func(string) string) (out []string, left int) {
	if r.Status != model.Active && r.Status != model.Trial {
		return nil, 0
	}
	shown := func(text string) string { return plugin.Shown(say(text)) }
	line := func(b model.Binding, what string) {
		if slices.Contains(in.OtherTools, b.Tool) {
			left++
			return
		}
		out = append(out, "rule "+say(string(r.ID))+": "+shown(b.Key)+" of "+shown(b.Tool)+what)
	}
	rest := toolEntries(was.Bindings)
	for _, b := range toolEntries(r.Bindings) {
		at := slices.IndexFunc(rest, func(o model.Binding) bool { return o.Tool == b.Tool && o.Target == b.Target && o.Key == b.Key })
		if at < 0 {
			line(b, " holds it now")
			continue
		}
		for _, what := range in.entryChanges(rest[at], b, shown) {
			line(b, ": "+what)
		}
		rest = slices.Delete(rest, at, at+1)
	}
	for _, b := range rest {
		line(b, " holds it no more")
	}
	return out, left
}

// toolEntries are the bindings of bs a tool holds, in a list of their own.
func toolEntries(bs []model.Binding) []model.Binding {
	return slices.DeleteFunc(slices.Clone(bs), func(b model.Binding) bool { return b.Rung >= model.MaxRung })
}

// entryChanges is what of one entry differs, none where nothing a tool is set to
// does: its severity, its value, each option by name, then what fills it.
func (in UpgradeInput) entryChanges(was, now model.Binding, shown func(string) string) []string {
	var out []string
	add := func(name string, a, b any) {
		if jsonText(a) == jsonText(b) {
			return
		}
		from, short := in.valueSaid(a, shown)
		to, too := in.valueSaid(b, shown)
		if !short || !too {
			out = append(out, name+" is another")
			return
		}
		out = append(out, name+" "+from+" to "+to)
	}
	if was.Severity != now.Severity {
		out = append(out, "severity "+shown(string(was.Severity))+" to "+shown(string(now.Severity)))
	}
	add("value", was.Value, now.Value)
	names := append(canon.SortedKeys(was.Options), canon.SortedKeys(now.Options)...)
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		add("option "+shown(name), was.Options[name], now.Options[name])
	}
	if jsonText(was.Fills) != jsonText(now.Fills) {
		out = append(out, "what fills it from the project's places is another")
	}
	return out
}

// valueSaid is v as a line says it, and whether it says it: a word, a number or
// a yes or no that is short, and "none" for no value. One that holds a login is
// not said, since two that differ by it would read alike.
func (in UpgradeInput) valueSaid(v any, shown func(string) string) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "none", true
	case string:
		return strconv.Quote(shown(x)), len(x) <= longestSaid && in.noLogin(x) == x
	case *ordered.Map, map[string]any, []any, []string:
		return "", false
	}
	text := jsonText(v)
	return shown(text), len(text) <= longestSaid
}

// jsonText is v as JSON, which has one text for a value however it was read.
func jsonText(v any) string {
	text, err := json.Marshal(ordered.Plain(v), json.Deterministic(true))
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(text)
}

// otherToolsLine is the plan's line on the n settings that are of a tool of
// other parts than the project's.
func otherToolsLine(n int) string {
	if n == 1 {
		return "1 setting changes of a tool that is for other parts than this project's, and is not listed"
	}
	return strconv.Itoa(n) + " settings change of tools that are for other parts than this project's, and are not listed"
}
