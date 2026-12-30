package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namedAsk is a query as it runs: what was asked, the name of the saved query
// it is, if one, and its paths as the project has them.
type namedAsk struct {
	q     model.QueryAsk
	name  string
	files []string
	names *format.Names
}

// guarded resolves the settings of the call, runs q on rb, has judge say what
// the answer leaves open, and holds the rows of an answer to the size guard. A
// refused answer has no rows, so it has no cut. judge is nil where there is no
// project to judge by.
func guarded(ctx context.Context, rb port.Rulebook, own fs.FS, in namedAsk, judge func(model.QueryAnswer) (model.QueryAnswer, error)) (model.QueryAnswer, error) {
	q := in.q
	settings, findings, err := settingsOf(ctx, rb, own, q.Flags, in.names)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	a := model.QueryAnswer{Findings: findings}
	if a.Rows, err = selected(ctx, rb, q, in.name, in.files); err != nil {
		return model.QueryAnswer{}, err
	}
	if judge != nil {
		if a, err = judge(a); err != nil || a.Refused != "" {
			return a, err
		}
	}
	if q.Offset > len(a.Rows.Rows) {
		return model.QueryAnswer{}, pastAnswer(q.Offset, len(a.Rows.Rows))
	}
	// what a hook prints is whole only once the answer is, so it is held last
	if q.Printed != nil {
		a.Guard = settings.SizeGuard.Value
		return a, nil
	}
	a.Rows, a.Cut = asking.Guard(a.Rows, q.Offset, settings.SizeGuard.Value)
	return a, nil
}

// heldAnswer is a, its listed names hidden, with the rows a hook asked for held to
// the guard by all it prints, and a cut's next command marked where it cannot
// be written.
func heldAnswer(names *format.Names, q model.QueryAsk, a model.QueryAnswer, folder string) model.QueryAnswer {
	a = maskAnswer(names, a)
	if q.Printed != nil && a.Rules == nil && a.Refused == "" && a.Guard > 0 {
		a.Rows, a.Cut = asking.GuardPrinted(a.Rows, q.Offset, a.Guard, func(rows model.StoreRows, cut *model.QueryCut) int {
			page := a
			page.Rows, page.Cut = rows, cut
			holdNext(names, q, cut, folder)
			return answer.Estimate(q.Printed(page))
		})
	}
	holdNext(names, q, a.Cut, folder)
	return a
}

// holdNext marks a cut whose next command would hold a listed name or a login:
// the command repeats what was typed, and one with either hidden would not run.
func holdNext(names *format.Names, q model.QueryAsk, cut *model.QueryCut, folder string) {
	if cut == nil {
		return
	}
	cut.NextHidden = nextHidden(names, q, folder)
}

// nextHidden says whether the command of the next rows of q cannot be written.
// folder is the --try-rulebook folder it names, "" without one.
func nextHidden(names *format.Names, q model.QueryAsk, folder string) bool {
	return typedLogin(q) || textLogin(folder) || names != nil && holdsName(names, q, folder)
}

// holdsName says whether what was typed of q, or the tried folder, holds a
// listed name.
func holdsName(names *format.Names, q model.QueryAsk, folder string) bool {
	typed := append([]string{q.SQL, folder}, q.Files...)
	for _, v := range q.Params {
		typed = append(typed, v.Name+"="+v.Value)
	}
	return slices.ContainsFunc(typed, func(s string) bool { return names.Mask(s) != s })
}

// settingsOf is SettingsInForce, a value that cannot be held being the
// query's refusal.
func settingsOf(ctx context.Context, rb port.Rulebook, own fs.FS, flags map[string]int, names *format.Names) (model.Settings, []model.Finding, error) {
	settings, findings, err := settingsInForce(ctx, rb, own, flags, memberSay(names))
	if refused, ok := errors.AsType[*settingRefused](err); ok {
		err = &model.QueryRefused{Err: err, Msg: refused.Msg}
	}
	return settings, findings, err
}

// pastAnswer is the usage of an offset past the rows the answer has.
func pastAnswer(offset, rows int) error {
	return &model.QueryUsage{Msg: fmt.Sprintf("--offset %d is past the answer, which has %s", offset, model.Plural(rows, "row"))}
}

// maskQueryErr is err with each login and each name of the list hidden, also in
// the words of a refusal, which a command prints by themselves: the engine's
// can quote a row. An error with nothing to hide is handed back as it is.
func maskQueryErr(names *format.Names, err error) error {
	if usage, ok := errors.AsType[*model.QueryUsage](err); ok {
		if msg, hid := saidHiding(names, usage.Msg); hid {
			return &model.QueryUsage{Msg: msg}
		}
	}
	if refused, ok := errors.AsType[*model.QueryRefused](err); ok {
		msg, hid := saidHiding(names, refused.Msg)
		cause := maskErr(names, refused.Err)
		if _, hidCause := errors.AsType[*maskedError](cause); hid || hidCause {
			return &model.QueryRefused{Msg: msg, Err: cause}
		}
	}
	return maskErr(names, err)
}
