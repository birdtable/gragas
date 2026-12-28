package audit

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// readEntries holds a repository's config to the bindings of its tool by the
// entries the tool's plugin reads from it: an entry at
// a binding's key that is on holds the binding, one that is off is a finding,
// and no entry is one. What the config means, what is run to learn it and what
// the plugin refuses to run are the plugin's: the check sends the file as it
// found it, or none, and judges the answer. A file that is not text is not
// sent, and the rules are not checked.
//
// A run the host refuses because it can neither hold nor read the run's
// memory (port.ErrNotHeld) is no "not checked": the rules could be checked on
// a host that holds the run, so the check halts red on it. Any other error of
// the call is the reason the tool's rules are not checked, in the call's
// words.
func readEntries(ctx context.Context, in Input, c config) (verdict, string, error) {
	if in.Entries == nil {
		return nil, "no plugin of " + c.Tool + " is there to read its config", nil
	}
	call, version, why := in.Entries(c.Tool)
	if why != "" {
		return nil, why, nil
	}
	req := plugin.PlanRequest{
		ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{},
		For: plugin.ForConfig,
	}
	if c.Target != "" {
		req.Target = plugin.Target(c.Target)
	}
	if c.Present {
		text := string(c.Data)
		if strings.ToValidUTF8(text, "") != text {
			return nil, c.File + " is not UTF-8 text, so it is not given to the plugin", nil
		}
		req.Config = []plugin.Config{{Path: path.Join(in.Dir, c.File), Data: &plugin.Bytes{Text: &text}}}
	}
	got, err := call(ctx, req)
	switch {
	case errors.Is(err, port.ErrNotHeld):
		return nil, "", err
	case err != nil:
		if errors.Is(err, port.ErrNotCompiled) && in.notes != nil {
			in.notes.unrun, in.notes.refused = true, errors.Is(err, port.ErrModule)
		}
		return nil, err.Error(), nil
	}
	on := make(map[string]bool, len(got.Entries))
	at := make(map[string]plugin.Entry, len(got.Entries))
	each := make(map[string][]plugin.Entry, len(got.Entries))
	for _, e := range got.Entries {
		on[e.Key] = e.On
		each[e.Key] = append(each[e.Key], e)
		// a key held twice keeps each one's exceptions
		e.Except = append(at[e.Key].Except, e.Except...)
		at[e.Key] = e
	}
	in.kept = map[reachKey]reachAnswer{}
	return func(b Binding) string {
		if e, held := at[b.Key]; held && in.notes != nil {
			judgeSettings(in, c, b, e, in.notes)
			// the last one's finding stands; where it holds and an earlier one
			// does not, no one of them is the one that runs
			if entryHolds(in, b, e) && slices.ContainsFunc(each[b.Key], func(x plugin.Entry) bool { return !entryHolds(in, b, x) }) {
				saysUnjudged(in, c, b, b.Key+" has entries that differ in their setting", in.notes)
			}
		}
		return judgeEntry(on, c, b)
	}, "", nil
}

// entryHolds is whether e by itself holds b: off where the rulebook binds it off,
// else on, and neither weaker nor without a word.
func entryHolds(in Input, b Binding, e plugin.Entry) bool {
	if b.Off || !e.On || in.Against == nil {
		return e.On != b.Off
	}
	weaker, unjudged := in.Against(b, e)
	return weaker == "" && unjudged == ""
}

// judgeEntry is the finding, "" for none, of one binding: an entry at its key
// that is on holds it, and one the rulebook binds off holds while it is absent
// or off.
func judgeEntry(on map[string]bool, c config, b Binding) string {
	enabled, held := on[b.Key]
	switch {
	case b.Off && held && enabled:
		return b.Key + " is on, and the rulebook binds it off: " + b.Reason
	case b.Off:
		return ""
	case held && enabled:
		return ""
	case held:
		return b.Key + " is off"
	case c.Project:
		return "no rule " + b.Key + " is in the policy folders"
	case !c.Present:
		return "there is no " + c.File + ", so " + b.Key + " is not set"
	}
	return c.File + " has no entry " + b.Key
}
