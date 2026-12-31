package project

// The bodies of the explain index and the config cache as canon values, and
// back. A decode is strict: a member of the wrong type, or one missing, makes
// the whole body not ok, so the file is rebuilt and never half read.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// encodeIndex is idx as the explain file's body.
func encodeIndex(idx Index) (canon.Object, error) {
	ms := canon.Array{}
	for _, m := range idx.Manifests {
		ms = append(ms, canon.Object{"path": canon.String(m.Path), "digest": canon.String(m.Digest)})
	}
	rows := canon.Array{}
	for _, r := range idx.Rows {
		rows = append(rows, canon.Object{
			"id": canon.String(r.ID), "aliases": canonStrs(r.Aliases), "entries": canonStrs(r.Entries),
			"statement": canon.String(r.Statement), "standing": canon.String(r.Standing), "scope": canonStrs(r.Scope),
			"scope_parts": canonStrs(r.ScopeParts), "scope_kinds": canonStrs(r.ScopeKinds), "scope_tags": canonStrs(r.ScopeTags), "exemptions": encodeExemptions(r.Exemptions), "subjects": canonStrs(r.Subjects),
		})
	}
	preset := canon.Array{}
	for _, b := range idx.Preset {
		o, ok := encodeBinding(b)
		if !ok {
			// a value the preset never holds: the index is not kept, never
			// kept with an entry missing
			return nil, fmt.Errorf("the preset entry %s %s of rule %s holds a value the cache cannot keep", b.Tool, b.Key, b.Rule)
		}
		preset = append(preset, o)
	}
	out := canon.Object{"lock": canon.String(idx.Lock), "book": canon.String(idx.Book), "manifests": ms, "rows": rows, "preset": preset, "by_hand": canonStrs(idx.ByHand), "implies": encodeImplications(idx.Implies),
		"docs_url": canon.String(idx.DocsURL), "explorer_url": canon.String(idx.ExplorerURL)}
	// written for a pin of several alone, so the index of one reads as it did
	if len(idx.Others) > 0 {
		others := canon.Object{}
		for name, site := range idx.Others {
			others[name] = canonStrs([]string{site.DocsURL, site.ExplorerURL})
		}
		out["others"] = others
	}
	return out, nil
}

// encodeImplications is what each tag implies, as an object.
func encodeImplications(imp Implications) canon.Object {
	out := canon.Object{}
	for tag, more := range imp {
		out[tag] = canonStrs(more)
	}
	return out
}

// encodeBinding is b as an object.
func encodeBinding(b IndexBinding) (canon.Object, bool) {
	val, ok1 := canonOf(b.Value)
	opts, ok2 := canonOf(b.Options)
	if !ok1 || !ok2 {
		return nil, false
	}
	return canon.Object{
		"rule": canon.String(b.Rule), "tool": canon.String(b.Tool), "target": canon.String(b.Target), "key": canon.String(b.Key),
		"severity": canon.String(b.Severity), "value": val, "options": opts, "layer": canon.String(b.Layer),
		"decision": canon.String(b.Decision), "excluded": canon.Bool(b.Excluded), "dropped": canon.String(b.Dropped),
		"overlay": canon.String(b.Overlay),
	}, true
}

// decodeBinding is the binding v holds, and whether it is one whole.
func decodeBinding(v canon.Value) (IndexBinding, bool) {
	o, ok := v.(canon.Object)
	if !ok {
		return IndexBinding{}, false
	}
	var b IndexBinding
	oks := make([]bool, 10)
	b.Rule, oks[0] = str(o["rule"])
	b.Tool, oks[1] = str(o["tool"])
	b.Target, oks[2] = str(o["target"])
	b.Key, oks[3] = str(o["key"])
	b.Severity, oks[4] = str(o["severity"])
	b.Layer, oks[5] = str(o["layer"])
	b.Decision, oks[6] = str(o["decision"])
	b.Dropped, oks[7] = str(o["dropped"])
	b.Overlay, oks[8] = str(o["overlay"])
	ex, okx := o["excluded"].(canon.Bool)
	b.Excluded, oks[9] = bool(ex), okx
	for _, ok := range oks {
		if !ok {
			return IndexBinding{}, false
		}
	}
	val, hasV := o["value"]
	opts, hasO := o["options"]
	if !hasV || !hasO {
		return IndexBinding{}, false
	}
	b.Value, b.Options = plainOf(val), plainOf(opts)
	return b, true
}

func decodeManifests(v canon.Value) ([]ManifestDigest, bool) {
	ms, ok := v.(canon.Array)
	if !ok {
		return nil, false
	}
	var out []ManifestDigest
	for _, v := range ms {
		o, ok := v.(canon.Object)
		if !ok {
			return nil, false
		}
		p, ok1 := str(o["path"])
		d, ok2 := str(o["digest"])
		if !ok1 || !ok2 {
			return nil, false
		}
		out = append(out, ManifestDigest{Path: p, Digest: d})
	}
	return out, true
}

func decodeRows(v canon.Value) ([]IndexRow, bool) {
	rows, ok := v.(canon.Array)
	if !ok {
		return nil, false
	}
	var out []IndexRow
	for _, v := range rows {
		r, ok := decodeRow(v)
		if !ok {
			return nil, false
		}
		out = append(out, r)
	}
	return out, true
}

func decodeImplies(v canon.Value) (Implications, bool) {
	implies, ok := v.(canon.Object)
	if !ok {
		return nil, false
	}
	out := Implications{}
	for tag, v := range implies {
		if out[tag], ok = strList(v); !ok {
			return nil, false
		}
	}
	return out, true
}

