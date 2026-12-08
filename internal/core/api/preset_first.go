package coreapi

import (
	"fmt"
	"strconv"
	"strings"
)

// firstDifference names the first line at which have is not want: its number,
// what the tree holds there and what the book makes, each cut to a short
// quote. A file that ends early or runs on names the missing or extra line.
func firstDifference(have, want []byte) string {
	_, s := firstDifferenceAt(have, want, "the book makes")
	return s
}

// firstDifferenceAt is firstDifference with the maker named as makes says, and
// the number of the line too, 0 when the bytes differ and no line does.
func firstDifferenceAt(have, want []byte, makes string) (int, string) {
	h, w := strings.SplitAfter(string(have), "\n"), strings.SplitAfter(string(want), "\n")
	for i := 0; i < max(len(h), len(w)); i++ {
		var a, b string
		if i < len(h) {
			a = h[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a == b {
			continue
		}
		switch {
		case i >= len(h) || a == "":
			return i + 1, fmt.Sprintf("line %d is missing: %s %s", i+1, makes, quoteLine(b))
		case i >= len(w) || b == "":
			return i + 1, fmt.Sprintf("line %d is not one %s: it holds %s", i+1, makes, quoteLine(a))
		}
		return i + 1, fmt.Sprintf("line %d holds %s, %s %s", i+1, quoteLine(a), makes, quoteLine(b))
	}
	return 0, "the bytes differ"
}

// quoteLine is line quoted, its newline kept visible, cut to 60 bytes.
func quoteLine(line string) string {
	const most = 60
	if len(line) > most {
		return strconv.Quote(line[:most]) + "…"
	}
	return strconv.Quote(line)
}
