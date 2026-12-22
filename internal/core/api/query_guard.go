package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// guarded resolves the settings of the call, runs q on rb, has judge say what
// the answer leaves open, and holds the rows of an answer to the size guard. A
// refused answer has no rows, so it has no cut. judge is nil where there is no
// project to judge by.
func guarded(ctx context.Context, rb port.Rulebook, own fs.FS, q model.QueryAsk, name string, files []string, judge func(model.QueryAnswer) (model.QueryAnswer, error)) (model.QueryAnswer, error) {
	settings, findings, err := SettingsInForce(ctx, rb, own, q.Flags)
	if err != nil {
		if refused, ok := errors.AsType[*settingRefused](err); ok {
			err = &QueryRefused{Err: err, Msg: refused.Msg}
		}
		return model.QueryAnswer{}, err
	}
	a := model.QueryAnswer{Findings: findings}
	if a.Rows, err = selected(ctx, rb, q, name, files); err != nil {
		return model.QueryAnswer{}, err
	}
	if judge != nil {
		if a, err = judge(a); err != nil || a.Refused != "" {
			return a, err
		}
	}
	if q.Offset > len(a.Rows.Rows) {
		return model.QueryAnswer{}, &QueryUsage{Msg: fmt.Sprintf("--offset %d is past the answer, which has %s", q.Offset, model.Plural(len(a.Rows.Rows), "row"))}
	}
	a.Rows, a.Cut = asking.Guard(a.Rows, q.Offset, settings.SizeGuard.Value)
	return a, nil
}

// holdNext marks a cut whose next command would hold a listed name: the
// command repeats what was typed, and one with a name hidden would not run.
func holdNext(names *format.Names, q model.QueryAsk, cut *model.QueryCut) {
	if names == nil || cut == nil {
		return
	}
	typed := append([]string{q.SQL}, q.Files...)
	for _, v := range q.Params {
		typed = append(typed, v.Name+"="+v.Value)
	}
	cut.NextHidden = slices.ContainsFunc(typed, func(s string) bool { return names.Mask(s) != s })
}

// maskQueryErr is err with each name of the list hidden, also in the words of a
// refusal, which a command prints by themselves: the engine's can quote a row.
func maskQueryErr(names *format.Names, err error) error {
	if usage, ok := errors.AsType[*QueryUsage](err); ok && names != nil {
		return &QueryUsage{Msg: names.Mask(usage.Msg)}
	}
	if refused, ok := errors.AsType[*QueryRefused](err); ok && names != nil {
		return &QueryRefused{Msg: names.Mask(refused.Msg), Err: maskErr(names, refused.Err)}
	}
	return maskErr(names, err)
}
