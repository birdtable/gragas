package coreapi

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A config may say that a rule is off for some of its files, or that it cannot
// say for which. Another config of the same tool may hold the rule for those
// files, so such a setting is judged by the files, once all the tool's configs
// are read, and is said once for the tool.

// takenAway is an exception of the entry key that turns it off, or was not read
// whole, and that the release's own entry does not have.
type takenAway struct {
	key    string
	rules  []string
	except plugin.Except
}

// saidConfig is what one config says of the files of its folder at one target.
type saidConfig struct {
	target plugin.Target
	file   string
	judged []audit.Judged
	away   []takenAway
}

// base is the folder the config's globs count from, "" for the project's own.
func (c saidConfig) base() string {
	if dir := path.Dir(c.file); dir != "." {
		return dir
	}
	return ""
}

// setAside is got without the exceptions that are judged by the files, and
// those. An entry that is off, or bound off, keeps what it says.
func setAside(bound []boundEntry, want, got []plugin.Entry) ([]plugin.Entry, []takenAway) {
	out := slices.Clone(got)
	var aside []takenAway
	for i, e := range out {
		at := slices.IndexFunc(bound, func(b boundEntry) bool { return b.Key == e.Key })
		if at < 0 || !bound[at].On || !e.On {
			continue
		}
		var kept []plugin.Except
		for _, x := range e.Except {
			if byFiles(x) && !exceptOf(want, e.Key, x) {
				rules := make([]string, len(bound[at].Rules))
				for n, r := range bound[at].Rules {
					rules[n] = string(r)
				}
				aside = append(aside, takenAway{e.Key, rules, x})
				continue
			}
			kept = append(kept, x)
		}
		out[i].Except = kept
	}
	return out, aside
}

// byFiles is whether x only takes files away from an entry: it was not read
// whole, or it turns the entry off and says nothing else.
func byFiles(x plugin.Except) bool {
	if x.Partial != nil && *x.Partial {
		return true
	}
	return x.On != nil && !*x.On && x.Severity == nil && x.Value == nil && x.Options == nil
}

func exceptOf(entries []plugin.Entry, key string, x plugin.Except) bool {
	return slices.ContainsFunc(entries, func(e plugin.Entry) bool {
		return e.Key == key && slices.ContainsFunc(e.Except, func(o plugin.Except) bool { return canonText(o.ToCanon()) == canonText(x.ToCanon()) })
	})
}

// sourceFiles are the patterns of the source files of tool, as its plugin's
// manifest names them.
func (p pluginTools) sourceFiles(tool string) []string {
	return sourcesNamed(p.bound[tool])
}

// leftRule is what one rule's configs leave out: the files no other config
// takes in, those another may take in, where their settings were not read
// whole, and why the files of one are not known, each with the configs that
// say it.
type leftRule struct {
	rule, key                  string
	soft                       bool
	files, unread, unknown     []string
	maybe, others              []string
	leftBy, partly, unknownFor []string
	maybeFor                   []string
}

// taking is whether a config takes a file in with a rule on.
type taking int

const (
	takenNot taking = iota
	takenMaybe
	takenOn
)

// reachedBy is audit.Reached, as a test counts it.
type reachedBy func(audit.TrackedFiles, string, plugin.Except, []string, func(string) string) ([]string, string)

// reach is the files of one exception, asked once.
type reach struct {
	files []string
	has   map[string]bool
	why   string
}

// ruleKey is a rule as it is bound to one key.
type ruleKey struct{ rule, key string }

// askedConfig is a config with each of its exceptions asked, none for one that
// was not read whole, and how it holds each rule.
type askedConfig struct {
	saidConfig
	reaches []*reach
	held    map[ruleKey]taking
}

// asked is each of configs with its exceptions asked, the same one of a folder
// once: a plugin may put it on every entry. A rule a live waiver covers counts
// as on, and one that could not be judged may be.
func (p pluginTools) asked(tool string, configs []saidConfig, tracked audit.TrackedFiles) []askedConfig {
	ask := p.reached
	if ask == nil {
		ask = audit.Reached
	}
	sources, once := p.sourceFiles(tool), map[string]*reach{}
	out := make([]askedConfig, len(configs))
	for i, c := range configs {
		out[i] = askedConfig{saidConfig: c, reaches: make([]*reach, len(c.away)), held: map[ruleKey]taking{}}
		for n, a := range c.away {
			if partly(a.except) {
				continue
			}
			same := c.base() + "\x00" + canonText(a.except.ToCanon())
			r, ok := once[same]
			if !ok {
				r = reachHeld(ask(tracked, c.base(), a.except, sources, p.show))
				once[same] = r
			}
			out[i].reaches[n] = r
		}
		out[i].hold()
	}
	return out
}

func reachHeld(files []string, why string) *reach {
	r := &reach{files: files, has: make(map[string]bool, len(files)), why: why}
	for _, f := range files {
		r.has[f] = true
	}
	return r
}

// hold reads how c holds each rule it judged.
func (c askedConfig) hold() {
	for _, j := range c.judged {
		k := ruleKey{j.Rule, j.Key}
		switch {
		case j.Why == "" || strings.HasPrefix(j.Why, whyWaived):
			c.held[k] = takenOn
		case j.Why == whyUncompared || j.Why == whyNotJudged:
			c.held[k] = max(c.held[k], takenMaybe)
		}
	}
}

func partly(x plugin.Except) bool { return x.Partial != nil && *x.Partial }

// takes is whether c takes the file f in with the rule on at its key.
func (c askedConfig) takes(k ruleKey, f string) taking {
	if base := c.base(); base != "" && !strings.HasPrefix(f, base+"/") {
		return takenNot
	}
	best := c.held[k]
	for n, a := range c.away {
		r := c.reaches[n]
		switch {
		case a.key != k.key || r == nil:
		case r.has[f]:
			return takenNot
		case r.why != "":
			best = min(best, takenMaybe)
		}
	}
	return best
}

// alike is what of the other configs says for k, as one text: rules they say it
// the same of leave out the same files.
func alike(configs []askedConfig, k ruleKey) string {
	var out strings.Builder
	for _, c := range configs {
		fmt.Fprint(&out, " ", c.held[k])
		for n, a := range c.away {
			if a.key == k.key && c.reaches[n] != nil {
				fmt.Fprintf(&out, ",%p", c.reaches[n])
			}
		}
	}
	return out.String()
}

// saidSame is a text that is the same for the rules that the exception n of the
// config i leaves the same out of: one with no reach is its own.
func saidSame(configs []askedConfig, i, n int, k ruleKey) string {
	r := configs[i].reaches[n]
	if r != nil {
		n = -1
	}
	return fmt.Sprintf("%d,%d,%p%s", i, n, r, alike(configs, k))
}

// eachSaid gives each rule that an exception of one of configs says something
// of, asking once for those that leave the same out.
func (p pluginTools) eachSaid(configs []askedConfig, give func(ruleKey, string, leftSaid)) {
	once := map[string]leftSaid{}
	for i, c := range configs {
		for n, a := range c.away {
			for _, rule := range a.rules {
				if p.skipped != nil && p.skipped(rule) {
					continue
				}
				k := ruleKey{rule, a.key}
				same := saidSame(configs, i, n, k)
				said, ok := once[same]
				if !ok {
					said = p.leftOut(configs, i, n, k)
					once[same] = said
				}
				if said.some() {
					give(k, c.file, said)
				}
			}
		}
	}
}
