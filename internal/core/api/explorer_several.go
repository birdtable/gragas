package coreapi

// The explorer's page of a project on several rulebooks: the tables joined as
// gragas query joins them, and what each release's files hold, under the name
// of its rulebook.

import (
	"context"
	"path"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// severalPage is the page of l, whose pin lists several rulebooks, from the
// join got of their releases and its book. ask.Releases.Contracts reads the
// grids and the changelogs.
func severalPage(ctx context.Context, p port.Ports, l project.Loaded, got *pinnedRelease, book model.Book, ask ProjectAsk) (pageMade, error) {
	contracts := ask.Releases.Contracts
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	tables, err := releaseBookTables(p, *got, book, l.Pin)
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	if err := placeBindings(book.Rules, tables); err != nil {
		return pageMade{}, maskErr(names, err)
	}
	grid, _, err := gridOf(p.Tree, *got, gridDecoder(p, contracts))
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	trials, err := releaseTrials(p, got, contracts, book.Rules)
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	told, chain, err := severalChain(ctx, p, l.Root, got, book)
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	files, documents, several, err := severalFiles(p, l, got, names)
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	for _, r := range book.Rules {
		for _, name := range r.Books {
			// the ids as the rows say them, or the two would not join
			several.Rules = append(several.Rules, model.PageRuleBook{ID: rowSay(names)(string(r.ID)), Rulebook: textSaid(names, name)})
		}
	}
	rows, err := standingPageRows(ctx, p, pageFacts{root: l.Root, names: names, book: told, chain: &chain, tables: tables, cells: grid.Cells,
		program: ask.Engine, released: true, trials: &trials, documents: &documents, several: &several})
	return pageMade{rows: rows, files: files, names: names, releases: several.Releases}, maskErr(names, err)
}

// severalFiles are each release's listed files under its rulebook's folder,
// none over another's, and the documents the page draws from them, each saying
// whose it is, with the rule ids as the join writes them.
func severalFiles(p port.Ports, l project.Loaded, got *pinnedRelease, names *format.Names) ([]model.File, model.PageDocuments, model.PageSeveral, error) {
	var (
		out     []model.File
		all     model.PageDocuments
		several model.PageSeveral
	)
	id, say := joinedIDs(*got), rowSay(names)
	taken := map[string]bool{}
	for i, e := range got.entries {
		pin := l.Pin.Entries()[i]
		name := textSaid(names, pin.Rulebook)
		several.Releases = append(several.Releases, model.PageBookRelease{Rulebook: name, Version: pin.Version})
		var files []model.File
		for _, f := range e.held.List.Files {
			data, err := listedFile(p.Tree, e.held, f.Path, "the page is not made")
			if err != nil {
				return nil, all, several, err
			}
			files = append(files, model.File{Path: f.Path, Data: data})
		}
		shown, err := shownFiles(files, names)
		if err != nil {
			return nil, all, several, err
		}
		docs, err := pageDocuments(shown)
		if err != nil {
			return nil, all, several, err
		}
		folder := rulebookFolder(name, taken)
		addDocuments(&all, docs, name, folder, func(rule string) string {
			return say(string(id(i, model.RuleID(rule))))
		})
		for _, f := range shown {
			out = append(out, model.File{Path: path.Join(folder, f.Path), Data: f.Data})
		}
	}
	emptyLists(&all)
	return out, all, several, nil
}

// rulebookFolder is the folder of the files of the rulebook said so: its name
// in lower case with each run of anything but a letter or a digit one '-', so
// that it leads nowhere and stands on any disk. A folder already taken is
// numbered, in the pin's order.
func rulebookFolder(said string, taken map[string]bool) string {
	words := strings.FieldsFunc(strings.ToLower(said), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	base := strings.Join(words, "-")
	if base == "" {
		base = "rulebook"
	}
	folder := base
	for n := 2; taken[folder]; n++ {
		folder = base + "-" + strconv.Itoa(n)
	}
	taken[folder] = true
	return folder
}

// addDocuments puts the documents of the rulebook name, whose files stand
// under folder, to all. written is a rule's id as the join writes it.
func addDocuments(all *model.PageDocuments, docs model.PageDocuments, name, folder string, written func(rule string) string) {
	for _, r := range docs.Changelog {
		r.Rulebook = name
		for i := range r.Entries {
			if rule, ok := strings.CutPrefix(r.Entries[i].Entity, "rule:"); ok {
				r.Entries[i].Entity = "rule:" + written(rule)
			}
		}
		all.Changelog = append(all.Changelog, r)
	}
	for _, h := range docs.Health {
		h.Rulebook = name
		all.Health = append(all.Health, h)
	}
	for _, c := range docs.Proof {
		if rule, text, cut := strings.Cut(c.Binding, "#"); cut {
			c.Binding = written(rule) + "#" + text
		}
		all.Proof = append(all.Proof, c)
	}
	for _, m := range docs.RuleMaps {
		m.Rulebook = name
		// Left is a rule of this rulebook, Arrived one of the mapped one
		for i := range m.Rows {
			if m.Rows[i].Left != "" {
				m.Rows[i].Left = written(m.Rows[i].Left)
			}
		}
		all.RuleMaps = append(all.RuleMaps, m)
	}
	for _, preset := range docs.Presets {
		preset.Path = path.Join(folder, preset.Path)
		all.Presets = append(all.Presets, preset)
	}
	for _, c := range docs.Checkers {
		c.Path = path.Join(folder, c.Path)
		all.Checkers = append(all.Checkers, c)
	}
}
