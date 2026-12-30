package proof

import (
	"slices"
	"strings"
)

const (
	// widest is the most columns a line may take at a wide terminal.
	widest = 96
	// maxShort bounds what a version or a help command prints where each text of it is looked for in another output, or
	// is a list of its own.
	maxShort = 64 << 10
)

func judgeBannerOnce(b *bench) {
	var banners []string
	for _, m := range b.of("menu") {
		lines := screenLines(m.out)
		if at := slices.Index(lines, ""); at >= 3 && b.tells(m, false) {
			banners = append(banners, strings.Join(lines[:at], "\n"))
		}
	}
	others := slices.DeleteFunc(b.of("terminal"), func(s shown) bool { return len(s.args()) == 0 })
	if len(banners) == 0 {
		b.lacks("the case menu with a banner of three lines")
	}
	if len(others) == 0 {
		b.lacks("the case terminal with an argument")
	}
	if len(banners) == 0 {
		return
	}
	for _, s := range others {
		if b.tells(s, false) {
			text := strings.Join(screenLines(s.text()), "\n")
			b.fault(slices.ContainsFunc(banners, func(l string) bool { return strings.Contains(text, l) }), s, "prints the menu's banner")
		}
	}
}

func judgeNarrowLines(b *bench) {
	all := b.of("sized")
	atEach := func(a shown) bool {
		return !slices.ContainsFunc([]int64{80, 60, 40}, func(n int64) bool {
			return !slices.ContainsFunc(all, func(s shown) bool { return whole(s.RecordItem, "width") == n && s.same(a, "") })
		})
	}
	if !slices.ContainsFunc(all, atEach) {
		b.lacks("the case sized, one command at 80, 60 and 40 columns")
		return
	}
	for _, s := range all {
		width := whole(s.RecordItem, "width")
		if b.tells(s, false) {
			b.faults(width < 80 && tooWide(s.out, width), s, "a line is wider than the terminal", width)
		}
	}
}

func judgeLineWidth(b *bench) {
	sized, columns := b.of("sized"), b.of("columns")
	wider := func(s shown) bool { return whole(s.RecordItem, "columns") > whole(s.RecordItem, "width") }
	past := func(s shown) bool { return whole(s.RecordItem, "columns") > widest }
	if !slices.ContainsFunc(sized, wider) {
		b.lacks("the case sized with a setting over the terminal's width")
		return
	}
	if !slices.ContainsFunc(columns, past) {
		b.lacks("the case columns with a setting over 96")
		return
	}
	hold := func(all []shown, key string) {
		for _, s := range all {
			width := min(widest, whole(s.RecordItem, key))
			if b.tells(s, false) {
				b.faults(tooWide(s.out, width), s, "a line is wider than it may be", width)
			}
		}
	}
	hold(sized, "width")
	hold(columns, "columns")
}

func judgeColorSwitches(b *bench) {
	b.eachCase(func(s shown) {
		if s.name() == "forced-piped" {
			b.fault(escapes(s.text()), s, "an escape code on a stream that is no terminal")
			return
		}
		b.fault(colorCode.MatchString(s.atTerminal()), s, "a color on a terminal where color is off")
	}, "no-color", "dumb", "no-color-flag", "forced-piped")
}

func judgeColorDepth(b *bench) {
	hued := slices.DeleteFunc(b.of("terminal"), func(s shown) bool { return !colorCode.MatchString(s.text()) })
	if len(hued) == 0 {
		b.lacks("the case terminal with a color")
	}
	for _, s := range hued {
		if b.tells(s, false) {
			b.fault(deepColor.MatchString(s.text()), s, "a color of more than 16 at a terminal of 16")
		}
	}
}

func judgeNoColorWords(b *bench) {
	hued := func(s shown) bool { return colorCode.MatchString(s.out) }
	b.eachPair(false, b.pairs("no-color", "terminal", "", "prints a color", hued), func(p pair) {
		n := b.lacking(p.control.out, p.item.out)
		b.faults(n > 0, p.item, "lacks words the colored output holds", n)
	})
}

func judgePagerFails(b *bench) {
	speaks := func(s shown) bool { return len(wordsOf(s.out)) > 0 }
	b.eachPair(false, b.pairs("paged-failing", "piped", "", "prints a word", speaks), func(p pair) {
		n := b.lacking(p.control.out, p.item.out)
		b.faults(n > 0, p.item, "lacks words the piped output holds", n)
	})
}

