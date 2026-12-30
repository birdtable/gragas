package plugin

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
)

// The step caps are declared here and judged in two other places, each with
// its own at-and-over tests: core/wire's codec, through its aliases of these
// constants, judges what a plugin sends, and host/tool's step runner judges a
// run and a read at the read. This package judges nothing but what its
// generated decoder holds, so each test here holds a cap to the value the
// design gives it, written out, and the decoder's own bound where it has one.
// Moving a cap a step turns its test red. The judges' tests take the cap from
// here, so they would follow the move and stay green.

// schemaPath is the plugin contract's wire schema, the source of the
// generated decoder.
const schemaPath = "../../../contract/plugin/v4/wire.schema.json"

// resultOf is a read's result giving n files, each empty.
func resultOf(n int) canon.Value {
	files := canon.Array{}
	for i := range n {
		files = append(files, canon.Object{"path": canon.String("f" + strconv.Itoa(i)), "data": canon.Object{"text": canon.String("")}})
	}
	return canon.Object{"round": canon.Int(0), "step": canon.Int(0), "kind": canon.String("read"), "files": files}
}

// TestAReadsResultIsHeldAtMaxReadFilesByTheDecoderAndTheSchema
// (boundary: MaxReadFiles): the generated decoder takes a result of 256 files
// and refuses one of 257 at /files, and the schema it is generated from
// bounds a result's files at MaxReadFiles, so the codec, the step runner and
// the schema give a read the same number of files. Planted: MaxReadFiles at
// 255 and at 257.
// Risk: a read or a glob that gives back a whole tree.
func TestAReadsResultIsHeldAtMaxReadFilesByTheDecoderAndTheSchema(t *testing.T) {
	t.Parallel()
	if MaxReadFiles != 256 {
		t.Errorf("MaxReadFiles = %d, want 256", MaxReadFiles)
	}
	var at Result
	if err := at.FromCanon(resultOf(MaxReadFiles)); err != nil || len(at.Files) != MaxReadFiles {
		t.Errorf("a result of %d files: %d files, %v; want it taken", MaxReadFiles, len(at.Files), err)
	}
	var over Result
	err := over.FromCanon(resultOf(MaxReadFiles + 1))
	if f, ok := errors.AsType[*Fault](err); !ok || f.At != "/files" {
		t.Errorf("a result of %d files: %v, want a *Fault at /files", MaxReadFiles+1, err)
	}
	b, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	v, err := canon.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	node := v
	for _, k := range []string{"$defs", "result", "properties", "files", "maxItems"} {
		o, ok := node.(canon.Object)
		if !ok {
			t.Fatalf("%s has no /$defs/result/properties/files/maxItems: %s is not an object", schemaPath, k)
		}
		node = o[k]
	}
	if node != canon.Int(MaxReadFiles) {
		t.Errorf("the schema bounds a result's files at %v, want MaxReadFiles = %d", node, MaxReadFiles)
	}
}

// TestMaxStreamIsTheEightMiBItsJudgesHold (boundary: MaxStream): one stream
// of a run is 8 MiB. core/wire's
// TestTheStreamStdinAndFileCapsAreHeldAtTheBoundary takes a stream at it and
// refuses one a byte over, and host/tool's TestAStreamIsCutAtItsCap cuts a run
// printing past it at exactly that many bytes. Planted: 8<<20 - 1 and
// 8<<20 + 1.
// Risk: one step's output taking the memory of the engine.
func TestMaxStreamIsTheEightMiBItsJudgesHold(t *testing.T) {
	t.Parallel()
	if MaxStream != 8388608 {
		t.Errorf("MaxStream = %d, want 8 MiB, 8388608", MaxStream)
	}
}

// TestMaxStdinIsTheOneMiBItsJudgesHold (boundary: MaxStdin): a run's stdin is
// 1 MiB. core/wire's TestTheStreamStdinAndFileCapsAreHeldAtTheBoundary
// decodes a plan whose stdin is at it and refuses one a byte over, and
// host/tool's TestAStepRunsItsWordsAndItsStdin runs a step at it and refuses
// one past it with nothing started. Planted: 1<<20 - 1 and 1<<20 + 1.
// Risk: one step's input taking the memory of the engine.
func TestMaxStdinIsTheOneMiBItsJudgesHold(t *testing.T) {
	t.Parallel()
	if MaxStdin != 1048576 {
		t.Errorf("MaxStdin = %d, want 1 MiB, 1048576", MaxStdin)
	}
}

// TestMaxFileIsTheOneMiBItsJudgesHold (boundary: MaxFile): one file's data is
// 1 MiB. core/wire's TestTheStreamStdinAndFileCapsAreHeldAtTheBoundary takes a
// config file at it and refuses one a byte over, and host/tool's
// TestAReadIsHeldToItsCapsAtTheRead reads a file at it and refuses one a byte
// over. Planted: 1<<20 - 1 and 1<<20 + 1.
// Risk: one file of a read taking the memory of the engine.
func TestMaxFileIsTheOneMiBItsJudgesHold(t *testing.T) {
	t.Parallel()
	if MaxFile != 1048576 {
		t.Errorf("MaxFile = %d, want 1 MiB, 1048576", MaxFile)
	}
}

