//go:build entriesbound

// A trial that is never merged: the made requests an entries call is measured
// with, and the judgement of what the measured calls answered. The calls
// themselves are in internal/host/plugin, which imports no core.

package wire

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// within is how far below its size a made request may stay.
const within = 4 << 10

func boundSizes() []int { return []int{524_288, 786_432, 1_048_576} }

// boundShape writes the linters.settings of a config of units units, and names
// the entries it asks about.
type boundShape func(units int) (settings string, keys []string)

// manySmall is one settings block of one short setting for each unit.
func manySmall(units int) (string, []string) {
	var b strings.Builder
	keys := make([]string, units)
	for i := range units {
		keys[i] = fmt.Sprintf("madeupset%06d", i)
		fmt.Fprintf(&b, "    %s:\n      limit: 1\n", keys[i])
	}
	return b.String(), keys
}

func madeRow(i int) (pattern, msg string) {
	return fmt.Sprintf("^madeup[.]Name%06d$", i), fmt.Sprintf("a made-up row to size the request, number %06d", i)
}

// rowsInABlock is the most rows whose block of options is within MaxValue in
// canonical form. Every row has one length.
func rowsInABlock(t *testing.T) int {
	t.Helper()
	size := func(n int) int {
		rows := make(canon.Array, n)
		for i := range rows {
			p, m := madeRow(i)
			rows[i] = canon.Object{"pattern": canon.String(p), "msg": canon.String(m)}
		}
		b, err := canon.Encode(canon.Object{"rows": rows}, canon.Canonical)
		if err != nil {
			t.Fatal(err)
		}
		return len(b)
	}
	one := size(2) - size(1)
	n := 1 + (MaxValue-size(1))/one
	if size(n) > MaxValue || size(n+1) <= MaxValue {
		t.Fatalf("%d rows take %d bytes, not just under %d", n, size(n), MaxValue)
	}
	return n
}

// fewLargeOf is one row for each unit, in blocks of inABlock rows, the most one
// entry's options hold.
func fewLargeOf(inABlock int) boundShape {
	return func(units int) (string, []string) {
		var b strings.Builder
		var keys []string
		for i := range units {
			if i%inABlock == 0 {
				keys = append(keys, fmt.Sprintf("madeupbig%03d", i/inABlock))
				fmt.Fprintf(&b, "    %s:\n      rows:\n", keys[len(keys)-1])
			}
			p, m := madeRow(i)
			fmt.Fprintf(&b, "        - pattern: '%s'\n          msg: '%s'\n", p, m)
		}
		return b.String(), keys
	}
}

// madePrint is what `golangci-lint linters --json` prints, with 115 made-up
// linters, the count the released tool lists, and their names.
func madePrint(t *testing.T) (string, []string) {
	t.Helper()
	type linter struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	var doc struct {
		Enabled, Disabled []linter
	}
	names := make([]string, 115)
	for i := range names {
		names[i] = fmt.Sprintf("madeuplinter%03d", i)
		l := linter{Name: names[i], Description: "A made-up linter. " + strings.Repeat("It reports nothing. ", 8)}
		if i < 8 {
			doc.Enabled = append(doc.Enabled, l)
		} else {
			doc.Disabled = append(doc.Disabled, l)
		}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), names
}

// madeRequest is the entries request of a config of units units, in the shape
// gragas sends: the file's data, and the result of the plan's one run.
func madeRequest(c *Codec, shape boundShape, printed string, units int) ([]byte, []string, error) {
	settings, keys := shape(units)
	config := "version: \"2\"\nlinters:\n  default: standard\n  settings:\n" + settings
	scratch, stderr, exit, cut := "/tmp/madeup-scratch", "", 0, false
	in := plugin.EntriesRequest{
		ToolVersion: "2.15.0",
		Scratch:     &scratch,
		Config:      []plugin.Config{{Path: ".golangci.yml", Data: &plugin.Bytes{Text: &config}}},
		Have: []plugin.Result{{
			Kind: plugin.KindRun, Exit: &exit, Cut: &cut, Files: []plugin.File{},
			Stdout: &plugin.Bytes{Text: &printed}, Stderr: &plugin.Bytes{Text: &stderr},
		}},
		Target: plugin.TargetSource,
	}
	body, ok := in.ToCanon().(canon.Object)
	if !ok {
		return nil, nil, errors.New("the request is no object")
	}
	b, err := c.EncodeRequest(NewRequest(plugin.OpEntries, body))
	return b, keys, err
}

