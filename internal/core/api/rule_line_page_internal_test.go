package coreapi

import (
	"bytes"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// linePaths is each key of a struct of the rule line, as the page writes its
// path, with whether the line or the item needs it: every key that is never
// left out, and the three the tables require that are.
func linePaths(t reflect.Type, prefix string, out map[string]bool) {
	needed := []string{"origin", "sources[].backs", "pairs[].target"}
	for f := range t.Fields() {
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		path := prefix + name
		out[path] = opts != "omitzero" || slices.Contains(needed, path)
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Slice && ft.Elem().Kind() == reflect.Struct {
			linePaths(ft.Elem(), path+"[].", out)
		} else if ft.Kind() == reflect.Struct {
			linePaths(ft, path+".", out)
		}
	}
}

// The page of rules describes the line gragas reads: its table has a row for
// each key and for no other, and its examples are rule files of the fixture,
// whole, each line in the form gragas writes.
func TestTheFormatPageHoldsTheKeysOfARuleLine(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../../docs/format/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, found := strings.Cut(string(page), "Keys of a rule line:\n\n")
	if !found {
		t.Fatal("the page has no table of the keys of a rule line")
	}
	table, _, _ = strings.Cut(table, "\n\n")
	want := map[string]bool{}
	linePaths(reflect.TypeFor[ruleLine](), "", want)
	rows := map[string]bool{}
	for row := range strings.SplitSeq(table, "\n") {
		cells := strings.Split(row, "|")
		if len(cells) < 4 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			continue
		}
		key := strings.Trim(strings.TrimSpace(cells[1]), "`")
		required, ok := want[key]
		switch _, twice := rows[key]; {
		case twice:
			t.Errorf("%s has two rows", key)
		case !ok:
			t.Errorf("the row %s names no key of a rule line", key)
		case required != (strings.TrimSpace(cells[2]) == "yes"):
			t.Errorf("%s: a line needs it: %t, and the row says %q", key, required, strings.TrimSpace(cells[2]))
		}
		rows[key] = true
	}
	for key := range want {
		if !rows[key] {
			t.Errorf("the key %s has no row", key)
		}
	}
	named := regexp.MustCompile("`([a-z_]+(?:\\[\\])?(?:\\.[a-z_]+(?:\\[\\])?)+|[a-z_]+\\[\\])`")
	// The schema's table below that line names the fields of the rule gragas
	// holds, which internal/repo/docs holds to the schema.
	prose, _, found := strings.Cut(string(page), "\nSchema: [rule.schema.json]")
	_, after, more := strings.Cut(string(page), "\n## Target types")
	if !found || !more {
		t.Fatal("the page has no table of the rule's schema")
	}
	for _, m := range named.FindAllStringSubmatch(prose+after, -1) {
		// Under another first key it is a schema's, which internal/repo/docs holds.
		first, _, _ := strings.Cut(strings.TrimSuffix(m[1], "[]"), ".")
		_, ofLine := want[strings.TrimSuffix(first, "[]")]
		if _, ok := want[strings.TrimSuffix(m[1], "[]")]; ofLine && !ok {
			t.Errorf("the page names %s, which is no key of a rule line", m[1])
		}
	}
	for _, name := range []string{"go/rules/layout.jsonl", "web/rules/forms.jsonl"} {
		data, err := os.ReadFile("../../host/assets/fixture/base/language/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), "```text\n"+string(data)+"```\n") {
			t.Errorf("the page does not hold the fixture's %s whole", name)
		}
		for line := range bytes.Lines(data) {
			r, err := readRuleLine(line)
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			if written, err := writeRuleLine(r); err != nil || !bytes.Equal(written, line) {
				t.Errorf("%s: gragas writes the line of %s another way: %s %v", name, r.ID, written, err)
			}
		}
	}
}
