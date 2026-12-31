package coreapi

import (
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// waiting is the row of the lock that holds r while what the release holds
// waits. The row's own mark of which of the two is looser is not read, since a
// hand can write it: a row passes only where the plugin ranks what is held at
// least as strict as what waits. Under an id r had before a row holds no value
// in force, and counts where it still has r at report.
func (w lockedWays) waiting(r model.Rule) []wayRound {
	waits := w.l.Records.Lock.WaitRows()
	levels := project.WaitingLevels(nil, waits, w.today)
	for _, row := range waits {
		if row.Rule != r.ID && (!slices.Contains(r.Aliases, row.Rule) ||
			!slices.ContainsFunc(levels, func(k model.PinLevel) bool { return k.For == model.LevelForRule+string(row.Rule) })) {
			continue
		}
		how := "it waits since " + row.Since
		if held := row.Held; held != nil && held.Severity != model.SeverityOff {
			as := func(s model.LockSetting) model.Binding {
				return model.Binding{Tool: row.Tool, Target: row.Target, Key: row.Key, Severity: s.Severity, Value: s.Value, Options: s.Options}
			}
			rank := w.rank(row.Tool)
			if _, against := link.Tighten(rank, as(row.Waiting), as(*held)); against == nil {
				continue
			}
			setting := model.Shown(row.Tool) + " " + model.Shown(row.Key)
			same, against := link.Tighten(rank, as(*held), as(row.Waiting))
			switch {
			case !w.asked(row.Tool):
				how = model.Shown(row.Tool) + " could not be asked, so what holds " + setting + " while it waits is not held"
			case same || against != nil:
				how = model.Shown(row.Tool) + " can't say what holds " + setting + " while it waits is as strict, so it is not held"
			}
		}
		return []wayRound{{path.Join(w.l.Folder, project.LockPath), 0, how, fmt.Sprintf("type gragas raise %s", r.ID)}}
	}
	return nil
}

// waivedRows are the rules a live row of the exemptions file waives, anywhere
// in the project, each with the latest day of one. A row under an id the rule
// had before is the rule's, under the id current gives it.
func waivedRows(repo fs.FS, today string, current func(string) string) map[model.RuleID]string {
	out := map[model.RuleID]string{}
	if data, err := fs.ReadFile(repo, project.ExemptionsFile); err == nil {
		eachLive(data, today, func(rule, until string, _ *ordered.Map) {
			id := model.RuleID(current(rule))
			out[id] = max(out[id], until)
		})
	}
	return out
}