// TestMaxFilesIsTheEightMiBItsJudgesHold (boundary: MaxFiles): the files of
// one read are 8 MiB in all, a whole number of files at MaxFile, which both
// judges' at-the-cap rows are built from. core/wire's
// TestTheFilesOfOneReadAreHeldAtTheBoundary takes eight files of 1 MiB and
// refuses a byte more, and host/tool's TestAReadIsHeldToItsCapsAtTheRead
// reads 8 MiB in all and refuses one byte past it. Planted: 8<<20 - 1 and
// 8<<20 + 1.
// Risk: a read or a glob that gives back a whole tree.
func TestMaxFilesIsTheEightMiBItsJudgesHold(t *testing.T) {
	t.Parallel()
	if MaxFiles != 8388608 {
		t.Errorf("MaxFiles = %d, want 8 MiB, 8388608", MaxFiles)
	}
	if MaxFiles < MaxFile || MaxFiles%MaxFile != 0 {
		t.Errorf("MaxFiles = %d is not a whole number of files at MaxFile = %d", MaxFiles, MaxFile)
	}
}

// TestAReadOfNamesIsHeldAtMaxNamesByTheDecoder (boundary: MaxNames): the
// decoder takes a result of MaxNames paths and refuses one more at /paths.
// Risk: a read of names that gives back every path of a large tree.
func TestAReadOfNamesIsHeldAtMaxNamesByTheDecoder(t *testing.T) {
	t.Parallel()
	of := func(n int) canon.Value {
		paths := canon.Array{}
		for i := range n {
			paths = append(paths, canon.String("f"+strconv.Itoa(i)))
		}
		return canon.Object{"round": canon.Int(0), "step": canon.Int(0), "kind": canon.String("read"), "files": canon.Array{}, "paths": paths}
	}
	var at Result
	if err := at.FromCanon(of(MaxNames)); err != nil || len(at.Paths) != MaxNames {
		t.Errorf("a result of %d paths: %d paths, %v; want it taken", MaxNames, len(at.Paths), err)
	}
	var over Result
	err := over.FromCanon(of(MaxNames + 1))
	if f, ok := errors.AsType[*Fault](err); !ok || f.At != "/paths" {
		t.Errorf("a result of %d paths: %v, want a *Fault at /paths", MaxNames+1, err)
	}
}

// TestACompareRequestsPrintsAreSentToAPluginThatNeedsThemAlone: a plugin whose
// manifest does not need built-results is sent results empty and no
// built_results member; one that needs it is sent both as they are. Planted:
// SentTo leaving BuiltResults, and leaving Results.
// Risk: a plugin refusing a member it does not know, or comparing prints it
// never asked for.
func TestACompareRequestsPrintsAreSentToAPluginThatNeedsThemAlone(t *testing.T) {
	t.Parallel()
	printed := []Result{{Kind: "run", Files: []File{}}}
	req := CompareRequest{Packages: []BuildPackage{}, Built: []File{}, Own: []File{}, Results: printed, BuiltResults: printed}
	for _, c := range []struct {
		needs        []string
		results      int
		builtResults bool
	}{
		{nil, 0, false},
		{[]string{FeatureReadNames}, 0, false},
		{[]string{FeatureReadNames, FeatureBuiltResults}, 1, true},
	} {
		sent, ok := req.SentTo(c.needs).ToCanon().(canon.Object)
		if !ok {
			t.Fatalf("needs %v: the request is not an object", c.needs)
		}
		results, ok := sent["results"].(canon.Array)
		if !ok || len(results) != c.results {
			t.Errorf("needs %v: results is %v, want %d of them", c.needs, sent["results"], c.results)
		}
		if _, there := sent["built_results"]; there != c.builtResults {
			t.Errorf("needs %v: built_results there is %t, want %t", c.needs, there, c.builtResults)
		}
	}
}

// TestACompareAnswersUnseenIsHeldToAPluginThatNeedsIt: a plugin whose manifest
// does not need compare-unseen may not answer unseen, empty too, and the refusal
// names the member and the feature; one that needs it may, and built-results
// alone does not give it.
// Risk: rows that end no run taken from a plugin an older engine would not have
// refused.
func TestACompareAnswersUnseenIsHeldToAPluginThatNeedsIt(t *testing.T) {
	t.Parallel()
	row := []Unread{{File: "a.json", Why: "a part of it"}}
	for _, c := range []struct {
		needs   []string
		unseen  []Unread
		refused bool
	}{
		{nil, nil, false},
		{nil, row, true},
		{nil, []Unread{}, true},
		{[]string{FeatureBuiltResults}, row, true},
		{[]string{FeatureCompareUnseen}, row, false},
		{[]string{FeatureBuiltResults, FeatureCompareUnseen}, row, false},
	} {
		err := CompareResponse{Unseen: c.unseen}.HeldTo(c.needs)
		if (err != nil) != c.refused {
			t.Errorf("needs %v, unseen %v: %v", c.needs, c.unseen, err)
		}
		if err != nil && (!strings.Contains(err.Error(), "unseen") || !strings.Contains(err.Error(), FeatureCompareUnseen)) {
			t.Errorf("the refusal does not name both: %v", err)
		}
	}
}
