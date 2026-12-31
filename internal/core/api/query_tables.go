package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bookTables are the table files of the rulebook at root and their folder.
func bookTables(tree port.Tree, root model.Root) (string, []model.StoreFile, error) {
	if _, err := findBook(tree, root); err != nil {
		return "", nil, err
	}
	return tableFiles(tree, root)
}

// pinnedTables are the table files of the rulebook l's pin names, once it can
// judge the project: a folder's own, or those a release lists at its root,
// each with the digest the list gives it. A release that lists none holds its
// rules in its bundle alone.
func pinnedTables(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (dir string, out []model.StoreFile, joined *model.Book, unheld model.QueryUnheld, err error) {
	if l.Pin.Version == "" {
		rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
		if err != nil {
			return "", nil, nil, unheld, err
		}
		dir, files, err := bookTables(p.Tree, l.Rulebook)
		if err != nil {
			return "", nil, nil, unheld, err
		}
		g, err := proof.Read(p.Tree, l.Rulebook, rep.Dir, gridDecoder(p, ask.Releases.Contracts))
		if err != nil {
			return "", nil, nil, unheld, fmt.Errorf("read the proof grid: %w", err)
		}
		// status reads no chain in a project, so nothing is blocked here.
		facts, err := standingFiles(rep.Book, proof.Truths(rep.Book, g.Cells), model.Chain{})
		if err != nil {
			return "", nil, nil, unheld, err
		}
		history, err := bookHistoryFiles(p.Tree, l.Rulebook, dir)
		if anyOnTrial(rep.Book.Rules) {
			unheld.Trials = trialsUncounted("the project pins a folder, which has no release to count by", "pin a release")
			if l.Tried != "" {
				unheld.Trials = trialsUncounted(l.Tried+" is no release to count by", "run gragas query without --try-rulebook")
			}
		}
		return dir, append(append(files, facts...), history...), nil, unheld, err
	}
	got, book, err := releaseAtLock(ctx, p, l, ask)
	if err != nil {
		return "", nil, nil, unheld, err
	}
	if book, _, _, err = booksAgree(ctx, p, l, dateOf(ask.Today), book); err != nil {
		return "", nil, nil, unheld, err
	}
	files, unheld, err := bookOfRelease(p, got, book, l.Pin, ask.Releases.Contracts)
	return "", files, joinedOf(got, book), unheld, err
}

// joinedOf is the joined book of got where it is of several rulebooks, else nil.
func joinedOf(got pinnedRelease, book model.Book) *model.Book {
	if got.entries == nil {
		return nil
	}
	return &book
}

// bookOfRelease are the table files a project is judged by over the release
// got, whose book is book: those it lists at its root, with the standing facts,
// the trials and the history it holds, and what it does not hold.
func bookOfRelease(p port.Ports, got pinnedRelease, book model.Book, pin model.Pin, contracts port.Schema) ([]model.StoreFile, model.QueryUnheld, error) {
	var unheld model.QueryUnheld
	files, err := releaseBookTables(p, got, book, pin)
	if err != nil {
		return nil, unheld, err
	}
	g, _, err := gridOf(p.Tree, got, gridDecoder(p, contracts))
	if err != nil {
		return nil, unheld, err
	}
	if err := placeBindings(book.Rules, files); err != nil {
		return nil, unheld, err
	}
	if got.entries != nil {
		if err := heldValues(book.Rules, files); err != nil {
			return nil, unheld, err
		}
	}
	facts, err := standingFiles(book, proof.Truths(book, g.Cells), model.Chain{})
	if err != nil {
		return nil, unheld, err
	}
	counted, err := releaseTrials(p, &got, contracts, book.Rules)
	if err != nil {
		return nil, unheld, err
	}
	trials, err := trialFiles(counted.Releases)
	if err != nil {
		return nil, unheld, err
	}
	facts = append(facts, trials...)
	// A release lists no history.jsonl: its bundle holds the history.
	history, err := historyFiles(got.history)
	unheld.History = got.fromTables
	unheld.Trials = counted.NotCounted
	return append(append(files, facts...), history...), unheld, err
}

// releaseBookTables are the table files of the release got. Those of several
// rulebooks are each one's own, its history among them, joined.
func releaseBookTables(p port.Ports, got pinnedRelease, book model.Book, pin model.Pin) ([]model.StoreFile, error) {
	if got.entries == nil {
		return releaseTables(p.Tree, got.held, pin)
	}
	books := make([]namedTables, 0, len(got.entries))
	for i, e := range got.entries {
		name := pin.Entries()[i].Rulebook
		files, err := releaseTables(p.Tree, e.held, model.Pin{Rulebook: name, Version: pin.Entries()[i].Version})
		if err != nil {
			return nil, err
		}
		history, err := historyFiles(e.history)
		if err != nil {
			return nil, err
		}
		books = append(books, namedTables{name: name, files: append(files, history...)})
	}
	return joinTables(books, book.Rules)
}

// placeBindings gives each binding of rules, read from a release's bundle, the
// n of its row in the release's tables (Binding.Place). A bundle holds no n and
// lists a rule's bindings in its order, so the i-th binding of a rule is its
// i-th row by n.
func placeBindings(rules []model.Rule, files []model.StoreFile) error {
	name := contract.TableFiles()["bindings"]
	places := map[model.RuleID][]int{}
	for _, f := range files {
		if f.Name != name {
			continue
		}
		for line := range bytes.Lines(f.Data) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var row model.BindingPlace
			if err := json.Unmarshal(line, &row); err != nil {
				return &queryNotReady{msg: fmt.Sprintf("%s of the release has a line that is no row: %v", name, err)}
			}
			places[row.Rule] = append(places[row.Rule], row.N)
		}
	}
	for _, r := range rules {
		at := places[r.ID]
		slices.Sort(at)
		for i := range min(len(at), len(r.Bindings)) {
			r.Bindings[i].Place = at[i]
		}
	}
	return nil
}

