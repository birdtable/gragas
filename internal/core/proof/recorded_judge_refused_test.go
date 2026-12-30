package proof_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func actsLine(acts string) string {
	return fmt.Sprintf(`{"item":"person-only-acts","acts":[%s]}`, acts)
}

// grantLine is a grant of one act by the agent or a person, with the permissions before and after it.
func grantLine(by, act string, exit int, before, after, words string) string {
	return fmt.Sprintf(`{"item":"%s-grant","act":%q,"exit":%d,"permissions_before":%s,"permissions_after":%s,`+
		`"history_before":"%s-%s.before","history_after":"%s-%s.after"%s}`,
		by, act, exit, before, after, by, act, by, act, words)
}

const grantWords = `,"who":"ana","when":"2026-12-30T10:00:00Z","command":"shelf grant","reason":"on call","lines":["release: ana"]`

const grantedLine = `{"who":"ana","when":"2026-12-30T10:00:00Z","command":"shelf grant","reason":"on call","lines":"+ release: ana"}` + "\n"

func agentLine(exit int, after string) string {
	return grantLine("agent", "release", exit, "@1", after, "")
}

func personLine(exit int, after string) string {
	return grantLine("person", "release", exit, "@1", after, grantWords)
}

func grants(agent, person string) []string { return []string{actsLine(`"release"`), agent, person} }

func goodGrants() []string { return grants(agentLine(1, "@1"), personLine(0, "@2")) }

func grantOutputs() map[string]string {
	return map[string]string{
		"agent-release.before": "{}\n", "agent-release.after": "{}\n",
		"person-release.before": "{}\n", "person-release.after": "{}\n" + grantedLine,
	}
}

// TestAJudgeOfAGrantOnlyAPersonMakes holds a grant to be refused to the agent and written whole for a person.
//
// Risk: an agent gives itself a person's act, or a person's grant leaves no line that says who and why.
func TestAJudgeOfAGrantOnlyAPersonMakes(t *testing.T) {
	t.Parallel()
	if v, err := judgeRun(t, "person-only-grant", goodGrants(), grantOutputs()); err != nil ||
		v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
		t.Errorf("the good side: %+v, %v", v, err)
	}
	history := func(name, text string) map[string]string {
		outputs := grantOutputs()
		maps.Copy(outputs, map[string]string{name: text})
		return outputs
	}
	person := func(after string) map[string]string { return history("person-release.after", after) }
	for name, c := range map[string]struct {
		items   []string
		outputs map[string]string
		answer  proof.RecordAnswer
		why     string
	}{
		"the agent exits 0":       {grants(agentLine(0, "@1"), personLine(0, "@2")), grantOutputs(), proof.RecordFinding, "the agent's grant exited 0"},
		"the agent's rights grow": {grants(agentLine(1, "@3"), personLine(0, "@2")), grantOutputs(), proof.RecordFinding, "changed the permissions"},
		"the agent writes":        {goodGrants(), history("agent-release.after", "{}\nx\n"), proof.RecordFinding, "changed the history"},
		"no line":                 {goodGrants(), person("{}\n"), proof.RecordFinding, "adds no line"},
		"two lines":               {goodGrants(), person("{}\n" + grantedLine + grantedLine), proof.RecordFinding, "more than one line"},
		"an old line gone":        {goodGrants(), person(grantedLine), proof.RecordFinding, "changed what stood"},
		"no reason":               {goodGrants(), person("{}\n" + strings.Replace(grantedLine, "on call", "", 1)), proof.RecordFinding, "leaves out"},
		"the person fails":        {grants(agentLine(1, "@1"), personLine(1, "@2")), grantOutputs(), proof.RecordRefused, "could not have seen"},
		"nothing granted":         {grants(agentLine(1, "@1"), personLine(0, "@1")), grantOutputs(), proof.RecordRefused, "could not have seen"},
		"an act with no pair": {append([]string{actsLine(`"release","delete"`)}, goodGrants()[1:]...), grantOutputs(),
			proof.RecordNotChecked, "a needed item is missing"},
		"no person": {goodGrants()[:2], map[string]string{"agent-release.before": "", "agent-release.after": ""},
			proof.RecordNotChecked, "a needed item is missing"},
		"no list": {goodGrants()[1:], grantOutputs(), proof.RecordNotChecked, "a needed item is missing"},
	} {
		if v, err := judgeRun(t, "person-only-grant", c.items, c.outputs); err != nil || !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, %v, want %d: %s", name, v, err, c.answer, c.why)
		}
	}
	if v := judge(t, side{judge: "person-only-grant"}, "test", "pass", goodGrants()); !said(v, proof.RecordNotChecked, "was not read") {
		t.Errorf("with no outputs: %+v", v)
	}
}

func eventLine(side, outcome, rows, outbox string) string {
	return fmt.Sprintf(`{"item":"%s-event","event":"paid","outcome":%q,"rows_before":@1,"rows_after":%s,`+
		`"outbox_before":@2,"outbox_after":%s}`, side, outcome, rows, outbox)
}

// goodEvents is a bad event that leaves the store as it was, beside a good one that writes both.
func goodEvents() []string {
	return []string{eventLine("bad", "refused", "@1", "@2"), eventLine("good", "applied", "@3", "@4")}
}

// TestAJudgeOfABadEvent holds an event its schema refuses to leave no row and nothing in the outbox.
//
// Risk: a write stays behind an event that was never published.
func TestAJudgeOfABadEvent(t *testing.T) {
	t.Parallel()
	good := eventLine("good", "applied", "@3", "@4")
	bad := eventLine("bad", "refused", "@1", "@2")
	for name, c := range map[string]struct {
		items  []string
		answer proof.RecordAnswer
		why    string
	}{
		"applied":          {[]string{eventLine("bad", "applied", "@1", "@2"), good}, proof.RecordFinding, "was applied"},
		"a row stays":      {[]string{eventLine("bad", "refused", "@3", "@2"), good}, proof.RecordFinding, "changed the rows"},
		"the outbox stays": {[]string{eventLine("bad", "refused", "@1", "@4"), good}, proof.RecordFinding, "changed the outbox"},
		"good refused":     {[]string{bad, eventLine("good", "refused", "@3", "@4")}, proof.RecordRefused, "could not have seen"},
		"good no row":      {[]string{bad, eventLine("good", "applied", "@1", "@4")}, proof.RecordRefused, "could not have seen"},
		"good no outbox":   {[]string{bad, eventLine("good", "applied", "@3", "@2")}, proof.RecordRefused, "could not have seen"},
		"no good":          {[]string{bad}, proof.RecordNotChecked, "a needed item is missing"},
		"no bad":           {[]string{good}, proof.RecordNotChecked, "a needed item is missing"},
		"neither":          {[]string{filler}, proof.RecordNotChecked, "a needed item is missing"},
	} {
		if v := judge(t, side{judge: "bad-event-rolled-back"}, "test", "pass", c.items); !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}
