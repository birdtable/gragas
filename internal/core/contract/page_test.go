package contract

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// promiseOf is the compatibility promise as the spec's section 9 words it.
func promiseOf(spec string) string {
	_, after, _ := strings.Cut(spec, "\n- **Compatibility promise.** ")
	line, _, _ := strings.Cut(after, "\n")
	return line
}

// unlisted are the versions a schema or the engine names that the page's
// changelog has no row for.
func unlisted(page string, versions []string) []string {
	var out []string
	for _, v := range versions {
		if !strings.Contains(page, "\n| "+v+" |") {
			out = append(out, v)
		}
	}
	return out
}

func TestTheContractPageQuotesThePromiseAndListsEachVersion(t *testing.T) {
	t.Parallel()
	page := readRepoFile(t, "contract/README.md")
	promise := promiseOf(readRepoFile(t, "docs/spec.md"))
	if promise == "" || !strings.Contains(page, "\n> "+promise+"\n") {
		t.Errorf("contract/README.md does not quote the spec's promise: %q", promise)
	}
	versions := []string{Current().String()}
	for _, row := range regexp.MustCompile(`(?m)^\| [^|]+ \| [^|]+ \| ([0-9]+\.[0-9]+) \|`).FindAllStringSubmatch(readRepoFile(t, "contract/field-reference.md"), -1) {
		versions = append(versions, row[1])
	}
	if len(versions) < 2 {
		t.Fatal("the field reference names no version")
	}
	if got := unlisted(page, versions); got != nil {
		t.Errorf("no changelog row in contract/README.md for %v", got)
	}
	// The plants: a changed word and a version with no row.
	if strings.Contains(page, strings.Replace(promise, "two minors", "one minor", 1)) {
		t.Error("a changed promise passes")
	}
	if got := unlisted(page, []string{"9.9"}); len(got) != 1 {
		t.Errorf("a version with no row passes: %v", got)
	}
}
