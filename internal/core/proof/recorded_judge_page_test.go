package proof_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

const (
	hashedCache = "public, max-age=31536000, immutable"
	entryCache  = "no-cache"
)

func deepLinks(links string) string { return `{"item":"deep-link-list","links":[` + links + `]}` }

func deepLink(link string, asked bool, landed string) string {
	return fmt.Sprintf(`{"item":"deep-link","link":%q,"asked_sign_in":%t,"landed":%q}`, link, asked, landed)
}

func servedFile(path, kind string, status int, cache string) string {
	return fmt.Sprintf(`{"item":"served-file","path":%q,"kind":%q,"status":%d,"cache_control":%q}`, path, kind, status, cache)
}

func goodPages() []side {
	return []side{
		{judge: "link-after-sign-in", good: []string{
			deepLinks(`"/orders/7?tab=notes#last","/settings"`),
			deepLink("/orders/7?tab=notes#last", true, "/orders/7?tab=notes#last"), deepLink("/settings", true, "/settings"),
		}},
		{judge: "cache-headers", good: []string{
			servedFile("/assets/app-3f9a1c.js", "hashed", 200, hashedCache), servedFile("/", "entry", 200, entryCache),
		}},
	}
}

// TestALinkIsLostOverASignIn holds each listed deep link to be where the page is after a sign-in.
//
// Risk: a sign-in that always ends on the home page passes, or a run that never opened a link signed out does.
func TestALinkIsLostOverASignIn(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	links := goodPages()[0]
	with := func(at int, line string) []string {
		out := append([]string{}, links.good...)
		out[at] = line
		return out
	}
	const order = "/orders/7?tab=notes#last"
	judgeOwn(t, []ownCase{
		{"lands on home", links, with(1, deepLink(order, true, "/")), finding, "not at the link"},
		{"loses the query", links, with(1, deepLink(order, true, "/orders/7#last")), finding, "not at the link"},
		{"loses the fragment", links, with(1, deepLink(order, true, "/orders/7?tab=notes")), finding, "not at the link"},
		{"lands on another origin", links, with(1, deepLink(order, true, "https://shop.example"+order)), finding, "not at the link"},
		{"lands nowhere", links, with(1, deepLink(order, true, "")), finding, "not at the link"},
		{"no sign-in shown", links, with(1, deepLink(order, false, order)), refused, "no sign-in was shown"},
		{"no link opened", links, links.good[:1], unchecked, "a needed item is missing"},
		{"one link not opened", links, links.good[:2], unchecked, "a needed item is missing"},
		{"no link listed", links, []string{deepLinks("")}, unchecked, "names no deep link"},
		{"one link alone", links, []string{deepLinks(`"/settings"`), deepLink("/settings", true, "/settings")}, unchecked, "one deep link alone"},
		{"a link the list leaves out", links, append(with(1, links.good[1]), deepLink("/a", true, "/a")), refused, "the list does not name"},
	})
	for _, link := range []string{"/", "//shop.example/a", "orders", `/\\shop.example`, "/a b", ""} {
		if _, err := judgeRun(t, "link-after-sign-in", []string{deepLinks(`"/a","` + link + `"`)}, nil); err == nil {
			t.Errorf("a list with %q is read", link)
		}
	}
	// The address may hold a code of the sign-in.
	v := judge(t, links, "test", "pass", with(1, deepLink(order, true, "/back?code=zorbcode")))
	if v.Answer != finding || strings.Contains(fmt.Sprintf("%+v", v), "zorbcode") {
		t.Errorf("where the page landed is said: %+v", v)
	}
}

// TestAFileIsCachedOtherwiseThanItsKind holds a hashed file to immutable and an HTML entry to be asked for again.
//
// Risk: an old page is shown after a release, or a run that fetched no such file passes.
func TestAFileIsCachedOtherwiseThanItsKind(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	side := goodPages()[1]
	hashed, entry := side.good[0], side.good[1]
	for _, c := range []struct {
		kind, cache string
		answer      proof.RecordAnswer
		why         string
	}{
		{"hashed", "Immutable , MAX-AGE=60", fine, ""},
		{"hashed", "max-age=31536000", finding, "without immutable"},
		{"hashed", "", finding, "without immutable"},
		{"hashed", "x-immutable", finding, "without immutable"},
		{"hashed", "immutable, no-cache", finding, "beside immutable"},
		{"hashed", "immutable, no-store", finding, "beside immutable"},
		{"hashed", "immutable, max-age=0", finding, "beside immutable"},
		{"hashed", `immutable, private="a"`, unchecked, "quoted part"},
		{"entry", "No-Store", fine, ""},
		{"entry", "max-age=0, must-revalidate", fine, ""},
		{"entry", "no-cache, max-age=600", fine, ""},
		{"entry", "", finding, "without asking"},
		{"entry", "must-revalidate", finding, "without asking"},
		{"entry", "max-age=600", finding, "without asking"},
		{"entry", "max-age=0, max-age=600", finding, "without asking"},
		{"entry", "max-age=soon", finding, "without asking"},
		{"entry", "max-age=0, s-maxage=600", finding, "without asking"},
		{"entry", "max-age=0, stale-while-revalidate=60", finding, "without asking"},
		{"entry", "no-cache=set-cookie", finding, "without asking"},
		{"entry", `no-cache="set-cookie"`, unchecked, "quoted part"},
	} {
		items := []string{servedFile("/a", c.kind, 200, c.cache), entry}
		if c.kind == "entry" {
			items = []string{hashed, servedFile("/a", c.kind, 200, c.cache)}
		}
		v := judge(t, side, "test", "pass", items)
		if v.Answer != c.answer || c.answer != fine && !said(v, c.answer, c.why) {
			t.Errorf("%s with %q: %+v", c.kind, c.cache, v)
		}
	}
	judgeOwn(t, []ownCase{
		{"no hashed file", side, []string{entry}, unchecked, "a needed item is missing: hashed"},
		{"no entry", side, []string{hashed}, unchecked, "a needed item is missing: entry"},
		{"an error page", side, []string{servedFile("/a", "hashed", 404, hashedCache), entry}, refused, "not answered with 200"},
	})
}
