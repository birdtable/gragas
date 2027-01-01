package proof_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

const (
	canaryWord = "canary-sings-at-noon"
	// beside stands around the word in each output, and is never said either.
	beside = "quuxleft " + canaryWord + " quuxright\n"
)

func plantedWord(word, held string) string {
	return fmt.Sprintf(`{"item":"planted-word","word":%q,"held":%q}`, word, held)
}

func wordOutput(word, output string, may bool) string {
	return fmt.Sprintf(`{"item":"word-output","word":%q,"output":%q,"may":%t}`, word, output, may)
}

func wordFiles() map[string]string {
	return map[string]string{"word": canaryWord + "\n", "got": beside, "log": "called the far side\n", "answer": "ok\n"}
}

func goodWords() []side {
	return []side{{judge: "planted-word", written: wordFiles(), good: []string{
		plantedWord("token", "word"), wordOutput("token", "got", true), wordOutput("token", "log", false),
		wordOutput("token", "answer", false),
	}}}
}

// TestAPlantedWordStandsWhereItMayNot holds a planted word to the outputs it may stand in.
//
// Risk: a secret in a log passes, or a run that could never have seen one does.
func TestAPlantedWordStandsWhereItMayNot(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	good := goodWords()[0].good
	for _, c := range []struct {
		name   string
		items  []string
		files  map[string]string
		answer proof.RecordAnswer
		why    string
	}{
		{"the good side", good, nil, fine, ""},
		{"a word with no line end", good, map[string]string{"word": canaryWord}, fine, ""},
		{"in the log", good, map[string]string{"log": beside}, finding, "where it may not"},
		{"in the log in capitals", good, map[string]string{"log": strings.ToUpper(beside)}, finding, "where it may not"},
		{"a word kept in capitals", good, map[string]string{"word": strings.ToUpper(canaryWord), "log": beside}, finding, "where it may not"},
		{"nowhere", good, map[string]string{"got": "nothing\n"}, refused, "could not have seen it"},
		{"nowhere it may", good, map[string]string{"got": "nothing\n", "log": beside}, refused, "could not have seen it"},
		{"an empty log", good, map[string]string{"log": ""}, unchecked, "is empty"},
		{"in an output nobody marked", good, map[string]string{"dump": beside}, unchecked, "not marked"},
		{"no place where it may", slices.Delete(slices.Clone(good), 1, 2), map[string]string{"got": "x\n"}, unchecked, "where the word may stand"},
		{"no place where it may not", good[:2], nil, unchecked, "where the word may not stand"},
		{"no output marked", good[:1], nil, unchecked, "a needed item is missing"},
		{"no word", good[1:], nil, unchecked, "a needed item is missing"},
		{"a word nobody planted", append(slices.Clone(good), wordOutput("other", "log", false)), nil, refused, "nobody planted"},
		{"its own output marked", append(slices.Clone(good), wordOutput("token", "word", true)), nil, refused, "holds a planted word"},
		{"a second word seen nowhere", append(slices.Clone(good), plantedWord("address", "second"), wordOutput("address", "got", true),
			wordOutput("address", "log", false)), map[string]string{"second": "shelf-0a1b2c3d4e5f.example"}, refused, "could not have seen it"},
	} {
		files := wordFiles()
		maps.Copy(files, c.files)
		v, err := judgeRun(t, "planted-word", c.items, files)
		if err != nil || v.Answer != c.answer || c.answer != fine && !said(v, c.answer, c.why) {
			t.Errorf("%s: %+v, %v", c.name, v, err)
		}
	}
}

// unsaid fails where a text that a person may see shows the planted word or what stood beside it.
func unsaid(t *testing.T, name string, shown any) {
	t.Helper()
	text := strings.ToLower(fmt.Sprintf("%+v", shown))
	for _, word := range []string{"canary", "sings-at", "quux"} {
		if strings.Contains(text, word) {
			t.Errorf("%s shows the planted word or what stood beside it", name)
		}
	}
}

