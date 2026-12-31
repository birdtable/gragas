package root

import (
	"context"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Baseline plans the record of the findings the report req names holds, in the
// project around the working folder, through the one form every plan ends in;
// with check it writes nothing and ends on findings where the report holds
// more than the record. The words live in internal/cli/cmd/baseline.
func (k kitSession) Baseline(ctx context.Context, cmd kit.Cmd, req model.CountReport, check bool) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("baseline was run with %T, not a cobra command", cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	report := req.Name
	if !filepath.IsAbs(report) {
		report = filepath.Join(string(here), report)
	}
	dir, name := filepath.Split(filepath.Clean(report))
	req.Dir, req.Name = filepath.ToSlash(filepath.Clean(dir)), name
	at := coreapi.LedgerAsk{Start: string(here), PinFile: pinPath, Project: k.projectAsk(string(here))}
	if check {
		return k.checkBaseline(ctx, c, at, req)
	}
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, []string{report}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, c.Name())
		if err != nil {
			return nil, nil, err
		}
		return coreapi.Baseline(ctx, w, ask, at, req)
	})
}

// checkBaseline says what the report holds against the record.
func (k kitSession) checkBaseline(ctx context.Context, c *cobra.Command, at coreapi.LedgerAsk, req model.CountReport) int {
	s := k.s
	w := s.p.World
	history, err := s.p.History(c.Name())
	if err == nil {
		w.History = history
		w, err = s.withRemote(w, c.Name())
	}
	if err != nil {
		return s.end(ending{word: model.NotReady, what: err.Error(), steps: model.StepsOf(err)})
	}
	made, grown, refusal, err := coreapi.CheckBaseline(ctx, w, c.Name(), at, req)
	if refusal != nil || err != nil {
		return s.notPlanned(c, refusal, err)
	}
	mask, unread := coreapi.MaskWords(w.Owned, s.p.Config.NamesFile)
	if unread != nil {
		return s.end(ending{word: model.NotReady, what: unread.Error()})
	}
	s.data = coreapi.PlanDocument(made, mask)
	var lines []string
	for _, section := range made.Sections {
		if section.Shown != nil {
			section = *section.Shown
		}
		lines = append(lines, section.Title)
		for _, line := range section.Lines {
			lines = append(lines, "  "+line)
		}
	}
	s.sayReport(lines...)
	if grown {
		return s.end(ending{word: model.Findings, what: "the report holds more findings than recorded"})
	}
	return s.end(ending{word: model.Done, what: "no more findings than recorded"})
}
