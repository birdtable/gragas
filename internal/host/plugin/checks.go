package plugin

import (
	"cmp"
	"maps"
	"slices"
)

// The bounds of what runs between two checks. A function with no listener,
// with all it calls that has none, takes at most unlistenedBytes of code and
// unlistenedFrames frames, its own among both; and a function with a listener
// calls at most BodyLimit bytes of such code beside its own body. Loops are not counted:
// wazero ends one at its head.
const (
	unlistenedBytes  = 4 << 10
	unlistenedFrames = 4
)

// function is what the pass over one defined function's code keeps for the
// choice of listeners: the bytes of its body, the function it calls at each
// direct call site, by its index, how many sites call through a table, and
// whether it fills, copies or lays memory or a table.
type function struct {
	size     int
	direct   []int
	indirect int
	bulk     bool
}

// picksKey is the context's key of the listeners a module is compiled under.
type picksKey struct{}

// picksOf is the listeners of wasm, a module the pass read as read: the frames
// each defined function's listener adds to a call's depth, 0 for a function
// that has none. A function has one where it is called from outside, calls
// through a table, fills or copies memory or a table, closes a cycle of calls,
// or would else be past the bounds above. Its listener adds 1 and the most
// frames of functions with none it can have above it, so the depth is never
// under the real one. A module whose exports, start, globals or element
// segments cannot be read, or that needs a listener on every function, is
// answered with the zero value: every function has one, and adds 1.
func picksOf(wasm []byte, read reading) stopped {
	outside, held, ok := reachable(wasm, len(read.defined)+read.imported)
	if !ok {
		return stopped{}
	}
	p := picking{
		fns: read.defined, imported: read.imported,
		picked: make([]bool, len(read.defined)),
		code:   make([]int, len(read.defined)),
		frames: make([]int, len(read.defined)),
		state:  make([]byte, len(read.defined)),
	}
	for i, f := range p.fns {
		p.picked[i] = f.indirect > 0 || f.bulk
	}
	for _, i := range outside {
		if i >= p.imported {
			p.picked[i-p.imported] = true
		}
	}
	for i := range p.fns {
		if !p.picked[i] && p.state[i] == unseen {
			p.visit(i)
		}
	}
	table := p.unpicked(held)
	p.holdStretches(table)
	return p.weights(table)
}

// picking is the choice of one module's listeners. Functions are named by
// their place among the defined ones. code and frames are those of a function
// with no listener, with all it calls that has none.
type picking struct {
	fns          []function
	imported     int
	picked       []bool
	code, frames []int
	state        []byte
}

// The states of a function in the walk of the calls.
const (
	unseen byte = iota
	walking
	walked
)

// visit measures u, a function with no listener, after all it calls that has
// none. It picks the function a call comes back to, and u where it is past a
// bound.
func (p *picking) visit(u int) {
	p.state[u] = walking
	code, frames := p.fns[u].size, 0
	for _, i := range p.fns[u].direct {
		v := i - p.imported
		if v < 0 || p.picked[v] {
			continue
		}
		switch p.state[v] {
		case walking:
			p.picked[v] = true
			continue
		case unseen:
			p.visit(v)
		}
		if !p.picked[v] {
			code = min(code+p.code[v], unlistenedBytes+1)
			frames = max(frames, p.frames[v])
		}
	}
	p.state[u] = walked
	if code > unlistenedBytes || frames+1 > unlistenedFrames {
		p.picked[u] = true
	}
	p.code[u], p.frames[u] = code, frames+1
}

// unpicked is the functions of held, by index, that have no listener, the one
// of the most code first.
func (p *picking) unpicked(held []int) []int {
	var out []int
	for _, i := range held {
		if v := i - p.imported; v >= 0 && !p.picked[v] {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b int) int { return cmp.Or(cmp.Compare(p.code[b], p.code[a]), cmp.Compare(a, b)) })
	return slices.Compact(out)
}

// holdStretches picks callees until no function with a listener calls more
// than BodyLimit bytes of code with none. A call through a table counts as the
// longest such function a table holds.
func (p *picking) holdStretches(table []int) {
	for u, f := range p.fns {
		if p.picked[u] {
			table = p.holdStretch(f, table)
		}
	}
}

