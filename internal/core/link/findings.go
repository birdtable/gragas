package link

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// Facts is what the link's findings in a rulebook's check are made from
// (S14, S8, S7). The caller reads every part through the ports and the
// plugins; Findings reads no port and no clock, so the same facts give the
// same findings. Nothing here names a tool: each tool's name comes from the
// book, the plugins or the files read.
type Facts struct {
	// Book is the rulebook, read with no finding.
	Book model.Book
	// Conflicts are the book's entry conflicts, open and resolved.
	Conflicts []model.Conflict
	// Coverage is the book's coverage both ways, standing derived over the
	// conflicts.
	Coverage model.Coverage
	// Today is the date the zero-by dates are held to, as YYYY-MM-DD.
	Today string
	// Unserved are the bound tools no installed plugin serves, less those the
	// identity lists as hand-written.
	Unserved []string
	// UnservedTargets are the targets a rule binds a served tool at and its
	// plugin does not serve.
	UnservedTargets []UnservedTarget
	// OutOfRange are the bound tools whose plugin does not serve the version
	// the tested set names.
	OutOfRange []Range
	// Stale are the committed preset files that are not what the book
	// generates.
	Stale []StalePreset
	// Refused are the entries a plugin refused to write, one for each plugin
	// that refused.
	Refused []PluginRefusal
	// Lists are the upstream lists that name the tool version they were read
	// from, by tool.
	Lists map[string]model.Upstream
}

// Range is a tool whose chosen plugin serves Served, a tool version range,
// and the tested set names Tested, outside it.
type Range struct {
	Tool, Tested, Served string
}

// StalePreset is a preset file below the root that differs from what the
// book generates; First says where, as the preset check says it.
type StalePreset struct {
	Tool, Path, First string
	// Unwanted: the rulebook keeps no generated preset, and this one is there
	Unwanted bool
}

// Findings are the link's findings in a rulebook's check, in the order of
// model.LinkKinds and of one kind in the order of the facts: an open entry
// conflict, a must or should rule planned past its zero-by, an upstream entry
// no rule explains, a binding to a tool, or at a target, no plugin serves, a bound tool whose
// tested version its plugin does not serve, and a committed preset that is
// not what the book generates. Each names the rule it concerns, where there
// is one, and offers its plan's command line as the fix.
func Findings(f Facts) []model.GateFinding {
	return slices.Concat(conflictFindings(f.Conflicts), zeroByFindings(f.Book, f.Coverage, f.Today),
		unmappedFindings(f.Coverage), noAdapterFindings(f.Book, f.Unserved), noTargetFindings(f.UnservedTargets),
		rangeFindings(f.Book, f.OutOfRange), presetFindings(f.Stale), refusedFindings(f.Refused),
		oldListFindings(f.Book, f.Coverage.Dir, f.Lists))
}

// oldListFindings are the upstream lists read from a tool version older than
// the newest the tested set names for the tool: a rule the tool has added since
// is not in them. A list that names no version, and a tool the set does not
// name, give none.
func oldListFindings(b model.Book, dir string, lists map[string]model.Upstream) []model.GateFinding {
	if b.Identity.Tested == nil {
		return nil
	}
	var out []model.GateFinding
	for _, tool := range canon.SortedKeys(lists) {
		read, newest := lists[tool].ToolVersion, ""
		for _, v := range b.Identity.Tested.Tools {
			if v.Name == tool && (newest == "" || Compare(v.Version, newest) > 0) {
				newest = v.Version
			}
		}
		if read == "" || newest == "" || Compare(read, newest) >= 0 {
			continue
		}
		file := path.Join(dir, "upstream", tool+".flat.json")
		out = append(out, gateFinding(model.GateOldList, "", file, file,
			tool+"'s upstream list was read from "+read+", older than the tested "+newest, "gragas preset --apply"))
	}
	return out
}

