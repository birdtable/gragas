package coreapi

// A rule a comparison names missing beside the weaker lines that leave it out:
// whether the record of those lines is all of why it is missing.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
)

// whyFileNotHeld is what the judgement of a rule file says of an entry that
// does not hold.
const whyFileNotHeld = "its tool config does not hold it"

// missedRule is a rule one comparison found missing: its finding's place among
// the check's, the folders it is missing in and the places in c.weak of the
// weaker lines that comparison named of it.
type missedRule struct {
	rule      builtEntry
	folders   []string
	onFinding int
	lines     []int
}

// explained says of each rule that is missing whether the weaker lines that
// are kept, as kept says of c.weak, are all of why: each of its weaker lines is
// kept, each folder it is missing in is one such a line holds in, the tool left
// no file unread and its placed files are as built.
func (c *placedCheck) explained(kept []bool) map[builtEntry]bool {
	out := map[builtEntry]bool{}
	for _, m := range c.missed {
		before, seen := out[m.rule]
		out[m.rule] = (before || !seen) && c.covered(m) && c.wholly(m.rule, kept)
	}
	return out
}

// covered says whether each folder m is missing in is one a weaker line of its
// comparison holds in.
func (c *placedCheck) covered(m missedRule) bool {
	held := func(folder string) bool {
		return slices.ContainsFunc(m.lines, func(i int) bool {
			return len(c.weak[i].folders) == 0 || slices.Contains(c.weak[i].folders, folder)
		})
	}
	folders := m.folders
	if len(folders) == 0 {
		folders = []string{""}
	}
	return !slices.ContainsFunc(folders, func(f string) bool { return !held(f) })
}

// wholly says whether nothing of rule is left that the kept lines do not
// answer for. A rule with more than one entry of the tool may be missing for an
// entry no line names, so there each must be known to hold, or be known not to
// and be named by a kept line, and there is one such at least. An entry nobody could
// judge may be why the rule is missing, whatever a line names.
func (c *placedCheck) wholly(rule builtEntry, kept []bool) bool {
	if c.gaps[builtEntry{tool: rule.tool}] || len(c.built[rule.tool]) == 0 {
		return false
	}
	for _, b := range c.built[rule.tool] {
		if !c.asBuilt[path.Join(c.l.Folder, b.Path())] {
			return false
		}
	}
	var said []string
	for i, w := range c.weak {
		if w.tool != rule.tool || w.rule != rule.rule {
			continue
		}
		if !kept[i] {
			return false
		}
		for _, l := range w.lines {
			said = append(said, l.Text, l.Theirs)
		}
	}
	return len(c.boundKeys[rule]) < 2 || c.eachAccounted(rule, said)
}

// eachAccounted says whether each entry bound to rule holds, or is off, other
// or absent and named in said, and whether one at least is the latter.
func (c *placedCheck) eachAccounted(rule builtEntry, said []string) bool {
	named := false
	for _, key := range c.boundKeys[rule] {
		judged := 0
		names := slices.ContainsFunc(said, func(s string) bool { return namesKey(s, key) })
		for _, j := range c.judgedEntries {
			if j.Tool != rule.tool || j.Rule != rule.rule || j.Key != key {
				continue
			}
			judged++
			if j.Why == "" {
				continue
			}
			if !names || !knownNotHeld(j.Why) {
				return false
			}
			named = true
		}
		// each binding of the entry has to have been judged
		if judged < c.boundTimes(rule, key) {
			return false
		}
	}
	return named
}

// boundTimes is how many bindings of rule are on the entry key.
func (c *placedCheck) boundTimes(rule builtEntry, key string) int {
	n := 0
	for _, k := range c.boundKeys[rule] {
		if k == key {
			n++
		}
	}
	return n
}

// knownNotHeld says whether why is of an entry that was judged and does not
// hold, or is waived, and not of one that could not be judged.
func knownNotHeld(why string) bool {
	return slices.Contains([]string{whyOff, whyWeaker, whyDiffers, whyAbsent, whyOn, whyFileNotHeld}, why) ||
		strings.HasPrefix(why, "waived until ")
}

// keysBound are the entries of each tool that bs binds each rule to, one for
// each binding: one entry bound at two targets is judged at each.
func keysBound(bs []audit.Binding) map[builtEntry][]string {
	out := map[builtEntry][]string{}
	for _, b := range bs {
		e := builtEntry{tool: b.Tool, rule: b.Rule}
		out[e] = append(out[e], b.Key)
	}
	return out
}

// namesKey says whether s holds key as a word of its own.
func namesKey(s, key string) bool {
	return key != "" && slices.Contains(strings.FieldsFunc(s, func(r rune) bool { return r != '/' && !nameRune(r) && !strings.ContainsRune(key, r) }), key)
}
