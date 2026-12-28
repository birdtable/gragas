package proof

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// Switched answers the config set of j with each boolean option named given the
// other value, written as the job's own config was. The names are of j.Switches
// and of the binding being judged.
type Switched func(ctx context.Context, j Job, flip []string) ([]model.File, error)

// What a binding's fail says of itself. Each is gragas's own words, with
// option names and finding codes alone.
const (
	whyNothing    = "the bad example drew nothing"
	whyGood       = "the good example drew "
	whyElsewhere  = "found under %s, not tied to the option"
	whyNotBool    = "found under %s, and not provable by switching the option"
	whyWith       = "not told apart from "
	whyApart      = "told apart with %s switched"
	whyMany       = "not told apart, by more than one option"
	whyBoth       = "found under %s, and the option is bound both true and false, so it is not switched"
	whyAnother    = "another fault stays: "
	mostCodes     = 3
	mostNameRunes = 64
)

// name is what a why may hold of a key: a code or an option's name, and
// nothing that could be a line a tool said.
var name = regexp.MustCompile(`^[A-Za-z0-9_@/.:-]+$`)

// atPair says whether f is at the path of p's pair.
func atPair(f found, p placed) bool {
	at := p.c.Binding.PairPath
	return f.path == at || p.c.Pair.Tree() && strings.HasPrefix(f.path, at+"/")
}

