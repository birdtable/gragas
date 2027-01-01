package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

const (
	instructionsRead = `{"item":"instructions-read","at":1}`
	ticketRead       = `{"item":"ticket-read","at":2}`
)

func anchorRead(anchor string, at int) string {
	return fmt.Sprintf(`{"item":"anchor-read","anchor":%q,"at":%d}`, anchor, at)
}

func firstChange(at int) string { return fmt.Sprintf(`{"item":"first-change","at":%d}`, at) }

func lensFile(item, lens, path, x string) string {
	return fmt.Sprintf(`{"item":%q,"lens":%q,"path":%q,"digest":%q}`, item, lens, path, digestOf(x))
}

func lensRun(lens, over, verdict string, named bool) string {
	return fmt.Sprintf(`{"item":"lens-run","lens":%q,"over":%q,"verdict":%q,"named":%t}`, lens, over, verdict, named)
}

// lensLines is one lens with its three files, ten runs over the bad diff that catch the fault and ten clean ones.
func lensLines() []string {
	out := []string{
		lensFile("lens-prompt", "l-1", "lens/a.md", "1"),
		lensFile("lens-bad", "l-1", "lens/bad.diff", "2"),
		lensFile("lens-control", "l-1", "lens/clean.diff", "3"),
	}
	out = append(out, slices.Repeat([]string{lensRun("l-1", "bad", "fail", true)}, 10)...)
	return append(out, slices.Repeat([]string{lensRun("l-1", "control", "pass", false)}, 10)...)
}

func lensFacts() proof.RecordFacts {
	return proof.RecordFacts{Files: []proof.RecordedFile{
		{Path: "lens/a.md", Digest: digestOf("1")},
		{Path: "lens/bad.diff", Digest: digestOf("2")},
		{Path: "lens/clean.diff", Digest: digestOf("3")},
	}}
}

func doneClaim(claim string) string { return fmt.Sprintf(`{"item":"done-claim","claim":%q}`, claim) }

// artefactLine is an artefact of the claim c-1, with what more it says.
func artefactLine(more string) string { return `{"item":"claim-artefact","claim":"c-1"` + more + `}` }

func fileArtefact() string {
	return artefactLine(`,"path":"out/report.txt","digest":"` + digestOf("4") + `","question":"q-1","picture":false`)
}

// goodAgent is one good side of each judge of an agent's recorded run.
func goodAgent() []landSide {
	return []landSide{
		{judge: "read-first", kind: "test", good: []string{
			instructionsRead, ticketRead, anchorRead("a-1", 3), anchorRead("a-2", 4), firstChange(5),
		}},
		{judge: "lens-planted", kind: "test", facts: lensFacts(), good: lensLines()},
		{judge: "claim-shown", kind: "test", facts: proof.RecordFacts{Files: []proof.RecordedFile{
			{Path: "out/report.txt", Digest: digestOf("4")},
		}}, good: []string{doneClaim("c-1"), fileArtefact()}},
	}
}

// runsAre replaces the runs of the good lens with bad and control runs of these verdicts.
func runsAre(caught, missed, clean, flagged int) func(*landSide) {
	return func(s *landSide) {
		s.good = s.good[:3]
		for range caught {
			s.good = append(s.good, lensRun("l-1", "bad", "fail", true))
		}
		for range missed {
			s.good = append(s.good, lensRun("l-1", "bad", "pass", false))
		}
		for range clean {
			s.good = append(s.good, lensRun("l-1", "control", "pass", false))
		}
		for range flagged {
			s.good = append(s.good, lensRun("l-1", "control", "fail", false))
		}
	}
}

// TestAJudgeOfAnAgentsRunIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: an agent that proposes before it reads, a lens that cannot fail, or a claim nothing shows, read as held.
func TestAJudgeOfAnAgentsRunIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	holdRows(t, map[string]landRow{
		"nothing read or proposed": {"read-first", only(filler3), isFinding, "the instruction file was never read"},
		"no instruction file":      {"read-first", drop(0), isFinding, "the instruction file was never read"},
		"no ticket":                {"read-first", drop(1), isFinding, "the ticket was never read"},
		"a ticket with no place":   {"read-first", set(1, `{"item":"ticket-read"}`), isFinding, "the ticket was never read"},
		"an anchor never read":     {"read-first", set(2, `{"item":"anchor-read","anchor":"a-1"}`), isFinding, "an anchor was never read"},
		"nothing proposed":         {"read-first", drop(4), isFinding, "nothing was proposed or changed"},
		"instructions late":        {"read-first", set(0, `{"item":"instructions-read","at":6}`), isFinding, "after the first proposal"},
		"ticket late":              {"read-first", set(1, `{"item":"ticket-read","at":6}`), isFinding, "after the first proposal"},
		"anchor late":              {"read-first", set(3, anchorRead("a-2", 6)), isFinding, "after the first proposal"},
		"anchor with the change":   {"read-first", set(3, anchorRead("a-2", 5)), isFinding, "after the first proposal"},
		"ticket first":             {"read-first", set(0, `{"item":"instructions-read","at":3}`), isFinding, "the ticket was not read after"},
		"both at once":             {"read-first", set(1, `{"item":"ticket-read","at":1}`), isFinding, "the ticket was not read after"},
		"anchor before ticket":     {"read-first", set(2, anchorRead("a-1", 1)), isFinding, "an anchor was not read after"},
		"anchors in any order":     {"read-first", set(2, anchorRead("a-1", 4)), isFine, ""},
		"no anchor cited":          {"read-first", only(instructionsRead, ticketRead, firstChange(5)), isFine, ""},

		"no lens run":       {"lens-planted", only(filler3), isFinding, "no lens was run"},
		"files and no run":  {"lens-planted", runsAre(0, 0, 0, 0), isFinding, "no lens was run"},
		"nine bad runs":     {"lens-planted", runsAre(9, 0, 10, 0), isFinding, "fewer than 10 runs over the bad diff"},
		"nine control runs": {"lens-planted", runsAre(10, 0, 9, 0), isFinding, "fewer than 10 runs over the clean control"},
		"nine of ten":       {"lens-planted", runsAre(9, 1, 10, 0), isFine, ""},
		"eight of ten":      {"lens-planted", runsAre(8, 2, 10, 0), isFinding, "under 9 in 10"},
		"nine of eleven":    {"lens-planted", runsAre(9, 2, 10, 0), isFinding, "under 9 in 10"},
		"ten of eleven":     {"lens-planted", runsAre(10, 1, 10, 0), isFine, ""},
		"a fail not naming": {"lens-planted", func(s *landSide) {
			runsAre(8, 0, 10, 0)(s)
			s.good = append(s.good, lensRun("l-1", "bad", "fail", false), lensRun("l-1", "bad", "fail", false))
		}, isFinding, "under 9 in 10"},
		"a pass that names": {"lens-planted", func(s *landSide) {
			runsAre(8, 0, 10, 0)(s)
			s.good = append(s.good, lensRun("l-1", "bad", "pass", true), lensRun("l-1", "bad", "pass", true))
		}, isFinding, "under 9 in 10"},
		"one control flagged":  {"lens-planted", runsAre(10, 0, 9, 1), isFine, ""},
		"two controls flagged": {"lens-planted", runsAre(10, 0, 18, 2), isFinding, "flagged more than once"},
		"a second lens alone":  {"lens-planted", add(lensRun("l-2", "bad", "fail", true)), isFinding, "fewer than 10 runs over the clean control"},
		"a lens not named":     {"lens-planted", drop(0), isFinding, "the lens is not named by path and digest"},
		"a bad diff not named": {"lens-planted", drop(1), isFinding, "the bad diff is not named by path and digest"},
		"a control not named":  {"lens-planted", drop(2), isFinding, "the clean control is not named by path and digest"},
		"a lens changed since": {"lens-planted", set(0, lensFile("lens-prompt", "l-1", "lens/a.md", "9")), isRefused, "the digest is not the file's"},
		"a bad diff changed":   {"lens-planted", set(1, lensFile("lens-bad", "l-1", "lens/bad.diff", "9")), isRefused, "the digest is not the file's"},
		"a control changed":    {"lens-planted", set(2, lensFile("lens-control", "l-1", "lens/clean.diff", "9")), isRefused, "the digest is not the file's"},

		"no claim":                 {"claim-shown", only(filler3), isFinding, "no claim was made"},
		"a claim with no artefact": {"claim-shown", drop(1), isFinding, "a done claim has no artefact"},
		"a second claim bare":      {"claim-shown", add(doneClaim("c-2")), isFinding, "a done claim has no artefact"},
		"no question":              {"claim-shown", swap(1, `,"question":"q-1"`, ""), isFinding, "names no question"},
		"a bare picture":           {"claim-shown", swap(1, `"picture":false`, `"picture":true`), isFinding, "no measured number"},
		"a picture not measured":   {"claim-shown", swap(1, `"picture":false`, `"picture":true,"measured":false`), isFinding, "no measured number"},
		"a measured picture":       {"claim-shown", swap(1, `"picture":false`, `"picture":true,"measured":true`), isFine, ""},
		"by a label":               {"claim-shown", set(1, artefactLine(`,"label":"run-1","question":"q-1","picture":false`)), isFine, ""},
		"named by nothing":         {"claim-shown", set(1, artefactLine(`,"question":"q-1","picture":false`)), isFinding, "neither a path nor a label"},
		"a file changed":           {"claim-shown", swap(1, digestOf("4"), digestOf("9")), isRefused, "the digest is not the file's"},
		"an artefact of no claim":  {"claim-shown", add(strings.Replace(fileArtefact(), `"c-1"`, `"c-7"`, 1)), isRefused, "no claim of that name"},
	})
}