// decodeOthers is the addresses of the later rulebooks, nil where the index
// names none, and whether what it names is whole.
func decodeOthers(body any) (map[string]Site, bool) {
	if body == nil {
		return nil, true
	}
	others, ok := body.(canon.Object)
	if !ok {
		return nil, false
	}
	out := map[string]Site{}
	for name, v := range others {
		site, ok := strList(v)
		if !ok || len(site) != 2 {
			return nil, false
		}
		out[name] = Site{DocsURL: site[0], ExplorerURL: site[1]}
	}
	return out, true
}

// decodeIndex is the index body holds, and whether it is one whole.
func decodeIndex(body canon.Object) (Index, bool) {
	var idx Index
	var ok bool
	if idx.Lock, ok = str(body["lock"]); !ok {
		return Index{}, false
	}
	if idx.Book, ok = str(body["book"]); !ok {
		return Index{}, false
	}
	if idx.Manifests, ok = decodeManifests(body["manifests"]); !ok {
		return Index{}, false
	}
	if idx.Rows, ok = decodeRows(body["rows"]); !ok {
		return Index{}, false
	}
	if idx.DocsURL, ok = str(body["docs_url"]); !ok {
		return Index{}, false
	}
	if idx.ExplorerURL, ok = str(body["explorer_url"]); !ok {
		return Index{}, false
	}
	if idx.Others, ok = decodeOthers(body["others"]); !ok {
		return Index{}, false
	}
	if idx.Implies, ok = decodeImplies(body["implies"]); !ok {
		return Index{}, false
	}
	byHand, ok := strList(body["by_hand"])
	if !ok {
		return Index{}, false
	}
	if len(byHand) > 0 {
		idx.ByHand = byHand
	}
	preset, ok := body["preset"].(canon.Array)
	if !ok {
		return Index{}, false
	}
	for _, v := range preset {
		b, ok := decodeBinding(v)
		if !ok {
			return Index{}, false
		}
		idx.Preset = append(idx.Preset, b)
	}
	return idx, true
}

// decodeRow is the row v holds, and whether it is one whole.
func decodeRow(v canon.Value) (IndexRow, bool) {
	o, ok := v.(canon.Object)
	if !ok {
		return IndexRow{}, false
	}
	var r IndexRow
	oks := make([]bool, 11)
	r.ID, oks[0] = str(o["id"])
	r.Statement, oks[1] = str(o["statement"])
	r.Standing, oks[2] = str(o["standing"])
	r.Aliases, oks[3] = strList(o["aliases"])
	r.Entries, oks[4] = strList(o["entries"])
	r.Scope, oks[5] = strList(o["scope"])
	r.ScopeParts, oks[6] = strList(o["scope_parts"])
	r.ScopeKinds, oks[7] = strList(o["scope_kinds"])
	r.Exemptions, oks[8] = decodeExemptions(o["exemptions"])
	r.ScopeTags, oks[9] = strList(o["scope_tags"])
	r.Subjects, oks[10] = strList(o["subjects"])
	for _, ok := range oks {
		if !ok {
			return IndexRow{}, false
		}
	}
	return r, true
}

// encodeExemptions is a rule's exemptions as an array of objects.
func encodeExemptions(es []IndexExemption) canon.Array {
	out := canon.Array{}
	for _, e := range es {
		out = append(out, canon.Object{"paths": canonStrs(e.Paths), "kinds": canonStrs(e.Kinds), "tags": canonStrs(e.Tags)})
	}
	return out
}

// decodeExemptions is the exemptions v holds, and whether it is a whole list.
func decodeExemptions(v canon.Value) ([]IndexExemption, bool) {
	a, ok := v.(canon.Array)
	if !ok {
		return nil, false
	}
	out := []IndexExemption{}
	for _, x := range a {
		o, ok := x.(canon.Object)
		if !ok {
			return nil, false
		}
		var e IndexExemption
		var ok1, ok2, ok3 bool
		e.Paths, ok1 = strList(o["paths"])
		e.Kinds, ok2 = strList(o["kinds"])
		e.Tags, ok3 = strList(o["tags"])
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		out = append(out, e)
	}
	return out, true
}

// encodeSets is the config file's body: each config set's digest and its
// entries.
func encodeSets(sets map[string][]plugin.Entry) canon.Object {
	o := canon.Object{}
	for set, entries := range sets {
		a := canon.Array{}
		for _, e := range entries {
			a = append(a, e.ToCanon())
		}
		o[set] = a
	}
	return canon.Object{"sets": o}
}

// decodeSets is the sets body holds, and whether it is one whole.
func decodeSets(body canon.Object) (map[string][]plugin.Entry, bool) {
	o, ok := body["sets"].(canon.Object)
	if !ok {
		return nil, false
	}
	out := map[string][]plugin.Entry{}
	for set, v := range o {
		a, ok := v.(canon.Array)
		if !ok {
			return nil, false
		}
		entries := []plugin.Entry{}
		for _, ev := range a {
			var e plugin.Entry
			if err := e.FromCanon(ev); err != nil {
				return nil, false
			}
			entries = append(entries, e)
		}
		out[set] = entries
	}
	return out, true
}

func canonStrs(ss []string) canon.Array {
	a := canon.Array{}
	for _, s := range ss {
		a = append(a, canon.String(s))
	}
	return a
}

func str(v canon.Value) (string, bool) {
	s, ok := v.(canon.String)
	return string(s), ok
}

func strList(v canon.Value) ([]string, bool) {
	a, ok := v.(canon.Array)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, e := range a {
		s, ok := str(e)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}
