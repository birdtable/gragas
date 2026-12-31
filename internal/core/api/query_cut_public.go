package coreapi

import (
	"slices"
)

// leaveToPublic takes out of cut each dimension, tag and scope that public
// holds too and means the same by, so that the public one's row, with its
// words, is the join's. One that means something else there stays, and is
// written under the rulebook's name as any such is.
func leaveToPublic(cut, public map[string][]tableRow) {
	same := func(file, id string, meaning func(map[string][]tableRow) map[string]string) map[string]bool {
		mine, theirs := meaning(cut), meaning(public)
		out := map[string]bool{}
		for _, row := range cut[file] {
			key := text(row[id])
			if other, ok := theirs[key]; ok && other == mine[key] {
				out[key] = true
			}
		}
		return out
	}
	drop := func(file, id string, gone map[string]bool) {
		cut[file] = slices.DeleteFunc(cut[file], func(row tableRow) bool { return gone[text(row[id])] })
	}
	dimensions := same("dimensions.jsonl", "dimension_id", func(t map[string][]tableRow) map[string]string {
		out := map[string]string{}
		for _, row := range t["dimensions.jsonl"] {
			out[text(row["dimension_id"])] = ""
		}
		return out
	})
	tags := same("tags.jsonl", "tag_id", tagMeanings)
	scopes := same("scopes.jsonl", "scope_id", scopeMeanings)
	drop("dimensions.jsonl", "dimension_id", dimensions)
	for _, file := range []string{"tags.jsonl", "tag_relations.jsonl", "tag_matchers.jsonl"} {
		drop(file, "tag_id", tags)
	}
	for _, file := range []string{"scopes.jsonl", "scope_tags.jsonl"} {
		drop(file, "scope_id", scopes)
	}
}

// tagMeanings are each tag of t with its dimension, and, where it may be two,
// its matchers.
func tagMeanings(t map[string][]tableRow) map[string]string {
	dimension, matchers := matchersOf(t)
	out := map[string]string{}
	for id, of := range dimension {
		out[id] = of
		if !oneTag(of) {
			out[id] += canonical(matchers[id])
		}
	}
	return out
}

// scopeMeanings are each scope of t with the tags it takes and leaves.
func scopeMeanings(t map[string][]tableRow) map[string]string {
	out := map[string]string{}
	for _, row := range t["scopes.jsonl"] {
		out[text(row["scope_id"])] = ""
	}
	tags := map[string][]string{}
	for _, row := range t["scope_tags.jsonl"] {
		id := text(row["scope_id"])
		tags[id] = append(tags[id], canonical(row))
	}
	for id, of := range tags {
		slices.Sort(of)
		out[id] = canonical(of)
	}
	return out
}