// gateFinding is a link finding of kind about entity, concerning rule.
func gateFinding(kind model.GateKind, rule model.RuleID, entity, file, msg, fix string) model.GateFinding {
	return model.GateFinding{Kind: kind, Rule: rule, Entity: entity, Msg: msg, Fix: fix, File: file}
}

// conflictFindings are the open conflicts, each concerning the first rule of
// its sides. A conflict a decision settles blocks nothing and is none.
func conflictFindings(cs []model.Conflict) []model.GateFinding {
	var out []model.GateFinding
	for _, c := range cs {
		if !c.Open() || len(c.Sides) == 0 {
			continue
		}
		first, e := c.Sides[0].Rule, c.Entry
		fix := "change the bindings list of " + string(first) + ", or record a decision in decisions.jsonl"
		if slices.Contains(c.Differs, model.DiffOwner) {
			fix = stateAlike(c) + ", in its rule's bindings list"
		}
		out = append(out, gateFinding(model.GateConflict, first, entityOf(e), "", openLine(c), fix))
	}
	return out
}

// entityOf names an entry as a finding and a refusal do.
func entityOf(e model.EntryRef) string {
	return "entry:" + e.Tool + " " + string(e.Target) + ": " + e.Key
}

// ConflictRefusal is what a release of version is refused over for one conflict
// of its book, open or settled: a bundle keeps the rules' statements and not
// which one a decision chose, so a project could make no preset of either.
func ConflictRefusal(c model.Conflict, version string) model.BundleRefusal {
	why := "a blocked entry: " + openLine(c)
	if !c.Open() {
		why = "a settled conflict: " + UnsaidLine(c, version)
	}
	if c.TrialNamed == "" {
		why += "; " + stateAlike(c) + ", or retire one binding"
	}
	return model.BundleRefusal{Subject: entityOf(c.Entry), Why: why}
}

// openLine is an open conflict as its finding and the release's refusal say it:
// what ships of it and, where a decision names a trial rule over an active one,
// what the owner can do.
func openLine(c model.Conflict) string {
	line := ConflictLine(c) + ", so " + whatShips(c)
	if c.TrialNamed != "" {
		id := string(c.TrialNamed)
		line += "; a decision names " + id + ", but a trial rule wins over no active rule: promote " + id + ", " + stateAlike(c) + ", or retire the active binding"
	}
	return line
}

// stateAlike is the way out of a conflict that leaves each binding: the rules
// state the entry alike. An owner is not given to both: the one that tightens
// leaves it out, and may still be the stricter one in severity.
func stateAlike(c model.Conflict) string {
	alike := slices.DeleteFunc(slices.Clone(c.Differs), func(d string) bool {
		return d == model.DiffOwner || d == model.DiffSeverity && slices.Contains(c.Differs, model.DiffOwner)
	})
	if len(alike) == len(c.Differs) {
		return "give the rules the same " + strings.Join(alike, " and ")
	}
	out := "leave the owner out of the binding that tightens"
	if len(alike) > 0 {
		out = "give the rules the same " + strings.Join(alike, " and ") + ", and " + out
	}
	return out
}

// UnsaidLine is a conflict the bundle of release version holds, as the release
// and a project's preset are each refused over it.
func UnsaidLine(c model.Conflict, version string) string {
	return ConflictLine(c) + ", and the bundle of release " + version + " does not say which of them ships"
}

// ConflictLine is one conflict as a sentence: the entry, the rules that hold
// it and what they differ in. Where the bindings name two targets, each rule is
// said with its own.
func ConflictLine(c model.Conflict) string {
	e, apart := c.Entry, slices.ContainsFunc(c.Sides, func(s model.ConflictSide) bool { return s.Target != "" })
	rules := make([]string, len(c.Sides))
	for i, s := range c.Sides {
		rules[i] = string(s.Rule)
		if apart {
			rules[i] += " at " + string(cmp.Or(s.Target, e.Target))
		}
	}
	at := e.Tool + " " + string(e.Target)
	if apart {
		at = e.Tool
	}
	return at + ": " + e.Key + " is set differently by " + strings.Join(rules, " and ") + " (" + strings.Join(c.Differs, ", ") + ")"
}

