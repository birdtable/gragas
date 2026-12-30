package watch

import "testing"

// TestALooksPanicKeepsNoMoreThanItsStacksCap: a trace longer than maxStack is
// cut at it, and a shorter one is kept whole.
// boundary: maxStack
func TestALooksPanicKeepsNoMoreThanItsStacksCap(t *testing.T) {
	t.Parallel()
	for name, n := range map[string]int{"one under": maxStack - 1, "one over": maxStack + 1} {
		got := keptStack(func(buf []byte, _ bool) int { return copy(buf, make([]byte, n)) })
		if len(got) != min(n, maxStack) {
			t.Errorf("%s: %d bytes are kept, want %d", name, len(got), min(n, maxStack))
		}
	}
}
