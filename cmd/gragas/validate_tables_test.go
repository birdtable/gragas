package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestValidateNamesTheFileAndLineOfARowOfTables: a clean rulebook of tables
// has no finding; a rule that names a rule that is not there, a line written
// by hand and a path pattern gragas cannot match are one finding each, on its
// file and line.
// Risk: validate says a rulebook is wrong and not where, or passes a pattern
// that tags nothing.
func TestValidateNamesTheFileAndLineOfARowOfTables(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	clean := map[string]string{}
	for _, name := range []string{"rules.jsonl", "tags.jsonl"} {
		clean[name] = readIn(t, dir, name)
	}
	// init writes no matcher, so the file of the matchers starts empty.
	writeIn(t, dir, "tag_matchers.jsonl", "")
	if code, said := run("validate"); code != 0 {
		t.Fatalf("a clean rulebook: exit %d\n%s", code, said)
	}
	after := strings.Count(clean["rules.jsonl"], "\n") + 1
	rule, _, _ := strings.Cut(clean["rules.jsonl"], "\n")
	other := regexp.MustCompile(`"rule_id":"[^"]*"`).ReplaceAllString(rule, `"rule_id":"base.general.9"`)
	dangling := strings.Replace(other, `"replaced_by_rule_id":null`, `"replaced_by_rule_id":"base.general.8"`, 1)
	_, tag, _ := strings.Cut(clean["tags.jsonl"], `"tag_id":"`)
	tag, _, _ = strings.Cut(tag, `"`)
	for _, c := range []struct {
		name, file, becomes string
		line                int
		words               string
	}{
		{"a rule that names a rule that is not there", "rules.jsonl", clean["rules.jsonl"] + dangling + "\n", after, "base.general.9"},
		{"a line written by hand", "tags.jsonl", strings.Replace(clean["tags.jsonl"], `{"`, `{ "`, 1), 1, "edited by hand"},
		{"a pattern that cannot be matched", "tag_matchers.jsonl",
			`{"matcher_kind":"path","pattern":"a/[","tag_id":"` + tag + `"}` + "\n", 1, "cannot be matched"},
	} {
		writeIn(t, dir, c.file, c.becomes)
		code, said := run("validate")
		if code != 1 || !strings.Contains(said, "1 finding") || !strings.Contains(said, c.file+":"+strconv.Itoa(c.line)) || !strings.Contains(said, c.words) {
			t.Errorf("%s: exit %d, want one finding at %s:%d saying %q\n%s", c.name, code, c.file, c.line, c.words, said)
		}
		writeIn(t, dir, c.file, clean[c.file])
	}
}

// TestValidateRewritesALineWrittenByHandOnApply: a line with its members in
// another order is one finding and a plan that writes nothing; --apply puts
// the line back in its canonical form, every other byte as it was.
// Risk: a hand edit can only be undone by hand.
func TestValidateRewritesALineWrittenByHandOnApply(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	was := readIn(t, dir, "rules.jsonl")
	line := strings.TrimSuffix(was, "\n")
	cut := strings.LastIndex(line, `,"`)
	edited := "{" + line[cut+1:len(line)-1] + "," + line[1:cut] + "}"
	writeIn(t, dir, "rules.jsonl", edited)
	code, said := run("validate")
	if code != 1 || !strings.Contains(said, "1 finding") || !strings.Contains(said, "rules.jsonl:1") || !strings.Contains(said, "gragas validate --apply") {
		t.Errorf("a reordered line: exit %d\n%s", code, said)
	}
	if now := readIn(t, dir, "rules.jsonl"); now != edited {
		t.Errorf("validate without --apply wrote %q", now)
	}
	if code, said := run("validate", "--apply"); code != 0 {
		t.Errorf("validate --apply: exit %d\n%s", code, said)
	}
	if now := readIn(t, dir, "rules.jsonl"); now != was {
		t.Errorf("after --apply the file holds %q, want %q", now, was)
	}
}
