package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// unknownJudges is a finding for each binding in force that names no judge of recorded runs this gragas has: no run
// could show its rule. A rule that is neither active nor on trial is not asked. The words are the rulebook's own, not
// masked here.
func unknownJudges(book model.Book) []model.Finding {
	var names []string
	for _, j := range proof.RecordedJudges() {
		names = append(names, j.Name)
	}
	var out []model.Finding
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, b := range r.Bindings {
			if !recordedBinding(b) {
				continue
			}
			judge, named := b.Value.(string)
			if named && slices.Contains(names, judge) {
				continue
			}
			says := "names no judge"
			if named {
				says = fmt.Sprintf("names the judge %q, which this gragas does not have", judge)
			}
			out = append(out, model.Finding{Entity: string(r.ID), Msg: string(r.ID) + "'s binding " + b.Key + " " + says + ": no recorded run can show the rule",
				Fix: "give the binding one of these as its value: " + strings.Join(names, ", ")})
		}
	}
	return out
}
