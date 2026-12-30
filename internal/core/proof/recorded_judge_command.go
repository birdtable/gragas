package proof

import (
	"slices"
	"strings"
)

// shown is one item of a command with what its two outputs hold.
type shown struct {
	RecordItem
	out, err string
}

func (s shown) text() string { return s.out + s.err }

func (s shown) name() string { return s.Values.Text("case") }

func (s shown) args() []string { return s.Values.List("args") }

func (s shown) program() string { return s.Values.Text("program") }

func (s shown) exits(code int64) bool {
	return yes(s.RecordItem, "ended") && whole(s.RecordItem, "exit") == code
}

// waits is whether the command printed something and was still there, waiting for an answer.
func (s shown) waits() bool { return !yes(s.RecordItem, "ended") && s.text() != "" }

// atTerminal is what the command printed on the streams that were a terminal.
func (s shown) atTerminal() string {
	var out string
	if yes(s.RecordItem, "stdout_tty") {
		out = s.out
	}
	if yes(s.RecordItem, "stderr_tty") {
		out += s.err
	}
	return out
}

// same is whether two items ran the same command, the word drop aside.
func (s shown) same(as shown, drop string) bool {
	without := func(args []string) []string {
		return slices.DeleteFunc(slices.Clone(args), func(w string) bool { return drop != "" && w == drop })
	}
	return s.program() == as.program() && slices.Equal(without(s.args()), without(as.args()))
}

// maxPrinted is the most a command may print on one stream to be judged. A judge keeps lines and words of it.
const maxPrinted = 1 << 20

// of is every item of a case, in the record's order. An item whose outputs were not read is not there: nothing is said
// of what nobody read. One that printed more than maxPrinted is refused, and no judge gets it.
func (b *bench) of(name string) []shown {
	var out []shown
	for _, it := range b.each(commandItem) {
		stdout, ok := b.record.outputs[it.Values.Text("stdout")]
		stderr, too := b.record.outputs[it.Values.Text("stderr")]
		if !ok || !too || it.Values.Text("case") != name {
			continue
		}
		fits := max(len(stdout), len(stderr)) <= maxPrinted
		b.ran(fits, it, nil, "case "+name+": more than 1 MiB")
		if fits {
			out = append(out, shown{it, string(stdout), string(stderr)})
		}
	}
	return out
}

// lacks says that the record has not what the judge needs; what is words of the form.
func (b *bench) lacks(what string) { b.missing(commandItem, nil, what) }

// cases is every item of the named cases, and false where one of them is not there, which it says.
func (b *bench) cases(names ...string) (map[string][]shown, bool) {
	out, ok := map[string][]shown{}, true
	for _, name := range names {
		if out[name] = b.of(name); len(out[name]) == 0 {
			b.lacks("the case " + name)
			ok = false
		}
	}
	return out, ok
}

// eachProgram asks about the items of each program by themselves, since a record may hold a program and its daemon. Where
// there is no item it asks once, about none.
func eachProgram(some, others []shown, ask func(some, others []shown)) {
	var programs []string
	for _, s := range slices.Concat(some, others) {
		if !slices.Contains(programs, s.program()) {
			programs = append(programs, s.program())
		}
	}
	if len(programs) == 0 {
		ask(nil, nil)
	}
	for _, p := range programs {
		other := func(s shown) bool { return s.program() != p }
		ask(slices.DeleteFunc(slices.Clone(some), other), slices.DeleteFunc(slices.Clone(others), other))
	}
}

// pair is an item with its control, the same command in another case.
type pair struct{ item, control shown }

// pairs is each item of a case with each control that shows what it has to; what says that in words of the form.
func (b *bench) pairs(name, control, drop, what string, shows func(shown) bool) []pair {
	return b.pairsOf(b.of(name), name, control, drop, what, shows)
}

// pairsOf is pairs over the items of name that the caller holds.
func (b *bench) pairsOf(items []shown, name, control, drop, what string, shows func(shown) bool) []pair {
	var out []pair
	controls := slices.DeleteFunc(b.of(control), func(c shown) bool { return !shows(c) })
	for _, it := range items {
		for _, c := range controls {
			if it.same(c, drop) {
				out = append(out, pair{it, c})
			}
		}
	}
	if len(out) == 0 {
		b.lacks("the case " + name + ", and the same command in the case " + control + " that " + what)
	}
	return out
}

