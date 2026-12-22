package format

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// hiddenField is which field of a pin holds an address that is not shown, and
// why (model.SecretFault); "" and "" for a pin that may be shown. The name is
// judged too: it may be a full location.
func hiddenField(rulebook, source string) (field, why string) {
	if why := model.SecretFault(rulebook); why != "" {
		return "rulebook", why
	}
	if why := model.SecretFault(source); why != "" {
		return "source", why
	}
	return "", ""
}

// notShown says that the field holds an address that is not shown, never the
// address.
func notShown(field, why string) string {
	return field + " " + why + ", so it is not shown and nothing is fetched from it"
}

// hiddenPins are the findings on the parent and the imports of the identity
// document m, the file at file, that are named by an address that is not
// shown. The identity of such a file is not read, so no later message, fetch
// or release has the address.
func hiddenPins(file string, m *ordered.Map) []Finding {
	var out []Finding
	judge := func(at string, pin *ordered.Map) {
		if field, why := hiddenField(pin.Str("rulebook"), pin.Str("source")); why != "" {
			out = append(out, Finding{File: file, Line: pin.KeyLine(field), Msg: notShown(at+"."+field, why), Fix: model.SourceMend})
		}
	}
	if e := m.Sub("extends"); e != nil {
		judge("extends", e)
	}
	for i, im := range ordered.Maps(m.List("imports")) {
		judge(fmt.Sprintf("imports[%d]", i), im)
	}
	return out
}

// Compared is the book for a gate that compares it with another commit's and
// writes no address: Book, with the identity as the file has it even when an
// address in it is not shown.
func (l Loaded) Compared() model.Book {
	if l.unread == nil {
		return l.Book
	}
	b := l.Book
	b.Identity = *l.unread
	return b
}

// hiddenRow is ErrBadTables for row n of table when it names a rulebook by an
// address that is not shown, nil when it may be shown.
func hiddenRow(table string, n int, rulebook, source string) error {
	field, why := hiddenField(rulebook, source)
	if why == "" {
		return nil
	}
	if field == "rulebook" {
		field = "other_rulebook"
	}
	return fmt.Errorf("%w: %s; %s", ErrBadTables, notShown(fmt.Sprintf("%s row %d: %s", table, n, field), why), model.SourceMend)
}