// joinedEntry is one entry of one tool on one target of one rule.
type joinedEntry struct {
	rule                model.RuleID
	tool, target, entry string
}

// heldValues writes into each binding the table files hold, on a rule's own
// line or as a row of the bindings table, the value the binding of rules has:
// the joined tables say what each rulebook wrote, and rules what holds where
// two of them set a setting two ways.
func heldValues(rules []model.Rule, files []model.StoreFile) error {
	held := valuesByEntry(rules)
	// put writes into row, at member, what the binding of rule it is holds
	put := func(row tableRow, rule, tool, member string) error {
		value, has := held[joinedEntry{rule: model.RuleID(rule), tool: text(row[tool]), target: text(row["target"]), entry: text(row["entry"])}]
		if !has {
			return nil
		}
		var err error
		row[member], err = encoded(value)
		return err
	}
	for i := range files {
		f := &files[i]
		var write func(tableRow) error
		switch f.Name {
		case format.RuleLinesFile:
			write = func(line tableRow) error { return onBindings(line, put) }
		case contract.TableFiles()["bindings"]:
			write = func(row tableRow) error { return put(row, text(row["rule_id"]), "tool_id", "entry_value") }
		default:
			continue
		}
		rows, err := rowsIn(*f)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		var data []byte
		for _, row := range rows {
			if err := write(row); err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
			line, err := encoded(row)
			if err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
			data = append(append(data, line...), '\n')
		}
		f.Data = data
	}
	return nil
}

// valuesByEntry is the value each entry the rules set has.
func valuesByEntry(rules []model.Rule) map[joinedEntry]any {
	held := map[joinedEntry]any{}
	for _, r := range rules {
		for _, b := range r.Bindings {
			if b.Value != nil {
				held[joinedEntry{rule: r.ID, tool: b.Tool, target: string(b.Target), entry: b.Key}] = b.Value
			}
		}
	}
	return held
}

// onBindings has put write into each binding the rule line holds.
func onBindings(line tableRow, put func(row tableRow, rule, tool, member string) error) error {
	if line["bindings"] == nil {
		return nil
	}
	var bindings []tableRow
	if err := json.Unmarshal(line["bindings"], &bindings); err != nil {
		return fmt.Errorf("read the bindings of a rule line: %w", err)
	}
	for _, b := range bindings {
		if err := put(b, text(line["id"]), "tool", "value"); err != nil {
			return err
		}
	}
	var err error
	line["bindings"], err = encoded(bindings)
	return err
}

// releaseTables are the files the Store loads the held release's tables from,
// each read again and held to the digest the release's list gives it.
func releaseTables(tree port.Tree, held release.Fetched, pin model.Pin) ([]model.StoreFile, error) {
	if held.Owner != nil {
		return nil, &queryNotReady{msg: "a release of several rulebooks is read one rulebook at a time"}
	}
	if listedDigest(held, format.RulebookFile) == "" {
		return nil, &queryNotReady{msg: fmt.Sprintf("the release %s of %s holds no %s, and a query reads a rulebook kept as tables", pin.Version, pin.Rulebook, format.RulebookFile)}
	}
	read := map[string]bool{}
	files, err := format.ReleaseStoreFiles(listedTree{Tree: tree, held: held, read: read}, held.Root, standingTables(), contract.MaxDocument)
	if err == nil {
		err = everyListedRead(held, read)
	}
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		return nil, &ParentError{Msg: fmt.Sprintf("%s (the release %s of %s)", refused.Msg, pin.Version, pin.Rulebook), Err: err}
	}
	if err != nil {
		return nil, fmt.Errorf("read the tables of the release %s of %s: %w", pin.Version, pin.Rulebook, err)
	}
	return files, nil
}

// listedTree reads a held release's files only at the digest its list gives.
type listedTree struct {
	port.Tree
	held release.Fetched
	// read are the paths read so far.
	read map[string]bool
}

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
// tables hold its own rules alone, so an answer for a project would be from a part.
func wholeBook(ctx context.Context, rb port.Rulebook, whose string) error {
	got, err := rb.Select(ctx, "SELECT other_rulebook FROM rulebook_base WHERE NOT EXISTS (SELECT 1 FROM rulebook_bases) ORDER BY other_rulebook")
	if err != nil {
		return fmt.Errorf("read what the rulebook takes from others: %w", err)
	}
	if len(got.Rows) == 0 {
		return nil
	}
	// a release's tables are another party's: a name there may be an address
	from := cell[string](got.Rows[0][0])
	if model.SecretFault(from) != "" {
		from = "another one (its name is not shown)"
	}
	return &queryNotReady{msg: fmt.Sprintf("%s takes rules from %s, which its tables do not hold, so a query would answer from a part of the rules", whose, from)}
}
