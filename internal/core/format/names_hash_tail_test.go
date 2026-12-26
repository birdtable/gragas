package format

import (
	"errors"
	"strings"
	"testing"
)

// TestAHashLineWithMoreAfterItIsRefused: a line that begins with 64
// hexadecimal digits and holds anything more is refused by its number, with
// nothing of the line. Risk: the line is read as a pattern that never matches,
// so its name is never found and nothing says so.
func TestAHashLineWithMoreAfterItIsRefused(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"a letter count":            hashAlex + " 4",
		"a count and a word":        hashAlex + " 4 marker",
		"a count after a tab":       hashAlex + "\t4",
		"upper-case digits":         strings.ToUpper(hashAlex) + " 4",
		"65 digits":                 hashAlex + "a",
		"two hashes run together":   hashAlex + hashTwoWords,
		"a word against the digits": hashAlex + "marker",
	} {
		_, err := ParseNames([]byte("# c\n" + hashAlex + "\n" + line + "\n"))
		if _, ok := errors.AsType[*BadNames](err); !ok {
			t.Errorf("%s: ParseNames = %v, want a refused line", name, err)
			continue
		}
		const want = "line 3 of the names file begins with 64 hexadecimal digits and holds more: a hashed name is those digits alone, " +
			"and a letter count after them is not read, so write the line again without the count"
		// the whole text is fixed but for the number, so it holds nothing of the line
		if got := err.Error(); got != want {
			t.Errorf("%s: Error() = %q, want %q", name, got, want)
		}
	}
}
