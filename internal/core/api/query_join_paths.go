package coreapi

import (
	"slices"
	"strings"
)

// matchersOf are each tag of t with its dimension and its matchers, sorted.
func matchersOf(t map[string][]tableRow) (dimension map[string]string, matchers map[string][][2]string) {
	dimension, matchers = map[string]string{}, map[string][][2]string{}
	for _, row := range t["tags.jsonl"] {
		dimension[text(row["tag_id"])] = text(row["dimension_id"])
	}
	for _, row := range t["tag_matchers.jsonl"] {
		id := text(row["tag_id"])
		matchers[id] = append(matchers[id], [2]string{text(row["matcher_kind"]), text(row["pattern"]) + text(row["name"])})
	}
	for _, of := range matchers {
		slices.SortFunc(of, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	}
	return dimension, matchers
}

// tagPaths are each tag that may be two, with what tells it from another of its
// id: all its matchers where a path gives it, since the patterns of an agent
// file are summed by the tag's id, and nothing where none does.
func tagPaths(t map[string][]tableRow) map[string]string {
	dimension, matchers := matchersOf(t)
	out := map[string]string{}
	for id, of := range dimension {
		if oneTag(of) {
			continue
		}
		out[id] = ""
		if slices.ContainsFunc(matchers[id], isPath) {
			out[id] = canonical(matchers[id])
		}
	}
	return out
}

func isPath(m [2]string) bool { return m[0] == "path" }

// sharedPaths are each tag that is one in every rulebook with the paths that
// give it.
func sharedPaths(t map[string][]tableRow) map[string]string {
	dimension, matchers := matchersOf(t)
	out := map[string]string{}
	for id, of := range dimension {
		if oneTag(of) {
			var paths []string
			for _, m := range matchers[id] {
				if isPath(m) {
					paths = append(paths, m[1])
				}
			}
			out[id] = strings.Join(paths, "\x00")
		}
	}
	return out
}
