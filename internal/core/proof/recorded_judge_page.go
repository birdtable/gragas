package proof

import (
	"slices"
	"strings"
)

// The judges of what a browser is given: the page a sign-in ends on, and how long a file may be used again.

const (
	deepLinkList   = "deep-link-list"
	deepLinkItem   = "deep-link"
	servedFileItem = "served-file"
)

const (
	servedHashed = "hashed"
	servedEntry  = "entry"
)

func pageItems() []itemRow {
	link := recordKey{kind: textKind, form: &valueForm{bad: notADeepLink}}
	return []itemRow{
		{deepLinkList, true, "", "test", map[string]recordKey{"links": manyKey(0, notADeepLink)}},
		// Where the sign-in landed is any address, whole where it is on another origin.
		{deepLinkItem, true, "link", "test", map[string]recordKey{
			"link": link, "asked_sign_in": flagKey(), "landed": textKey(),
		}},
		{servedFileItem, true, "path", "test", map[string]recordKey{
			"path": {kind: textKind, form: &valueForm{bad: notAServedPath}}, "kind": wordKey(servedHashed, servedEntry),
			"status": statusKey(), "cache_control": textKey(),
		}},
	}
}

func pageJudges() []RecordedJudge {
	return []RecordedJudge{
		{"link-after-sign-in", []string{deepLinkList, deepLinkItem}, judgeLinkAfterSignIn},
		{"cache-headers", []string{servedFileItem}, judgeCacheHeaders},
	}
}

// notAnAddress is why s is not an address on the page's own origin, as a browser writes it.
func notAnAddress(s string) string {
	switch {
	case len(s) > 512 || !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//"):
		return "not an address of at most 512 that begins with one /"
	case strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' || r == '\\' }):
		return "not printable ASCII with no space and no backslash"
	}
	return ""
}

// notADeepLink is why s is not a deep link, which may hold a query and a fragment. The home page is none: a sign-in
// that forgets where it came from ends there too.
func notADeepLink(s string) string {
	if s == "/" {
		return "the home page, which is no deep link"
	}
	return notAnAddress(s)
}

// notAServedPath is why s is not the path a file is served at.
func notAServedPath(s string) string {
	if strings.ContainsAny(s, "?#") {
		return "holds more than a path"
	}
	return notAnAddress(s)
}

// judgeLinkAfterSignIn: each listed deep link, opened signed out, shows a sign-in, and the page is at that link after
// it. With one link alone a sign-in that always ends on that page would pass.
func judgeLinkAfterSignIn(b *bench) {
	links := b.heldTo(listing{
		deepLinkList, "links", deepLinkItem, "link", func(it RecordItem) string { return it.Values.Text("link") },
		"the list names no deep link", "a deep link the list does not name",
	})
	if list, ok := b.held(deepLinkList); ok {
		b.shows(len(list.Values.List("links")) != 1, list, nil,
			"the list names one deep link alone, so a sign-in that always ends there would pass")
	}
	var judged []RecordItem
	for _, it := range links {
		labels := labelled("link", it.Values.Text("link"))
		if !yes(it, "asked_sign_in") {
			b.ran(false, it, labels, "no sign-in was shown, so nothing was kept over one")
			continue
		}
		judged = append(judged, it)
		// Where it landed is not said: an address after a sign-in may hold a code of it.
		b.finds(it.Values.Text("landed") != it.Values.Text("link"), it, labels, "the page after the sign-in is not at the link", 0)
	}
	b.judged(judged)
}

// judgeCacheHeaders: each file with a hash in its name is answered with immutable, and each HTML entry so that it is
// asked for again.
func judgeCacheHeaders(b *bench) {
	files := b.all(servedFileItem)
	if len(files) == 0 {
		return
	}
	served := map[string]bool{}
	var judged []RecordItem
	for _, it := range files {
		labels, kind := labelled("path", it.Values.Text("path")), it.Values.Text("kind")
		if whole(it, "status") != 200 {
			b.ran(false, it, labels, "the file was not answered with 200")
			continue
		}
		served[kind] = true
		header := it.Values.Text("cache_control")
		if strings.Contains(header, `"`) {
			b.shows(false, it, labels, "the header holds a quoted part, which is not read")
			continue
		}
		judged = append(judged, it)
		cache := cacheWords(header)
		if kind == servedEntry {
			b.finds(!cache.askedAgain(), it, labels, "the HTML entry may be used again without asking", 0)
			continue
		}
		b.finds(!cache.has("immutable"), it, labels, "a hashed file is answered without immutable", 0)
		b.finds(cache.has("immutable") && cache.endsImmutable(), it, labels, "a hashed file is asked for again beside immutable", 0)
	}
	for _, kind := range []string{servedHashed, servedEntry} {
		if !served[kind] {
			b.missing(servedFileItem, nil, kind)
		}
	}
	b.judged(judged)
}

// cacheControl is the directives of a Cache-Control header in small letters, each with every value it was given. One
// with no value has an empty one.
type cacheControl map[string][]string

func cacheWords(header string) cacheControl {
	out := cacheControl{}
	for part := range strings.SplitSeq(strings.ToLower(header), ",") {
		name, value, _ := strings.Cut(part, "=")
		if name = strings.TrimSpace(name); name != "" {
			out[name] = append(out[name], strings.TrimSpace(value))
		}
	}
	return out
}

// has is whether the directive stands by itself. no-cache with a value is about the header it names alone.
func (c cacheControl) has(name string) bool {
	return slices.Contains(c[name], "")
}

// noAge is whether an age is 0. One that is no number is not: who reads it may take it for any.
func noAge(value string) bool { return value != "" && strings.Trim(value, "0") == "" }

// zero is whether no value of the directive is an age over 0.
func (c cacheControl) zero(name string) bool {
	return !slices.ContainsFunc(c[name], func(value string) bool { return !noAge(value) })
}

// askedAgain is whether no cache uses the answer a second time before it asks.
func (c cacheControl) askedAgain() bool {
	if c.has("no-store") || c.has("no-cache") {
		return true
	}
	return len(c["max-age"]) > 0 && c.zero("max-age") && c.zero("s-maxage") && c.zero("stale-while-revalidate")
}

// endsImmutable is whether a directive beside immutable has the file asked for again all the same.
func (c cacheControl) endsImmutable() bool {
	return c.has("no-store") || c.has("no-cache") || slices.ContainsFunc(c["max-age"], noAge)
}
