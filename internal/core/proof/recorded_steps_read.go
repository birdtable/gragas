package proof

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// listedLine is one line of a listing. sha256sum begins the line of a name it had to escape with a backslash, and no
// such line is read.
var listedLine = regexp.MustCompile(`^([0-9a-f]{64})  \./(.+)$`)

// plantedKey is the key a test plants in a config file, at the start of a line or of an object: not a word of a comment
// or of a value.
var plantedKey = regexp.MustCompile(`(?m)^[ \t]*\{?[ \t]*(?:"planted_unknown"|'planted_unknown'|planted_unknown)[ \t]*[=:]`)

// files is the digest of each file that step n lists, by its path below the listed folder.
func (b *stepBench) files(n int) (map[string]string, bool) {
	if !b.passed(n) {
		return nil, false
	}
	out := map[string]string{}
	for line := range strings.Lines(b.step(n).out) {
		at := listedLine.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if at == nil || !fs.ValidPath(at[2]) {
			return nil, b.refuse(n, "has a line that is no digest and path of a listed file")
		}
		if _, twice := out[at[2]]; twice {
			return nil, b.refuse(n, "lists one file twice")
		}
		out[at[2]] = at[1]
	}
	return out, true
}

// changes is what differs between two listings: the files that were changed or are gone, and those that came.
type changes struct{ touched, came []string }

func (c changes) all() []string { return slices.Concat(c.touched, c.came) }

// between is what differs between the listings of steps from and to.
func (b *stepBench) between(from, to int) (changes, bool) {
	was, ok := b.files(from)
	now, also := b.files(to)
	if !ok || !also {
		return changes{}, false
	}
	var c changes
	for _, p := range canon.SortedKeys(was) {
		if now[p] != was[p] {
			c.touched = append(c.touched, p)
		}
	}
	for _, p := range canon.SortedKeys(now) {
		if _, there := was[p]; !there {
			c.came = append(c.came, p)
		}
	}
	return c, true
}

// applied is what step n, a run that writes, changed between the listings around it. One that fails or changes nothing
// shows no rule.
func (b *stepBench) applied(n int) (changes, bool) {
	c, ok := b.between(n-1, n+1)
	switch {
	case !ok || !b.passed(n):
		return changes{}, false
	case len(c.all()) == 0:
		return changes{}, b.refuse(n, "changed no file, so the run does not show that it writes")
	}
	return c, true
}

// wordByte is whether c is a byte of a word, a letter past ASCII among them.
func wordByte(c byte) bool { return asciiWord(c) || c == '_' || c == '-' || c >= 0x80 }

// says is whether s holds word by itself: --apply is not in --apply-all.
func says(s, word string) bool {
	return holdsAlone(s, word, func(before, after string) bool {
		return (before == "" || !wordByte(before[len(before)-1])) && ends(after)
	})
}

// pathSaid is how a text says a path, the surest last.
type pathSaid int

const (
	pathNotSaid pathSaid = iota
	// pathBareWord: "notes" may be the folder or a word of the sentence.
	pathBareWord
	// pathFromRoot: the run does not tell where its folder lies, so what ends with the path may be another file.
	pathFromRoot
	pathNamed
)

// howSaid is the surest way s says the whole path p: a.md is neither in aa.md nor in b/a.md, and is in ./a.md. A folder
// is not named by a path below it. whole is fromRoot(s).
func howSaid(s, p string, folder bool, whole []bool) pathSaid {
	// a name with no "/" in it is a path only by what stands around it, but for a file's name with a dot
	word, best := !strings.Contains(p, "/") && (folder || !strings.Contains(p, ".")), pathNotSaid
	holdsAlone(s, p, func(before, after string) bool {
		rest, slash := strings.CutPrefix(after, "/")
		if !ends(rest) {
			return false
		}
		if cut, ok := strings.CutSuffix(before, "./"); ok && !strings.HasSuffix(cut, ".") {
			before, slash = cut, true
		}
		switch {
		case strings.HasSuffix(before, "/"):
			if whole[len(before)-1] {
				best = max(best, pathFromRoot)
			}
		case before != "" && (wordByte(before[len(before)-1]) || before[len(before)-1] == '.'):
		case word && !slash:
			best = max(best, pathBareWord)
		default:
			best = pathNamed
		}
		return best == pathNamed
	})
	return best
}

// fromRoot is, for each byte of s, whether it stands in a path from the disk's root or the home folder: one that begins
// with a single "/" or with "~/" after a space, a quote, a bracket or a mark, so that neither x/a.md nor
// https://example.com/a.md is one.
func fromRoot(s string) []bool {
	const marks = " \t\r\n\"'`()[]{}<>=:,;|"
	out, in := make([]bool, len(s)), false
	for i := range len(s) {
		if strings.IndexByte(marks, s[i]) >= 0 {
			in = false
		} else if i == 0 || strings.IndexByte(marks, s[i-1]) >= 0 {
			in = strings.HasPrefix(s[i:], "~/") || s[i] == '/' && !strings.HasPrefix(s[i:], "//")
		}
		out[i] = in
	}
	return out
}

// ends is whether a word is over where after begins: a full stop belongs to it only before another byte of a word.
func ends(after string) bool {
	after = strings.TrimPrefix(after, ".")
	return after == "" || !wordByte(after[0])
}

// holdsAlone is whether s holds word at a place where alone says so of what stands before and after it.
func holdsAlone(s, word string, alone func(before, after string) bool) bool {
	for from := 0; ; {
		at := strings.Index(s[from:], word)
		if at < 0 {
			return false
		}
		at += from
		if alone(s[:at], s[at+len(word):]) {
			return true
		}
		from = at + 1
	}
}

// linesThatSay is how many lines of s hold word by itself.
func linesThatSay(s, word string) int {
	n := 0
	for line := range strings.Lines(s) {
		if says(line, word) {
			n++
		}
	}
	return n
}

// lastLines is the last n lines of s, blank ones at its end left out.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, " \t\r\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// statSays is what a stat step printed before the name it was given.
func (b *stepBench) statSays(n int) (string, bool) {
	return strings.CutSuffix(b.step(n).out, " "+b.chosen+"\n")
}

// othersWrite is whether the mode that step n printed lets the file's group or others write it. A mode that is no octal
// number says nothing of the program, so the run is refused.
func (b *stepBench) othersWrite(n int) (writes, ok bool) {
	said, named := b.statSays(n)
	if b.step(n).exit != 0 || !named {
		return false, b.refuse(n, "does not print the file's mode and its name")
	}
	mode, octal := modeBits(said)
	if !octal {
		return false, b.refuse(n, "prints a mode that is no octal number")
	}
	return mode&b.system.othersWrite != 0, true
}
