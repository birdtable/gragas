package schema

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// session answers with got and keeps the names it was asked, the document it
// was handed and how the run ended.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	json        bool
	got         model.SchemaTables
	asked       []string
	doc         any
	end         kit.Ending
}

func (s *session) SchemaTables(_ context.Context, name string) model.SchemaTables {
	s.asked = append(s.asked, name)
	return s.got
}
func (s *session) JSON() bool           { return s.json }
func (s *session) Document(v any)       { s.doc = v }
func (s *session) End(e kit.Ending) int { s.end = e; return 1 }
func (s *session) Exit(int) error       { return nil }

func exec(t *testing.T, s *session, args ...string) {
	t.Helper()
	c := New(s)
	c.SetArgs(args)
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatalf("schema %q: %v", args, err)
	}
}

// one is an answer of one table: a key that is never null, and a column that
// may be.
func one() model.SchemaTables {
	return model.SchemaTables{Tables: []model.SchemaTable{{Name: "files", From: model.SchemaOfProject, Comment: "files are files.", Columns: []model.SchemaColumn{
		{Name: "path", Type: "text", Key: true, Comment: "where it is"}, {Name: "size", Type: "integer", Nullable: true, Comment: "how big"},
	}}}}
}

// TestTheSchemaIsDrawnAsTablesOrAsOneTablesColumns: with no name each table is
// a row, with where it is from and its words; with a name the table's words
// stand above a row for each column, its key and null told apart.
// Under the tables one line names the views, those of a project apart.
// Risk: a column that may be null reads as one that never is, or a view only a
// project has is offered for a rulebook.
func TestTheSchemaIsDrawnAsTablesOrAsOneTablesColumns(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args, asked []string
		what        string
		first       []string
		rows        [][]string
	}{
		"every table": {nil, []string{""}, "1 table", []string{"A query can also read what is made from them: words. In a project also: file_rules, file_scopes."}, [][]string{{"files", "project", "files are files."}}},
		"one table": {[]string{"files"}, []string{"files"}, "files, 2 columns", []string{"files are files."},
			[][]string{{"path", "text", "yes", "", "where it is"}, {"size", "integer", "", "yes", "how big"}}},
	} {
		s := &session{got: one()}
		if len(c.args) == 0 {
			s.got.Views = []model.SchemaView{{Name: "file_rules", From: model.SchemaOfProject}, {Name: "file_scopes", From: model.SchemaOfProject}, {Name: "words", From: model.SchemaOfRulebook}}
		}
		exec(t, s, c.args...)
		var notes []string
		var rows [][]string
		for _, b := range s.end.Lead {
			switch b := b.(type) {
			case model.Note:
				notes = append(notes, b.Text)
			case model.Table:
				rows = b.Rows
			}
		}
		if s.end.Word != model.Done || s.end.What != c.what || !slices.Equal(s.asked, c.asked) || !slices.Equal(notes, c.first) || !reflect.DeepEqual(rows, c.rows) {
			t.Errorf("%s: asked %q, ended %+v, want done, %q, the notes %q and the rows %q", name, s.asked, s.end, c.what, c.first, c.rows)
		}
	}
}

// TestASchemaOfNoTableEndsUsage: an empty name asks nothing, and a name no
// table has ends usage with the names there are, on the screen and in the
// document.
// Risk: a script that names a table wrong reads an empty answer as done.
func TestASchemaOfNoTableEndsUsage(t *testing.T) {
	t.Parallel()
	empty := &session{got: one()}
	exec(t, empty, "")
	if empty.end.Word != model.Usage || len(empty.asked) != 0 {
		t.Errorf("an empty name: asked %q, ended %+v, want usage and nothing asked", empty.asked, empty.end)
	}
	none := model.SchemaTables{Usage: `there is no table "fils"`, Known: []string{"files"}}
	for _, asJSON := range []bool{false, true} {
		s := &session{json: asJSON, got: none}
		exec(t, s, "fils")
		if s.end.Word != model.Usage || !reflect.DeepEqual(s.end.Lead, []model.Block{model.List{Items: []string{"files"}}}) || (s.doc != nil) != asJSON {
			t.Errorf("json %v: document %v, ended %+v, want usage and the tables there are", asJSON, s.doc, s.end)
		}
	}
}