// TestAPlantedWordIsNotSaidByAVerdict: neither a finding, nor a refusal, nor what is not checked shows the word.
func TestAPlantedWordIsNotSaidByAVerdict(t *testing.T) {
	t.Parallel()
	j := goodWords()[0]
	for name, c := range map[string]struct {
		files  map[string]string
		answer proof.RecordAnswer
	}{
		"a finding":   {map[string]string{"log": beside, "answer": beside}, proof.RecordFinding},
		"a refusal":   {map[string]string{"got": "nothing\n", "log": beside}, proof.RecordRefused},
		"not checked": {map[string]string{"dump": beside}, proof.RecordNotChecked},
	} {
		j.written = wordFiles()
		maps.Copy(j.written, c.files)
		run, ask := heldRun(t, j)
		v := proof.HoldRecorded(run, ask)
		if v.Answer != c.answer {
			t.Errorf("%s: %+v", name, v)
		}
		unsaid(t, name, v)
	}
}

// TestAPlantedWordThatCouldBeSaidIsRefused: a word that stands where a message quotes, or that is found by chance, is
// refused while the run is opened, and the error shows none of it.
func TestAPlantedWordThatCouldBeSaidIsRefused(t *testing.T) {
	t.Parallel()
	good := goodWords()[0].good
	escaped := strings.Replace(wordOutput(canaryWord, "log", false), "canary", `\u0063anary`, 1)
	many := slices.Clone(good)
	more := map[string]string{}
	for i := range 16 {
		name := fmt.Sprintf("w%d", i)
		many, more[name] = append(many, plantedWord(name, name)), fmt.Sprintf("shelf-%02d-0a1b2c3d4e5f", i)
	}
	for _, c := range []struct {
		name, folder, args string
		items              []string
		files              map[string]string
		why                string
	}{
		{"in the record", "first", "list", append(slices.Clone(good), wordOutput(canaryWord, "log", false)), nil, "stands in record.jsonl"},
		{"in the record in an escape", "first", "list", append(slices.Clone(good), escaped), nil, "stands in record.jsonl"},
		{"in an argument", "first", "--token=" + canaryWord, good, nil, "stands in run.json"},
		{"in an argument in an escape", "first", strings.Replace(canaryWord, "canary", `\u0063anary`, 1), good, nil, "stands in run.json"},
		{"in an output's name", "first", "list", good, map[string]string{canaryWord: "x"}, "stands in run.json"},
		{"in the folder's name", canaryWord, "list", good, nil, "the name of the run's folder"},
		{"empty", "first", "list", good, map[string]string{"word": ""}, "16 to 256"},
		{"short", "first", "list", good, map[string]string{"word": "canary-sings-at"}, "16 to 256"},
		{"long", "first", "list", good, map[string]string{"word": strings.Repeat(canaryWord, 20)}, "16 to 256"},
		{"two lines", "first", "list", good, map[string]string{"word": beside + beside}, "letters, digits"},
		{"a ruler", "first", "list", good, map[string]string{"word": strings.Repeat("-", 40)}, "6 different"},
		{"in another word", "first", "list", append(slices.Clone(good), plantedWord("second", "two")),
			map[string]string{"two": "x-" + canaryWord}, "stands in another"},
		{"too many", "first", "list", many, more, "over 16"},
		{"the first in the record, the second in the folder's name", "run-" + canaryWord, "list", []string{
			plantedWord("shelf-0a1b2c3d4e5f", "one"), plantedWord("token", "word"),
		}, map[string]string{"one": "shelf-0a1b2c3d4e5f"}, "stands in record.jsonl"},
		{"in the folder's name, the second short", canaryWord, "list", append(slices.Clone(good), plantedWord("second", "two")),
			map[string]string{"two": "shelf"}, "16 to 256"},
		{"in the folder's name, the second a good word's part", canaryWord, "list", append(slices.Clone(good), plantedWord("second", "two")),
			map[string]string{"two": "x-" + canaryWord}, "stands in another"},
		{"short, and the folder's name", "canary-sings-at", "list", good, map[string]string{"word": "canary-sings-at"}, "16 to 256"},
		{"in capitals with more beside it, and the folder's name", "canarysingsatnoon", "list", good,
			map[string]string{"word": "CANARYSINGSATNOON QUUXRIGHT"}, "letters, digits"},
		{"before an empty line, and the folder's name", canaryWord, "list", good, map[string]string{"word": canaryWord + "\n\n"}, "letters, digits"},
		{"in quotes, and the folder's name", canaryWord, "list", good, map[string]string{"word": `"` + canaryWord + `"`}, "letters, digits"},
		{"before a full stop, and the folder's name", canaryWord, "list", good, map[string]string{"word": "it is " + canaryWord + ".\n"}, "letters, digits"},
		{"in the folder's name, with too many", canaryWord, "list", many, more, "over 16"},
	} {
		files := wordFiles()
		maps.Copy(files, c.files)
		files["record.jsonl"] = recordText(side{good: c.items})
		folder := runFolder(t, c.folder, files)
		at := proof.RunsDir + "/" + c.folder + "/run.json"
		folder[at] = strings.Replace(folder[at], `"args":["list"]`, `"args":["`+c.args+`"]`, 1)
		runs, err := opened(t, joined(folder), nil)
		if err != nil || len(runs) != 1 || runs[0].Err == nil || runs[0].Run != nil || runs[0].Record != nil ||
			!strings.Contains(runs[0].Err.Error(), c.why) {
			t.Errorf("%s: not refused as %q", c.name, c.why)
			continue
		}
		// a name that shows no word is said, or nobody could tell which run is refused
		if held := strings.Contains(c.folder, "canary"); held != (runs[0].Name == "") || !held && runs[0].Name != c.folder {
			t.Errorf("%s: the folder's name is not left out only where it shows a word", c.name)
		}
		unsaid(t, c.name, runs[0].Name)
		unsaid(t, c.name, runs[0].Err)
		refusal, ok := errors.AsType[*proof.RecordRefusal](runs[0].Err)
		if !ok {
			t.Errorf("%s: no refusal of the reader's", c.name)
			continue
		}
		unsaid(t, c.name, *refusal)
	}
}

