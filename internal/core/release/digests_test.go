package release_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// dg is a digest of 64 copies of the hex digit c.
func dg(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// someRelease is a release's assets and checker code, out of every order the
// file sorts them in.
func someRelease() ([]release.Asset, []model.CheckerRecord) {
	assets := []release.Asset{
		{Path: "renderings/rules.md", Digest: dg("2")},
		{Path: "bundle.json", Digest: dg("1")},
		{Path: "presets/go strict/.golangci.yml", Digest: dg("3")},
	}
	code := []model.CheckerRecord{
		{Name: "wrapcheck-plugin", Publisher: "alex", Digest: dg("a")},
		{Name: "errcheck-policy", Publisher: "box", Digest: dg("b"), From: "base-rules"},
		{Name: "api-lint", Publisher: "alex", Digest: dg("c")},
		{Name: "api-lint", Publisher: "box", Digest: dg("d"), From: "api-rules"},
	}
	return assets, code
}

// TestDigestsIsTheSameBytesInTheFormsOrder: digests.txt is its header, the
// assets by path, the rulebook's own checker code by name, and the references
// by rulebook and name, the same bytes whatever order they are handed in.
func TestDigestsIsTheSameBytesInTheFormsOrder(t *testing.T) {
	t.Parallel()
	assets, code := someRelease()
	got, err := release.Digests(assets, code)
	if err != nil {
		t.Fatal(err)
	}
	want := "gragas-digests 1\n" +
		"asset " + dg("1") + " bundle.json\n" +
		"asset " + dg("3") + " presets/go strict/.golangci.yml\n" +
		"asset " + dg("2") + " renderings/rules.md\n" +
		"checker " + dg("c") + " api-lint alex\n" +
		"checker " + dg("a") + " wrapcheck-plugin alex\n" +
		"reference " + dg("d") + " api-rules api-lint box\n" +
		"reference " + dg("b") + " base-rules errcheck-policy box\n"
	if string(got) != want {
		t.Fatalf("digests.txt is\n%s\nwant\n%s", got, want)
	}
	slices.Reverse(assets)
	slices.Reverse(code)
	again, err := release.Digests(assets, code)
	if err != nil || string(again) != string(got) {
		t.Errorf("the same release in another order is\n%s\n%v; want the same bytes", again, err)
	}
	// the sort is bytewise on the field's UTF-8: an upper case letter sorts
	// before a lower case one, and a letter past ASCII after both
	got, err = release.Digests([]release.Asset{{Path: "é.md", Digest: dg("1")}, {Path: "b.md", Digest: dg("1")}, {Path: "Z.md", Digest: dg("1")}}, nil)
	paths := []string{}
	for _, l := range strings.Split(strings.TrimSpace(string(got)), "\n")[1:] {
		paths = append(paths, l[strings.LastIndex(l, " ")+1:])
	}
	if err != nil || !slices.Equal(paths, []string{"Z.md", "b.md", "é.md"}) {
		t.Errorf("the bytewise order gave %v, %v; want [Z.md b.md é.md]", paths, err)
	}
}

// TestDigestsRefusesALineThatReadsTwoWays: each plant is refused, naming what
// it refused; the control, a path with a space inside it as a line's last
// field, is written.
func TestDigestsRefusesALineThatReadsTwoWays(t *testing.T) {
	t.Parallel()
	plants := []struct {
		name   string
		assets []release.Asset
		code   []model.CheckerRecord
		names  string
	}{
		{"a path with a newline", []release.Asset{{Path: "a.md\nasset " + dg("9") + " b.md", Digest: dg("1")}}, nil, "holds a newline"},
		{"a path with a leading space", []release.Asset{{Path: " a.md", Digest: dg("1")}}, nil, "leading or trailing space"},
		{"a path with a trailing space", []release.Asset{{Path: "a.md ", Digest: dg("1")}}, nil, "leading or trailing space"},
		{"an empty path", []release.Asset{{Path: "", Digest: dg("1")}}, nil, "it is empty"},
		{"a path listed twice", []release.Asset{{Path: "a.md", Digest: dg("1")}, {Path: "a.md", Digest: dg("2")}}, nil, "listed twice"},
		{"an asset with no digest", []release.Asset{{Path: "a.md"}}, nil, "has no digest"},
		{"an upper case digest", []release.Asset{{Path: "a.md", Digest: "sha256:" + strings.Repeat("A", 64)}}, nil, "has no digest"},
		{"a name with a space", nil, []model.CheckerRecord{{Name: "wrap check", Publisher: "alex", Digest: dg("a")}}, "only a line's last field may hold a space"},
		{"a rulebook with a space", nil, []model.CheckerRecord{{Name: "x", Publisher: "alex", Digest: dg("a"), From: "base rules"}}, "only a line's last field may hold a space"},
		{"a publisher with a newline", nil, []model.CheckerRecord{{Name: "x", Publisher: "alex\nchecker", Digest: dg("a")}}, "holds a newline"},
		{"an empty publisher", nil, []model.CheckerRecord{{Name: "x", Digest: dg("a")}}, "it is empty"},
		{"a name listed twice", nil, []model.CheckerRecord{{Name: "x", Publisher: "alex", Digest: dg("a")}, {Name: "x", Publisher: "box", Digest: dg("b")}}, "listed twice"},
		{"checker code with no digest", nil, []model.CheckerRecord{{Name: "x", Publisher: "alex"}}, "has no digest"},
	}
	for _, p := range plants {
		got, err := release.Digests(p.assets, p.code)
		if err == nil || !strings.Contains(err.Error(), p.names) {
			t.Errorf("%s: wrote %q, %v; want it refused with %q", p.name, got, err, p.names)
		}
	}
	got, err := release.Digests([]release.Asset{{Path: "presets/go strict/a.yml", Digest: dg("1")}}, []model.CheckerRecord{{Name: "x", Publisher: "alex and box", Digest: dg("a")}})
	if err != nil || !strings.Contains(string(got), " presets/go strict/a.yml\n") || !strings.Contains(string(got), " x alex and box\n") {
		t.Errorf("control: a space inside a line's last field wrote %q, %v; want it written", got, err)
	}
}
