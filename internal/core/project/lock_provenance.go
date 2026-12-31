package project

import "github.com/birdtable/gragas/internal/model"

// provenanceFault is what is wrong with the provenance of the lock l, or no
// fault, as for a lock that holds none: two releases named whole, the one moved
// to being the one the lock holds, a day, and a map as the move has one. An
// upgrade stays in one rulebook and names no map; a switch names the one of its
// two rulebooks that published the map it read, or PresetDiff.
func provenanceFault(l model.LockRulebook) fault {
	p := l.Provenance
	if p == nil {
		return fault{}
	}
	for _, r := range []struct {
		name string
		is   model.LockRelease
	}{{"from", p.From}, {"to", p.To}} {
		switch {
		case r.is.Release == "":
			return faultf("provenance: %s names no rulebook", r.name)
		case !lockVersion.MatchString(r.is.Version):
			return faultf("provenance: %s has the version %q, which is not a semantic version written whole with no v", r.name, plainWord(r.is.Version))
		}
	}
	switched := p.From.Release != p.To.Release
	switch {
	case p.To != model.LockRelease{Release: l.Release, Version: l.Version}:
		return faultf("provenance: to is %s %s, and the lock holds %s %s: it is the move that made this lock, or is left out", plainWord(p.To.Release), plainWord(p.To.Version), plainWord(l.Release), plainWord(l.Version))
	case p.From == p.To:
		return faultf("provenance: from and to are both %s %s, which is no move", plainWord(p.To.Release), plainWord(p.To.Version))
	case !isDate(p.On):
		return faultf("provenance: on is %q, not a day written YYYY-MM-DD", plainWord(p.On))
	case !switched && p.Map != "":
		return faultf("provenance: map is %q, and an upgrade reads none: write \"\"", plainWord(p.Map))
	case switched && p.Map != PresetDiff && p.Map != p.From.Release && p.Map != p.To.Release:
		return faultf("provenance: map is %q: name the rulebook that published the rule map, %s or %s, or write %q for none", plainWord(p.Map), plainWord(p.From.Release), plainWord(p.To.Release), PresetDiff)
	}
	return fault{}
}
