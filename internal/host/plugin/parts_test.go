package plugin

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// parting is a command that calls the WASI function name once over a list of n
// parts, each of no bytes, and drops its answer. offset says the function
// takes an offset before its result.
func parting(name string, offset bool, fd int32, n int64) mod {
	const i64 = 0x7e
	// The count of bytes lies past the longest list read, at 64 KiB. The
	// function called is the last import.
	const count, call = 1 << 16, startFn
	body := [][]byte{i32c(fd), i32c(0), i32c(int32(n))}
	params := []byte{i32, i32, i32, i32}
	if offset {
		body = append(body, []byte{0x42, 0x00}) // i64.const 0
		params = []byte{i32, i32, i32, i64, i32}
	}
	body = append(body, i32c(count), op(opCall, call), []byte{opDrop})
	m := wasiMod(2, code(body...))
	m.imports = append(m.imports, wasiImport{module: "wasi_snapshot_preview1", name: name, typ: len(m.types)})
	m.types = append(m.types, fnType{params: params, results: []byte{i32}})
	m.exports[0].index = call + 1
	return m
}

// TestAListOfPartsIsHeldToPartLimit: a read or a write may list PartLimit
// parts. One that lists one more, or far more, is ended.
func TestAListOfPartsIsHeldToPartLimit(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		offset bool
		fd     int32
	}{"fd_read": {false, 0}, "fd_pread": {true, 0}, "fd_write": {false, 1}, "fd_pwrite": {true, 1}} {
		for _, md := range modes() {
			if _, err := ran(t, md, parting(name, row.offset, row.fd, PartLimit), 0, hard); err != nil {
				t.Errorf("%s, %s, %d parts = %v; want the call to go on", md.name, name, PartLimit, err)
			}
			for _, n := range []int64{PartLimit + 1, 1 << 28} {
				_, err := ran(t, md, parting(name, row.offset, row.fd, n), 0, hard)
				if !errors.Is(err, port.ErrTrap) || limitOf(err) != "" || !strings.Contains(err.Error(), errPartsPast.Error()) {
					t.Errorf("%s, %s, %d parts = %v; want the call ended at PartLimit", md.name, name, n, err)
				}
			}
		}
	}
}
