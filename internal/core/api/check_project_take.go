package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// entryBooks are the books of got's entries, or book alone where it has none.
func entryBooks(book model.Book, got *pinnedRelease) []model.Book {
	if got == nil || got.entries == nil {
		return []model.Book{book}
	}
	var books []model.Book
	for _, e := range got.entries {
		books = append(books, e.book())
	}
	return books
}

func configExemptRows(exempt []audit.Exempt) []string {
	rows := make([]string, 0, len(exempt))
	for _, e := range exempt {
		rows = append(rows, ConfigExempt{ConfigFinding(e.Finding), e.Until}.String())
	}
	return rows
}

// underTake is units with each scope under the pin's take, so that a rule it does
// not take is asked of no config. The lines of skip stay out: each check asks
// them itself.
func underTake(units []unit, l project.Loaded, rules []model.Rule) []unit {
	return underLines(units, l.Folder, project.TakeOf(l.Pin, rules))
}

// underLines is units with each scope under the lines of take of the project in
// folder.
func underLines(units []unit, folder string, take []model.Take) []unit {
	out := slices.Clone(units)
	for i := range out {
		out[i].scope = out[i].scope.Under(folder, take, nil, "")
	}
	return out
}

// unskipped is each of found, what the tools' configs miss, that no skip takes,
// as said says it.
func unskipped(found []audit.Finding, skipped func(string) (string, bool), said func(audit.Finding) model.GateFinding) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range found {
		if _, ok := skipped(f.Rule); !ok {
			out = append(out, said(f))
		}
	}
	return out
}
