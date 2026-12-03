// Package wcag reads the #rrggbb colours of the repository for their WCAG 2.1
// contrast. The numbers are go-console's measure package. The terminal's
// palette check (host/term) and the token generator's contrast check
// (dev/tokens) both read them here, so the number a person is told in the
// terminal is the number the browser's tokens were held to (cli.look.2,
// web.tokens.8). It is a leaf: it reaches no host and nothing of gragas's.
package wcag

import (
	"errors"
	"fmt"
	"image/color"
	"strconv"

	"github.com/birdtable/go-console/measure"
)

// ErrColour is a colour that is not #rrggbb.
var ErrColour = errors.New("not #rrggbb")

// Luminance is the WCAG relative luminance of a #rrggbb colour, 0 for black
// and 1 for white.
func Luminance(hex string) (float64, error) {
	c, err := parse(hex)
	if err != nil {
		return 0, err
	}
	return measure.RelativeLuminance(c), nil
}

// Contrast is the WCAG ratio of two #rrggbb colours, always at least 1. A
// colour that does not parse is an error.
func Contrast(a, b string) (float64, error) {
	x, err := parse(a)
	if err != nil {
		return 0, err
	}
	y, err := parse(b)
	if err != nil {
		return 0, err
	}
	return measure.ContrastRatio(x, y), nil
}

// parse is the opaque colour #rrggbb names.
func parse(hex string) (color.NRGBA, error) {
	if len(hex) != 7 || hex[0] != '#' {
		return color.NRGBA{}, fmt.Errorf("%q is %w", hex, ErrColour)
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("%q is %w", hex, ErrColour)
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}, nil
}
