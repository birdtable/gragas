package audit

import (
	"path"
	"slices"
	"strings"
)

// Paste is what a finding of key has to be pasted, and what to do with it: the
// cmds entries of a member ("full tests", "full empty", or "pre-push build
// <system>" for one system), or a whole task where the task is not there
// ("full", "land landing"). A hook's mode has nothing to paste. Both are "" and nil
// for a key of anything else.
func (t Tiers) Paste(key string, systems []Declared) (string, []string) {
	const entry, task = "add the cmds entry below to the task", "add the task below under tasks:"
	if key == keyHookMode {
		return mendHookMode, nil
	}
	if t.Land.Task != "" && key == "land "+t.Land.Task {
		return task, t.landing()
	}
	for _, tier := range t.Tiers {
		if key == tier.Name {
			return task, t.block(tier, systems)
		}
		for _, m := range tier.Members {
			name := tier.Name + " " + m.ID
			// the count line is read by the tests member's own entry
			if key == name || key == tier.Name+" empty" && slices.Contains(m.Any, "gotestsum") {
				return entry, t.entries(m, systems)
			}
			if s, ok := strings.CutPrefix(key, name+" "); ok && m.PerSystem && slices.Contains(t.Known, s) {
				return entry, t.entries(m, []Declared{{Name: s}})
			}
		}
	}
	return "", nil
}

// block is a tier's task as its lines, as they stand under tasks:.
func (t Tiers) block(tier Tier, systems []Declared) []string {
	var entries []string
	for _, m := range tier.Members {
		entries = append(entries, t.entries(m, systems)...)
	}
	if len(entries) == 0 {
		return []string{"  " + tier.Name + ": {cmds: []}"}
	}
	out := []string{"  " + tier.Name + ":", "    cmds:"}
	for _, e := range entries {
		out = append(out, "      "+e)
	}
	return out
}

// landing is the land job's task as its lines, as it stands under tasks:.
func (t Tiers) landing() []string {
	out := []string{"  " + t.Land.Task + ":", "    cmds:"}
	for _, call := range t.Land.Calls {
		out = append(out, "      - task: "+call)
	}
	return out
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
		out = append(out, t.block(tier, systems)...)
		for _, m := range tier.Members {
			if m.Get != "" {
				got = append(got, "# to get "+m.ID+", see "+m.Get)
			}
		}
	}
	if t.Land.Task != "" {
		out = append(append(out, t.landing()...), "# a CI job runs task "+t.Land.Task+" for every change")
	}
	if len(t.Hook) > 0 && len(t.HookCalls) > 0 {
		out = append(out, "# "+t.Hook[0]+" runs: "+strings.Join(t.HookCalls, " and "),
			"# git runs it once each clone has run: git config core.hooksPath "+path.Dir(t.Hook[0])+" (the setting moves every hook)")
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
