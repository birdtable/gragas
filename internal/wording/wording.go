// Package wording says numbers, sizes, durations, times, dates and lists the
// way the explorer's formatter says them: the two are held to one table,
// explorer/contract/testdata/formats.json. It reads no clock and no zone: a
// time carries the zone it is said in.
package wording

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrNegative is what a size or a duration below zero is refused with.
var ErrNegative = errors.New("wording: a size and a duration are never below zero")

// US is the one locale that is not said the British way.
const US = "en-US"

// Formatter says values in one locale. The zero value is en-GB, as is any
// locale but US.
type Formatter struct{ Locale string }

// Number is v with its thousands grouped and at most two decimals, a half
// rounded away from zero.
func (Formatter) Number(v float64) string { return decimal(v, 2) }

// decimal is v at no more than places decimals. It rounds the shortest decimal
// form of v, as the explorer's runtime does, so 1.005 is 1.01.
func decimal(v float64, places int) string {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	sign := ""
	if rest, ok := strings.CutPrefix(text, "-"); ok {
		sign, text = "-", rest
	}
	whole, frac, _ := strings.Cut(text, ".")
	up := len(frac) > places && frac[places] >= '5'
	frac = (frac + strings.Repeat("0", places))[:places]
	digits := []byte(whole + frac)
	for i := len(digits) - 1; up; i-- {
		if i < 0 {
			digits = append([]byte{'1'}, digits...)
			break
		}
		if up = digits[i] == '9'; up {
			digits[i] = '0'
		} else {
			digits[i]++
		}
	}
	cut := len(digits) - places
	whole, frac = string(digits[:cut]), strings.TrimRight(string(digits[cut:]), "0")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if frac != "" {
		whole += "." + frac
	}
	return sign + whole
}

// Size is bytes in the largest unit of a thousand, at one decimal.
func (Formatter) Size(bytes int64) (string, error) {
	if bytes < 0 {
		return "", ErrNegative
	}
	units := []string{"B", "kB", "MB", "GB", "TB"}
	value, step := float64(bytes), 0
	// From 999.95 a value is shown as 1000, which is the next unit's 1.
	for step < len(units)-1 && value >= 999.95 {
		value /= 1000
		step++
	}
	return decimal(value, 1) + " " + units[step], nil
}

// Duration is d in at most its two largest units, or in milliseconds under a
// second.
func (Formatter) Duration(d time.Duration) (string, error) {
	switch {
	case d < 0:
		return "", ErrNegative
	case d < time.Second:
		return decimal(float64(d)/float64(time.Millisecond), 0) + " ms", nil
	}
	rest := d.Truncate(time.Second)
	var parts []string
	for _, u := range []struct {
		name string
		of   time.Duration
	}{{"d", 24 * time.Hour}, {"h", time.Hour}, {"min", time.Minute}, {"s", time.Second}} {
		whole := rest / u.of
		rest -= whole * u.of
		if whole > 0 && len(parts) < 2 {
			parts = append(parts, decimal(float64(whole), 0)+" "+u.name)
		}
	}
	return strings.Join(parts, " "), nil
}

// Relative is how far then is from now, in the largest whole unit; from thirty
// days on it is the date of then.
func (f Formatter) Relative(then, now time.Time) string {
	diff := then.Sub(now)
	size := diff.Abs()
	const day = 24 * time.Hour
	var of time.Duration
	var unit string
	switch {
	case size < time.Minute:
		return "now"
	case size < time.Hour:
		of, unit = time.Minute, "minute"
	case size < day:
		of, unit = time.Hour, "hour"
	case size < 30*day:
		of, unit = day, "day"
	default:
		return f.Date(then)
	}
	n := int64(diff / of)
	switch {
	case unit == "day" && n == -1:
		return "yesterday"
	case unit == "day" && n == 1:
		return "tomorrow"
	}
	count := max(n, -n)
	said := strconv.FormatInt(count, 10) + " " + unit
	if count != 1 {
		said += "s"
	}
	if n < 0 {
		return said + " ago"
	}
	return "in " + said
}

// Date is the day of t in t's zone. The month names are the three first
// letters of the English ones, as the explorer's are.
func (f Formatter) Date(t time.Time) string {
	if f.Locale == US {
		return t.Format("Jan 2, 2006")
	}
	return t.Format("2 Jan 2006")
}

// DateTime is the day and the minute of t, and the name of t's zone.
func (f Formatter) DateTime(t time.Time) string {
	return f.Date(t) + t.Format(", 15:04 ") + t.Location().String()
}

// List is items as one English list.
func (f Formatter) List(items []string) string {
	last := len(items) - 1
	switch {
	case last < 0:
		return ""
	case last == 0:
		return items[0]
	}
	and := " and "
	if f.Locale == US && last > 1 {
		and = ", and "
	}
	return strings.Join(items[:last], ", ") + and + items[last]
}
