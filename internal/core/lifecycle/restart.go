package lifecycle

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// RestartEntity is the entity a restart entry is about: the history file
// itself, not an entity of the book.
const RestartEntity = "history:history.jsonl"

// PlanRestart plans gragas history restart: history.jsonl begins again at
// one restart entry, on a reason and a decision, and every line it held goes.
// The restart names the old file's last entry, the book's files and ids.lock
// (the caller's, who reads the files), so nothing else of the old lines is
// kept, and ids.lock is left as it is: no id is ever given again. A history
// that is a restart and nothing after it is left as it is. The plan's one
// change is the count of entries, n then 1; a new decision is the other.
func PlanRestart(b model.Book, r model.RestartHistory, m Moment) (Plan, error) {
	switch {
	case strings.TrimSpace(r.Reason) == "":
		return Plan{}, refuse("say why the history begins again with --reason, on one line", "a restart needs a reason, and none was given")
	case !clean(r.Reason):
		return Plan{}, refuse("write the reason on one line", "the reason runs over more than one line")
	case len(b.History) == 0:
		return Plan{}, refuseAs(model.NotReady, "make a change with gragas rule, term, source or decision first", "the history holds no entry to begin again from")
	}
	if err := checkWhy(b, r.Why, "restart", "history"); err != nil {
		return Plan{}, err
	}
	slug := decisionSlug(r.Why, "restart", "history")
	if len(b.History) == 1 && b.History[0].Kind == RestartKind {
		return Plan{Record: Record{Kind: "restart", Entity: RestartEntity, Decision: slug},
			Sections: sections([]string{"the history is a restart already, with no entry after it"}, nil, "")}, nil
	}
	d, changes, written := whyChanges(r.Why, slug, m, r.Files)
	n := len(b.History)
	d.Changes = append(d.Changes, model.Change{Entity: RestartEntity, Field: "entries", Before: strconv.Itoa(n), After: "1"})
	changes = append([]string{
		fmt.Sprintf("history: %s, then 1, a restart that names the last of them and nothing else. Reason: %s", model.Plural(n, "entry"), r.Reason),
		"ids.lock is kept as it is: no id the old entries gave is given again",
	}, changes...)
	written = append([]string{r.Files.History + ": replaced by one entry (restart)"}, written...)
	consumers := "a branch made before the restart is refused by check: make it again from the restart and run its commands there"
	return Plan{Delta: d, Record: Record{Kind: "restart", Entity: RestartEntity, Decision: slug}, Sections: sections(changes, written, consumers)}, nil
}
