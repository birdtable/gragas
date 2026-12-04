package kit_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
)

// TestOptionsReadAListOfOneOnlyWhenTheNameSaysSo: an option flag's texts read
// as a binding's options. A name given once is its value, a name given twice a
// list, and a name spelled with [] a list even of one value, so a tool's schema
// that wants a list gets one. A value is never parsed as a list. Risk: a list
// option of one value written as the bare value, which the tool refuses, or an
// old spelling that changes what it writes.
func TestOptionsReadAListOfOneOnlyWhenTheNameSaysSo(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		texts []string
		want  map[string]any
	}{
		"none":                       {nil, nil},
		"a name once is its value":   {[]string{"forbid=style"}, map[string]any{"forbid": "style"}},
		"a value is never a list":    {[]string{"forbid=[style]"}, map[string]any{"forbid": "[style]"}},
		"a name twice is a list":     {[]string{"skip=a", "skip=b"}, map[string]any{"skip": []any{"a", "b"}}},
		"[] makes a list of one":     {[]string{"forbid[]=style"}, map[string]any{"forbid": []any{"style"}}},
		"[] twice is a list of two":  {[]string{"forbid[]=style", "forbid[]=class"}, map[string]any{"forbid": []any{"style", "class"}}},
		"[] values read as a scalar": {[]string{"n[]=3", "on=true"}, map[string]any{"n": []any{int64(3)}, "on": true}},
		"an empty value in a list":   {[]string{"x[]="}, map[string]any{"x": []any{""}}},
	} {
		got, err := kit.Options(c.texts)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Options(%q) = %#v, %v, want %#v", name, c.texts, got, err, c.want)
		}
	}
}

// TestOptionsRefuseATextWithNoNameAndANameGivenBothWays: a text with no name,
// no equals sign or only the [] is refused naming it, and so is a name given
// with [] and without it, which says two things of one option. Risk: an option
// read under an empty name, or a list whose first value's spelling decides it.
func TestOptionsRefuseATextWithNoNameAndANameGivenBothWays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		texts []string
		want  string
	}{
		"no equals sign":    {[]string{"forbid"}, `"forbid" is not name=value or name[]=value`},
		"no name":           {[]string{"=style"}, `"=style" is not name=value`},
		"only the brackets": {[]string{"[]=style"}, `"[]=style" is not name=value`},
		"[] then bare":      {[]string{"forbid[]=a", "forbid=b"}, `"forbid=b" gives forbid both with [] and without it`},
		"bare then []":      {[]string{"forbid=a", "forbid[]=b"}, `"forbid[]=b" gives forbid both with [] and without it`},
	} {
		got, err := kit.Options(c.texts)
		if err == nil || !strings.Contains(err.Error(), c.want) || got != nil {
			t.Errorf("%s: Options(%q) = %#v, %v, want an error saying %s", name, c.texts, got, err, c.want)
		}
	}
}
