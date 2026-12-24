package release

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// lead is what stands between a comma and the last member's key, from the last
// line end on. The object has a member.
func lead(o canon.Located, data []byte) string {
	last := len(o.Members) - 1
	from := o.Inside.From
	if last > 0 {
		from = o.Members[last-1].Value.To
	}
	gap := string(data[from:o.Members[last].Key.From])
	if _, behind, comma := strings.Cut(gap, ","); comma {
		gap = behind
	}
	if at := strings.LastIndexByte(gap, '\n'); at > 0 && gap[at-1] == '\r' {
		return gap[at-1:]
	} else if at >= 0 {
		return gap[at:]
	}
	return gap
}

// colon is what stands between the last member's key and its value.
func colon(o canon.Located, data []byte) string {
	if len(o.Members) == 0 {
		return ": "
	}
	last := o.Members[len(o.Members)-1]
	return string(data[last.Key.To:last.Value.From])
}

// layout is how a file sets a member: its line end, none in a file of one line,
// and one step of its indentation.
type layout struct{ line, step string }

// layoutOf is the layout of the file whose one object is top.
func layoutOf(data []byte, top canon.Located) layout {
	if len(top.Members) > 0 {
		behind := lead(top, data)
		at := strings.LastIndexByte(behind, '\n') + 1
		if at == 0 {
			return layout{}
		}
		return layout{behind[:at], behind[at:]}
	}
	if bytes.Contains(data, []byte("\r\n")) {
		return layout{"\r\n", "  "}
	}
	return layout{"\n", "  "}
}

// block is members for an object that has none and stands depth steps deep. The
// brace's own line is left out where the object holds a line end already.
func (l layout) block(members []string, depth int, ended bool) string {
	if l.line == "" {
		return strings.Join(members, ", ")
	}
	before := l.line + strings.Repeat(l.step, depth+1)
	out := before + strings.Join(members, ","+before)
	if !ended {
		out += l.line + strings.Repeat(l.step, depth)
	}
	return out
}

// edit is one part of a file and what is written in its place.
type edit struct {
	at   canon.Span
	text string
}

// added is the edit that puts members behind the last one of o, which stands
// depth steps deep.
func added(o canon.Located, data []byte, l layout, members []string, depth int) edit {
	if len(o.Members) == 0 {
		ended := bytes.IndexByte(data[o.Inside.From:o.Inside.To], '\n') >= 0
		return edit{canon.Span{From: o.Inside.From, To: o.Inside.From}, l.block(members, depth, ended)}
	}
	behind, before := o.Members[len(o.Members)-1].Value.To, ","+lead(o, data)
	return edit{canon.Span{From: behind, To: behind}, before + strings.Join(members, before)}
}

// withPackages is data with each package of set under devDependencies: at its
// place where it stands there, and else behind the last one.
func withPackages(data []byte, set []PackageLine) ([]byte, error) {
	top, err := canon.Locate(data, 0)
	if err != nil {
		return nil, fmt.Errorf("%s can't be read: %w", PackageFile, err)
	}
	l := layoutOf(data, top)
	at := slices.IndexFunc(top.Members, func(m canon.Member) bool { return m.Name == devDependencies })
	if at < 0 {
		between := colon(top, data)
		under := `"` + devDependencies + `"` + between + "{" + l.block(pairs(set, between), 1, false) + "}"
		return written(data, []edit{added(top, data, l, []string{under}, 0)}), nil
	}
	dev, err := canon.Locate(data, top.Members[at].Value.From)
	if err != nil {
		return nil, fmt.Errorf("the %s of %s can't be read: %w", devDependencies, PackageFile, err)
	}
	var edits []edit
	for _, m := range dev.Members {
		if i := slices.IndexFunc(set, func(p PackageLine) bool { return p.Name == m.Name }); i >= 0 {
			edits = append(edits, edit{m.Value, `"` + set[i].Version + `"`})
			set = slices.Delete(slices.Clone(set), i, i+1)
		}
	}
	if len(set) > 0 {
		edits = append(edits, added(dev, data, l, pairs(set, colon(dev, data)), 1))
	}
	return written(data, edits), nil
}

// pairs are the lines of set in package.json.
func pairs(set []PackageLine, colon string) []string {
	out := make([]string, len(set))
	for i, p := range set {
		out[i] = quotedPair(p, colon)
	}
	return out
}

// written is data with the edits in it, which stand in the order of the file.
func written(data []byte, edits []edit) []byte {
	var out []byte
	done := 0
	for _, e := range edits {
		out = append(append(out, data[done:e.at.From]...), e.text...)
		done = e.at.To
	}
	return append(out, data[done:]...)
}
