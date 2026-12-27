package plugin

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// polling is a command that calls poll_oneoff once over a list of n entries,
// each waiting to read stdin, and writes to stdout the count of events and
// the type of the last; an errno other than 0 is a trap. A list past the
// memory's size is left as it is, for the call to answer.
func polling(n int64) mod {
	// An entry is 48 bytes in the list and 32 in the answer. Its byte 8 is
	// what it waits for, 1 to read a file, and its file is at byte 16: 0,
	// stdin.
	const entry, answer, pages = 48, 32, 128
	var body [][]byte
	count, events := int32(0), int32(0)
	// Past the list and its answer lie the count and write's iovec, 16 bytes.
	fits := n*(entry+answer)+16 <= pages*pageSize
	if fits {
		body = append(body, i32c(8), i32c(1), memArg(opI32Store, 2, 0))
		for size := int32(entry); int64(size) < n*entry; size *= 2 {
			body = append(body, i32c(size), i32c(0), i32c(size), []byte{opMisc, opMemoryCopy, 0, 0})
		}
		count, events = int32(n*(entry+answer)), int32(n*entry)
	}
	const poll = startFn
	body = append(body,
		i32c(0), i32c(events), i32c(int32(n)), i32c(count), op(opCall, poll),
		op(opIf, blockEmpty), op(opUnreachable), op(opEnd),
		write(1, count, 4, count+8))
	if fits {
		// An answer's byte 10 is what it answers, as an entry's byte 8.
		body = append(body, write(1, events+int32(n-1)*answer+10, 1, count+8))
	}
	m := wasiMod(pages, code(body...))
	m.imports = append(m.imports, wasiImport{module: "wasi_snapshot_preview1", name: "poll_oneoff", typ: 0})
	m.exports[0].index = poll + 1
	return m
}

// TestAPollListIsHeldToPollLimit: a poll_oneoff call may list PollLimit
// entries, and every one is answered. A call that lists one more, or far
// more, is ended.
func TestAPollListIsHeldToPollLimit(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		out, err := ran(t, md, polling(PollLimit), 0, hard)
		if err != nil || len(out) != 5 || binary.LittleEndian.Uint32(out) != PollLimit || out[4] != 1 {
			t.Errorf("%s, %d entries = %x, %v; want every one answered as a read of stdin", md.name, PollLimit, out, err)
		}
		for _, n := range []int64{PollLimit + 1, 1 << 28} {
			_, err := ran(t, md, polling(n), 0, hard)
			if !errors.Is(err, port.ErrTrap) || limitOf(err) != "" || !strings.Contains(err.Error(), errPolledPast.Error()) {
				t.Errorf("%s, %d entries = %v; want the call ended at PollLimit", md.name, n, err)
			}
		}
	}
}