// sizedRequest is the largest made request of shape that is size bytes or less.
func sizedRequest(t *testing.T, c *Codec, shape boundShape, printed string, size int) ([]byte, []string) {
	t.Helper()
	// no unit is shorter than 16 bytes, so size/16 units are over size
	low, high := 0, size/16
	for low < high {
		mid := (low + high + 1) / 2
		b, _, err := madeRequest(c, shape, printed, mid)
		var over *plugin.LimitError
		var bad *RequestError
		switch {
		// a file over the most one may hold is a *RequestError, so it is too big as well
		case errors.As(err, &over) || errors.As(err, &bad) || err == nil && len(b) > size:
			high = mid - 1
		case err != nil:
			t.Fatal(err)
		default:
			low = mid
		}
	}
	b, keys, err := madeRequest(c, shape, printed, low)
	if err != nil {
		t.Fatal(err)
	}
	return b, keys
}

// boundOut is the folder of the run, at the tree's root, which the script
// makes. internal/host/plugin reads the same one.
const boundOut = "../../../.entries-bound"

// TestMakeTheEntriesBoundRequests writes each shape at each size, and the
// entries each request asks about, into the run's folder.
func TestMakeTheEntriesBoundRequests(t *testing.T) {
	t.Parallel()
	dir, c := boundOut, codec(t)
	shapes := map[string]boundShape{"small": manySmall, "large": fewLargeOf(rowsInABlock(t))}
	printed, linters := madePrint(t)
	for name, shape := range shapes {
		for _, size := range boundSizes() {
			b, keys := sizedRequest(t, c, shape, printed, size)
			if len(b) > size || size-len(b) > within {
				t.Errorf("%s %d: a request of %d bytes, not within %d below", name, size, len(b), within)
			}
			asked, err := json.Marshal(append(append([]string{}, linters...), keys...))
			if err != nil {
				t.Fatal(err)
			}
			base := filepath.Join(dir, name+"-"+strconv.Itoa(size))
			for file, data := range map[string][]byte{base + ".request": b, base + ".keys": asked} {
				if err := os.WriteFile(file, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("%s %d: %d bytes, %d settings blocks", name, size, len(b), len(keys))
		}
	}
}

// boundRow is one measured call, as internal/host/plugin writes it.
type boundRow struct {
	Shape, Refused, Answer string
	Size, Request, Round   int
	Millis, Peak           int64
}

// The most a call may take for its size to hold.
const (
	boundTime = 15 * time.Second
	boundPeak = 128 << 20
)

// unanswered says why r's answer is not one gragas would take, or one that
// leaves out an entry asked about; "" for an answer that counts.
func unanswered(c *Codec, dir string, r boundRow) string {
	if r.Refused != "" {
		return r.Refused
	}
	out, err := os.ReadFile(filepath.Join(dir, r.Answer))
	if err != nil {
		return err.Error()
	}
	got, err := c.DecodeEntries(out)
	if err != nil {
		return "not checked: " + err.Error()
	}
	asked, err := os.ReadFile(filepath.Join(dir, r.Shape+"-"+strconv.Itoa(r.Size)+".keys"))
	if err != nil {
		return err.Error()
	}
	var keys []string
	if err := json.Unmarshal(asked, &keys); err != nil {
		return err.Error()
	}
	covered := map[string]bool{}
	for _, e := range got.Entries {
		covered[e.Key] = true
	}
	for _, k := range keys {
		if !covered[k] {
			return "the answer leaves out " + k
		}
	}
	return ""
}

// TestJudgeTheEntriesBound reads the rows of the measured calls and says each,
// and the largest size at which every call of both shapes was answered within
// boundTime and boundPeak. It fails when rows are missing.
func TestJudgeTheEntriesBound(t *testing.T) {
	t.Parallel()
	dir, c := boundOut, codec(t)
	data, err := os.ReadFile(filepath.Join(dir, "rows.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	said.WriteString("shape size request_bytes round milliseconds peak_bytes result\n")
	calls, over := map[int]int{}, map[int]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var r boundRow
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		why := unanswered(c, dir, r)
		calls[r.Size]++
		result := "held"
		switch {
		case why != "":
			result, over[r.Size] = "NOT ANSWERED: "+why, true
		case time.Duration(r.Millis)*time.Millisecond > boundTime || r.Peak > boundPeak:
			result, over[r.Size] = "OVER", true
		}
		fmt.Fprintf(&said, "%s %d %d %d %d %d %s\n", r.Shape, r.Size, r.Request, r.Round, r.Millis, r.Peak, result)
	}
	holds := 0
	for _, size := range boundSizes() {
		if calls[size] != 6 {
			t.Errorf("%d: %d rows, want 6", size, calls[size])
		} else if !over[size] {
			holds = size
		}
	}
	if holds == 0 {
		said.WriteString("MaxEntriesInput: none of the three holds\n")
	} else {
		fmt.Fprintf(&said, "MaxEntriesInput: %d\n", holds)
	}
	if err := os.WriteFile(filepath.Join(dir, "measure.txt"), []byte(said.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + said.String())
}
