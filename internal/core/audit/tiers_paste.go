package audit

import (
	"slices"
	"strings"
)

// Entries is the cmds entries that hold the member a finding's key names, as
// "full tests", or "pre-push build linux/arm64" for one system of systems; nil
// for a key of anything else.
func (t Tiers) Entries(key string, systems []Declared) []string {
	for _, tier := range t.Tiers {
		for _, m := range tier.Members {
			name := tier.Name + " " + m.ID
			if key == name {
				return t.entries(m, systems)
			}
			if s, ok := strings.CutPrefix(key, name+" "); ok && m.PerSystem && slices.Contains(t.Known, s) {
				return t.entries(m, []Declared{{Name: s}})
			}
		}
	}
	return nil
}

// entries is m's examples as list items, one for each declared system where the
// member is asked once a system.
func (t Tiers) entries(m Member, systems []Declared) []string {
	targets := []string{""}
	if m.PerSystem {
		var declared []string
		for _, s := range systems {
			if goos, arch, ok := strings.Cut(s.Name, "/"); ok && slices.Contains(t.Known, s.Name) {
				declared = append(declared, "GOOS="+goos+" GOARCH="+arch+" ")
			} else if slices.Contains(t.Known, s.Name) {
				declared = append(declared, "GOOS="+s.Name+" ")
			}
		}
		if len(declared) > 0 {
			targets = declared
		}
	}
	var out []string
	for _, words := range targets {
		for _, e := range m.Example {
			if rest, ok := strings.CutPrefix(e, "{cmd: "); ok {
				out = append(out, "- {cmd: "+words+rest)
				continue
			}
			out = append(out, "- "+words+e)
		}
	}
	return out
}

// FirstTaskfile is a Taskfile the table holds nothing against, as its lines:
// every tier with each member's examples, the land job's task, and in comments
// what the file alone cannot do.
func (t Tiers) FirstTaskfile(systems []Declared) []string {
	out := []string{"version: '3'", "tasks:"}
	var got []string
	for _, tier := range t.Tiers {
		var entries []string
		for _, m := range tier.Members {
			entries = append(entries, t.entries(m, systems)...)
			if m.Get != "" {
				got = append(got, "# to get "+m.ID+", see "+m.Get)
			}
		}
		if len(entries) == 0 {
			out = append(out, "  "+tier.Name+": {cmds: []}")
			continue
		}
		out = append(out, "  "+tier.Name+":", "    cmds:")
		for _, e := range entries {
			out = append(out, "      "+e)
		}
	}
	if t.Land.Task != "" {
		out = append(out, "  "+t.Land.Task+":", "    cmds:")
		for _, call := range t.Land.Calls {
			out = append(out, "      - task: "+call)
		}
		out = append(out, "# a CI job runs task "+t.Land.Task+" for every change")
	}
	if len(t.Hook) > 0 && len(t.HookCalls) > 0 {
		out = append(out, "# "+t.Hook[0]+" runs: "+strings.Join(t.HookCalls, " and "))
	}
	return append(out, got...)
}

// nearMiss says which command of cmds a person may have taken for m, and what
// counts instead; "" where none is there.
func (t *tierRun) nearMiss(m Member, cmds []command) string {
	for _, near := range m.Near {
		if !slices.ContainsFunc(cmds, func(c command) bool { return c.skip == "" && strings.Contains(" "+c.text+" ", " "+near+" ") }) {
			continue
		}
		counts := strings.Join(m.Any, " or ")
		if counts == "" {
			counts = strings.Join(m.All, " ")
		}
		return ": it runs " + near + ", which does not count; " + counts + " does"
	}
	return ""
}
