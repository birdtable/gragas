package proof

import (
	"path"
	"strings"
)

// The bounds of what one run may change under names-changes, which looks for each path in what the program printed.
const (
	maxChanged = 1000
	maxSought  = 4 * maxChanged
)

// allPassed is judge over sevenSteps, where no command of the project's is meant to fail: one that did not exit 0 refuses a
// run in which judge found nothing. What judge did find stays the answer.
func allPassed(judge func(*stepBench)) func(*stepBench) {
	return func(b *stepBench) {
		judge(b)
		if b.verdict.Answer != RecordNothingFound {
			return
		}
		for _, n := range []int{2, 4, 6} {
			b.passed(n)
		}
	}
}

// eachApply gives look what each of the two runs with --apply in sevenSteps changed, the second only where the first
// left nothing to say. The second need not change anything.
func (b *stepBench) eachApply(look func(n int, c changes)) {
	c, ok := b.applied(4)
	if !ok {
		return
	}
	look(4, c)
	if b.verdict.Answer != RecordNothingFound {
		return
	}
	if c, ok = b.between(5, 7); ok {
		look(6, c)
	}
}

// judgeDryRun: a run without --apply changes nothing, and says at its end how to write.
func judgeDryRun(b *stepBench) {
	c, ok := b.between(1, 3)
	if !ok {
		return
	}
	if n := len(c.all()); n > 0 {
		b.say(RecordFinding, 2, "changed files, and it was not given --apply", int64(n))
		return
	}
	if !b.passed(2) {
		return
	}
	if _, ok := b.applied(4); ok && !says(lastLines(plainText(b.step(2).out), 3), "--apply") {
		b.finds(2, "does not name --apply in its last three lines")
	}
}

// judgeApplyTwice: the same run with --apply once more changes nothing.
func judgeApplyTwice(b *stepBench) {
	if _, ok := b.applied(4); !ok {
		return
	}
	c, ok := b.between(5, 7)
	if n := len(c.all()); ok && n > 0 {
		b.say(RecordFinding, 6, "changed files again", int64(n))
	}
}

// judgeOneFolder: a run with --apply writes in the project's one folder for it alone.
func judgeOneFolder(b *stepBench) {
	if b.folder == "" {
		b.verdict = only(RecordNotChecked, "the row names no folder the command may write in")
		return
	}
	b.eachApply(func(n int, c changes) {
		outside := 0
		for _, p := range c.all() {
			if !strings.HasPrefix(p, b.folder+"/") {
				outside++
			}
		}
		if outside > 0 {
			b.say(RecordFinding, n, "changed files outside the folder the row names", int64(outside))
		}
	})
}

// judgeOneFooter: a dry run names --apply on one line.
func judgeOneFooter(b *stepBench) {
	if _, ok := b.applied(4); !ok || !b.passed(2) {
		return
	}
	if n := linesThatSay(plainText(b.step(2).out), "--apply"); n != 1 {
		b.say(RecordFinding, 2, "does not name --apply on one line and no more", int64(n))
	}
}

// judgeNamesChanges: a run with --apply names each file it changed or deleted, or a folder that holds it.
func judgeNamesChanges(b *stepBench) { b.eachApply(b.namesEach) }

// namesEach holds what step n changed to what that step printed.
func (b *stepBench) namesEach(n int, c changes) {
	if len(c.touched) > maxChanged {
		b.refuse(n, "changed more than 1000 files, more than are looked for")
		return
	}
	said, printed := map[string]pathSaid{}, plainText(b.step(n).out)
	if len(printed) > maxShort {
		b.refuse(n, "printed more than 64 KiB, more than is looked through")
		return
	}
	whole, files := fromRoot(printed), map[pathSaid]int{}
	for _, p := range c.touched {
		best := pathNotSaid
		for at := p; at != "." && best != pathNamed; at = path.Dir(at) {
			if _, sought := said[at]; !sought {
				said[at] = howSaid(printed, at, at != p, whole)
			}
			best = max(best, said[at])
		}
		if len(said) > maxSought {
			b.refuse(n, "changed files in more folders than are looked for")
			return
		}
		files[best]++
	}
	const (
		root = "prints paths from the disk's root or the home folder; run it so that it prints them from the folder"
		bare = "names a changed file only by a word that may be no path; print the folder with a \"/\" at its end, or the file by its path"
	)
	switch {
	case files[pathNotSaid] > 0:
		b.say(RecordFinding, n, "changed files that it does not name", int64(files[pathNotSaid]))
	case files[pathFromRoot] > 0 && files[pathBareWord] > 0:
		b.refuse(n, root+"; and "+bare)
	case files[pathFromRoot] > 0:
		b.refuse(n, root)
	case files[pathBareWord] > 0:
		b.refuse(n, bare)
	}
}