// codesAt is the keys found at the path of p's pair, each once, in order.
func codesAt(fs []found, p placed) []string {
	var out []string
	for _, f := range fs {
		if atPair(f, p) {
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
// to the binding asked again with the option switched.
func settled(ctx context.Context, ports port.Ports, req Request, j Job, batch []placed, got sides) ([]verdict, error) {
	out := got.verdicts(batch)
	for k, p := range batch {
		if out[k].truth == model.TruthFail {
			v, err := again(ctx, ports, req, j, p, got)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		if out[k].truth == model.TruthPass {
			v, err := further(ctx, ports, req, j, p, got.good)
			if err != nil {
				return nil, err
			}
			if v.truth != model.TruthPass {
				out[k] = v
			}
		}
	}
	return out, nil
}

// further runs each further bad example of a case that passed on its first, in
// a folder of its own, and judges it the same way, option switched included. The
// first one that does not pass decides the case, and an error or a fail says
// which file it was.
func further(ctx context.Context, ports port.Ports, req Request, j Job, p placed, good []found) (verdict, error) {
	for i, files := range p.pl.MoreBad {
		name := clip(req.Say, p.c.Pair.MoreBad[i].Name)
		alone := req
		if failed := req.Failed; failed != nil {
			alone.Failed = func(j Job, err error) { failed(j, fmt.Errorf("%s: %w", name, err)) }
		}
		one := p
		one.pl.Bad, one.pl.MoreBad = files, nil
		bad, why, err := runSide(ctx, ports, alone, j, []placed{one}, func(p placed) []model.File { return p.pl.Bad })
		if err != nil {
			return uncountable(alone, j, p, err)
		}
		v := judge(one.c.Binding, false, good, bad, why)
		if v.truth == model.TruthFail {
			if v, err = again(ctx, ports, alone, j, one, sides{good: good, bad: bad}); err != nil {
				return verdict{}, err
			}
		}
		switch v.truth {
		case model.TruthPass:
			continue
		case model.TruthFail:
			v.why = strings.TrimSuffix(name+": "+v.why, ": ")
			if req.Named != nil {
				req.Named(j, ofCase(p, errors.New(v.why)))
			}
		case model.TruthNotRun, model.TruthReviewed:
		}
		return v, nil
	}
	return verdict{truth: model.TruthPass}, nil
}

// again is the verdict on a case that judge failed. A tool that reports under
// its own codes never carries an option's name, so where the bad example drew
// codes and the good one none, the bad example is run with the option switched,
// true to false or false to true: a clean one is what the option alone found.
// Where it is not clean, one other option is switched with it, one at a time, so
// a pass is never given to an option that cannot be told apart from another. A
// key bound with both values has no one other value and is not switched.
func again(ctx context.Context, ports port.Ports, req Request, j Job, p placed, got sides) (verdict, error) {
	b := p.c.Binding
	fail := func(why string) (verdict, error) { return verdict{truth: model.TruthFail, why: why}, nil }
	good, bad := codesAt(got.good, p), codesAt(got.bad, p)
	switch {
	case len(good) > 0:
		return fail(whyGood + said(good))
	case len(bad) == 0:
		return fail(whyNothing)
	case slices.Contains(bad, b.Key):
		return fail("")
	case slices.Contains(j.Both, b.Key):
		return fail(strings.Replace(whyBoth, "%s", said(bad), 1))
	case req.Switched == nil || len(j.Switches) == 0:
		return fail("")
	}
	if _, ok := b.Value.(bool); !ok {
		return fail(strings.Replace(whyNotBool, "%s", said(bad), 1))
	}
	of := switching{placed: p, base: got.bad}
	left, why, err := without(ctx, ports, req, j, of, b.Key)
	// A config with one option switched may be refused, where another depends on it:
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
		still, why, err := without(ctx, ports, req, j, of, b.Key, other)
		switch {
		case errors.Is(err, ErrOutput):
			continue
		case err != nil:
			return verdict{}, err
		case why != "":
			return verdict{truth: model.TruthNotRun, reason: why}, nil
		case len(still) == 0:
			return apart(ctx, ports, req, j, of, other)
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

// switching is a case run again with options switched: base is what its bad
// example drew with every option as bound.
type switching struct {
	placed placed
	base   []found
}

// apart is the verdict where the bad example is clean with the option and
// other switched. It is run once with other switched alone: a fault of the pair that
// stays there, with nothing new, is gone when the option is switched too, so the two
// runs differ by the option alone.
func apart(ctx context.Context, ports port.Ports, req Request, j Job, of switching, other string) (verdict, error) {
	bad := codesAt(of.base, of.placed)
	alone, why, err := without(ctx, ports, req, j, of, other)
	switch {
	case err != nil && !errors.Is(err, ErrOutput):
		return verdict{}, err
	case why != "":
		return verdict{truth: model.TruthNotRun, reason: why}, nil
	case err == nil && len(alone) > 0 && !slices.ContainsFunc(alone, func(c string) bool { return !slices.Contains(bad, c) }):
		return verdict{truth: model.TruthPass, why: strings.Replace(whyApart, "%s", said([]string{other}), 1)}, nil
	}
	return verdict{truth: model.TruthFail, why: whyWith + said([]string{other})}, nil
}

// without is what the bad example of p still draws with the options of flip
// switched. A tool may refuse such a config and say so at the config's own
// place, or at none, and judge no file, which would read as clean. So a run is
// counted only when it found nothing outside the pair that base, the bad
// example's run with every option on, did not, and nothing without a path.
func without(ctx context.Context, ports port.Ports, req Request, j Job, of switching, flip ...string) ([]string, model.Reason, error) {
	p := of.placed
	cfg, err := req.Switched(ctx, j, flip)
	if err != nil {
		return nil, "", err
	}
	j.Config = cfg
	pathless, read := false, req.Findings
	req.Findings = func(ctx context.Context, j Job, sc model.Scratch, fixtures []string) (Side, error) {
		side, err := read(ctx, j, sc, fixtures)
		pathless = slices.ContainsFunc(side.Findings, func(f plugin.Finding) bool { return f.Path == nil })
		return side, err
	}
	got, why, err := runSide(ctx, ports, req, j, []placed{p}, func(p placed) []model.File { return p.pl.Bad })
	if err != nil || why != "" {
		return nil, why, err
	}
	if pathless {
		return nil, "", uncounted("with an option switched the tool said something of no file, so the examples may not have been judged")
	}
	for _, f := range got {
		if !atPair(f, p) && !slices.Contains(of.base, f) {
			return nil, "", uncounted("with an option switched the tool found %s outside the examples, so they may not have been judged", plugin.Shown(f.path))
		}
	}
	return codesAt(got, p), "", nil
}

// uncountable is a run with an option switched that cannot be counted, as runSides
// takes one of either side; any other error ends the run.
func uncountable(req Request, j Job, p placed, err error) (verdict, error) {
	if req.Failed == nil || !errors.Is(err, ErrOutput) {
		return verdict{}, err
	}
	req.Failed(j, ofCase(p, err))
	return verdict{truth: model.TruthNotRun, reason: model.ReasonToolFailed}, nil
}