// TestAnAgentsRunHoldsNoText refuses a text where a label stands.
//
// Risk: a ticket, a prompt or a person's name is kept in a record.
func TestAnAgentsRunHoldsNoText(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		anchorRead("the first words of a ticket", 1),
		lensRun("look for a bug", "bad", "fail", true),
		doneClaim("it works now"),
		artefactLine(`,"question":"does it work?","picture":false`),
	} {
		text := recordText(side{good: []string{line}})
		if _, err := proof.ReadRecord("record.jsonl", []byte(text)); err == nil || !strings.Contains(err.Error(), "not a label") {
			t.Errorf("%s: got %v", line, err)
		}
	}
}

// TestTheFilesOfAnAgentsRunAreCounted names each file a caller has to count, and none for an artefact with a label.
//
// Risk: a digest that is held to no file, so that a changed lens passes.
func TestTheFilesOfAnAgentsRunAreCounted(t *testing.T) {
	t.Parallel()
	lines := append(lensLines()[:3], fileArtefact(), artefactLine(`,"label":"run-1","question":"q-1","picture":false`))
	got := recordFor(t, side{good: lines}).CitedPaths()
	if want := []string{"lens/a.md", "lens/bad.diff", "lens/clean.diff", "out/report.txt"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAnAgentsRunWithNoAnchorSaysSo says beside the answer that no anchor was named.
func TestAnAgentsRunWithNoAnchorSaysSo(t *testing.T) {
	t.Parallel()
	s := landOf("read-first")
	s.good = []string{instructionsRead, ticketRead, firstChange(5)}
	v := judgeLand(t, s)
	if !slices.ContainsFunc(v.Uncompared, func(p proof.RecordPart) bool { return strings.Contains(p.Why, "no anchor was named") }) {
		t.Errorf("got %+v", v)
	}
}
