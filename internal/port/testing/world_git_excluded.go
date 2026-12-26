package porttest

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Excluded answers History's capability Excluded with a part of git's
// pattern language: comments, "!", a "/" before, inside or after a pattern,
// and one "*" in a pattern, letters of either case alike with fold. It has no other
// sign, no escape and no trailing-space rule, which only real git is asked for.
func (x historyPort) Excluded(_ context.Context, root model.Root, folder string, patterns []byte, fold bool) ([]string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.Excluded", root)
	if err != nil {
		return nil, err
	}
	at, _ := r.rev("")
	out := []string{}
	for _, files := range []map[string]string{at.Files, at.Links} {
		for p := range files {
			rel, below := p, true
			if folder != "" {
				rel, below = strings.CutPrefix(p, folder+"/")
			}
			text := string(patterns)
			if fold {
				rel, text = strings.ToLower(rel), strings.ToLower(text)
			}
			if below && leftOut(text, rel) {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

// ExcludedEach answers History's capability ExcludedEach: what Excluded
// answers for each text. No text is Unwritable here.
func (x historyPort) ExcludedEach(ctx context.Context, root model.Root, folder string, texts [][]byte, fold bool) ([]model.Match, error) {
	out := make([]model.Match, len(texts))
	for i, text := range texts {
		files, err := x.Excluded(ctx, root, folder, text, fold)
		if err != nil {
			return nil, err
		}
		out[i].Files = files
	}
	return out, nil
}

// named says whether pattern is name, a "*" of it standing for any run with
// no "/".
func named(pattern, name string) bool {
	before, after, star := strings.Cut(pattern, "*")
	if !star {
		return pattern == name
	}
	rest, ok := strings.CutPrefix(name, before)
	rest, end := strings.CutSuffix(rest, after)
	return ok && end && !strings.Contains(rest, "/")
}

// leftOut says whether patterns leave rel out: each folder above it in turn,
// then rel, by the last line that matches, and a folder left out takes all
// below it.
func leftOut(patterns, rel string) bool {
	parts := strings.Split(rel, "/")
	for i := range parts {
		out := false
		for line := range strings.Lines(patterns) {
			pattern := strings.TrimRight(line, "\r\n")
			if pattern == "" || pattern[0] == '#' {
				continue
			}
			pattern, back := strings.CutPrefix(pattern, "!")
			pattern, folder := strings.CutSuffix(pattern, "/")
			if folder && i == len(parts)-1 {
				continue
			}
			name := parts[i]
			if strings.Contains(pattern, "/") {
				pattern, name = strings.TrimPrefix(pattern, "/"), strings.Join(parts[:i+1], "/")
			}
			if named(pattern, name) {
				out = !back
			}
		}
		if out {
			return true
		}
	}
	return false
}
