package proof

import (
	"slices"
	"strconv"
	"strings"
)

// contractItems is what a run writes of a project's settings and its service's edge.
func contractItems() []itemRow {
	return []itemRow{
		{"setting-probe", true, "setting", "test", map[string]recordKey{
			"setting": labelKey(), "emitted": digestKey(), "repeat": digestKey(), "changed": digestKey(),
		}},
		{"catalogue", true, "", "test", map[string]recordKey{
			"path": textKey(), "digest": digestKey(), "routes": manyKey(1, notARouteText), "public": manyKey(0, notARouteText),
		}},
		{"regenerated", true, "", "test", map[string]recordKey{"output": textKey()}},
		{"generated", true, "path", "test", map[string]recordKey{"path": textKey(), "output": textKey()}},
		{"refusals", true, "", "test", map[string]recordKey{"statuses": statusesKey()}},
		{"shown-action", true, "action", "test", map[string]recordKey{"action": labelKey(), "status": statusKey()}},
		{"hidden-action", true, "action", "test", map[string]recordKey{
			"action": labelKey(), "method": methodKey(), "route": routeKey(), "status": statusKey(),
		}},
		{"unvouched", true, "method route", "test", map[string]recordKey{
			"method": methodKey(), "route": routeKey(), "status": statusKey(),
		}},
		{"uncatalogued", true, "method route", "test", map[string]recordKey{
			"method": methodKey(), "route": routeKey(), "status": statusKey(),
		}},
		{"listener-request", true, "method route listener identities", "test", map[string]recordKey{
			"method": methodKey(), "route": routeKey(), "listener": wordKey("own", "other"),
			"identities": rangeKey(0, 16), "status": statusKey(),
		}},
		{"list", true, "method route", "test", map[string]recordKey{
			"method": wordKey("GET"), "route": routeKey(), "status": statusKey(),
			"allowed": manyKey(0, notALabel), "hidden": manyKey(0, notALabel), "returned": manyKey(0, notALabel),
		}},
		{"single-read", true, "id", "test", map[string]recordKey{"id": labelKey(), "status": statusKey()}},
		{"refusal", true, "method route state", "test", map[string]recordKey{
			"method": methodKey(), "route": routeKey(), "state": labelKey(), "status": statusKey(), "body": digestKey(),
		}},
		{"identity", false, "", "test", map[string]recordKey{"keys": manyKey(1, notALabel)}},
		{"outbound", false, "", "test", map[string]recordKey{"headers": manyKey(0, notAHeader)}},
		{"identity-source", true, "", "test", map[string]recordKey{"identity_headers": manyKey(1, notAHeader)}},
		{"contract", true, "path", "test", map[string]recordKey{"path": textKey(), "digest": digestKey()}},
		{"declared", true, "operation", "test", map[string]recordKey{"operation": labelKey(), "statuses": declaredKey()}},
		{"answered", false, "", "test", map[string]recordKey{"operation": labelKey(), "status": statusKey()}},
		{"up", true, "", "test", map[string]recordKey{"liveness": statusKey(), "readiness": statusKey()}},
		{"broken", true, "dependency", "test", map[string]recordKey{
			"dependency": {kind: textKind, form: &valueForm{bad: notADependency}}, "liveness": statusKey(), "readiness": statusKey(),
		}},
	}
}

// declaredKey is the statuses a contract declares for an operation: a status, a whole class of them or any other.
func declaredKey() recordKey {
	return recordKey{kind: listKind, most: 20, form: &valueForm{bad: notDeclarable, least: 1}}
}

func notDeclarable(s string) string {
	if s == "default" || len(s) == 3 && s[1:] == "XX" && s[0] >= '1' && s[0] <= '5' || notAStatus(s) == "" {
		return ""
	}
	return "not a status, a digit and XX, or default"
}

func notADependency(s string) string {
	if strings.Contains(s, ".") || notALabel(s) != "" {
		return "not a label of 1 to 128 of letters, digits, - and _"
	}
	return ""
}