func moves(s shown) bool { return redraws(s.text()) }

func judgePipedNoQuestion(b *bench) {
	paired := b.eachAlone(true, [2]string{"piped", "terminal"}, "", "asks", shown.waits, func(s shown) {
		b.fault(escapes(s.text()) || moves(s), s, "an escape code or a line written over with no terminal")
	})
	b.faultUnended(paired)
}

func judgePipedStill(b *bench) {
	b.eachAlone(false, [2]string{"piped", "terminal"}, "", "redraws", moves, func(s shown) {
		b.fault(moves(s), s, "a line written over with no terminal")
	})
}

func judgeAccessibleStill(b *bench) {
	b.eachAlone(false, [2]string{"accessible", "terminal"}, "--accessible", "redraws", moves, func(s shown) {
		b.fault(moves(s), s, "a line written over in accessible mode")
	})
}

func judgeCIStill(b *bench) {
	lively := func(s shown) bool { return s.waits() || moves(s) }
	paired := b.eachAlone(true, [2]string{"ci", "terminal"}, "", "asks or redraws", lively, func(s shown) {
		b.fault(moves(s), s, "a line written over with CI set")
	})
	b.faultUnended(paired)
}

func (b *bench) faultUnended(all []shown) {
	for _, s := range all {
		b.fault(!yes(s.RecordItem, "ended"), s, "does not end")
	}
}

// judgeStreamApart asks every item of both cases: a color on one stream shows the case, and does not say which items
// are held.
func judgeStreamApart(b *bench) {
	out, err := b.of("stdout-only"), b.of("stderr-only")
	if !slices.ContainsFunc(out, func(s shown) bool { return colorCode.MatchString(s.out) && s.err != "" }) {
		b.lacks("the case stdout-only with a color, and a word on stderr")
	}
	if !slices.ContainsFunc(err, func(s shown) bool { return colorCode.MatchString(s.err) && s.out != "" }) {
		b.lacks("the case stderr-only with a color, and a word on stdout")
	}
	for _, s := range slices.Concat(out, err) {
		if b.tells(s, false) {
			other := s.err
			if s.name() == "stderr-only" {
				other = s.out
			}
			b.fault(escapes(other), s, "an escape code on the stream that is no terminal")
		}
	}
}

func judgeDrawnLine(b *bench) {
	all := b.of("piped")
	if !slices.ContainsFunc(all, func(s shown) bool {
		lines := slices.DeleteFunc(screenLines(s.out), func(l string) bool { return strings.TrimSpace(l) == "" })
		return len(lines) >= 2
	}) {
		b.lacks("the case piped with two lines")
		return
	}
	for _, s := range all {
		if b.tells(s, false) {
			b.fault(drawnLine(s.out), s, "a line that is only drawn")
		}
	}
}

// judgeJSONObject holds the objects of one program against each other: each program states the key of its own version.
func judgeJSONObject(b *bench) {
	eachProgram(b.of("json"), nil, func(all, _ []shown) { b.sharesKey(all) })
}

func (b *bench) sharesKey(all []shown) {
	if !slices.ContainsFunc(all, func(s shown) bool { return !s.same(all[0], "") }) {
		b.lacks("the case json for two commands of each program")
		return
	}
	var shared []string
	each := true
	for i, s := range all {
		if !b.tells(s, false) {
			each = false
			continue
		}
		b.ran(s.exits(0), s.RecordItem, nil, "case json: the command failed")
		keys, ok := b.object(s)
		each = each && ok
		if i == 0 {
			shared = keys
			continue
		}
		slices.Sort(keys)
		shared = slices.DeleteFunc(shared, func(k string) bool { _, has := slices.BinarySearch(keys, k); return !has })
	}
	b.fault(each && len(shared) == 0, all[0], "the objects of the commands share no key")
}

// short is whether the command printed no more than maxShort, and refuses it where it did.
func (b *bench) short(s shown) bool {
	fits := len(s.out) <= maxShort
	b.ran(fits, s.RecordItem, nil, "case "+s.name()+": more than 64 KiB")
	return fits
}
