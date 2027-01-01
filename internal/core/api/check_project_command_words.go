package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// The words of a command, read one by one for what they say of a tool's
// program.

// commandReader reads the commands of one stretch in order: a change of folder
// counts for what stands after it, up to the parenthesis that closes it.
type commandReader struct {
	program string
	step    toolStep
	// at is the folder the next command runs in, from where the stretch starts,
	// and outer those of the parentheses around it.
	at    string
	outer []string
	// of the command being read
	runs, flagged, handed, moving, listing, picks, named, valued bool
	// fetches is a command that runs the program it is handed, by its version
	// where one is named.
	fetches bool
	// lines are the words a run of the program may start with, said those the
	// command has after it, up to its first flag or path, where told ends them,
	// and held counts the packages of the commands before it.
	lines [][]string
	said  []string
	told  bool
	held  int
	// before is the word read last, and chdir says that it was go's -C, whose
	// folder still leaves the next word go's.
	before string
	chdir  bool
}

// line adds what the commands of line do.
func (r *commandReader) line(line string) {
	for _, word := range strings.FieldsFunc(line, func(c rune) bool { return strings.ContainsRune(" \t\r\n\"'`", c) }) {
		for strings.HasPrefix(word, "(") {
			r.outer, word = append(r.outer, r.at), word[1:]
		}
		ends := strings.ContainsAny(word, ";&|")
		word = strings.TrimRight(word, ";&|,")
		closed := 0
		for strings.HasSuffix(word, ")") && !strings.Contains(word, "(") {
			word, closed = word[:len(word)-1], closed+1
		}
		r.word(word)
		if ends || closed > 0 {
			r.end()
		}
		for ; closed > 0 && len(r.outer) > 0; closed-- {
			r.at, r.outer = r.outer[len(r.outer)-1], r.outer[:len(r.outer)-1]
		}
	}
	r.end()
}

// word reads one word of a command.
func (r *commandReader) word(word string) {
	r.listing = r.listing && !strings.ContainsAny(word, "<>")
	flag, value, joined := strings.Cut(word, "=")
	r.tell(word)
	if r.runs && isPackagePath(word) {
		r.packagePath(word)
	}
	r.fetches = r.fetches || slices.Contains([]string{"npx", "bunx", "dlx", "exec"}, word) || r.before == "go" && word == "run"
	switch {
	case r.chdir:
		r.chdir = false // the folder: the word after it follows go
	case r.before == "go" && flag == "-C":
		r.chdir = !joined
	default:
		r.before = word
	}
	switch {
	case r.moving && word != "":
		r.at, r.moving = path.Join(r.at, word), false
	case word == "cd":
		r.moving = true
	case r.runs && (r.flagged || r.listing) && word != "" && !strings.HasPrefix(word, "-"):
		r.hand(word)
	case r.runs && joined && isProjectFlag(flag):
		r.listing = builds(flag)
		r.step.build = r.step.build || r.listing
		r.hand(value)
	case r.runs && isProjectFlag(word):
		r.flagged, r.listing = true, builds(word)
		r.step.build = r.step.build || r.listing
	case word == "--filter" || word == "--prefix" || flag == "-C":
		r.picks = true
	case r.isProgram(word):
		r.runs = true
	}
}

// tell takes word as one the command says after the program, while those are
// plain words.
func (r *commandReader) tell(word string) {
	if !r.runs || r.told || word == "" {
		return
	}
	if r.told = !isPlainWord(word); !r.told {
		r.said = append(r.said, word)
	}
}

// isProgram says whether word names the program.
func (r *commandReader) isProgram(word string) bool {
	name := path.Base(word)
	if r.fetches {
		name, _, _ = strings.Cut(name, "@")
	}
	return name == r.program
}

// packagePath reads a path that stands after the program: a config's or a
// redirection's is no package, and after a flag that holds no value it may be
// the flag's own, unless it ends in /... .
func (r *commandReader) packagePath(word string) {
	switch {
	case r.before == "-c" || r.before == "--config" || strings.HasSuffix(r.before, ">"):
	case strings.HasPrefix(r.before, "-") && !strings.Contains(r.before, "=") && !strings.HasSuffix(word, "..."):
		r.valued = true
	default:
		r.step.packages, r.named = append(r.step.packages, namedPackage{path.Join(".", r.at), word}), true
	}
}

// hand takes config as handed to the program.
func (r *commandReader) hand(config string) {
	r.step.moved = r.step.moved || varies(config)
	r.step.configs = append(r.step.configs, path.Join(r.at, config))
	r.flagged, r.handed = false, true
}

// end closes the command being read.
func (r *commandReader) end() {
	if r.runs {
		r.step.moved = r.step.moved || r.picks || varies(r.at)
		if !r.handed && !r.flagged {
			r.step.dirs = append(r.step.dirs, path.Join(".", r.at))
		}
		switch {
		case len(r.lines) > 0 && !slices.ContainsFunc(r.lines, func(line []string) bool { return slices.Equal(line, r.said) }):
			r.step.packages = r.step.packages[:r.held]
		case r.named:
		case r.valued:
			r.step.unsure = append(r.step.unsure, path.Join(".", r.at))
		default:
			r.step.plain = append(r.step.plain, path.Join(".", r.at))
		}
	}
	r.runs, r.flagged, r.handed, r.listing, r.picks, r.named = false, false, false, false, false, false
	r.valued, r.fetches, r.chdir = false, false, false
	r.said, r.told, r.held = nil, false, len(r.step.packages)
}

// isPlainWord says whether word is neither a flag nor a path, nor holds what a
// shell fills in or takes for itself.
func isPlainWord(word string) bool {
	return !strings.HasPrefix(word, "-") && !isPackagePath(word) && !strings.ContainsAny(word, "/<>$*{#\\")
}

// wordsOfRun are the plain words that stand after the program in each of m's
// run lines.
func wordsOfRun(m plugin.Tool) [][]string {
	var out [][]string
	for _, line := range []*string{m.Wiring.RunLine, m.Wiring.RunLineAll} {
		if line == nil {
			continue
		}
		read := commandReader{program: runProgram(m)}
		for word := range strings.FieldsSeq(*line) {
			if read.runs && !isPlainWord(word) {
				break
			}
			read.word(word)
		}
		if read.runs {
			out = append(out, read.said)
		}
	}
	return out
}

// isPackagePath says whether word names packages by their path.
func isPackagePath(word string) bool {
	return word == "." || strings.HasSuffix(word, "...") || strings.HasPrefix(word, "./") ||
		strings.HasPrefix(word, "../") || strings.HasSuffix(word, ".go")
}

// builds says whether flag takes a list of configs.
func builds(flag string) bool { return flag == "-b" || flag == "--build" }