// tells is whether the item shows that its command ran, and refuses it where it does not. A command that did not end is
// taken where the case may leave it waiting and it printed something, or where that is what the judge asks: ends.
func (b *bench) tells(s shown, ends bool) bool {
	ended := yes(s.RecordItem, "ended")
	waiting := slices.Contains([]string{"terminal", "menu", "accessible"}, s.name())
	stuck := !ended && !ends && !waiting
	silent := s.text() == "" && (ended || !ends && waiting)
	b.ran(!stuck, s.RecordItem, nil, "case "+s.name()+": the command did not end")
	b.ran(!silent, s.RecordItem, nil, "case "+s.name()+": the command printed nothing")
	return !stuck && !silent
}

// fault says the fault a command shows, by its case and its line alone.
func (b *bench) fault(is bool, s shown, why string) { b.faults(is, s, why, 0) }

func (b *bench) faults(is bool, s shown, why string, count int64) {
	b.finds(is, s.RecordItem, nil, "case "+s.name()+": "+why, count)
}

// eachCase asks about every item of the named cases that shows its command ran, once all the cases are there.
func (b *bench) eachCase(ask func(shown), names ...string) {
	all, ok := b.cases(names...)
	if !ok {
		return
	}
	for _, name := range names {
		for _, s := range all[name] {
			if b.tells(s, false) {
				ask(s)
			}
		}
	}
}

// eachPair asks about every pair of which both show that the command ran.
func (b *bench) eachPair(ends bool, pairs []pair, ask func(pair)) {
	for _, p := range pairs {
		item, control := b.tells(p.item, ends), b.tells(p.control, ends)
		if item && control {
			ask(p)
		}
	}
}

// eachAlone asks of every item of the first of cases what is a fault of the item alone: a control shows the case, and does not say
// which items are held. The second of cases is the control's. It returns the items that a control which ran stands beside, one for each.
func (b *bench) eachAlone(ends bool, cases [2]string, drop, what string, shows func(shown) bool, ask func(shown)) []shown {
	name, control := cases[0], cases[1]
	items := b.of(name)
	var paired []shown
	for _, p := range b.pairsOf(items, name, control, drop, what, shows) {
		if b.tells(p.control, ends) {
			paired = append(paired, p.item)
		}
	}
	for _, s := range items {
		if b.tells(s, ends) {
			ask(s)
		}
	}
	return paired
}

func judgeMistypedNext(b *bench) {
	b.eachCase(func(s shown) {
		b.fault(!s.exits(2), s, "exits other than 2")
		b.fault(s.out != "", s, "writes to stdout")
		args, program := s.args(), s.program()
		typed := func(l string) bool {
			words := strings.Fields(l)
			return len(words) > 1 && words[0] == program && !slices.Contains(words, args[len(args)-1])
		}
		b.fault(!slices.ContainsFunc(screenLines(s.err), typed), s, "no line to type on stderr")
	}, "mistyped-command", "mistyped-flag")
}

func judgeErrorStreams(b *bench) {
	b.eachCase(func(s shown) {
		if s.name() == "mistyped-command" {
			b.fault(s.out != "", s, "writes to stdout")
			return
		}
		b.ran(!s.exits(0), s.RecordItem, nil, "case "+s.name()+": the command did not fail")
		b.object(s)
	}, "mistyped-command", "json-failure")
}

// object is the one JSON object a command printed on stdout, and false where it says that there is none.
func (b *bench) object(s shown) (keys []string, ok bool) {
	o, is, known := jsonObject(s.out)
	b.ran(known, s.RecordItem, nil, "case "+s.name()+": stdout is JSON that is not read here")
	b.fault(known && !is, s, "stdout is not one JSON object")
	for k := range o {
		keys = append(keys, k)
	}
	return keys, is
}

func judgeUsageExits(b *bench) {
	b.eachCase(func(s shown) {
		if s.name() == "help" {
			b.fault(!s.exits(0), s, "exits other than 0")
			return
		}
		b.fault(!s.exits(2), s, "exits other than 2")
	}, "mistyped-command", "mistyped-flag", "help")
}
