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

// guarded resolves the settings of the call, runs q on rb, closes rb, and
// holds the answer to the size guard.
func guarded(ctx context.Context, rb port.Rulebook, own fs.FS, q model.QueryAsk, name string, files []string) (model.QueryAnswer, error) {
	settings, findings, err := settingsOf(ctx, rb, own, q.Flags)
	if err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	rows, err := selected(ctx, rb, q, name, files)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	if q.Offset > len(rows.Rows) {
		return model.QueryAnswer{}, pastAnswer(q.Offset, len(rows.Rows))
	}
	a := model.QueryAnswer{Findings: findings}
	a.Rows, a.Cut = asking.Guard(rows, q.Offset, settings.SizeGuard.Value)
	return a, nil
}

// holdNext marks a cut whose next command would hold a listed name: the
// command repeats what was typed, and one with a name hidden would not run.
func holdNext(names *format.Names, q model.QueryAsk, cut *model.QueryCut) {
	if names == nil || cut == nil {
		return
	}
	cut.NextHidden = holdsName(names, q)
}

// holdsName says whether what was typed of q holds a listed name.
func holdsName(names *format.Names, q model.QueryAsk) bool {
	typed := append([]string{q.SQL}, q.Files...)
	for _, v := range q.Params {
		typed = append(typed, v.Name+"="+v.Value)
	}
	return slices.ContainsFunc(typed, func(s string) bool { return names.Mask(s) != s })
}

// settingsOf is SettingsInForce, a value that cannot be held being the
// query's refusal.
func settingsOf(ctx context.Context, rb port.Rulebook, own fs.FS, flags map[string]int) (model.Settings, []model.Finding, error) {
	settings, findings, err := SettingsInForce(ctx, rb, own, flags)
	if refused, ok := errors.AsType[*settingRefused](err); ok {
		err = &QueryRefused{Err: err, Msg: refused.Msg}
	}
	return settings, findings, err
}

// pastAnswer is the usage of an offset past the rows the answer has.
func pastAnswer(offset, rows int) error {
	return &QueryUsage{Msg: fmt.Sprintf("--offset %d is past the answer, which has %s", offset, model.Plural(rows, "row"))}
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
