package root

// What a command line cobra did not understand looks like: the error, the
// nearest command or flag, and the line to type, on stderr, with the usage
// code (cli.commands.10).

import (
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
)

// errorHandler writes an error the tree returned. A command's own exit code
// is left unprinted: the command printed its ending.
func (s *session) errorHandler(tree *cobra.Command, args []string) func(io.Writer, error) {
	return func(_ io.Writer, err error) {
		// exitErr makes no error of exit.Done, so a code found is a failing one
		if code, ok := errors.AsType[exitCode](err); ok && code != exit.Done {
			return
		}
		lines, next := usageMessage(tree, args, err)
		s.dieSaying(next, lines...)
	}
}

// usageMessage is err said for a person, a line an element, with the line to
// type next in backticks, and that line. When a word of args is an address that
// may hold a login, that is said in err's place, and nothing of it.
func usageMessage(tree *cobra.Command, args []string, err error) (lines []string, next string) {
	msg := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	c, _, ferr := tree.Find(args)
	msg = leftOut(msg, args, err)
	switch {
	case strings.HasPrefix(msg, "unknown command"):
		if len(args) > 0 {
			if near := tree.SuggestionsFor(args[0]); len(near) > 0 {
				return meant(msg, "gragas "+near[0])
			}
		}
		return seeLine(msg, "gragas --help")
	case ferr == nil && strings.HasPrefix(msg, "unknown flag: --"):
		bad := strings.TrimPrefix(msg, "unknown flag: --")
		if near := nearestFlag(c, bad); near != "" {
			return meant(msg, c.CommandPath()+" --"+near)
		}
	}
	if ferr == nil {
		return seeLine(msg, c.CommandPath()+" --help")
	}
	return seeLine(msg, "gragas --help")
}

// leftOut is msg, a text that says words of args back, or what is said in its
// place when one of them is an address that may hold a login.
func leftOut(msg string, args []string, err error) string {
	if why := coreapi.AddressRepeated(args); why != "" {
		msg = why // cobra's text repeats the word it did not take
	}
	if coreapi.HoldsLogin(msg) || coreapi.BareLogin(msg) || quotesALogin(msg, args, err) {
		msg = unrepeated(err) // and a login may stand after other text of it
	}
	return msg
}

// quotesALogin says whether msg quotes a typed word that holds a login: quoting
// writes some characters anew, so the word is judged as typed.
func quotesALogin(msg string, args []string, err error) bool {
	if bad, ok := errors.AsType[*pflag.InvalidValueError](err); ok && wordLogin(bad.GetValue()) {
		return true
	}
	return slices.ContainsFunc(args, func(word string) bool {
		return strings.Contains(msg, strconv.Quote(word)) && wordLogin(word)
	})
}

// wordLogin says whether a word as typed holds a login, with a scheme or not.
func wordLogin(word string) bool { return coreapi.HoldsLogin(word) || coreapi.BareLogin(word) }

// unrepeated says err, whose own words hold a login, without them: the flag and
// what it takes, where a value was not taken.
func unrepeated(err error) string {
	const why = "it holds an address with a login, so it is not shown"
	bad, ok := errors.AsType[*pflag.InvalidValueError](err)
	if !ok {
		return "an argument is not understood, and " + why
	}
	takes := bad.GetFlag().Value.Type()
	switch takes {
	case "bool":
		takes = "true or false"
	case "int":
		takes = "a whole number"
	}
	return "--" + bad.GetFlag().Name + " takes " + takes + ", and is given something else: " + why
}

// meant is msg with the line it nearly names, and that line.
func meant(msg, line string) ([]string, string) {
	return []string{msg, "did you mean `" + line + "`?"}, line
}

// seeLine is msg with the line to see, and that line.
func seeLine(msg, line string) ([]string, string) {
	return []string{msg, "see `" + line + "`"}, line
}

// nearestFlag is the flag of c closest to bad, if it is close enough to be a typo.
func nearestFlag(c *cobra.Command, bad string) string {
	var names []string
	c.Flags().VisitAll(func(f *pflag.Flag) { names = append(names, f.Name) })
	c.InheritedFlags().VisitAll(func(f *pflag.Flag) { names = append(names, f.Name) })
	best, bestD := "", 3
	for _, n := range names {
		if d := distance(bad, n); d < bestD {
			best, bestD = n, d
		}
	}
	return best
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	prev := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur := make([]int, len(br)+1)
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(br)]
}