// whatShips says which bindings of an open conflict the presets hold.
func whatShips(c model.Conflict) string {
	var rules []string
	for _, s := range c.Sides {
		if s.Ships && !slices.Contains(rules, string(s.Rule)) {
			rules = append(rules, string(s.Rule))
		}
	}
	if len(rules) == 0 {
		return "neither binding ships"
	}
	return "only the statement of " + strings.Join(rules, " and ") + " ships"
}

// zeroByFindings are the must and should rules no effective binding holds
// whose zero-by date is before today. A rule with no zero-by has no date to
// pass, and none is made up for it.
func zeroByFindings(b model.Book, c model.Coverage, today string) []model.GateFinding {
	strength, warns := map[model.RuleID]model.Strength{}, map[model.RuleID]bool{}
	for _, r := range b.Rules {
		strength[r.ID], warns[r.ID] = r.Strength, onlyWarns(r)
	}
	var out []model.GateFinding
	for _, r := range c.Rules {
		s := strength[r.Rule]
		if r.Held || r.Standing != model.StandingPlanned || r.ZeroBy == "" || r.ZeroBy >= today || (s != model.Must && s != model.Should) {
			continue
		}
		why, fix := "no effective binding holds", "add a binding under bindings in the rule "+string(r.Rule)
		if warns[r.Rule] {
			why, fix = "only a warning checks", "set a binding of the rule "+string(r.Rule)+" at severity error"
		}
		out = append(out, gateFinding(model.GateZeroBy, r.Rule, string(r.Rule), "",
			string(r.Rule)+" is a "+string(s)+" rule "+why+", and its zero-by "+r.ZeroBy+" has passed", fix))
	}
	return out
}

// onlyWarns says whether r is an active must whose bindings below the last
// rung that are not off all warn.
func onlyWarns(r model.Rule) bool {
	if r.Status != model.Active || r.Strength != model.Must {
		return false
	}
	found := false
	for _, b := range r.Bindings {
		if b.Rung == model.MaxRung || b.Severity == model.SeverityOff {
			continue
		}
		if !warnsOnly(b) {
			return false
		}
		found = true
	}
	return found
}

// unmappedFindings are the upstream entries no rule explains.
func unmappedFindings(c model.Coverage) []model.GateFinding {
	var out []model.GateFinding
	for _, u := range c.Unmapped {
		out = append(out, gateFinding(model.GateUnmapped, "", u.Tool+": "+u.Entry, "",
			u.Tool+"'s upstream set holds "+u.Entry+", which no rule explains",
			"add a binding to "+u.Tool+" "+u.Entry+" under bindings in the rule that explains it"))
	}
	return out
}

// boundBy is each active or trial rule of b that binds tool below the last
// rung, in the book's order: the rules whose entries reach the tool's preset.
func boundBy(b model.Book, tool string) []model.RuleID {
	var out []model.RuleID
	for _, r := range b.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		if slices.ContainsFunc(r.Bindings, func(bd model.Binding) bool { return bd.Tool == tool && bd.Rung < model.MaxRung }) {
			out = append(out, r.ID)
		}
	}
	return out
}

// noAdapterFindings are, for each unserved tool, each rule that binds it.
func noAdapterFindings(b model.Book, unserved []string) []model.GateFinding {
	unserved = slices.Clone(unserved)
	slices.SortFunc(unserved, canon.Compare)
	var out []model.GateFinding
	for _, tool := range unserved {
		for _, id := range boundBy(b, tool) {
			out = append(out, gateFinding(model.GateNoAdapter, id, string(id), "",
				string(id)+" binds "+tool+", and no installed plugin writes a preset for it, so its entries reach no preset",
				"gragas plugin add <folder>, with a plugin of "+tool))
		}
	}
	return out
}

