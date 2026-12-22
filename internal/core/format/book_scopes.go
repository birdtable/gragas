package format

import (
	"context"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The queries a rule's scope and exemptions are read with. A scope with no tag
// answers one row with none, so it is refused and never lost.
const (
	matchersQuery   = `SELECT tag_id, matcher_kind, pattern FROM tag_matchers ORDER BY tag_id, matcher_id`
	scopesQuery     = `SELECT rs.rule_id, rs.scope_id, st.tag_id, t.dimension_id, CAST(st.is_excluded AS VARCHAR) AS excluded FROM rule_scopes AS rs LEFT JOIN scope_tags AS st ON st.scope_id = rs.scope_id LEFT JOIN tags AS t ON t.tag_id = st.tag_id ORDER BY rs.rule_id, rs.scope_id, t.dimension_id, st.tag_id`
	exemptionsQuery = `SELECT x.rule_id, x.scope_id, x.reason, st.tag_id, t.dimension_id, CAST(st.is_excluded AS VARCHAR) AS excluded FROM exemptions AS x LEFT JOIN scope_tags AS st ON st.scope_id = x.scope_id LEFT JOIN tags AS t ON t.tag_id = st.tag_id ORDER BY x.rule_id, x.scope_id, t.dimension_id, st.tag_id`
)

// The dimensions a tag with no matcher is read by: a part's tag is the part's
// slug, and a kind's is "kind." and the kind's slug, as the store's checks
// hold them. A rule's scope names no other dimension.
const (
	partDimension = "part"
	kindDimension = "kind"
	pathMatcher   = "path"
)

// tagGlobs is what a tag's matchers make of it in a scope: its path globs, or
// other when a matcher is of another kind, which a scope here does not hold.
type tagGlobs struct {
	paths []string
	other bool
}

// scopeTag is one tag of a scope, as a row gives it.
type scopeTag struct{ rule, scope, tag, dimension, excluded string }

// readScopes gives each rule its scope and its exemptions. A tag with path
// matchers is its globs, and one with no matcher is a part or a kind. What model.Rule cannot hold is refused by name.
func readScopes(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "tag_matchers", matchersQuery, "tag_id", "matcher_kind", "pattern")
	if err != nil {
		return err
	}
	matchers := map[string]tagGlobs{}
	for _, r := range rows {
		m := matchers[r[0]]
		if r[1] == pathMatcher {
			m.paths = append(m.paths, r[2])
		} else {
			m.other = true
		}
		matchers[r[0]] = m
	}
	if err := readRuleScopes(ctx, rb, x, matchers); err != nil {
		return err
	}
	return readExemptions(ctx, rb, x, matchers)
}

func readRuleScopes(ctx context.Context, rb port.Rulebook, x *ruleIndex, matchers map[string]tagGlobs) error {
	rows, err := ask(ctx, rb, "rule_scopes", scopesQuery, "rule_id", "scope_id", "tag_id", "dimension_id", "excluded")
	if err != nil {
		return err
	}
	of := map[string]string{}
	for _, r := range rows {
		rule, err := x.rule(r[0], "rule_scopes")
		if err != nil {
			return err
		}
		if had, ok := of[r[0]]; ok && had != r[1] {
			return fmt.Errorf("%w: rule_scopes gives the rule %q the scopes %q and %q, and a rule has one", ErrBadTables, r[0], had, r[1])
		}
		of[r[0]] = r[1]
		if rule.Scope == nil {
			rule.Scope = &model.RuleScope{}
		}
		at := scopeInto{paths: &rule.Scope.Paths, kinds: &rule.Scope.Kinds, parts: &rule.Scope.Parts}
		if err := at.add(scopeTag{r[0], r[1], r[2], r[3], r[4]}, matchers); err != nil {
			return err
		}
	}
	return nil
}

func readExemptions(ctx context.Context, rb port.Rulebook, x *ruleIndex, matchers map[string]tagGlobs) error {
	rows, err := ask(ctx, rb, "exemptions", exemptionsQuery, "rule_id", "scope_id", "reason", "tag_id", "dimension_id", "excluded")
	if err != nil {
		return err
	}
	last := [2]string{}
	for _, r := range rows {
		rule, err := x.rule(r[0], "exemptions")
		if err != nil {
			return err
		}
		if key := [2]string{r[0], r[1]}; key != last {
			last = key
			// The YAML loader gives an exemption both lists, one of them empty.
			rule.Exemptions = append(rule.Exemptions, model.Exemption{Paths: []string{}, Kinds: []string{}, Reason: r[2]})
		}
		e := &rule.Exemptions[len(rule.Exemptions)-1]
		var parts []string
		at := scopeInto{paths: &e.Paths, kinds: &e.Kinds, parts: &parts}
		if err := at.add(scopeTag{r[0], r[1], r[3], r[4], r[5]}, matchers); err != nil {
			return err
		}
		if len(parts) > 0 {
			return fmt.Errorf("%w: the exemption of %q by the scope %q names the part %q, and an exemption names paths or kinds", ErrBadTables, r[0], r[1], parts[0])
		}
		if len(e.Paths) > 0 && len(e.Kinds) > 0 {
			return fmt.Errorf("%w: the exemption of %q by the scope %q names both paths and kinds, and an exemption names one of them", ErrBadTables, r[0], r[1])
		}
	}
	return nil
}

// scopeInto is where the tags of one scope go.
type scopeInto struct{ paths, kinds, parts *[]string }

func (s scopeInto) add(t scopeTag, matchers map[string]tagGlobs) error {
	m := matchers[t.tag]
	switch {
	case t.tag == "":
		return fmt.Errorf("%w: the scope %q has no tag", ErrBadTables, t.scope)
	case t.excluded == "true":
		return fmt.Errorf("%w: the scope %q excludes the tag %q, and a rule's scope excludes none", ErrBadTables, t.scope, t.tag)
	case m.other:
		return fmt.Errorf("%w: the rule %q: the tag %q of the scope %q has a matcher that is no path, and a rule's scope holds paths", ErrBadTables, t.rule, t.tag, t.scope)
	case len(m.paths) > 0:
		*s.paths = append(*s.paths, m.paths...)
	case t.dimension == partDimension:
		*s.parts = append(*s.parts, t.tag)
	case t.dimension == kindDimension:
		*s.kinds = append(*s.kinds, strings.TrimPrefix(t.tag, kindDimension+"."))
	default:
		return fmt.Errorf("%w: the scope %q names the %s %q, which a rule's scope does not hold", ErrBadTables, t.scope, t.dimension, t.tag)
	}
	return nil
}