// holdStretch picks the callees of f, or of a table, that take the most code
// until what f calls with no listener is within BodyLimit. It answers table
// from its first function that still has none.
func (p *picking) holdStretch(f function, table []int) []int {
	sites := map[int]int{}
	direct := 0
	for _, i := range f.direct {
		if v := i - p.imported; v >= 0 && !p.picked[v] {
			sites[v]++
			direct += p.code[v]
		}
	}
	of := func(v int) int { return sites[v] * p.code[v] }
	callees := slices.SortedFunc(maps.Keys(sites), func(a, b int) int { return cmp.Or(cmp.Compare(of(b), of(a)), cmp.Compare(a, b)) })
	for {
		for len(table) > 0 && p.picked[table[0]] {
			table = table[1:]
		}
		through := 0
		if len(table) > 0 {
			through = f.indirect * p.code[table[0]]
		}
		if direct+through <= BodyLimit {
			return table
		}
		for len(callees) > 0 && p.picked[callees[0]] {
			callees = callees[1:]
		}
		var v int
		if len(callees) > 0 && of(callees[0]) > through {
			v = callees[0]
		} else {
			v = table[0]
		}
		direct -= of(v)
		p.picked[v] = true
	}
}

// weights is the listeners the choice comes to.
func (p *picking) weights(table []int) stopped {
	through := 0
	for _, v := range table {
		if !p.picked[v] {
			through = max(through, p.frames[v])
		}
	}
	w := make([]int, len(p.fns))
	unlistened := false
	for u, f := range p.fns {
		if !p.picked[u] {
			unlistened = true
			continue
		}
		above := 0
		if f.indirect > 0 {
			above = through
		}
		for _, i := range f.direct {
			if v := i - p.imported; v >= 0 && !p.picked[v] {
				above = max(above, p.frames[v])
			}
		}
		w[u] = 1 + above
	}
	if !unlistened {
		return stopped{}
	}
	return stopped{weights: w, imported: p.imported}
}

// reachable is what of wasm's functions, of which there are n, is reached
// other than by a direct call, by index: outside, those exported or started,
// and held, those an element segment or a global names, which a table may
// hold. ok is false where a section that says so cannot be read.
func reachable(wasm []byte, n int) (outside, held []int, ok bool) {
	const exportSection, globalSection, startSection, elementSection = 7, 6, 8, 9
	named := func(r *reader, to *[]int) {
		if i := r.index(); i < n {
			*to = append(*to, i)
		} else {
			r.fail("it names a function there is not")
		}
	}
	err := eachSection(wasm, func(id byte, body []byte) error {
		r := &reader{b: body}
		switch id {
		case exportSection:
			r.each(func() {
				r.bytes(r.count())
				if r.byte() == 0 {
					named(r, &outside)
				} else {
					r.index()
				}
			})
		case startSection:
			named(r, &outside)
		case globalSection:
			r.each(func() {
				r.byte()
				r.byte()
				r.functions(func() { named(r, &held) })
			})
		case elementSection:
			r.each(func() { r.segment(func() { named(r, &held) }) })
		}
		return r.err
	})
	return outside, held, err == nil
}

// segment reads one element segment, and calls named at each function index
// it holds, with r at the index.
func (r *reader) segment(named func()) {
	const passive, ofTable, asExpressions = 1, 2, 4
	flags := r.index()
	if flags >= 2*asExpressions {
		r.fail("it has an element segment of no form this reading knows")
		return
	}
	if flags&(passive|ofTable) == ofTable {
		r.index()
	}
	if flags&passive == 0 {
		r.constExpr()
	}
	if flags&(passive|ofTable) != 0 {
		r.byte()
	}
	if flags&asExpressions != 0 {
		r.each(func() { r.functions(named) })
		return
	}
	r.each(named)
}

// functions reads one constant expression, to its end, and calls named at each
// ref.func, with r at its index.
func (r *reader) functions(named func()) {
	const end, refFunc = 0x0b, 0xd2
	for r.err == nil {
		switch op := r.byte(); op {
		case end:
			return
		case refFunc:
			named()
		case 0x41, 0x42, 0x43, 0x44:
			r.constant(op)
		case 0x23:
			r.index()
		case 0xd0:
			r.byte()
		case 0xfd:
			r.byte()
			r.bytes(16)
		default:
			r.fail("it has a constant expression this reading does not know")
		}
	}
}
