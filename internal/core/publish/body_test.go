package publish

import (
	"slices"
	"testing"
)

// What a rulebook wrote in a section's body is on the page as text or code:
// nothing of it runs where the host builds the page or where it is read.
func TestASectionsBodyRunsNothing(t *testing.T) {
	t.Parallel()
	body := bodyWriter{own: map[string]int{"limits": 1}}
	for in, want := range bodyPlants() {
		if got := body.write(in); got != want {
			t.Errorf("the body %q = %q, want %q", in, got, want)
		}
	}
}

func TestEqualHeadingsGetAnchorsOfTheirOwn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ headings, want []string }{
		{[]string{"Foo", "Foo", "Foo 1"}, []string{"foo", "foo-1", "foo-1-1"}},
		{[]string{"Foo 1", "Foo", "Foo"}, []string{"foo-1", "foo", "foo-2"}},
	} {
		taken := map[string]int{}
		got := make([]string, len(tc.headings))
		for i, h := range tc.headings {
			got[i] = anchorOf(h, taken)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("anchors of %v = %v, want %v", tc.headings, got, tc.want)
		}
	}
}

// bodyPlants are bodies that would run or read something on a docs host, or
// that the writer must keep, with what it writes of each.
func bodyPlants() map[string]string {
	return map[string]string{
		"`import x`":   "<code>&#105;mport x</code>",
		"` export  a`": "<code> &#101;xport &#32;a</code>",
		// where the word ends, in code: no letter and no digit follows it
		"`import <x>`":               "<code>&#105;mport &#60;x&#62;</code>",
		"`import_a <x>`":             "<code>&#105;mport&#95;a &#60;x&#62;</code>",
		"`export`":                   "<code>&#101;xport</code>",
		"`import1 <x>`":              "<code>import1 &#60;x&#62;</code>",
		"`importa <x>`":              "<code>importa &#60;x&#62;</code>",
		"`importé <x>`":              "<code>importé &#60;x&#62;</code>",
		"- ~~~\n  - import x\n  ~~~": "- <pre><code>&#45; import x</code></pre>",
		"> ~~~\n> a\n>  b\n> ~~~":    "> ~~~\n> a\n>  b\n> ~~~",
		"> ~~~\n> {a}\n> \tb\n> ~~~": "> <pre><code>&#123;a&#125;&#10;&#9;b</code></pre>",
		"- | a |\n  |---|\n  - b":    "- | a |\n  | --- |\n\n  - b",
		"- | a | b |\n  |---|---|\n  #\n  `p|{globalThis.x()}`": "- | a | b |\n  | --- | --- |\n\n  <code>p&#124;&#123;globalThis&#46;x&#40;&#41;&#125;</code>",
		"- | a | b |\n  |---|---|\n  # Limits\n  `p|{x()}`":     "- | a | b |\n  | --- | --- |\n\n  **Limits**\n\n  <code>p&#124;&#123;x&#40;&#41;&#125;</code>",
		"`a`[``b`{globalThis.x()}``](c.md)":                     "`a`<code>b&#96;&#123;globalThis&#46;x&#40;&#41;&#125;</code>",
		"999999999. a\n1. ~~~\n   {globalThis.x()}\n   ~~~":     "999999998. a\n999999999. <pre><code>&#123;globalThis&#46;x&#40;&#41;&#125;</code></pre>",
		"- # Limits\n  5. ~~~\n     {globalThis.x()}\n     ~~~": "- **Limits**\n\n  5. <pre><code>&#123;globalThis&#46;x&#40;&#41;&#125;</code></pre>",
		"- <!-- c -->\n  5. ~~~\n     {a}\n     ~~~":            "- &#x3c;\\!-- c --\\>\n\n  5. <pre><code>&#123;a&#125;</code></pre>",
		"import x from \"y\"":                                   "&#x69;mport x from \"y\"",
		"a\n\nexport const a = 1":                               "a\n\n&#x65;xport const a = 1",
		"- a\n\nimport \"x\"":                                   "- a\n\n&#x69;mport \"x\"",
		"- a\nimport \"x\"":                                     "- a\n  &#x69;mport \"x\"",
		"a\nim&#112;ort z":                                      "a\n&#x69;mport z",
		"a&#10;export b":                                        "a export b",
		"{process.exit()}":                                      "&#x7b;process.exit()&#x7d;",
		"<script>alert(1)</script>":                             "&#x3c;script\\>alert(1)&#x3c;/script\\>",
		"a <Tag on={1}/> b":                                     "a &#x3c;Tag on=&#x7b;1&#x7d;/\\> b",
		"<div>\n\nexport const a":                               "&#x3c;div\\>\n\n&#x65;xport const a",
		"[go](javascript:alert(1))":                             "go",
		"[go]( JAVA&#x53;cript:a)":                              "go",
		"[go][r]\n\n[r]: javascript:alert(1)":                   "go",
		"<javascript:alert(1)>":                                 "javascript:alert(1)",
		"![x](data:text/html,a)":                                "x",
		`[a](b.md)`:                                             `a`,
		`[a](/b)`:                                               `a`,
		`[a](//host/x)`:                                         `a`,
		`![x](//host/x)`:                                        `x`,
		`[a](../../.env)`:                                       `a`,
		`![x](../../.env)`:                                      `x`,
		`[a](@site/.env)`:                                       `a`,
		`![x](@site/.env)`:                                      `x`,
		`[a](%2e%2e/c)`:                                         `a`,
		`[a](pathname:///x)`:                                    `a`,
		`[a](file:///etc/passwd)`:                               `a`,
		`[a](javascript&#58;alert)`:                             `a`,
		`![x](mailto:a@b.c)`:                                    `x`,
		`![x](#a)`:                                              `x`,
		`[a](#limits)`:                                          `[a](#limits)`,
		`[a](mailto:a@b.c)`:                                     `[a](mailto:a@b.c)`,
		`![x](http://h/i.png)`:                                  `![x](http://h/i.png)`,
		`[a](<https://h/b c{d}?x=1&y=2>)`:                       `[a](https://h/b%20c%7Bd%7D?x=1&amp;y=2)`,
		"## `a\r{globalThis.x()}`":                              "### \\`a\n\n&#x7b;globalThis.x()&#x7d;\\`",
		"> ~~~\n> a\rimport x from 'y'\n> ~~~":                  "> ~~~\n> a\n> ~~~\n\n&#x69;mport x from 'y'\n\n> ~~~\n> ~~~",
		"| a |\n|---|\n| `a\\\\|{x()}` |":                       "| a |\n| --- |\n| <code>a&#92;&#124;&#123;x&#40;&#41;&#125;</code> |",
		"| a |\r\n|---|\r\n| `b\r{x()}` |":                      "| a |\n| --- |\n| \\`b |\n| &#x7b;x()&#x7d;\\` |",
		"    {a}\n    <b>":                                      "~~~\n{a}\n<b>\n~~~",
		"````\n```js\n{a}\n```\n````":                           "~~~\n```js\n{a}\n```\n~~~",
		"~~~~\n~~~\n~~~~":                                       "~~~~\n~~~\n~~~~",
		"```go\nfunc a() {}":                                    "~~~go\nfunc a() {}\n~~~",
		"```mdx-code-block\n<A/>\n```":                          "~~~\n<A/>\n~~~",
		"``a ` {b}``":                                           "<code>a &#96; &#123;b&#125;</code>",
		"---\ntitle: x\n---":                                    "***\n\n### title: x",
		"# Limits\n\n## Other":                                  "**Limits**\n\n### Other",
		"## A {#limits}":                                        "**A &#x7b;\\#limits&#x7d;**",
		"| a | b |\n|:--|--:|\n| `x\\|y` | <i> |":               "| a | b |\n| :--- | ---: |\n| `x\\|y` | &#x3c;i\\> |",
		"> 1. *a*\n> 2. **b**":                                  "> 1. *a*\n> 2. **b**",
	}
}