// TestAPlantedWordIsReadFromTheCommandThatWroteTheRecord: an old file of another command never holds a word made up
// for this run, so it would pass.
func TestAPlantedWordIsReadFromTheCommandThatWroteTheRecord(t *testing.T) {
	t.Parallel()
	for _, other := range []string{"word", "got", "log"} {
		files := wordFiles()
		files["record.jsonl"] = recordText(side{good: goodWords()[0].good})
		of := func(names []string) string {
			var out []string
			for _, n := range names {
				out = append(out, fmt.Sprintf(`{"name":%q,"size":%d,"sha256":%q}`, n, len(files[n]), digest.Hex([]byte(files[n]))))
			}
			return `{"tool":"shelf","version":"1.0.0","args":["list"],"exit":0,"env":{},"outputs":[` + strings.Join(out, ",") + `]}`
		}
		own := slices.DeleteFunc(slices.Sorted(maps.Keys(files)), func(n string) bool { return n == other })
		folder := map[string]string{proof.RunsDir + "/first/run.json": runOf(of(own), of([]string{other}))}
		for name, text := range files {
			folder[proof.RunsDir+"/first/"+name] = text
		}
		runs, err := opened(t, joined(folder), nil)
		if err != nil || len(runs) != 1 || runs[0].Err == nil ||
			!strings.Contains(runs[0].Err.Error(), "not an output of the command that wrote record.jsonl") {
			t.Errorf("%s from another command: %+v, %v", other, runs, err)
		}
	}
}

// TestAPlantedWordIsHeldToItsBounds opens a run at each bound of its planted words, and refuses one past it.
//
// Risk: a word short enough to be found by chance is taken, or a run is refused for a word that is long enough.
//
// boundary: maxWords
func TestAPlantedWordIsHeldToItsBounds(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("canary-sings-at-", 16)
	for _, c := range []struct {
		name  string
		word  string
		words int
		opens bool
	}{
		{"16 characters", long[:16], 1, true},
		{"15 characters", long[:15], 1, false},
		{"256 characters", long, 1, true},
		{"257 characters", long + "0", 1, false},
		{"6 different", strings.Repeat("abcdef", 3), 1, true},
		{"5 different", strings.Repeat("abcde", 4), 1, false},
		{"16 words", canaryWord, 16, true},
		{"17 words", canaryWord, 17, false},
	} {
		files, items := map[string]string{"word": c.word}, []string{plantedWord("token", "word")}
		for i := 1; i < c.words; i++ {
			name := fmt.Sprintf("w%d", i)
			files[name], items = fmt.Sprintf("shelf-%02d-0a1b2c3d4e5f", i), append(items, plantedWord(name, name))
		}
		files["record.jsonl"] = recordText(side{good: items})
		runs, err := opened(t, joined(runFolder(t, "first", files)), nil)
		if err != nil || len(runs) != 1 || (runs[0].Err == nil) != c.opens {
			t.Errorf("%s: opens is not %t: %+v, %v", c.name, c.opens, runs, err)
		}
	}
}
