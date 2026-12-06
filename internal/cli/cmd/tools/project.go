package tools

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// inProject runs the project form when the working folder holds no
// rulebook.yaml of its own and a pin lies in it or above it, and says whether
// it did; the error is what the run returns.
func inProject(c *cobra.Command, s kit.Session) (bool, error) {
	ctx := c.Context()
	here, err := s.HoldsRulebook(ctx)
	if err != nil {
		return true, s.Exit(projectRefused(s, err)) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
	}
	if here {
		return false, nil
	}
	pinned, err := s.HoldsPin(ctx)
	if err != nil {
		return true, s.Exit(projectRefused(s, err)) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
	}
	if !pinned {
		return false, nil
	}
	t, err := s.ToolsProject(ctx)
	if err != nil {
		return true, s.Exit(projectRefused(s, err)) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
	}
	return true, s.Exit(kit.EndListing(s, coreapi.ProjectToolsDocument(t), projectSaid(t), projectLead(t))) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
}

// projectRefused ends the run on a project that is not ready or a folder that
// cannot be read.
func projectRefused(s kit.Session, err error) int {
	switch {
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: coreapi.ProjectNext(err, "gragas version")})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the tools could not be listed: " + err.Error()})
}

// counts are the entries of a tool's row as the command sets them apart: those
// a rule of the release explains, and those the config holds that none does.
func counts(t model.ProjectTool) (entries, unmapped int) {
	for _, o := range t.Observations {
		if o.Word == model.ObservedUnmapped {
			unmapped++
		} else {
			entries++
		}
	}
	return entries, unmapped
}

// projectSaid is the sentence beside the closing word.
func projectSaid(t model.ProjectTools) string {
	entries, unmapped := 0, 0
	for _, r := range t.Tools {
		e, u := counts(r)
		entries, unmapped = entries+e, unmapped+u
	}
	return fmt.Sprintf("%s, %s, %s unmapped, against release %s", model.Plural(len(t.Tools), "tool"), model.Plural(entries, "entry"), model.Plural(unmapped, "entry"), t.Release)
}

// projectLead is the listing above the closing word: for each tool its config
// files, then its entries as a table, then the entries no rule explains.
func projectLead(t model.ProjectTools) []model.Block {
	if len(t.Tools) == 0 {
		return []model.Block{model.Note{Text: "the release binds no tool"}}
	}
	var out []model.Block
	for _, r := range t.Tools {
		out = append(out, model.Heading{Text: projectHeading(r)})
		if r.Unknown != "" {
			out = append(out, model.Note{Text: "the config was not read: " + r.Unknown})
			continue
		}
		tbl := model.Table{Columns: []model.Column{{Title: "entry", Priority: 9}, {Title: "observed", Priority: 9}, {Title: "held by", Priority: 8}}}
		var unmapped []model.Block
		for _, o := range r.Observations {
			if o.Word == model.ObservedUnmapped {
				unmapped = append(unmapped, model.Note{Text: o.Key + ": " + o.Text})
				continue
			}
			w := string(o.Word)
			if w == "" {
				w = "-"
			}
			tbl.Rows = append(tbl.Rows, []string{string(o.Target) + ": " + o.Key, w, joined(o.Rules)})
		}
		if len(tbl.Rows) > 0 {
			out = append(out, tbl)
		}
		out = append(out, unmapped...)
	}
	return out
}

// projectHeading is the line over one tool: its name and the config files it
// is read from.
func projectHeading(r model.ProjectTool) string {
	if len(r.Files) == 0 {
		return r.Tool + ", no config file"
	}
	return r.Tool + ", config " + strings.Join(r.Files, ", ")
}

// joined is the rules' ids, comma separated.
func joined(rs []model.RuleID) string {
	if len(rs) == 0 {
		return "-"
	}
	ids := make([]string, len(rs))
	for i, r := range rs {
		ids[i] = string(r)
	}
	return strings.Join(ids, ", ")
}
