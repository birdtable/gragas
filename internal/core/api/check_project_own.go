package coreapi

// What a project's own settings make of the release's file for a tool, by the
// entries the tool's plugin reads of the two (spec S14, S42): every entry the
// release has on is still on, and what the project adds is listed.

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// entries reads preset, the release's file, and merged, the same with the
// project's own settings in it, through the tool's plugin at each target it
// serves. An entry the release has on that the merged file has not, or has off,
// is a finding: the plugin's merge is to refuse that, and a plugin that lets it
// through is not believed. What the merged file has beyond the release's is
// listed as the project's own, and ends nothing.
func (c *placedCheck) entries(ctx context.Context, preset, merged project.PlaceFile) error {
	var lost []string
	var own []model.OwnEntry
	for _, target := range c.from.targets[merged.Tool] {
		was, err := c.read(ctx, preset, target)
		if err != nil || was == nil {
			return err // a row says why there are none
		}
		is, err := c.read(ctx, merged, target)
		if err != nil || is == nil {
			return err
		}
		lost = append(lost, lostEntries(was, is)...)
		own = append(own, ownEntries(merged.Own, merged.Tool, was, is)...)
	}
	slices.Sort(lost)
	for _, key := range slices.Compact(lost) {
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, merged.Tool+" "+plugin.Shown(key), merged.Own, 0,
			merged.Own+" turns off "+plugin.Shown(key)+" of "+merged.Tool+", or leaves it out, and release "+c.l.Pin.Version+" has it on",
			"take out of "+merged.Own+" what turns it off, then type "+presetLine+"; a rule is turned off by an exemption in gragas"))
	}
	for _, e := range own {
		if !slices.Contains(c.out.Own, e) {
			c.out.Own = append(c.out.Own, e)
		}
	}
	return nil
}

// read is the entries the tool's plugin reads of f at target, nil after a row
// that says why there are none: the plugin could not read the file, or reads
// nothing in it, and a file with no entry is held to nothing. The error is a
// run that halts the check.
func (c *placedCheck) read(ctx context.Context, f project.PlaceFile, target plugin.Target) ([]plugin.Entry, error) {
	at := path.Join(c.l.Folder, f.Path())
	got, err := c.ask.entriesOf(ctx, c.from.tested, f.Tool, target, at, f.Data)
	switch {
	case err != nil:
		c.unchecked("the entries of " + at + " were not held to release " + c.l.Pin.Version + "'s: " + err.Error())
		return nil, notHeld(err)
	case len(got) == 0:
		c.unchecked("the entries of " + at + " were not held to release " + c.l.Pin.Version + "'s: the plugin of " + f.Tool + " reads none in it")
		return nil, nil
	}
	return got, nil
}

// entriesOf asks the installed plugin of tool for the entries of data, a
// config at name, which must be text, or with no config where name is "".
func (a ProjectAsk) entriesOf(ctx context.Context, tested *model.Tested, tool string, target plugin.Target, name string, data []byte) ([]plugin.Entry, error) {
	call, version, why := a.Plugins.entries(tested)(tool)
	if why != "" {
		return nil, errors.New(why)
	}
	req := plugin.PlanRequest{ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{}, For: plugin.ForConfig, Target: target}
	if name != "" {
		text := string(data)
		if strings.ToValidUTF8(text, "") != text {
			return nil, errors.New(name + " is not UTF-8 text, so it is not given to the plugin")
		}
		req.Config = []plugin.Config{{Path: name, Data: &plugin.Bytes{Text: &text}}}
	}
	got, err := call(ctx, req)
	return got.Entries, err
}

// lostEntries is each key that is on in was and is not on in is: not there, or
// off wherever it stands more than once.
func lostEntries(was, is []plugin.Entry) []string {
	on := map[string]bool{}
	for _, e := range is {
		before, seen := on[e.Key]
		on[e.Key] = e.On && (before || !seen)
	}
	var out []string
	for _, e := range was {
		if e.On && !on[e.Key] {
			out = append(out, e.Key)
		}
	}
	return out
}

// ownEntries is what is has beyond was, in its order, as the project's own in
// file for tool: a key was does not have, whether it is on or off, since an
// exclusion is an entry too; one it has off that is on; and one with another
// severity, value or options. An entry was has on and is has off is lost, and is
// not listed here.
func ownEntries(file, tool string, was, is []plugin.Entry) []model.OwnEntry {
	before := map[string][]plugin.Entry{}
	for _, e := range was {
		before[e.Key] = append(before[e.Key], e)
	}
	var out []model.OwnEntry
	for _, e := range is {
		one := model.OwnEntry{File: file, Tool: tool, Key: e.Key, On: e.On, Word: model.OwnAdded,
			Severity: severityOf(e), Value: canonText(e.Value), Options: canonText(e.Options)}
		of := before[e.Key]
		same := func(b plugin.Entry) bool {
			return b.On == e.On && severityOf(b) == one.Severity && canonText(b.Value) == one.Value && canonText(b.Options) == one.Options
		}
		on := slices.ContainsFunc(of, func(b plugin.Entry) bool { return b.On })
		switch {
		case slices.ContainsFunc(of, same), on && !e.On:
			continue
		case on == e.On && len(of) > 0:
			one.Word = model.OwnDiffers
		}
		one.Msg = ownSays(one)
		out = append(out, one)
	}
	return out
}

// ownSays is e as a line for a person, with what a file or a plugin wrote
// escaped.
func ownSays(e model.OwnEntry) string {
	says := e.File + ": " + e.Tool + " " + plugin.Shown(e.Key) + ": added"
	if e.Word == model.OwnDiffers {
		says = e.File + ": " + e.Tool + " " + plugin.Shown(e.Key) + ": differs from the release's"
	}
	if !e.On {
		says += ", off"
	}
	for _, p := range [][2]string{{"severity", e.Severity}, {"value", e.Value}, {"options", e.Options}} {
		if p[1] != "" {
			says += ", " + p[0] + " " + plugin.Shown(p[1])
		}
	}
	return says
}

// severityOf is e's severity, "" for none.
func severityOf(e plugin.Entry) string {
	if e.Severity == nil {
		return ""
	}
	return string(*e.Severity)
}

// canonText is v as canonical JSON, so that equal values have one text, and ""
// for a null or no value.
func canonText(v canon.Value) string {
	switch v.(type) {
	case nil, canon.Null:
		return ""
	}
	b, err := canon.Encode(v, canon.Canonical)
	if err != nil {
		return err.Error()
	}
	return string(b)
}
