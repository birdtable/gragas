package config

import (
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// colonRead is what a refusal says of a source or a mirror that loginColon
// holds for, in place of its text.
const colonRead = "it holds a colon where a login has one, so it is not shown"

// slashes are the two characters that part a path's names, on one system or
// another.
const slashes = `/\`

// loginColon is whether a source or a mirror has a colon where a login has
// one: in its host's part with no port number after it, or with no scheme
// before it that is known here. http is known, though no source may use it, so
// that its refusal can say the address. An absolute path has no host, and
// a file URL has none after one slash or three, of either kind. Square brackets
// hold an IPv6 address, as url.Parse judges one, whose colons are its own: round
// anything else, or never closed, they leave every colon to count.
func loginColon(s string) bool {
	scheme, rest, colon := strings.Cut(s, ":")
	if !colon || filepath.IsAbs(s) {
		return false
	}
	host := strings.TrimLeft(rest, slashes)
	n := len(rest) - len(host)
	switch scheme = strings.ToLower(scheme); {
	case !slices.Contains([]string{"https", "ssh", "file", "http"}, scheme):
		return true
	case scheme == "file" && (n == 1 || n == 3): // a path alone
		return false
	}
	rest = host
	if end := strings.IndexAny(rest, slashes); end >= 0 {
		rest = rest[:end]
	}
	if in, bracket := strings.CutPrefix(rest, "["); bracket {
		ip, after, closed := strings.Cut(in, "]")
		if _, err := url.Parse("//[" + ip + "]"); err != nil || !closed {
			return strings.Contains(rest, ":")
		}
		rest = after
	}
	_, port, colon := strings.Cut(rest, ":")
	_, err := strconv.ParseUint(port, 10, 16)
	return colon && err != nil
}

// anyLoginColon is loginColon of every string in v, a table's keys too.
func anyLoginColon(v any) bool {
	switch x := v.(type) {
	case string:
		return loginColon(x)
	case []any:
		return slices.ContainsFunc(x, anyLoginColon)
	case *ordered.Map:
		return slices.ContainsFunc(x.Keys(), func(k string) bool {
			val, _ := x.Get(k)
			return loginColon(k) || anyLoginColon(val)
		})
	}
	return false
}

// shownSource is shown for a source or a mirror, which says nothing of one that
// loginColon holds for either.
func shownSource(s string) string {
	if !maySecret(s) && loginColon(s) {
		return colonRead
	}
	return shown(s, strconv.Quote(s))
}

// notURL refuses s, a source or a mirror that url.Parse gives err for. err
// quotes s, so it is said only of one that may be shown.
func notURL(p place, s string, err error) *Problem {
	if maySecret(s) || loginColon(s) {
		return p.refuse("is not a URL, and %s", shownSource(s))
	}
	return p.refuse("is not a URL: %v", err)
}

// sawSource is saw for a value of the wrong type where a source or a mirror
// belongs.
func sawSource(v any) string {
	said := ordered.Repr(v)
	if told := shown(said, said); told != "it is "+said || !anyLoginColon(v) {
		return told
	}
	return colonRead
}
