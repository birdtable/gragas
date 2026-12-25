package coreapi

// What a project's own settings make of the release's file for a tool, by the
// entries the tool's plugin reads of the two (spec S14, S42): every entry the
// release has on is still on, and what the project adds is listed.

import (
	"bytes"
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// entries reads preset, the release's file, and merged, the same with the
// project's own settings in it, through the tool's plugin at each target it
// serves. An entry the release has on that the merged file has not, or has off,
// is a finding: the plugin's merge is to refuse that, and a plugin that lets it
// through is not believed. What the merged file has beyond the release's is
// listed as the project's own, and ends nothing. A target whose entries are not
// read has a row and hides nothing of another's: what was found is added also
// where the error, a run that halts the check, is given back.
func (c *placedCheck) entries(ctx context.Context, preset, merged project.PlaceFile) error {
	var lost []string
	var own []model.OwnEntry
	var halt error
	// Equal bytes read the same: no entry is lost and none is the project's own.
	if bytes.Equal(preset.Data, merged.Data) {
		return nil
	}
	for _, target := range c.from.targets[merged.Tool] {
		was, is, err := c.both(ctx, preset, merged, target)
		halt = errors.Join(halt, err)
		lost = append(lost, lostEntries(was, is)...)
		found, err := c.own(ctx, merged, was, is)
		halt = errors.Join(halt, err)
		own = append(own, found...)
	}
	slices.Sort(lost)
	show := maskedShown(c.names)
	for _, key := range slices.Compact(lost) {
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, merged.Tool+" "+show(key), merged.Own, 0,
			merged.Own+" turns off "+show(key)+" of "+merged.Tool+", or leaves it out, and release "+c.l.Pin.Version+" has it on",
			"take out of "+merged.Own+" what turns it off, then type "+presetLine+"; a rule is turned off by an exemption in gragas"))
	}
	for _, e := range own {
		if !slices.Contains(c.out.Own, e) {
			c.out.Own = append(c.out.Own, e)
		}
	}
	return halt
}

// own is the project's own entries of merged, ranked by the tool's plugin
// where one differs from the release's. A plugin that fails a rank is a row,
// and the entries are then listed as differing; the error is a run that halts
// the check.
func (c *placedCheck) own(ctx context.Context, merged project.PlaceFile, was, is []plugin.Entry) ([]model.OwnEntry, error) {
	rk := newRankers(c.ask.Plugins.Plugins, c.ask.Plugins.Root).reading(c.book)
	out := ownEntries(ownOf{merged.Own, merged.Tool, c.l.Pin.Version, rk.of(ctx)(merged.Tool), c.names}, was, is)
	if err := rk.close(); err != nil {
		c.unchecked("what " + merged.Own + " has of " + merged.Tool + " was not ranked against release " + c.l.Pin.Version + "'s: " + err.Error())
		return out, notHeld(err)
	}
	return out, nil
}

// ownOf is whose entries ownEntries lists, the release they are held to, and
// the rank of the tool's plugin.
type ownOf struct {
	file, tool, release string
	rank                link.Rank
	names               *format.Names
}

// both is the entries the tool's plugin reads at target of preset, the
// release's file, and of merged. Both are nil after a row that says why the two
// are not compared: the plugin could not read one of them, or reads nothing in
// the release's, which then holds the merged file to nothing. A merged file with
// no entry is compared: it has lost each one the release has on. The error is a
// run that halts the check.
func (c *placedCheck) both(ctx context.Context, preset, merged project.PlaceFile, target plugin.Target) (was, is []plugin.Entry, err error) {
	at := path.Join(c.l.Folder, merged.Path())
	row := "the entries of " + at + " for the target " + string(target) + " were not held to release " + c.l.Pin.Version + "'s: "
	was, err = c.ask.entriesOf(ctx, c.from.tested, merged.Tool, target, at, preset.Data)
	if err == nil && len(was) == 0 {
		c.unchecked(row + "the plugin of " + merged.Tool + " reads none in the release's")
		return nil, nil, nil
	}
	if err == nil {
		is, err = c.ask.entriesOf(ctx, c.from.tested, merged.Tool, target, at, merged.Data)
	}
	if err != nil {
		c.unchecked(row + err.Error())
		return nil, nil, notHeld(err)
	}
	return was, is, nil
}

