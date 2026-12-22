package asking_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/asking"
)

func TestTheSavedQueriesAreTheShippedRowsAndTheRulebooksOwn(t *testing.T) {
	t.Parallel()
	row := func(name, sql string) string {
		return `{"name":"` + name + `","description":"d","sql":"` + sql + `"}` + "\n"
	}
	shipped := row("b", "SELECT 'shipped b'") + row("d", "SELECT 'shipped d'")
	for _, c := range []struct {
		name    string
		shipped string
		own     []byte
		// want is each row's name and sql, in the order given.
		want    []string
		finding string
		err     string
	}{
		{name: "a rulebook's rows are added in name order", shipped: shipped,
			own:  []byte(row("c", "SELECT 'own c'") + row("a", "SELECT 'own a'")),
			want: []string{"a SELECT 'own a'", "b SELECT 'shipped b'", "c SELECT 'own c'", "d SELECT 'shipped d'"}},
		{name: "a rulebook's row with a shipped name is a finding and the shipped row stands", shipped: shipped,
			own:     []byte(row("d", "SELECT 'own d'")),
			want:    []string{"b SELECT 'shipped b'", "d SELECT 'shipped d'"},
			finding: "saved query:d"},
		{name: "a rulebook without a file gives the shipped rows alone", shipped: shipped,
			want: []string{"b SELECT 'shipped b'", "d SELECT 'shipped d'"}},
		{name: "a shipped line that does not read", shipped: "{\n", err: "the shipped queries"},
		{name: "a rulebook's line that does not read", shipped: shipped, own: []byte("{\n"), err: "the rulebook's queries"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			set, findings, err := asking.Set([]byte(c.shipped), c.own)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("got %v, want an error that names %s", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, q := range set {
				got = append(got, q.Name+" "+q.SQL)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("rows %q, want %q", got, c.want)
			}
			switch {
			case c.finding == "" && len(findings) != 0:
				t.Errorf("findings %v, want none", findings)
			case c.finding != "" && (len(findings) != 1 || findings[0].Entity != c.finding):
				t.Errorf("findings %v, want one of %s", findings, c.finding)
			}
		})
	}
}
