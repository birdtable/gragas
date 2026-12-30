package format

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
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