// noTargetFindings are each target a rule binds a tool at that the tool's
// plugin does not serve.
func noTargetFindings(us []UnservedTarget) []model.GateFinding {
	var out []model.GateFinding
	for _, u := range us {
		id, at := string(u.Rule), string(u.Target)
		out = append(out, gateFinding(model.GateNoAdapter, u.Rule, id, "",
			id+" binds "+u.Tool+" at "+at+", which its installed plugin does not serve, so its entries there reach no preset",
			"in the bindings of "+id+", name a target the plugin of "+u.Tool+" serves"))
	}
	return out
}

// rangeFindings are, for each tool out of its plugin's range, each rule that
// binds it.
func rangeFindings(b model.Book, rs []Range) []model.GateFinding {
	rs = slices.Clone(rs)
	slices.SortFunc(rs, func(x, y Range) int { return canon.Compare(x.Tool, y.Tool) })
	var out []model.GateFinding
	for _, r := range rs {
		for _, id := range boundBy(b, r.Tool) {
			out = append(out, gateFinding(model.GateOutOfRange, id, string(id), "",
				string(id)+" binds "+r.Tool+", and the tested set names "+r.Tool+" "+r.Tested+", outside the tool versions "+r.Served+" its plugin serves",
				"gragas plugin upgrade <source> <name>, to a plugin that serves "+r.Tool+" "+r.Tested))
		}
	}
	return out
}

// presetFindings are the committed preset files with a diff.
func presetFindings(stale []StalePreset) []model.GateFinding {
	stale = slices.Clone(stale)
	slices.SortFunc(stale, func(x, y StalePreset) int { return canon.Compare(x.Path, y.Path) })
	var out []model.GateFinding
	for _, s := range stale {
		says, fix := s.Path+" is not what the book generates for "+s.Tool+": "+s.First, "gragas preset --apply"
		if s.Unwanted {
			says, fix = s.Path+" is a generated preset of "+s.Tool+", and this rulebook keeps none: "+s.First, "take out "+s.Path
		}
		out = append(out, gateFinding(model.GatePreset, "", s.Path, s.Path, says, fix))
	}
	return out
}

// PluginRefusal is an entry the plugin of Tool refused to write into its preset, at
// Path of the request. Says is the plugin's own message, already escaped.
type PluginRefusal struct {
	Tool       string
	Entry      Entry
	Path, Says string
	// Listed says the plugin sent every refusal it has, so none follows this
	// one's mending. An entry with no rule is a refusal at no entry.
	Listed bool
}

// refusedFindings are each refusal, concerning the first rule of its entry. A
// plugin that sends no list answers one refusal, so its finding says others
// may follow.
func refusedFindings(rs []PluginRefusal) []model.GateFinding {
	var out []model.GateFinding
	for _, r := range rs {
		var rules []string
		for _, id := range r.Entry.Rules {
			rules = append(rules, string(id))
		}
		b := r.Entry.Binding
		var first model.RuleID
		if len(r.Entry.Rules) > 0 {
			first = r.Entry.Rules[0]
		}
		if first == "" {
			out = append(out, gateFinding(model.GateRefused, "", "preset:"+r.Tool, "",
				"the plugin of "+r.Tool+" refused its preset at "+r.Path+": "+r.Says, "gragas preset"))
			continue
		}
		says := "the plugin of " + r.Tool + " refused " + b.Key + " of " + strings.Join(rules, ", ") + " at " + r.Path + ": " + r.Says
		if !r.Listed {
			says += " (its first refusal: a call gives one, and others may follow once this one is mended)"
		}
		out = append(out, gateFinding(model.GateRefused, first, entityOf(model.EntryRef{Tool: r.Tool, Target: b.Target, Key: b.Key}), "",
			says, "mend that binding under bindings in the rule "+string(first)))
	}
	return out
}

// warnsOnly says whether the binding's tool only warns of it. A binding with no
// severity is one of a tool that has none, and does not.
func warnsOnly(b model.Binding) bool {
	return b.Severity == model.SeverityWarning || b.Severity == model.SeverityInfo
}
