package project

// The checks a switch loses, quiets and gains (S28). Each side of the move is
// read as check reads it, folder by folder: the scopes of the packages, the
// lines of take, of skip and of level, and the own rules that replace a rule.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// SwitchUnit is the pin's folder or a package, from the repository's root, and
// its scope.
type SwitchUnit struct {
	Dir   string
	Scope Scope
}

// SwitchReading is what check reads the project by on one side of a switch,
// beside the pin's own lines of skip: its units, the take of its pins and the
// lines of skip the packages' pins add, lifts among them.
type SwitchReading struct {
	Units []SwitchUnit
	Take  []model.Take
	Skips []model.Skip
}

// ReadingOf is the take and the packages' lines of skip that check reads l by
// with the packages' pins and the rules of one side.
func ReadingOf(l Loaded, pins []PackagePin, rules []model.Rule) SwitchReading {
	all := l.WithPackages(pins).Pin
	return SwitchReading{Take: TakeOf(all, rules),
		Skips: slices.DeleteFunc(all.Skips, func(k model.Skip) bool { return k.Package == "" })}
}

// switchSide is one side of a switch: its rules by the ids the project writes,
// and its lines of skip as written and as check reads them.
type switchSide struct {
	in           SwitchInput
	rules        ruleIndex
	take         []model.Take
	units        []SwitchUnit
	skips, lines []model.Skip
}

func (in SwitchInput) side(rules []model.Rule, skips []model.Skip, read SwitchReading) switchSide {
	skips = slices.Concat(skips, read.Skips)
	return switchSide{in: in, rules: indexRules(rules), take: read.Take, units: read.Units,
		skips: skips, lines: LineSkips(read.Take, skips, rules)}
}

// checked says whether the status of a rule is one that check runs it at: an
// active rule or one on trial.
func checked(s model.Status) bool { return s == model.Active || s == model.Trial }

// off says why r is no check in the folder at, a path from the project's
// folder, "" where it is one.
func (s switchSide) off(r model.Rule, at string) string {
	if !checked(r.Status) {
		return "is " + string(r.Status)
	}
	for _, o := range s.in.OwnRules {
		if o.Status == model.Active && o.Replaces != nil && (o.Replaces.Rule == r.ID || slices.Contains(r.Aliases, o.Replaces.Rule)) {
			return "is replaced by " + string(o.ID)
		}
	}
	full := rooted(path.Join(s.in.Folder, at))
	unit, scoped := s.unit(full)
	read := unit.Under(s.in.Folder, s.take, s.lines, s.in.Day)
	var l lines
	v := InScope
	if scoped {
		a := read.Applies(r)
		v, l = a.Verdict, a.lines
	} else {
		l = read.linesOf(r)
	}
	if v == InScope {
		v, _ = l.at(full)
	}
	switch v {
	case InScope:
		return ""
	case LeftOut:
		return "is left out by the skip of " + s.skipNamed(r, at)
	case NotTaken:
		return "is not taken"
	case Exempt:
		return "is exempt"
	default:
		return "does not apply"
	}
}

// unit is the scope of the deepest unit that holds the path full, from the
// repository's root.
func (s switchSide) unit(full string) (Scope, bool) {
	var out Scope
	depth := -1
	for _, u := range s.units {
		if dir := rooted(u.Dir); within(dir, full) && len(dir) > depth {
			out, depth = u.Scope, len(dir)
		}
	}
	return out, depth >= 0
}

// skipNamed is what the first line of skips that covers r at at names.
func (s switchSide) skipNamed(r model.Rule, at string) string {
	for _, k := range s.skips {
		if _, ok := bearsOn(r, k.Rule, k.Subject); !ok {
			continue
		}
		if len(k.In) > 0 && !slices.ContainsFunc(k.In, func(d string) bool { return within(rooted(d), at) }) {
			continue
		}
		if k.Rule != "" {
			return k.Rule
		}
		return "subject " + k.Subject
	}
	return string(r.ID)
}

// rooted is p with the root written "".
func rooted(p string) string {
	if p = path.Join(p); p == "." {
		return ""
	}
	return p
}

// within says whether p is dir or lies in it.
func within(dir, p string) bool { return dir == "" || p == dir || strings.HasPrefix(p, dir+"/") }

