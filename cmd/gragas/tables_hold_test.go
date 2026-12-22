package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const unrecordedKind = "change with no entry"

// TestCheckHoldsAHandEditToTheHistory: a field of a rule edited in its table
// passes validate and is one finding of check, against the base.
// Risk: a status or a sentence changes with nobody's name on it.
func TestCheckHoldsAHandEditToTheHistory(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	commit()
	edit(t, dir, "rules.jsonl", "Say why.", "Say why not.")
	commitHead(t, dir)
	if code, said := run("validate"); code != 0 {
		t.Errorf("gragas validate over a hand edit: exit %d\n%s", code, said)
	}
	code, said := run("check")
	if code == 0 || strings.Count(said, unrecordedKind) != 1 || !strings.Contains(said, "the statement of base.general.1") {
		t.Errorf("gragas check over a hand edit: exit %d, want the one finding of the statement\n%s", code, said)
	}
}

// TestCheckTakesWhatTheRuleCommandsChange: a rule added, edited and retired by
// the commands since the base is accounted for by their entries.
// Risk: the hold reads an entry otherwise than the command writes it, and the
// sanctioned way to change a rule is red.
func TestCheckTakesWhatTheRuleCommandsChange(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	commit()
	for _, args := range [][]string{
		{"rule", "new", "--concern", "base.general", "--statement", "Name it.", "--strength", "may"},
		{"rule", "edit", "base.general.1", "--statement", "Say why it is so.", "--strength", "should", "--review-by", "2030-01-01", "--zero-by", "2030-06-01"},
		{"rule", "edit", "base.general.1", "--statement", "Say why, and when."},
		{"rule", "retire", "base.general.1", "--replaced-by", "base.general.2"},
	} {
		if code, said := run(append(args, "--apply")...); code != 0 {
			t.Fatalf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	commitHead(t, dir)
	if code, said := run("check"); code != 0 || strings.Contains(said, unrecordedKind) {
		t.Errorf("gragas check over the commands' changes: exit %d\n%s", code, said)
	}
}

// TestCheckFindsABaseEntryRemoved: a line of the base's history.jsonl taken
// out is a finding over the tables.
// Risk: the record of a change is dropped and the change stays.
func TestCheckFindsABaseEntryRemoved(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	commit()
	lines := strings.SplitAfter(readIn(t, dir, "history.jsonl"), "\n")
	writeIn(t, dir, "history.jsonl", strings.Join(lines[:len(lines)-2], ""))
	commitHead(t, dir)
	if code, said := run("check"); code == 0 || !strings.Contains(said, "is removed or rewritten") {
		t.Errorf("gragas check over a history a line short: exit %d, want the finding\n%s", code, said)
	}
}

// TestTheStoreRefusesAnExclusionWrittenTwice: a rule left out of one scope by
// two rows, as a union merge of two branches would write it, does not load.
// Risk: both rows load, and one of the two reasons is read by nobody.
func TestTheStoreRefusesAnExclusionWrittenTwice(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	writeIn(t, dir, "scopes.jsonl", `{"description":"The old code.","scope_id":"old"}`+"\n")
	for name, line := range map[string]string{
		"tags.jsonl":       `{"description":"A command line tool.","dimension_id":"kind","tag_id":"kind.cli"}`,
		"scope_tags.jsonl": `{"is_excluded":false,"scope_id":"old","tag_id":"kind.cli"}`,
	} {
		appendIn(t, dir, name, line+"\n")
	}
	row := `{"reason":"Not yet.","rule_id":"base.general.1","scope_id":"old"}` + "\n"
	writeIn(t, dir, "exemptions.jsonl", row)
	if code, said := run("validate"); code != 0 {
		t.Fatalf("gragas validate with one row: exit %d\n%s", code, said)
	}
	writeIn(t, dir, "exemptions.jsonl", row+strings.Replace(row, "Not yet.", "Not here.", 1))
	if code, said := run("validate"); code == 0 || !strings.Contains(said, "exemptions") {
		t.Errorf("gragas validate with the row twice: exit %d, want a refusal naming exemptions\n%s", code, said)
	}
}

// appendIn adds body to the end of the table name, which init may have left out.
func appendIn(t *testing.T, dir, name, body string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	writeIn(t, dir, name, string(b)+body)
}

// TestCheckHoldsARulesOwner: the owner tag of a rule changed by hand is one
// finding of check, and the same change made by rule edit is none.
// Risk: who answers for a rule changes with nobody's name on it.
func TestCheckHoldsARulesOwner(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	appendIn(t, dir, "dimensions.jsonl", `{"description":"Who answers for a rule.","dimension_id":"owner"}`+"\n")
	appendIn(t, dir, "tags.jsonl", `{"description":"Ann.","dimension_id":"owner","tag_id":"owner.ann"}`+"\n"+
		`{"description":"Bo.","dimension_id":"owner","tag_id":"owner.bo"}`+"\n")
	own := func(name string) {
		t.Helper()
		if code, said := run("rule", "edit", "base.general.1", "--rule-owner", name, "--apply"); code != 0 {
			t.Fatalf("gragas rule edit --rule-owner %s: exit %d\n%s", name, code, said)
		}
	}
	own("ann")
	commit()
	own("bo")
	commitHead(t, dir)
	if code, said := run("check"); code != 0 || strings.Contains(said, unrecordedKind) {
		t.Errorf("gragas check over an owner changed by rule edit: exit %d\n%s", code, said)
	}
	commit()
	edit(t, dir, "rule_tags.jsonl", "owner.bo", "owner.ann")
	commitHead(t, dir)
	code, said := run("check")
	if code == 0 || strings.Count(said, unrecordedKind) != 1 || !strings.Contains(said, "owner of base.general.1") {
		t.Errorf("gragas check over an owner tag edited by hand: exit %d, want the one finding of the owner\n%s", code, said)
	}
}

// TestCheckFindsARulesLineGoneSinceTheBase: an active rule's line taken out in a
// later commit is a finding, and a retired rule that keeps its line is none.
// Risk: a rule leaves the book with no word said, and its id is free again.
func TestCheckFindsARulesLineGoneSinceTheBase(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	for _, args := range [][]string{
		{"rule", "new", "--concern", "base.general", "--statement", "Name it.", "--strength", "may"},
		{"rule", "retire", "base.general.2"},
	} {
		if code, said := run(append(args, "--apply")...); code != 0 {
			t.Fatalf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	lines := strings.SplitAfter(readIn(t, dir, "rules.jsonl"), "\n")
	lines[0] = strings.Replace(lines[0], `"status":"proposed"`, `"status":"active"`, 1)
	if !strings.Contains(lines[0], `"base.general.1"`) || !strings.Contains(lines[0], `"status":"active"`) {
		t.Fatalf("the first line is not the active base.general.1: %q", lines[0])
	}
	writeIn(t, dir, "rules.jsonl", strings.Join(lines, ""))
	commit()
	if code, said := run("check"); code != 0 {
		t.Fatalf("gragas check with both lines kept: exit %d\n%s", code, said)
	}
	writeIn(t, dir, "rules.jsonl", strings.Join(lines[1:], ""))
	commitHead(t, dir)
	code, said := run("check")
	if code == 0 || !strings.Contains(said, "base.general.1 is gone since the merge base") || strings.Contains(said, "base.general.2 is gone") {
		t.Errorf("gragas check with the active rule's line out: exit %d, want the one rule named as gone\n%s", code, said)
	}
}
