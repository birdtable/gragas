package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// MaskedSchema is SchemaTables(name) with each name of the list at namesFile
// hidden where the name typed is said back. The rest is the engine's own words.
// A list that cannot be read leaves the name out, so none is said unmasked.
func MaskedSchema(owned port.Owned, namesFile, name string) model.SchemaTables {
	out := SchemaTables(name)
	if out.Usage == "" {
		return out
	}
	switch names, _, err := readBookNames(owned, namesFile); {
	case err != nil:
		out.Usage = "there is no table of that name"
	case names != nil:
		out.Usage = names.Mask(out.Usage)
	}
	return out
}

// SchemaTables is the tables a query can name, by name: the published ones, and
// the project's, which are there in a project alone. A name asks for that table
// alone, and one no table has is a usage that lists those there are. With no
// name it also names the views. It reads no rulebook: every rulebook kept as
// tables has these.
func SchemaTables(name string) model.SchemaTables {
	out := model.SchemaTables{Schema: model.SchemaSchema, Contract: model.ContractVersion, Command: "schema", Tables: []model.SchemaTable{}}
	all := slices.Concat(schemaOf(model.SchemaOfRulebook, slices.Concat(contract.Tables(), []contract.Table{contract.Checkers()}, contract.StandingTables(), contract.HistoryTables())), schemaOf(model.SchemaOfProject, contract.ProjectTables()))
	slices.SortFunc(all, compareNames)
	if name == "" {
		out.Tables, out.Views = all, schemaViews()
		return out
	}
	if i := slices.IndexFunc(all, func(t model.SchemaTable) bool { return t.Name == name }); i >= 0 {
		out.Tables = append(out.Tables, all[i])
		return out
	}
	for _, t := range all {
		out.Known = append(out.Known, t.Name)
	}
	out.Usage = fmt.Sprintf("there is no table %q", ShownWord(name))
	views := schemaViews()
	if i := slices.IndexFunc(views, func(v model.SchemaView) bool { return v.Name == name }); i >= 0 {
		out.Usage = fmt.Sprintf("a query can read %s, which is made from the tables, and its columns are not listed. It holds: %s", name, strings.TrimSuffix(views[i].Comment, "."))
	}
	return out
}

// schemaViews are what a query is offered beside the tables, by name: the views
// of the one list of them, and the tables derived from the rulebook's. A view
// that is not kept over a rulebook alone is there in a project.
func schemaViews() []model.SchemaView {
	var out []model.SchemaView
	for _, t := range contract.CopyTables() {
		out = append(out, model.SchemaView{Name: t.Name, From: model.SchemaOfRulebook, Comment: t.Comment})
	}
	ofRulebook := link.StandingDefinitions()
	for _, o := range link.Offered() {
		v := model.SchemaView{Name: o.Name, From: model.SchemaOfProject, Comment: o.Holds}
		if slices.ContainsFunc(ofRulebook, func(d port.Definition) bool { return d.Name == o.Name }) {
			v.From = model.SchemaOfRulebook
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b model.SchemaView) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func compareNames(a, b model.SchemaTable) int { return strings.Compare(a.Name, b.Name) }

// schemaOf is tables as the schema tells them, each filled from from.
func schemaOf(from string, tables []contract.Table) []model.SchemaTable {
	out := make([]model.SchemaTable, 0, len(tables))
	for _, t := range tables {
		columns := make([]model.SchemaColumn, 0, len(t.Columns))
		for _, c := range t.Columns {
			columns = append(columns, model.SchemaColumn{Name: c.Name, Type: string(c.Type), Key: slices.Contains(t.PrimaryKey, c.Name), Nullable: c.Nullable, Comment: c.Comment})
		}
		out = append(out, model.SchemaTable{Name: t.Name, From: from, Comment: t.Comment, Columns: columns})
	}
	return out
}
