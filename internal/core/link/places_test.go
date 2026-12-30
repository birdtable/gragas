package link_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
)

// TestFillPutsAProjectsNamesWhereTheBindingSays: a whole option takes the
// list, an item's values stand in its stead, a field of an item has the item
// once for each value; a place nobody named has the entry wait, and one that
// exempts falls out. Risk: a preset written with a null, or a rule held in
// less than the whole tree without a word.
func TestFillPutsAProjectsNamesWhereTheBindingSays(t *testing.T) {
	t.Parallel()
	places := map[string]link.Place{
		"views":  {Values: []string{"a/**", "b/**"}},
		"layers": {Sets: true, Groups: map[string][]string{"core": {"core/**"}}},
		"tools":  {Values: []string{"t/**"}, Exempts: true},
		"unset":  {},
		"spare":  {Exempts: true},
		"skips":  {Sets: true, Exempts: true, Groups: map[string][]string{"gen": {"g/**"}}},
		"turned": {Values: []string{"!x"}},
		"blank":  {Values: []string{""}},
		"bus":    {Values: []string{"nats"}, One: true},
		"busses": {Values: []string{"a", "b"}, One: true},
	}
	for name, c := range map[string]struct {
		options, fills, want, waits, everywhere, omitted, refused string
	}{
		"no fills":                         {options: `{"a":1}`, want: `{"a":1}`},
		"a whole option":                   {options: `{"files":null}`, fills: `{"/files":"views"}`, want: `{"files":["a/**","b/**"]}`},
		"items, the later first":           {options: `{"deny":[null,"fmt",null]}`, fills: `{"/deny/0":"views","/deny/2":"layers.core"}`, want: `{"deny":["a/**","b/**","fmt","core/**"]}`},
		"excluded":                         {options: `{"files":["x",null]}`, fills: `{"/files/1":"!tools"}`, want: `{"files":["x","!t/**"]}`},
		"an item once a value":             {options: `{"deny":[{"pkg":null,"desc":"d"}]}`, fills: `{"/deny/0/pkg":"views"}`, want: `{"deny":[{"desc":"d","pkg":"a/**"},{"desc":"d","pkg":"b/**"}]}`},
		"waits":                            {options: `{"a":null,"b":null}`, fills: `{"/a":"unset","/b":"spare"}`, waits: "unset", everywhere: "spare"},
		"a group nobody named":             {options: `{"a":null}`, fills: `{"/a":"layers.shell"}`, waits: "layers.shell"},
		"a list a group empties":           {options: `{"a":null,"deny":[null]}`, fills: `{"/a":"layers.core","/deny/0":"layers.shell"}`, waits: "layers.shell"},
		"an option a group takes":          {options: `{"a":null,"deny":null}`, fills: `{"/a":"layers.core","/deny":"layers.shell"}`, waits: "layers.shell"},
		"a mapping a group empties":        {options: `{"a":null,"m":{"k":null}}`, fills: `{"/a":"layers.core","/m/k":"layers.shell"}`, waits: "layers.shell"},
		"a fixed option beside":            {options: `{"deny":[null],"mode":"x"}`, fills: `{"/deny/0":"layers.shell"}`, waits: "layers.shell"},
		"one group of two named":           {options: `{"deny":[null,null]}`, fills: `{"/deny/0":"layers.core","/deny/1":"layers.shell"}`, want: `{"deny":["core/**"]}`, omitted: "layers.shell"},
		"a group's item drops":             {options: `{"d":[{"f":null,"n":"a"},{"f":null,"n":"b"}]}`, fills: `{"/d/0/f":"layers.core","/d/1/f":"layers.shell"}`, want: `{"d":[{"f":"core/**","n":"a"}]}`, omitted: "layers.shell"},
		"a set without a group":            {options: `{"a":null}`, fills: `{"/a":"layers"}`, want: `{"a":{"core":["core/**"]}}`},
		"a group of a plain place":         {options: `{"a":null}`, fills: `{"/a":"spare.core"}`, refused: "filled by one of them"},
		"a list that all fell out":         {options: `{"a":1,"ignores":[null]}`, fills: `{"/ignores/0":"spare"}`, want: `{"a":1}`, everywhere: "spare"},
		"a value that turns":               {options: `{"a":null}`, fills: `{"/a":"turned"}`, refused: "begins with"},
		"an empty value":                   {options: `{"a":null}`, fills: `{"/a":"blank"}`, refused: "is empty"},
		"an item's odd number":             {options: `{"a":[null]}`, fills: `{"/a/00":"views"}`, refused: "names no item"},
		"an exempt item drops":             {options: `{"files":["x",null]}`, fills: `{"/files/1":"!spare"}`, want: `{"files":["x"]}`, everywhere: "spare"},
		"an exempt option drops":           {options: `{"a":1,"skip":null}`, fills: `{"/skip":"spare"}`, want: `{"a":1}`, everywhere: "spare"},
		"two places in one item":           {options: `{"d":[{"a":null,"b":null}]}`, fills: `{"/d/0/a":"views","/d/0/b":"tools"}`, refused: "from two places"},
		"a spot that is not null":          {options: `{"a":["x"]}`, fills: `{"/a":"views"}`, refused: "not null"},
		"a place the book has not":         {options: `{"a":null}`, fills: `{"/a":"gone"}`, refused: "has not"},
		"no such option":                   {options: `{}`, fills: `{"/a":"views"}`, refused: "names no option"},
		"no such item":                     {options: `{"a":[]}`, fills: `{"/a/0":"views"}`, refused: "names no item"},
		"excluding what must be":           {options: `{"a":[null]}`, fills: `{"/a/0":"!views"}`, refused: "exempts nothing"},
		"keys of a mapping":                {options: `{"build":"x","flags":{"publish":null,"0":null}}`, fills: `{"/flags/publish":"views","/flags/0":"bus"}`, want: `{"build":"x","flags":{"0":"nats","publish":["a/**","b/**"]}}`},
		"one thing is bare":                {options: `{"a":null,"l":[null]}`, fills: `{"/a":"bus","/l/0":"bus"}`, want: `{"a":"nats","l":["nats"]}`},
		"two for one":                      {options: `{"a":null}`, fills: `{"/a":"busses"}`, refused: "takes one value"},
		"a key not there":                  {options: `{"flags":{}}`, fills: `{"/flags/publish":"views"}`, refused: "/flags/publish names no key"},
		"a list below two mappings":        {options: `{"rules":{"x":{"files":null}}}`, fills: `{"/rules/x/files":"views"}`, want: `{"rules":{"x":{"files":["a/**","b/**"]}}}`},
		"an item below mappings":           {options: `{"rules":{"x":{"files":["k",null]}}}`, fills: `{"/rules/x/files/1":"views"}`, want: `{"rules":{"x":{"files":["k","a/**","b/**"]}}}`},
		"a field below mappings":           {options: `{"rules":{"x":{"deny":[{"pkg":null}]}}}`, fills: `{"/rules/x/deny/0/pkg":"layers.core"}`, want: `{"rules":{"x":{"deny":[{"pkg":"core/**"}]}}}`},
		"a step that is not there":         {options: `{"rules":{}}`, fills: `{"/rules/x/files":"views"}`, refused: "names no"},
		"a group takes a nested key":       {options: `{"rules":{"x":{"deny":null,"files":null}}}`, fills: `{"/rules/x/files":"layers.core","/rules/x/deny":"layers.shell"}`, waits: "layers.shell"},
		"a list on the way":                {options: `{"rules":[{"x":{"f":null}}]}`, fills: `{"/rules/0/x/f":"views"}`, refused: "no mapping"},
		"six steps":                        {options: `{"a":{}}`, fills: `{"/a/b/c/d/e/f":"views"}`, refused: "at most five"},
		"an exempting place nobody named":  {options: `{"rules":{"x":{"files":[null],"mode":"m"}}}`, fills: `{"/rules/x/files/0":"!spare"}`, want: `{"rules":{"x":{"mode":"m"}}}`, everywhere: "spare"},
		"a mapping that all fell out of":   {options: `{"a":1,"rules":{"x":{"files":[null]}}}`, fills: `{"/rules/x/files/0":"!spare"}`, want: `{"a":1}`, everywhere: "spare"},
		"a group empties a nested list":    {options: `{"a":null,"rules":{"x":{"files":[null]}}}`, fills: `{"/a":"layers.core","/rules/x/files/0":"layers.shell"}`, waits: "layers.shell"},
		"an item of a list in an item":     {options: `{"p":[{"group":["a",null],"m":"x"}]}`, fills: `{"/p/0/group/1":"bus"}`, want: `{"p":[{"group":["a","nats"],"m":"x"}]}`},
		"inner items, the later first":     {options: `{"p":[{"g":[null,"k",null]}]}`, fills: `{"/p/0/g/0":"views","/p/0/g/2":"layers.core"}`, want: `{"p":[{"g":["a/**","b/**","k","core/**"]}]}`},
		"inner items beside a field":       {options: `{"p":[{"f":null,"g":[null]}]}`, fills: `{"/p/0/f":"views","/p/0/g/0":"bus"}`, want: `{"p":[{"f":"a/**","g":["nats"]},{"f":"b/**","g":["nats"]}]}`},
		"an inner item before a field":     {options: `{"p":[{"g":[null],"z":null}]}`, fills: `{"/p/0/g/0":"bus","/p/0/z":"views"}`, want: `{"p":[{"g":["nats"],"z":"a/**"},{"g":["nats"],"z":"b/**"}]}`},
		"an inner list left empty":         {options: `{"a":1,"p":[{"g":[null],"m":"x"},{"g":["k"]}]}`, fills: `{"/p/0/g/0":"spare"}`, want: `{"a":1,"p":[{"m":"x"},{"g":["k"]}]}`, everywhere: "spare"},
		"an exempting place keeps the ban": {options: `{"paths":[{"name":"lodash","allow":[null]}]}`, fills: `{"/paths/0/allow/0":"spare"}`, want: `{"paths":[{"name":"lodash"}]}`, everywhere: "spare"},
		"an item with no key left":         {options: `{"a":1,"p":[{"g":[null]}]}`, fills: `{"/p/0/g/0":"spare"}`, want: `{"a":1}`, everywhere: "spare"},
		"an unnamed group empties a list":  {options: `{"p":[{"g":[null],"m":"x"},{"g":[null]}]}`, fills: `{"/p/0/g/0":"layers.shell","/p/1/g/0":"layers.core"}`, want: `{"p":[{"g":["core/**"]}]}`, omitted: "layers.shell"},
		"an exempt field goes alone":       {options: `{"paths":[{"name":"lodash","allow":null}]}`, fills: `{"/paths/0/allow":"spare"}`, want: `{"paths":[{"name":"lodash"}]}`, everywhere: "spare"},
		"an excluded field goes alone":     {options: `{"p":[{"allow":null,"m":"x"},{"m":"k"}]}`, fills: `{"/p/0/allow":"!spare"}`, want: `{"p":[{"m":"x"},{"m":"k"}]}`, everywhere: "spare"},
		"an exempt field beside a named":   {options: `{"d":[{"a":null,"b":null}]}`, fills: `{"/d/0/a":"skips.gen","/d/0/b":"skips.none"}`, want: `{"d":[{"a":"g/**"}]}`, everywhere: "skips.none"},
		"an exempt field, the only key":    {options: `{"a":1,"d":[{"f":null}]}`, fills: `{"/d/0/f":"spare"}`, want: `{"a":1}`, everywhere: "spare"},
		"an exempt field names the item":   {options: `{"p":[{"name":null,"m":"x"}]}`, fills: `{"/p/0/name":"spare"}`, want: `{"p":[{"m":"x"}]}`, everywhere: "spare"},
		"an unnamed group takes a field":   {options: `{"a":null,"d":[{"f":null,"m":"x"},{"m":"k"}]}`, fills: `{"/a":"layers.core","/d/0/f":"layers.shell"}`, want: `{"a":["core/**"],"d":[{"m":"k"}]}`, omitted: "layers.shell"},
		"a group's list beside exempt":     {options: `{"a":null,"d":[{"f":null,"g":[null]},{"m":"k"}]}`, fills: `{"/a":"layers.core","/d/0/f":"spare","/d/0/g/0":"layers.shell"}`, want: `{"a":["core/**"],"d":[{"m":"k"}]}`, everywhere: "spare", omitted: "layers.shell"},
		"an inner spot below no list":      {options: `{"p":[{"g":"k"}]}`, fills: `{"/p/0/g/0":"bus"}`, refused: "/p/0/g/0 goes on through what is no mapping"},
		"an inner group not named":         {options: `{"p":[{"g":[null,null]}]}`, fills: `{"/p/0/g/0":"layers.core","/p/0/g/1":"layers.shell"}`, want: `{"p":[{"g":["core/**"]}]}`, omitted: "layers.shell"},
		"an inner item that is not null":   {options: `{"p":[{"g":["k"]}]}`, fills: `{"/p/0/g/0":"bus"}`, refused: "/p/0/g/0 names an item that is not null"},
		"no such inner item":               {options: `{"p":[{"g":[null]}]}`, fills: `{"/p/0/g/1":"bus"}`, refused: "/p/0/g/1 names no item"},
		"no such inner list":               {options: `{"p":[{}]}`, fills: `{"/p/0/g/0":"bus"}`, refused: "/p/0/g/0 names a field that is not there"},
		"fills as a list":                  {options: `{}`, fills: `["views"]`, refused: "no mapping"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var options map[string]any
			var fills any
			if err := json.Unmarshal([]byte(c.options), &options); err != nil {
				t.Fatal(err)
			}
			if c.fills != "" {
				if err := json.Unmarshal([]byte(c.fills), &fills); err != nil {
					t.Fatal(err)
				}
			}
			got, err := link.Fill(options, fills, places)
			if c.refused != "" {
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Fatalf("err %v, want one with %q", err, c.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := c.want
			if want == "" {
				want = "null"
			}
			if have, _ := json.Marshal(got.Options); string(have) != want {
				t.Errorf("options %s, want %s", have, want)
			}
			if have := strings.Join(got.Waits, " "); have != c.waits {
				t.Errorf("waits %q, want %q", have, c.waits)
			}
			if have := strings.Join(got.Omitted, " "); have != c.omitted {
				t.Errorf("omitted %q, want %q", have, c.omitted)
			}
			if have := strings.Join(got.Everywhere, " "); have != c.everywhere {
				t.Errorf("everywhere %q, want %q", have, c.everywhere)
			}
			if have, _ := json.Marshal(options); c.fills != "" && strings.Contains(c.options, "null") && !strings.Contains(string(have), "null") {
				t.Errorf("the book's own options changed: %s", have)
			}
		})
	}
}
