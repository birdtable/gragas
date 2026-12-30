package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// told is book with each binding's MembersAdd as the plugin of its tool says
// it (link.Told): the chain, the presets and check all join by it. Nothing is
// opened for a book whose entries bring the same options from every binding. A
// plugin that fails to open is the error close gives.
func (r *rankers) told(ctx context.Context, book model.Book) model.Book {
	var all []model.Binding
	for _, rule := range book.Rules {
		if rule.Status == model.Active || rule.Status == model.Trial {
			all = append(all, rule.Bindings...)
		}
	}
	if !link.Differing(all) {
		return book
	}
	r.open(ctx)
	return link.Told(book, r.membersAdd)
}

// membersAdd is the options members_add of tool's open plugin lists for key.
func (r *rankers) membersAdd(tool, key string) []string {
	pl, ok := r.by[tool]
	if !ok {
		return nil
	}
	for _, a := range pl.Manifest().MembersAdd {
		if a.Key == key {
			return a.Options
		}
	}
	return nil
}

// toldEntries sets on preset what told sets on a book's bindings.
func toldEntries(ctx context.Context, plugins port.Plugins, root model.Root, preset []model.PresetEntry) {
	all := make([]model.Binding, len(preset))
	for i, e := range preset {
		all[i] = e.Binding
	}
	if root == "" || !link.Differing(all) {
		return
	}
	rk := newRankers(plugins, root)
	rk.open(ctx)
	said := make([][]string, len(preset))
	for i, e := range preset {
		said[i] = rk.membersAdd(e.Binding.Tool, e.Binding.Key)
	}
	if rk.close() != nil {
		return
	}
	for i := range preset {
		preset[i].Binding.MembersAdd = said[i]
	}
}

// toldBook is book as told gives it, for a read that goes on where a plugin
// does not open and says so itself: its fact is then not given, so nothing of
// its entries joins.
func toldBook(ctx context.Context, plugins port.Plugins, root model.Root, book model.Book) model.Book {
	if root == "" {
		return book
	}
	rk := newRankers(plugins, root).reading(book.Identity)
	told := rk.told(ctx, book)
	if rk.close() != nil {
		return book
	}
	return told
}
