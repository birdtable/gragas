package plugin

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// long is a module whose exported long keeps a value across a call again and
// again in one body of about size bytes.
func long(size int) mod {
	var body []byte
	for i := 0; len(body) < size-64; i++ {
		body = append(body, code(op(opGlobalGet, 0), i32c(int32(i)), op(opI32Add), op(opCall, 1), op(opGlobalSet, 0))...)
	}
	return mod{
		types:   []fnType{{}},
		funcs:   []fn{{typ: 0, body: code(body)}, {typ: 0}},
		globals: []int32{0},
		exports: []export{{name: "long", kind: exportFunc, index: 0}},
	}
}

// TestABodyIsHeldToBodyLimit: a function whose body is past BodyLimit bytes is
// refused, and one within it is admitted.
func TestABodyIsHeldToBodyLimit(t *testing.T) {
	t.Parallel()
	for _, size := range []int{BodyLimit - 64, BodyLimit + 128} {
		_, err := withinFrameLimit(long(size).bytes(), FrameLimit)
		if refused := errors.Is(err, port.ErrModule); refused != (size > BodyLimit) || (!refused && err != nil) {
			t.Errorf("a body of about %d bytes = %v; want refused past %d alone", size, err, BodyLimit)
		}
	}
}
