package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// VerifySchema is the schema number of VerifyDoc.
const VerifySchema = 1

// verifyShownMost is the most runes a verify shows of one text a tool, a plugin
// or the project can have written.
const verifyShownMost = 300

// ErrVerifyBusy is a verify of a project another run is writing in.
var ErrVerifyBusy = errors.New("another gragas run is writing in this project")

// VerifyProject says of each bound rule of the project at start whether its own
// config holds it. It writes nothing below the project. Its words, and those of
// its error, are those the names list lets be shown; a list that cannot be read
// is the error before anything is judged.
func VerifyProject(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.Verify, error) {
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return model.Verify{}, err
	}
	planned, err := planVerify(ctx, p, start, pinFile, verifyAsk{ProjectAsk: ask, Say: loginsThen(names.Mask)})
	if err != nil {
		if errors.Is(err, port.ErrHeld) {
			return model.Verify{}, fmt.Errorf("%w (%w)", ErrVerifyBusy, maskedOut(err, names))
		}
		return model.Verify{}, maskedOut(err, names)
	}
	report := verifyReport(planned, planned.cells)
	if report.Claims, err = verifyClaims(ctx, p, start, pinFile, ask, loginsThen(names.Mask)); err != nil {
		return model.Verify{}, maskedOut(err, names)
	}
	return maskedVerify(report, names), nil
}

// verifyReport is the answer of a planned verify whose run came to cells.
func verifyReport(planned verifyPlanned, cells []model.Cell) model.Verify {
	out := model.Verify{Tools: []model.VerifyTool{}, Rules: verifyAnswers(planned.rules, verifyShownJobs(planned),
		verifyReasons{notReady: planned.notReady, apart: planned.apart, noPair: planned.noPair, faults: planned.faults}, cells)}
	// a tool's job may run in two parts: the lower level is the one said
	ran := map[string]model.VerifyTool{}
	for _, j := range planned.plan.Jobs {
		if was, ok := ran[j.Tool]; !ok || was.Level != model.Isolated {
			ran[j.Tool] = model.VerifyTool{Tool: j.Tool, Version: j.Version, Level: j.Level}
		}
	}
	for tool := range verifyRunTools(planned.rules) {
		switch t, ok := ran[tool]; {
		case ok:
			out.Tools = append(out.Tools, t)
		case planned.notReady[tool] != "":
			out.Tools = append(out.Tools, model.VerifyTool{Tool: tool, Why: planned.notReady[tool]})
		}
	}
	slices.SortFunc(out.Tools, func(a, b model.VerifyTool) int { return strings.Compare(a.Tool, b.Tool) })
	return out
}

// verifyShownJobs is planned's jobs with each config file named by its path in
// the repository. The jobs that were run are left as they were.
func verifyShownJobs(planned verifyPlanned) []proof.Job {
	out := slices.Clone(planned.plan.Jobs)
	for i, j := range out {
		out[i].Config = slices.Clone(j.Config)
		for k, f := range j.Config {
			out[i].Config[k].Path = planned.shown[j.Tool+"\x00"+f.Path]
		}
	}
	return out
}

// maskedVerify is v with the logins and the listed names hidden, and then cut
// and escaped, in what a tool, a plugin or the project can have written.
func maskedVerify(v model.Verify, names *format.Names) model.Verify {
	say := func(text string) string {
		return model.Shown(model.CutWords(textSaid(names, text), verifyShownMost, "..."))
	}
	for i := range v.Tools {
		t := &v.Tools[i]
		t.Tool, t.Version, t.Why = say(t.Tool), say(t.Version), say(t.Why)
	}
	for i := range v.Rules {
		r := &v.Rules[i]
		r.Rule, r.Why = model.RuleID(say(string(r.Rule))), say(r.Why)
		for k := range r.Breaks {
			b := &r.Breaks[k]
			b.Tool, b.Setting = say(b.Tool), say(b.Setting)
			var shown []string
			for _, f := range b.Files {
				shown = append(shown, say(f))
			}
			b.Files = shown
		}
	}
	for i := range v.Claims {
		c := &v.Claims[i]
		c.Rule, c.Tool, c.ToolRule, c.Why = model.RuleID(say(string(c.Rule))), say(c.Tool), say(c.ToolRule), say(c.Why)
	}
	return v
}

// verifyRunTools is the tools a verify of rules is to run: those of a binding
// no reader judges, without gragas's own judging.
func verifyRunTools(rules []model.Rule) map[string]bool {
	out := map[string]bool{}
	for _, r := range rules {
		for _, b := range r.Bindings {
			if b.Rung != model.MaxRung && b.Tool != proof.Program {
				out[b.Tool] = true
			}
		}
	}
	return out
}
