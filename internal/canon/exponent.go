package canon

import "strings"

// maxExponentDigits is how many digits, leading zeros aside, an exponent may
// have. It bounds the exponent of every number gragas reads.
const maxExponentDigits = 5

// maxWholeDigits is how many digits, leading zeros aside, may stand before the
// point of a number with an exponent: a longer one is not read exactly.
const maxWholeDigits = 800

// ExponentOut says whether the decimal number lit is past the bound on a number
// with an exponent: 1 where its exponent makes it too large, or more than
// maxWholeDigits digits stand before its point, -1 where its exponent makes it
// too small, and 0 where it is in the bounds, lit has no exponent, or the digits
// before the exponent are all zero.
func ExponentOut(lit string) int {
	e := strings.LastIndexAny(lit, "eE")
	if e < 0 || !strings.ContainsAny(lit[:e], "123456789") {
		return 0
	}
	digits, sign := lit[e+1:], 1
	if digits != "" && (digits[0] == '+' || digits[0] == '-') {
		if digits[0] == '-' {
			sign = -1
		}
		digits = digits[1:]
	}
	if len(strings.TrimLeft(digits, "0")) > maxExponentDigits {
		return sign
	}
	whole, _, _ := strings.Cut(strings.TrimLeft(lit[:e], "+-"), ".")
	if len(strings.TrimLeft(whole, "0")) > maxWholeDigits {
		return 1
	}
	return 0
}