// switchPlaces are the folders of the project the two sides may differ in: the
// root, each package, and each folder a line of take, skip or level names.
func switchPlaces(in SwitchInput, was, is switchSide) []string {
	out := []string{""}
	for _, u := range slices.Concat(was.units, is.units) {
		dir, folder := rooted(u.Dir), rooted(in.Folder)
		if within(folder, dir) {
			out = append(out, strings.TrimPrefix(strings.TrimPrefix(dir, folder), "/"))
		}
	}
	var named [][]string
	for _, k := range slices.Concat(was.take, is.take) {
		named = append(named, k.In)
	}
	for _, k := range slices.Concat(was.skips, is.skips) {
		named = append(named, k.In)
	}
	for _, k := range in.Levels {
		named = append(named, k.In)
	}
	for _, d := range slices.Concat(named...) {
		out = append(out, rooted(d))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// parted are the folders among at where r is no check, those where it is one,
// and why it is none.
func (s switchSide) parted(r model.Rule, at []string) (gone, kept []string, why string) {
	for _, p := range at {
		if w := s.off(r, p); w != "" {
			gone, why = append(gone, p), w
		} else {
			kept = append(kept, p)
		}
	}
	return gone, kept, why
}

// switchChecks are the checks in force that the switch loses, quiets and gains.
func switchChecks(in SwitchInput, rows map[model.RuleID]switchRow, moves SwitchMoves) []string {
	before := in.Before
	if before == nil {
		before = in.From.Rules
	}
	was := in.side(PairedWhere(model.Book{Rules: before}, in.Pinned).Rules, in.Skips, in.Was)
	is := in.side(PairedWhere(model.Book{Rules: in.joined()}, moves.Pairs).Rules, rekeyedSkips(in.Skips, moves.Skips), in.Is)
	places := switchPlaces(in, was, is)
	var lost, quieter []string
	held := map[model.RuleID]bool{}
	for _, r := range in.From.Rules {
		old := was.rules.find(model.RuleID(in.writtenAs(r.ID)))
		if old == nil {
			continue
		}
		at := slices.DeleteFunc(slices.Clone(places), func(p string) bool { return was.off(*old, p) != "" })
		if len(at) == 0 {
			continue
		}
		row := switchRowOf(rows, r.ID)
		if row.arrived == "" {
			lost = append(lost, "lost: "+string(r.ID)+", which no rule of "+in.To.name()+" takes")
			continue
		}
		to := in.as(row.arrived)
		now := is.rules.find(to)
		if now == nil {
			continue
		}
		gone, kept, why := is.parted(*now, at)
		if len(gone) > 0 {
			lost = append(lost, "lost"+someFolders(gone, at)+": "+string(r.ID)+", as "+string(to)+" "+why)
		}
		if len(kept) == 0 {
			continue
		}
		held[row.arrived] = true
		if line := in.quieterLine(*old, *now, r.ID, to, kept, at); line != "" {
			quieter = append(quieter, line)
		}
	}
	return append(append(lost, quieter...), switchGained(in, is, places, held)...)
}

// switchGained are the lines for the checks of the release arrived at that
// none of the one left held.
func switchGained(in SwitchInput, is switchSide, places []string, held map[model.RuleID]bool) []string {
	var out []string
	for _, r := range in.To.Rules {
		now := is.rules.find(in.as(r.ID))
		if held[r.ID] || now == nil {
			continue
		}
		if slices.ContainsFunc(places, func(p string) bool { return is.off(*now, p) == "" }) {
			out = append(out, "gained: "+string(r.ID))
		}
	}
	return out
}

// writtenAs is the id the project writes the rule id of the release left by.
func (in SwitchInput) writtenAs(id model.RuleID) string {
	if in.Names != nil {
		return in.Names[id]
	}
	return string(id)
}

// someFolders names the folders some of all, and nothing where they are all of
// them.
func someFolders(some, all []string) string {
	if len(some) == len(all) {
		return ""
	}
	said := slices.Clone(some)
	for i, p := range said {
		if p == "" {
			said[i] = "the project's root"
		}
	}
	return " in " + strings.Join(said, ", ")
}

// loudness is how loud the project has r in the folder at, "" for as loud as
// the release has it.
func (in SwitchInput) loudness(r model.Rule, at string) model.Loudness {
	if k, ok := LevelAt(in.Levels, r, in.Day, at); ok {
		return k.Is
	}
	return ""
}

// quieterLine says in which of the folders kept now, written to, is at a lower
// level than was, the rule left, and "" where it is in none.
func (in SwitchInput) quieterLine(was, now model.Rule, left, to model.RuleID, kept, all []string) string {
	lower := slices.DeleteFunc(slices.Clone(kept), func(p string) bool {
		return in.loudness(now, p).Rank() >= in.loudness(was, p).Rank()
	})
	if len(lower) == 0 {
		return ""
	}
	said := string(in.loudness(was, lower[0]))
	if said == "" {
		said = "the release's own level"
	}
	return "quieter" + someFolders(lower, all) + ": " + string(left) + " was at " + said + ", and " + string(to) + " is at " + string(in.loudness(now, lower[0]))
}
