package project

// The bodies of the explain index and the config cache as canon values, and
// back. A decode is strict: a member of the wrong type, or one missing, makes
// the whole body not ok, so the file is rebuilt and never half read.

import (
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// encodeIndex is idx as the explain file's body.
func encodeIndex(idx Index) canon.Object {
	ms := canon.Array{}
	for _, m := range idx.Manifests {
		ms = append(ms, canon.Object{"path": canon.String(m.Path), "digest": canon.String(m.Digest)})
	}
	rows := canon.Array{}
	for _, r := range idx.Rows {
		rows = append(rows, canon.Object{
			"id": canon.String(r.ID), "aliases": canonStrs(r.Aliases), "entries": canonStrs(r.Entries),
			"statement": canon.String(r.Statement), "standing": canon.String(r.Standing), "scope": canonStrs(r.Scope),
		})
	}
	return canon.Object{"lock": canon.String(idx.Lock), "book": canon.String(idx.Book), "manifests": ms, "rows": rows}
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
	ms, ok := body["manifests"].(canon.Array)
	if !ok {
		return Index{}, false
	}
	for _, v := range ms {
		o, ok := v.(canon.Object)
		if !ok {
			return Index{}, false
		}
		p, ok1 := str(o["path"])
		d, ok2 := str(o["digest"])
		if !ok1 || !ok2 {
			return Index{}, false
		}
		idx.Manifests = append(idx.Manifests, ManifestDigest{Path: p, Digest: d})
	}
	rows, ok := body["rows"].(canon.Array)
	if !ok {
		return Index{}, false
	}
	for _, v := range rows {
		r, ok := decodeRow(v)
		if !ok {
			return Index{}, false
		}
		idx.Rows = append(idx.Rows, r)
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
	oks := make([]bool, 6)
	r.ID, oks[0] = str(o["id"])
	r.Statement, oks[1] = str(o["statement"])
	r.Standing, oks[2] = str(o["standing"])
	r.Aliases, oks[3] = strList(o["aliases"])
	r.Entries, oks[4] = strList(o["entries"])
	r.Scope, oks[5] = strList(o["scope"])
	for _, ok := range oks {
		if !ok {
			return IndexRow{}, false
		}
	}
	return r, true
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
