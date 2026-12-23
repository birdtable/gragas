package proof

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Switched answers the config set of j with the options named switched off,
// written as the job's own config was. The names are of j.Switches and of the
// binding being judged.
type Switched func(ctx context.Context, j Job, off []string) ([]model.File, error)

// What a binding's fail says of itself. Each is gragas's own words, with
// option names and finding codes alone.
const (
	whyNothing    = "the bad example drew nothing"
	whyGood       = "the good example drew "
	whyElsewhere  = "found under %s, not tied to the option"
	whyNotBool    = "found under %s, and not provable by switching the option off"
	whyWith       = "not told apart from "
	whyMany       = "not told apart, by more than one option"
	whyAnother    = "another fault stays: "
	mostCodes     = 3
	mostNameRunes = 64
)

// name is what a why may hold of a key: a code or an option's name, and
// nothing that could be a line a tool said.
var name = regexp.MustCompile(`^[A-Za-z0-9_@/.:-]+$`)

// codesAt is the keys found at the path of p's pair, each once, in order.
func codesAt(fs []found, p placed) []string {
	var out []string
	for _, f := range fs {
		at := p.c.Binding.PairPath
		if f.path == at || p.c.Pair.Tree() && strings.HasPrefix(f.path, at+"/") {
			out = append(out, f.key)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// said is codes as a why holds them: the first few that are names.
func said(codes []string) string {
	var out []string
	for _, c := range codes {
		if len(c) <= mostNameRunes && name.MatchString(c) {
			out = append(out, c)
		}
	}
	switch {
	case len(out) == 0:
		return "another code"
	case len(out) > mostCodes:
		return strings.Join(out[:mostCodes], ", ") + " and more"
	}
	return strings.Join(out, ", ")
}

// settled is the verdicts of a batch, each fail that its findings cannot tie
// to the binding asked again with the option off.
func settled(ctx context.Context, ports port.Ports, req Request, j Job, batch []placed, got sides) ([]verdict, error) {
	out := got.verdicts(batch)
	for k, p := range batch {
		if out[k].truth != model.TruthFail {
			continue
		}
		v, err := again(ctx, ports, req, j, p, got)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

// again is the verdict on a case that judge failed. A tool that reports under
// its own codes never carries an option's name, so where the bad example drew
// codes and the good one none, the bad example is run with the option off: a
// clean one is what the option alone found. Where it is not clean, one other
// option is switched off with it, one at a time, so a pass is never given to
// an option that cannot be told apart from another.
func again(ctx context.Context, ports port.Ports, req Request, j Job, p placed, got sides) (verdict, error) {
	b := p.c.Binding
	fail := func(why string) (verdict, error) { return verdict{truth: model.TruthFail, why: why}, nil }
	good, bad := codesAt(got.good, p), codesAt(got.bad, p)
	switch {
	case len(good) > 0:
		return fail(whyGood + said(good))
	case len(bad) == 0:
		return fail(whyNothing)
	case req.Switched == nil || len(j.Switches) == 0 || slices.Contains(bad, b.Key):
		return fail("")
	}
	if on, ok := b.Value.(bool); !ok || !on {
		return fail(strings.Replace(whyNotBool, "%s", said(bad), 1))
	}
	left, why, err := without(ctx, ports, req, j, p, []string{b.Key})
	// A config with one option off may be refused, where another depends on it:
	// the others are still tried, and the refusal stands only when none clears.
	refused := err
	switch {
	case err != nil && !errors.Is(err, ErrOutput):
		return verdict{}, err
	case why != "":
		return verdict{truth: model.TruthNotRun, reason: why}, nil
	case err == nil && len(left) == 0:
		return verdict{truth: model.TruthPass}, nil
	}
	others := 0
	for _, other := range j.Switches {
		if other == b.Key {
			continue
		}
		others++
		still, why, err := without(ctx, ports, req, j, p, []string{b.Key, other})
		switch {
		case errors.Is(err, ErrOutput):
			continue
		case err != nil:
			return verdict{}, err
		case why != "":
			return verdict{truth: model.TruthNotRun, reason: why}, nil
		case len(still) == 0:
			return fail(whyWith + said([]string{other}))
		}
	}
	switch {
	case refused != nil:
		return uncountable(req, j, p, refused)
	case !slices.Equal(left, bad):
		return fail(whyAnother + said(left))
	case others == 0:
		return fail(strings.Replace(whyElsewhere, "%s", said(bad), 1))
	}
	return fail(whyMany)
}

// without is what the bad example of p still draws with the options of off
// switched off.
func without(ctx context.Context, ports port.Ports, req Request, j Job, p placed, off []string) ([]string, model.Reason, error) {
	cfg, err := req.Switched(ctx, j, off)
	if err != nil {
		return nil, "", err
	}
	j.Config = cfg
	got, why, err := runSide(ctx, ports, req, j, []placed{p}, func(p placed) []model.File { return p.pl.Bad })
	if err != nil || why != "" {
		return nil, why, err
	}
	return codesAt(got, p), "", nil
}

// uncountable is a run with an option off that cannot be counted, as runSides
// takes one of either side; any other error ends the run.
func uncountable(req Request, j Job, p placed, err error) (verdict, error) {
	if req.Failed == nil || !errors.Is(err, ErrOutput) {
		return verdict{}, err
	}
	req.Failed(j, ofCase(p, err))
	return verdict{truth: model.TruthNotRun, reason: model.ReasonToolFailed}, nil
}
