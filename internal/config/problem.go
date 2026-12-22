package config

import (
	"errors"
	"fmt"
	"strconv"
)

// Kind is how a run ends on a settings problem.
type Kind int

// The three endings a settings problem has.
const (
	// Refused: the file says something gragas will not run with. It is
	// fixed in the file.
	Refused Kind = iota
	// NotReady: something is missing before gragas can start, and Next
	// says what to do.
	NotReady
	// Failed: the file is there and could not be read.
	Failed
)

// Problem is what is wrong with the settings, and how the run ends on it.
// What is the sentence, with no full stop; it may hold a path a person
// chose, which the command tree prints through ui.Name.
type Problem struct {
	Kind Kind
	What string
	// Next is the line that makes it ready, for NotReady.
	Next string
	// Steps is the fix of a file gragas will not read, one step an element,
	// when it takes two or more; What says a fix of one step itself.
	Steps []string
}

func (p *Problem) Error() string { return p.What }

func refused(format string, args ...any) *Problem {
	return &Problem{Kind: Refused, What: fmt.Sprintf(format, args...)}
}

func notReady(next, format string, args ...any) *Problem {
	return &Problem{Kind: NotReady, What: fmt.Sprintf(format, args...), Next: next}
}

// at is a refusal at a line of the settings file: file:line: what.
func at(file string, line int, format string, args ...any) *Problem {
	where := file
	if line > 0 {
		where = fmt.Sprintf("%s:%d", file, line)
	}
	return refused("%s: %s", where, fmt.Sprintf(format, args...))
}

// refusal is what the reader returns for a file it will not read (host/fs's
// Unsafe): another account owns it, its group or others can write it, or it
// is not a regular file (cli.config.12). why ends "the settings file
// <path> ...", and fix is the lines that fix it, one a step,
// empty when there is none.
type refusal interface {
	error
	Refusal() (why string, fix []string)
}

// mountsEntry is a refusal of an entry of GRAGAS_MOUNTS (host/trust's Owned).
type mountsEntry interface {
	MountsEntry() (place int, reason string)
}

// mountRefused refuses the entry of GRAGAS_MOUNTS at place, from 1, or 0 for
// one not told, between before and after. It is named by its place alone, never
// by any part of its path, which can hold a login.
func mountRefused(before string, place int, after string) *Problem {
	entry := "an entry of " + MountsVar
	if place > 0 {
		entry = MountsVar + "'s " + ordinal(place) + " entry"
	}
	p := refused("%s%s %s", before, entry, after)
	p.Next = "take that entry out of " + MountsVar + ", or name the mount itself: the folder the disk is mounted on, as root made it, with no link on the way and no folder above it another account can write"
	return p
}

// ordinal is n as a place is said: 1st, 2nd, 3rd, 4th, 11th.
func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return strconv.Itoa(n) + suffix
}

// readProblem is how a run ends when read failed on the file what (such as
// "the settings file") at path. An error that matches errors.ErrUnsupported
// says this system gives no owner or mode to check, so the file is not read
// and the run is not ready: the check fails closed.
func readProblem(what, path string, err error) *Problem {
	var u refusal
	switch {
	case errors.As(err, &u):
		if m, ok := u.(mountsEntry); ok {
			if place, reason := m.MountsEntry(); reason != "" {
				// no path is said: the file's own may lie under the entry
				return mountRefused(what+" is read with the mounts "+MountsVar+" names, and ", place, reason+", so it is not read")
			}
		}
		why, fix := u.Refusal()
		p := refused("%s %s %s, and it names the programs gragas runs, so it is not read", what, path, why)
		switch len(fix) {
		case 0:
		case 1:
			p.What += ". Fix it with `" + fix[0] + "`"
		default:
			p.Steps = fix
		}
		return p
	case errors.Is(err, errors.ErrUnsupported):
		return notReady("move "+path+" away to run with the defaults",
			"%s %s exists, and its owner and mode cannot be checked on this system, so it is not read", what, path)
	}
	return &Problem{Kind: Failed, What: fmt.Sprintf("%s %s could not be read: %v", what, path, err)}
}