// entriesOf asks the installed plugin of tool for the entries of data, a
// config at name, which must be text, or with no config where name is "".
func (a ProjectAsk) entriesOf(ctx context.Context, tested *model.Tested, tool string, target plugin.Target, name string, data []byte) ([]plugin.Entry, error) {
	call, version, why := a.Plugins.entries(tested, sourcesOf(a.Readers.Rows))(tool)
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

// lostEntries is each key that is on in was and is not on in is: it is nowhere
// on there, or stands off there in an entry beyond was's.
func lostEntries(was, is []plugin.Entry) []string {
	on, off := map[string]bool{}, map[string]bool{}
	for _, e := range is {
		if e.On {
			on[e.Key] = true
		}
	}
	for _, e := range beyond(was, is) {
		if !e.On {
			off[e.Key] = true
		}
	}
	var out []string
	for _, e := range was {
		if e.On && (!on[e.Key] || off[e.Key]) {
			out = append(out, e.Key)
		}
	}
	return out
}

// beyond is what is has more than was, in its order: each entry of was stands for
// one equal to it, so of two equal ones where was has one the second is beyond.
// An entry does not say which files it holds for where the plugin gives no
// options, so two that read the same may be two.
func beyond(was, is []plugin.Entry) []plugin.Entry {
	left := slices.Clone(was)
	var out []plugin.Entry
	for _, e := range is {
		if i := slices.IndexFunc(left, func(b plugin.Entry) bool { return sameEntry(b, e) }); i >= 0 {
			left = slices.Delete(left, i, i+1)
			continue
		}
		out = append(out, e)
	}
	return out
}

// sameEntry says whether a and b are one entry: the same key, on or off alike,
// with equal severity, value, options and exceptions.
func sameEntry(a, b plugin.Entry) bool {
	return a.Key == b.Key && a.On == b.On && severityOf(a) == severityOf(b) &&
		canonText(a.Value) == canonText(b.Value) && canonText(a.Options) == canonText(b.Options) &&
		exceptText(a) == exceptText(b)
}

// exceptText is e's exceptions in canonical form, in their order, "" for none.
func exceptText(e plugin.Entry) string {
	if len(e.Except) == 0 {
		return ""
	}
	list := make(canon.Array, len(e.Except))
	for i, x := range e.Except {
		list[i] = x.ToCanon()
	}
	return canonText(list)
}

// ownEntries is what is has beyond was, in its order, as the project's own in
// of's file for its tool: a key was does not have, whether it is on or off, since an
// exclusion is an entry too; one it has off that is on; one with another
// severity, value or options, said as weaker where it is weaker than each one
// was has on; and one more of an entry it has. An entry was has on and is has
// off is lost, and is not listed here.
func ownEntries(o ownOf, was, is []plugin.Entry) []model.OwnEntry {
	before := map[string][]plugin.Entry{}
	for _, e := range was {
		before[e.Key] = append(before[e.Key], e)
	}
	var out []model.OwnEntry
	for _, e := range beyond(was, is) {
		one := model.OwnEntry{File: o.file, Tool: o.tool, Key: e.Key, On: e.On, Word: model.OwnAdded,
			Severity: severityOf(e), Value: canonText(e.Value), Options: canonText(e.Options)}
		of := before[e.Key]
		on := slices.ContainsFunc(of, func(b plugin.Entry) bool { return b.On })
		switch {
		case on && !e.On:
			continue
		case on == e.On && len(of) > 0 && !slices.ContainsFunc(of, func(b plugin.Entry) bool { return sameEntry(b, e) }):
			one.Word = model.OwnDiffers
			if weakerThanEach(o.rank, of, e) {
				one.Word = model.OwnWeaker
			}
		}
		one.Msg = ownSays(one, o.release, o.names)
		out = append(out, one)
	}
	return out
}

// weakerThanEach says whether e is weaker than every entry of the release's
// that is on, and there is one. What cannot be ranked is not weaker.
func weakerThanEach(rank link.Rank, release []plugin.Entry, e plugin.Entry) bool {
	found := false
	for _, b := range release {
		if !b.On {
			continue
		}
		found = true
		lower := severityRank(e) > 0 && severityRank(e) < severityRank(b)
		if !lower && (canonText(b.Value) == "" || canonText(e.Value) == "" || canonText(b.Value) == canonText(e.Value) ||
			rank(e.Key, b.Value, e.Value) != plugin.WordWeaker) {
			return false
		}
	}
	return found
}

// severityRank orders e's severity, the higher the graver, 0 for none.
func severityRank(e plugin.Entry) int {
	return slices.Index([]plugin.Severity{"", plugin.SeverityInfo, plugin.SeverityWarning, plugin.SeverityError}, plugin.Severity(severityOf(e)))
}

// ownSays is e as a line for a person, with what a file or a plugin wrote
// masked by names, then escaped. A value is masked inside its JSON first.
func ownSays(e model.OwnEntry, release string, names *format.Names) string {
	show := maskedShown(names)
	e.Value, e.Options = maskedValue(names, e.Value), maskedValue(names, e.Options)
	says := e.File + ": " + e.Tool + " " + show(e.Key) + ": added"
	switch e.Word {
	case model.OwnDiffers:
		says = e.File + ": " + e.Tool + " " + show(e.Key) + ": differs from the release's"
	case model.OwnWeaker:
		says = e.File + ": " + e.Tool + " " + show(e.Key) + ": weaker than release " + show(release) + "'s"
	case model.OwnAdded:
	}
	if !e.On {
		says += ", off"
	}
	for _, p := range [][2]string{{"severity", e.Severity}, {"value", e.Value}, {"options", e.Options}} {
		if p[1] != "" {
			says += ", " + p[0] + " " + show(p[1])
		}
	}
	return says
}

// say is text as a finding of c says it.
func (c *placedCheck) say(text string) string { return textSaid(c.names, text) }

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
