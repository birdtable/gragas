package asking

import (
	"os"
	"slices"
	"testing"
)

// TestOnlyANameHasTheFormOfAName: a word of a-z, digits and hyphens that starts
// with a letter is a name, and no SELECT is.
// Risk: a SELECT taken for a name, so what worked stops.
func TestOnlyANameHasTheFormOfAName(t *testing.T) {
	t.Parallel()
	if IsName("") {
		t.Error(`IsName("") = true, want false`)
	}
	for typed, want := range map[string]bool{
		"find": true, "rules-for-files": true, "a1": true,
		"1a": false, "-a": false, "Find": false, "a_b": false, "SELECT 1": false, "select 1": false, "find\n": false,
	} {
		if got := IsName(typed); got != want {
			t.Errorf("IsName(%q) = %v, want %v", typed, got, want)
		}
	}
}

// TestTheParametersOfAQueryAreThoseItReads: each $name once, and none from a
// quoted text, a quoted name or a comment.
// Risk: a query asks for a value it does not read, so it cannot be run.
func TestTheParametersOfAQueryAreThoseItReads(t *testing.T) {
	t.Parallel()
	const sql = `SELECT $words, '$text', 'it''s $too', "$name" /* $block
$block2 */ FROM t WHERE a = $s OR b = $words -- $line
AND c = $files AND d = $$ $no $$ AND e = $t$ $nor $$ $t$ AND a$b = c$$d`
	if got, want := Params(sql), []string{"words", "s", "files"}; !slices.Equal(got, want) {
		t.Errorf("Params = %q, want %q", got, want)
	}
}

// TestAParameterIsReadWhereTheStoreReadsOne: a comment inside a comment does not
// end the outer one, a letter outside ASCII is a letter of a tag and of a name,
// and a space outside ASCII is none. The store answers each of these with the
// names wanted here and no other.
// Risk: a query asks for a value that stands in a comment or a text.
func TestAParameterIsReadWhereTheStoreReadsOne(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string][]string{
		"SELECT /* /* */ $x */ $s":            {"s"},
		"SELECT /* /* /* */ */ $x */ $s":      {"s"},
		"SELECT /*/ $x */ $s":                 {"s"},
		"SELECT /* a **/ $s":                  {"s"},
		"SELECT /* /* */ $x":                  nil,
		"SELECT $\u00e9$ $x $\u00e9$, $s":     {"s"},
		"SELECT $\u00e9$ $x $e$ $\u00e9$, $s": {"s"},
		"SELECT 1 AS \u00e9$x, $s":            {"s"},
		"SELECT $na\u00efve, $s":              {"na\u00efve", "s"},
		"SELECT\u00a0$x,\u3000$s":             {"x", "s"},
		"SELECT\u2003$x,\u200b$s":             {"x", "s"},
		"SELECT\ufeff$x, $s":                  {"x", "s"},
		"SELECT 1 AS \u0085$x, $s":            {"s"},
	} {
		if got := Params(sql); !slices.Equal(got, want) {
			t.Errorf("Params(%q) = %q, want %q", sql, got, want)
		}
	}
}

// TestAWrongNameIsAnsweredWithTheNearestAndTheNames: a name two letters away or
// less is offered, and of many names ten are listed and the rest counted.
// Risk: a slip answered with another query's name, or a list without an end.
func TestAWrongNameIsAnsweredWithTheNearestAndTheNames(t *testing.T) {
	t.Parallel()
	var set []Query
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "find", "g", "h", "i", "j", "k"} {
		set = append(set, Query{Name: n})
	}
	for typed, want := range map[string]string{"fnd": "find", "finds": "find", "zzzz": "", "z": "", "\u00e9": ""} {
		if got := Nearest(set, typed); got != want {
			t.Errorf("Nearest(%q) = %q, want %q", typed, got, want)
		}
	}
	if got, want := Names(set), "a, b, c, d, e, f, find, g, h, i and 2 more"; got != want {
		t.Errorf("Names = %q, want %q", got, want)
	}
	if got, want := Names(set[:2]), "a, b"; got != want {
		t.Errorf("Names = %q, want %q", got, want)
	}
}

// TestEveryQueryHasANameItCanBeRunBy: a rulebook's query whose name has not the
// form is a finding and is left out, and every shipped name has the form.
// Risk: a query that is kept and can never be run.
func TestEveryQueryHasANameItCanBeRunBy(t *testing.T) {
	t.Parallel()
	shipped, err := os.ReadFile("../../host/assets/" + ShippedFile)
	if err != nil {
		t.Fatal(err)
	}
	set, findings, err := Set(shipped, []byte(`{"name":"Rule_Count","description":"d","sql":"SELECT 1"}`+"\n"))
	if err != nil || len(findings) != 1 || findings[0].Entity != "saved query:Rule_Count" {
		t.Fatalf("Set: %v, findings %+v, want one for Rule_Count", err, findings)
	}
	for _, q := range set {
		if !IsName(q.Name) {
			t.Errorf("%q is kept and has not the form of a name", q.Name)
		}
	}
}