// notAHeader is why s is not the name of a header.
func notAHeader(s string) string {
	if s == "" || len(s) > 128 || strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") != "" {
		return "not a header's name of 1 to 128 of letters, digits and -"
	}
	return ""
}

// rangeKey is a whole number from low to high.
func rangeKey(low, high int64) recordKey {
	return recordKey{kind: wholeKind, form: &valueForm{low: low, high: high}}
}

func statusKey() recordKey { return rangeKey(100, 599) }

// statusesKey is a list of 1 to 20 statuses, each written as three digits.
func statusesKey() recordKey {
	return recordKey{kind: listKind, most: 20, form: &valueForm{bad: notAStatus, least: 1}}
}

func notAStatus(s string) string {
	if n, err := strconv.Atoi(s); err != nil || n < 100 || n > 599 || s != strconv.Itoa(n) {
		return "not a status of three digits from 100 to 599"
	}
	return ""
}

// valueForm is what the form asks of a value beyond its kind.
type valueForm struct {
	// bad is why a text is not of the form, and empty where it is; nil asks nothing.
	bad func(string) string
	// least is the fewest entries of a list, which holds none twice.
	least int
	// low and high bound a whole number.
	low, high int64
}

// maxMany is the most a list of the contract's items holds.
const maxMany = 1000

// manyKey is a list of at least least texts, none twice, each of the form bad holds it to.
func manyKey(least int, bad func(string) string) recordKey {
	return recordKey{kind: listKind, most: maxMany, form: &valueForm{bad: bad, least: least}}
}

func labelKey() recordKey { return recordKey{kind: textKind, form: &valueForm{bad: notALabel}} }

// notALabel is why s is not a label: a made-up key of a test or a project's own name for a thing.
func notALabel(s string) string {
	if s == "" || len(s) > 128 || strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.") != "" {
		return "not a label of 1 to 128 of letters, digits, - _ and ."
	}
	return ""
}

// methodKey is the method of a request.
func methodKey() recordKey { return wordKey(requestMethods()...) }

func requestMethods() []string {
	return []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
}

// routeKey is a route as the project writes its pattern, the path alone: one shape wherever the form has one.
func routeKey() recordKey { return recordKey{kind: textKind, form: &valueForm{bad: notARoute}} }

func notARoute(s string) string {
	switch {
	case strings.Contains(s, "?"):
		return "holds a query"
	case len(s) > 512 || !strings.HasPrefix(s, "/"):
		return "not a path of at most 512 that begins with /"
	case strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' }):
		return "not printable ASCII with no space"
	case strings.ContainsAny(s, "#@") || strings.Contains(s, "://"):
		return "holds more than a path"
	}
	return ""
}

// notARouteText is why s is not a method, one space and a route.
func notARouteText(s string) string {
	method, route, spaced := strings.Cut(s, " ")
	if !spaced || len(s) > 512 || !slices.Contains(requestMethods(), method) || notARoute(route) != "" {
		return "not a method, one space and a route, at most 512"
	}
	return ""
}

// held is why a list or a number is outside the form, and empty where it is inside.
func (f *valueForm) heldList(l []string) (at int, why string) {
	if len(l) < f.least {
		return -1, "holds fewer than " + strconv.Itoa(f.least)
	}
	seen := make(map[string]bool, len(l))
	for i, s := range l {
		if seen[s] {
			return i, "an entry that is there already"
		}
		seen[s] = true
		if f.bad != nil {
			if why := f.bad(s); why != "" {
				return i, why
			}
		}
	}
	return -1, ""
}

// CitedPaths is each path of the project that the record names a digest of, for a caller to count from the files.
func (r *Record) CitedPaths() []string {
	if r == nil {
		return nil
	}
	var out []string
	for _, it := range r.Items {
		path := it.Values.Text("path")
		if slices.Contains([]string{"catalogue", "generated", "contract", "golden", "surface", quarantineFile, budgetFile, eventRowItem, "lens-prompt", "lens-bad", "lens-control", "claim-artefact"}, it.Name) && path != "" &&
			!slices.Contains(out, path) {
			out = append(out, path)
		}
	}
	return out
}
