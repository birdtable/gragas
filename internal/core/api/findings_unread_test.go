package coreapi

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// unopened is a project whose files cannot be read, for err.
type unopened struct{ err error }

func (u unopened) Open(string) (fs.File, error) { return nil, u.err }

// TestAnUnreadExemptionsFileSaysNoListedName: the system's words for a file it
// could not read are masked as the file's own are.
func TestAnUnreadExemptionsFileSaysNoListedName(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := exemptionFindings(unopened{errors.New("zorbquux is in the way")}, model.Book{}, "2026-01-01", memberSay(names))
	if len(got) != 1 || strings.Contains(got[0].Msg+got[0].Entity, "zorbquux") {
		t.Errorf("got %+v", got)
	}
}

// TestAQueryOfSettingsSaysNoListedName: the answer of a query holds neither a
// listed name nor a login of a setting that does not exist.
func TestAQueryOfSettingsSaysNoListedName(t *testing.T) {
	t.Parallel()
	for secret, mark := range map[string]string{"zorbquux": "zorbquux", "https://bob:zq@example.com/x": "bob:zq"} {
		w := porttesting.NewWorld(t)
		root := w.Seed("/book", map[string]string{"rulebook.jsonl": `{"name":"example"}` + "\n", ".gragas/settings.json": `{"x\t` + secret + `":1}` + "\n"})
		w.SeedOutside("/names", "zorbquux\n")
		ports, tables := w.Ports(), []string{}
		ports.Store = emptied{tables: &tables}
		a, err := Query(t.Context(), ports, root, "/names", ports.Schema, model.QueryAsk{SQL: "SELECT id FROM rules"})
		if err != nil || len(a.Findings) != 1 || strings.Contains(a.Findings[0].Msg+a.Findings[0].Entity, mark) {
			t.Errorf("Query = %+v, %v", a.Findings, err)
		}
	}
}