// judgeConfirmByName: --yes alone destroys nothing, and the program asks for the name.
func judgeConfirmByName(b *stepBench) {
	c, ok := b.between(1, 3)
	if !ok {
		return
	}
	switch n := len(c.all()); {
	case n > 0:
		b.say(RecordFinding, 2, "changed files with --yes alone", int64(n))
	case b.step(2).exit == 0:
		b.finds(2, "exited 0 with --yes alone")
	case !says(plainText(b.step(2).err), "--confirm"):
		b.finds(2, "does not name --confirm on its standard error")
	default:
		b.applied(4)
	}
}

// judgeDoneTwice: what is done already is no error.
func judgeDoneTwice(b *stepBench) {
	if b.passed(1) && b.step(2).exit != 0 {
		b.finds(2, "did not exit 0, though there was nothing left to do")
	}
}

// judgeExplainOnly: --explain changes nothing, --apply beside it or not, and gives a source.
func judgeExplainOnly(b *stepBench) {
	c, ok := b.between(1, 3)
	if n := len(c.all()); !ok || n > 0 {
		if ok {
			b.say(RecordFinding, 2, "changed files under --explain", int64(n))
		}
		return
	}
	if b.passed(2) && !holdsAlone(b.step(2).out, "https://", func(_, after string) bool { return after != "" && asciiWord(after[0]) }) {
		b.finds(2, "names no https source")
	}
}

// judgeUnknownKey: a key the program does not know ends it, by its name.
func judgeUnknownKey(b *stepBench) {
	if !b.passed(1) {
		return
	}
	// a word at the start of a line may stand in a text of several lines
	if file := b.step(1).out; !plantedKey.MatchString(file) || strings.Contains(file, `"""`) || strings.Contains(file, "'''") {
		b.refuse(1, "prints no config file with the key planted_unknown")
		return
	}
	switch s := b.step(2); {
	case s.exit == 0:
		b.finds(2, "exited 0 with a key it does not know")
	case !says(plainText(s.err), "planted_unknown"):
		b.finds(2, "does not name the key on its standard error")
	}
}

// judgeUnreadConfig: a config file that is not there is no fault, and one that can't be read ends the program.
func judgeUnreadConfig(b *stepBench) {
	if s := b.step(1); s.exit != 1 || s.out != "" {
		b.refuse(1, "does not show that there is no file of that name")
		return
	}
	if kind, named := b.statSays(3); b.step(3).exit != 0 || !named || kind != "directory" {
		b.refuse(3, "does not show a folder of that name")
		return
	}
	if b.step(2).exit != 0 {
		b.finds(2, "did not exit 0 with no config file there")
	}
	switch s := b.step(4); {
	case s.exit == 0:
		b.finds(4, "exited 0 with a config file it could not read")
	case !says(plainText(s.err), path.Base(b.chosen)):
		b.finds(4, "does not name the config file on its standard error")
	}
}

// judgeWritableConfig: a config file that others may write ends the program.
func judgeWritableConfig(b *stepBench) {
	was, ok := b.othersWrite(1)
	now, also := b.othersWrite(3)
	switch {
	case !ok || !also:
	case was:
		b.refuse(1, "shows a file that others may write")
	case !now:
		b.refuse(3, "shows a file that others may not write")
	case b.passed(2) && b.step(4).exit == 0:
		b.finds(4, "exited 0 with a config file that others may write")
	}
}

// judgeAsksForYes: a program that asks a question names the flag that answers it, and takes it.
func judgeAsksForYes(b *stepBench) {
	switch s := b.step(1); {
	case s.exit == 0:
		b.finds(1, "exited 0 without --yes")
	case !says(plainText(s.err), "--yes"):
		b.finds(1, "does not name --yes on its standard error")
	}
	if s := b.step(2); s.exit != 0 && says(plainText(s.err), "--yes") {
		b.finds(2, "asks for --yes again")
		return
	}
	b.passed(2)
}
