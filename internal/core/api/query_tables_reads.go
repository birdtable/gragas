package coreapi

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// everyListedRead refuses a release that lists a file of its book which was
// not read: it is gone from the folder since the release was held.
func everyListedRead(held release.Fetched, read map[string]bool) error {
	for _, e := range held.List.Files {
		if bookFile(e.Path) && !read[e.Path] {
			return sinceWalk(e.Path, true, false)
		}
	}
	return nil
}

// bookFile says whether a load of a release's tables reads the file at p.
func bookFile(p string) bool {
	steps := strings.Split(p, "/")
	switch {
	case len(steps) == 1:
		return p == format.RulebookFile || path.Ext(p) == ".jsonl" && p != format.HistoryFile
	case len(steps) == 3:
		return steps[2] == format.GuideFile
	}
	return format.RuleFile("", p)
}

// ReadWithin refuses a file the list does not hold as it is.
func (t listedTree) ReadWithin(root model.Root, at string, maxBytes int64, names port.Names) ([]byte, error) {
	data, err := t.Tree.ReadWithin(root, at, maxBytes, names)
	if err != nil {
		return nil, err
	}
	switch want := listedDigest(t.held, at); {
	case want == "":
		return nil, sinceWalk(at, false, true)
	case digest.Hex(data) != want:
		return nil, sinceWalk(at, true, true)
	}
	t.read[at] = true
	return data, nil
}

// wholeBook refuses a rulebook on a base that no release has composed yet: its
// tables hold its own rules alone, so an answer for a project would be from a
// part. The joined tables say the first rulebook's base alone, so each
// rulebook of joined, nil for a pin of one, is asked by its own identity too.
func wholeBook(ctx context.Context, rb port.Rulebook, joined *model.Book, whose string) error {
	got, err := rb.Select(ctx, "SELECT other_rulebook FROM rulebook_base WHERE NOT EXISTS (SELECT 1 FROM rulebook_bases) ORDER BY other_rulebook")
	if err != nil {
		return fmt.Errorf("read what the rulebook takes from others: %w", err)
	}
	var names []string
	for _, row := range got.Rows {
		names = append(names, cell[string](row[0]))
	}
	if joined != nil {
		for _, id := range identitiesOf(*joined) {
			if id.Base != nil && !composedOver(id) {
				names = append(names, id.Base.Name)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	// a release's tables are another party's: a name there may be an address
	from := names[0]
	if model.SecretFault(from) != "" {
		from = "another one (its name is not shown)"
	}
	return &queryNotReady{msg: fmt.Sprintf("%s takes rules from %s, which its tables do not hold, so a query would answer from a part of the rules", whose, from)}
}
