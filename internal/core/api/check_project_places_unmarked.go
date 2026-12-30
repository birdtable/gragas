package coreapi

// What validate says of a release's shown_by marks: a binding that waits and
// has none, and a path mark no file is ever seen by.

import (
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// unmarked is one finding for each binding of an active must rule that waits
// where a project names no place, and says nothing of what shows that a project
// has what it is about. A book whose places cannot be read gives only those of unreadMarks:
// checkFills says why.
func unmarked(book model.Book) []model.Finding {
	out := unreadMarks(book)
	f, err := newPlaceFill(book, nil)
	if err != nil {
		return out
	}
	for _, rule := range book.Rules {
		if rule.Status != model.Active || rule.Strength != model.Must {
			continue
		}
		f.filledFor(rule, func(bd model.Binding, filled link.Filled, err error) {
			if err != nil || len(filled.Waits) == 0 || len(bd.ShownBy) > 0 {
				return
			}
			out = append(out, model.Finding{Entity: string(rule.ID),
				Msg: "its binding to " + bd.Tool + " " + bd.Key + " waits for " + strings.Join(filled.Waits, ", ") +
					" and has no shown_by, so nothing says which projects have that"})
		})
	}
	return out
}

// unreadMarks is one finding for each path mark of a binding that is outside
// the glob grammar: no file is ever seen by it, so the rule would wait in
// silence. It is said here and not where the mark is read, so that a release
// already out still reads.
func unreadMarks(book model.Book) []model.Finding {
	var out []model.Finding
	for _, rule := range book.Rules {
		for _, bd := range rule.Bindings {
			for _, m := range bd.ShownBy {
				if m.Path == "" {
					continue
				}
				if _, err := pathglob.Parse(m.Path); err != nil {
					out = append(out, model.Finding{Entity: string(rule.ID),
						Msg: "its binding to " + bd.Tool + " " + bd.Key + " has the shown_by path " + strconv.Quote(m.Path) + ", which no file is seen by: " + err.Error()})
				}
			}
		}
	}
	return out
}
