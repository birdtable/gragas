package main

import (
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestADraftedRowIsReadAsAnOwnRule: a row init drafts, put into a folder of
// rules, is read by the reader of own rules without a finding, whatever its
// line held. Risk: the row a person copies is not one gragas reads.
func TestADraftedRowIsReadAsAnOwnRule(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	// the line's text, and whether the statement holds it
	lines := []struct {
		tool, text string
		kept       bool
	}{
		{"golangci-lint", "ban printing", true},
		{"spotbugs", "ban <name> \"x\" \u202e {} {x} {{.TASK_EXE}} a.b.", true},
		{"zorbquux", "ban printing. Then more", false},
		{"zorbquux", "msg: it is used\nwe say our own", false},
	}
	var rows []string
	for i, line := range lines {
		row := coreapi.DraftRow("myproject.drafts."+strconv.Itoa(i+1), line.tool, line.text)
		if got := !strings.Contains(row, "write here"); got != line.kept {
			t.Errorf("%q: the statement holds it %v: %s", line.text, got, row)
		}
		rows = append(rows, row)
	}
	folder := w.Seed("/drafted", map[string]string{
		"dimensions.jsonl": `{"description":"layer","dimension_id":"layer","when_missing":"nothing"}` + "\n" +
			`{"description":"part","dimension_id":"part","when_missing":"nothing"}` + "\n" +
			`{"description":"concern","dimension_id":"concern","when_missing":"nothing"}` + "\n",
		"tags.jsonl": `{"description":"Language","dimension_id":"layer","name":"Language","position":1,"tag_id":"language"}` + "\n" +
			`{"description":"Mine","dimension_id":"part","name":"Mine","position":2,"tag_id":"myproject"}` + "\n" +
			`{"description":"Drafts","dimension_id":"concern","name":"Drafts","position":3,"tag_id":"myproject.drafts"}` + "\n",
		"tag_relations.jsonl": `{"related_tag_id":"language","relation":"implies","tag_id":"myproject"}` + "\n" +
			`{"related_tag_id":"myproject","relation":"implies","tag_id":"myproject.drafts"}` + "\n",
		"rulebook.json": `{"checker_second_reviewer":false,"contract":3,"contribution":"open","decision_required":false,"extends":[],"imports":[],` +
			`"kind":"base","language":"en","licence_rules":"proprietary","name":"myproject","owners":[{"checker_publishers":false,"owner_id":"myproject"}],` +
			`"reasoning_words":0,"review_days":365,"rule_file_dimensions":["layer","part","concern"],"statement_words":0,"trial_releases":1,"version":"0.0.0"}` + "\n",
		"language/myproject/rules/drafts.jsonl": strings.Join(rows, "\n") + "\n",
	})
	ports := w.Ports()
	ports.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	rep, err := coreapi.LoadBookNamed(t.Context(), ports, folder, "")
	if err != nil || len(rep.Findings) > 0 || len(rep.Book.Rules) != len(lines) {
		t.Errorf("read %d rule(s), findings %v, %v:\n%s", len(rep.Book.Rules), rep.Findings, err, strings.Join(rows, "\n"))
	}
}
