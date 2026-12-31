package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func TestAPrivateFoldersFindingIsNotQuotedWhereThePinIsNotMarked(t *testing.T) {
	t.Parallel()
	rep := BookReport{Book: model.Book{Identity: model.RulebookIdentity{Private: true}}, Findings: []model.Finding{{Entity: "go.naming.1", Msg: "MARKER"}}}
	for _, marked := range []bool{false, true} {
		err := bookReady(rep, project.Loaded{Pin: model.Pin{Private: marked}})
		if err == nil || strings.Contains(err.Error(), "MARKER") != marked {
			t.Errorf("a pin marked %v: %v", marked, err)
		}
	}
}

func TestAPrivateRulesUnreadPathIsNotQuotedWhereThePinIsNotMarked(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.naming.1", Status: model.Active, Own: true, Scope: &model.RuleScope{Paths: []string{"MARKER/["}}}
	rep := BookReport{Book: model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{rule}}}
	for _, marked := range []bool{false, true} {
		err := bookReady(rep, project.Loaded{Pin: model.Pin{Private: marked}})
		if err == nil || strings.Contains(err.Error(), "MARKER") != marked {
			t.Errorf("a pin marked %v: %v", marked, err)
		}
	}
}
