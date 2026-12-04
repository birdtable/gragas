package coreapi

// rule exclude and rule include: an overlay drops a rule of its parent on a
// decision, and lifts the exclusion on another (S4). The rules of what may be
// done are the lifecycle context's. This file reads the parent's rules for it,
// from the parent's bundle through readPinned (A50), and hands them in as an
// argument (arch.ports.8). Only the rules' ids and statuses reach the plan,
// the fields the contract marks deciding (arch.ports.19); a bundle's prose
// is never read here.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// OverlayAsk is a change asked of an overlay: the ask, whose Cache is the
// releases cache the parent is read from, the contract's schemas its bundle
// is read by, and whether a parent the cache does not hold is fetched. A nil
// Contracts reads no bundle.
type OverlayAsk struct {
	model.ChangeAsk
	// Contracts is the Schema port over the contract's schemas.
	Contracts port.Schema
	// Fetch says the parent is fetched when the cache does not hold it: a
	// run with --apply. Without it the plan names the fetch as its first
	// step and ends not ready (M5-13).
	Fetch bool
}

// releases is how the ask reads the parent: the same command with --apply
// is the line that fetches it.
func (ask OverlayAsk) releases() Releases {
	return Releases{Cache: ask.Cache, Contracts: ask.Contracts, Fetch: ask.Fetch, Again: ask.Applies}
}

// RuleExclude is the change that excludes a parent's rule from the overlay
// in ask.Root. A parent that cannot be read at its pin is a *ParentError,
// ErrNotReady, naming the pin: one not in the cache of a run without
// --apply names the fetch as the plan's first step.
func RuleExclude(ctx context.Context, p port.Ports, ask OverlayAsk, req model.ExcludeRule) (*Change, *model.Refusal, error) {
	return overParent(ctx, p, ask, &req, &req.Files, lifecycle.PlanRuleExclude)
}

// RuleInclude is the change that lifts the overlay's exclusion of a parent's
// rule, with the same answers as RuleExclude.
func RuleInclude(ctx context.Context, p port.Ports, ask OverlayAsk, req model.IncludeRule) (*Change, *model.Refusal, error) {
	return overParent(ctx, p, ask, &req, &req.Files, lifecycle.PlanRuleInclude)
}

// overParent is the change plan makes of req, once the parent is read from
// its bundle; like withFiles, each reading sets the files the plan reads, at
// files. The plan's first section says how the parent was read.
func overParent[R any](ctx context.Context, p port.Ports, ask OverlayAsk, req *R, files *model.PlanFiles,
	plan func(model.Book, lifecycle.Parent, R, lifecycle.Moment) (lifecycle.Plan, error),
) (*Change, *model.Refusal, error) {
	// fetched says what a reading of this change fetched, "" for nothing:
	// the first reading of a run with --apply fetches, and the plan and the
	// applied run's ending say so.
	fetched := ""
	return sayFetched(&fetched)(composeTo(ctx, p, ask.ChangeAsk, exclusionFiles, func(ctx context.Context, b model.Book, f model.PlanFiles, m lifecycle.Moment) (lifecycle.Plan, error) {
		read, err := planParent(ctx, p, ask.releases(), b)
		if err != nil {
			return lifecycle.Plan{}, err
		}
		if read != nil && read.fresh {
			fetched = read.fetched()
		}
		*files = f
		out, err := plan(b, parentOf(b, read), *req, m)
		if err != nil || read == nil {
			return out, err
		}
		out.Sections = append([]model.Section{read.section(fetched != "")}, out.Sections...)
		return out, nil
	}))
}

// sayFetched has the change's applied run say, after the files it wrote,
// the release a reading fetched, which *fetched names when one did: an
// applied run shows no plan, so its ending is where a fetch is said.
func sayFetched(fetched *string) func(*Change, *model.Refusal, error) (*Change, *model.Refusal, error) {
	return func(c *Change, r *model.Refusal, err error) (*Change, *model.Refusal, error) {
		if c != nil {
			c.closing = func() (string, string) { return *fetched, "" }
		}
		return c, r, err
	}
}

// parentOf is the parent of the book as its bundle read holds it. A book
// that is not an overlay with a parent has none, and the plan refuses it.
func parentOf(b model.Book, read *pinnedRelease) lifecycle.Parent {
	if read == nil {
		return lifecycle.Parent{}
	}
	doc := &read.doc
	e := b.Identity.Extends
	rules := make(map[model.RuleID]bool, len(doc.Rules))
	for _, r := range doc.Rules {
		rules[model.RuleID(r.ID)] = r.Status == mc.StatusRetired
	}
	return lifecycle.Parent{Rulebook: e.Rulebook, Version: e.Version, Rules: rules}
}

// versionText says v is a semantic version as the identity schema writes it,
// so it is one path segment that names no folder above it.
func versionText(v string) bool {
	dots := 0
	for i := range len(v) {
		switch c := v[i]; {
		case c == '.' && i > 0 && v[i-1] != '.' && i < len(v)-1:
			dots++
		case c < '0' || c > '9':
			return false
		}
	}
	return dots == 2
}
