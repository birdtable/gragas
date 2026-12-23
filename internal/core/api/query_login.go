package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// wordsHidden stands where the database's own words are left out.
const wordsHidden = "the database's words may repeat an address that holds a user or a password before its host, so they are not shown"

// shownWhy is why, what the store says of q when it stopped it, as a refusal
// says it: as it is, or the database's kind of error alone where its words may
// repeat a login. The database quotes a value, a row or a piece of the query,
// and a piece may be cut where no @ is left to know a login by, so what was
// typed is judged too. A limit's words are gragas's own, name no kind and quote
// nothing.
func shownWhy(q model.QueryAsk, why string) string {
	kind, _, found := strings.Cut(why, ": ")
	if !found || !strings.HasSuffix(kind, " Error") || strings.ContainsFunc(kind, func(r rune) bool { return r != ' ' && (r|0x20 < 'a' || r|0x20 > 'z') }) {
		kind = ""
	}
	switch {
	case !holdsLogin(why) && (kind == "" || !typedLogin(q)):
		return why
	case kind == "":
		return wordsHidden
	}
	return kind + ": " + wordsHidden
}

// typedLogin says whether the SELECT of q, or a value given to it by name,
// holds an address with a login.
func typedLogin(q model.QueryAsk) bool {
	return holdsLogin(q.SQL) || slices.ContainsFunc(q.Params, func(p model.QueryParam) bool { return holdsLogin(p.Value) })
}

// holdsLogin says whether an address with a user or a password before its host
// stands anywhere in text. An address is known by the colon and the slash after
// its scheme, as the scheme itself may be cut off. Its host ends at a space, a
// slash, a query or a fragment. A quote ends it too, but for an @ after the
// quote, as a login may hold one.
func holdsLogin(text string) bool {
	for {
		_, after, found := strings.Cut(text, ":")
		if !found {
			return false
		}
		text = after
		host := strings.TrimLeft(after, `/\`)
		if host == after {
			continue
		}
		if end := strings.IndexAny(host, "/\\?# \t\r\n\v\f"); end >= 0 {
			host = host[:end]
		}
		if strings.Contains(host, "@") {
			return true
		}
		if quote := strings.IndexAny(host, "'\"`"); quote >= 0 {
			host = host[:quote]
		}
		if format.AddressLogin("https://" + strings.TrimRight(host, ",.;:!)>")) {
			return true
		}
	}
}
