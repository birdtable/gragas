package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// turned is one command of a judge's good side written otherwise, and what the judge then answers.
type turned struct {
	judge  string
	at     int
	to     func(typed) typed
	answer proof.RecordAnswer
	why    string
}

func keys(more map[string]any) func(typed) typed {
	return func(c typed) typed { return c.with(more) }
}

func out(text string) func(typed) typed {
	return func(c typed) typed { return c.prints(text, c.err) }
}

func errs(text string) func(typed) typed {
	return func(c typed) typed { return c.prints(c.out, text) }
}

func (r turned) check(t *testing.T, name string) {
	t.Helper()
	commands := slices.Clone(goodCommand(t, r.judge))
	commands[r.at] = r.to(commands[r.at])
	v := judgeCommands(t, r.judge, commands)
	if v.Answer != r.answer || !said(v, r.answer, r.why) {
		t.Errorf("%s, %s: %+v; want %v with %q", r.judge, name, v, r.answer, r.why)
	}
}

// TestARecordedCommandJudgeFindsAFault turns one command of each good side into one that breaks the rule. Risk: a
// program that breaks a rule is said to hold it.
func TestARecordedCommandJudgeFindsAFault(t *testing.T) {
	t.Parallel()
	const drawn = "|\r/\rsynced 3\r\n"
	wide := "Usage: shelf <command> " + strings.Repeat("and more words ", 8) + "\n"
	for name, r := range map[string]turned{
		"another exit of a mistyped command": {"mistyped-next", 0, keys(ends(1)), finding, "exits other than 2"},
		"a mistyped command on stdout":       {"mistyped-next", 0, out("shelf\n"), finding, "writes to stdout"},
		"no line to type":                    {"mistyped-next", 1, errs("unknown flag\n"), finding, "no line to type"},
		"the mistyped flag again":            {"mistyped-next", 1, errs("shelf list --al\n"), finding, "no line to type"},
		"a bare command that passes":         {"bare-help", 0, keys(ends(0)), finding, "exits other than 2"},
		"a bare command that waits":          {"bare-help", 0, keys(waiting()), finding, "does not end"},
		"a bare command with no help":        {"bare-help", 0, out("say more\n"), finding, "prints no line of the help"},
		"the banner again":                   {"banner-once", 1, out(banner + "\n1 rent\n"), finding, "the menu's banner"},
		"a line over 40 columns":             {"narrow-lines", 2, out("  add   add one entry to the shelf of this month\n"), finding, "wider than the terminal"},
		"a topic that fails":                 {"help-pointer", 1, keys(ends(2)), finding, "exits other than 0"},
		"a color with NO_COLOR":              {"color-switches", 0, out(red + "1" + plain), finding, "a color on a terminal"},
		"a color at a dumb terminal":         {"color-switches", 1, out("\x1b[1;92m1"), finding, "a color on a terminal"},
		"a color with the flag":              {"color-switches", 2, out("\x1b[48:5:9m1"), finding, "a color on a terminal"},
		"an escape code piped":               {"color-switches", 3, out("\x1b[1m1"), finding, "a stream that is no terminal"},
		"a page the pager lost":              {"pager-fails", 1, out("one\r\n"), finding, "lacks words"},
		"a word in color alone":              {"no-color-words", 1, out("1\n"), finding, "lacks words"},
		"a color of 256":                     {"color-depth", 0, out("\x1b[38;5;9m1 rent"), finding, "more than 16"},
		"a true color":                       {"color-depth", 0, out("\x1b[38:2::200:0:0m1 rent"), finding, "more than 16"},
		"a color of 256 after a colon":       {"color-depth", 0, out("\x1b[4:3;38;5;200m1 rent"), finding, "more than 16"},
		"a line over 96 columns":             {"line-width", 0, out(wide), finding, "wider than it may be"},
		"a line over the terminal":           {"line-width", 1, out(wide), finding, "wider than it may be"},
		"a line written over in CI":          {"ci-still", 1, out(drawn), finding, "written over with CI"},
		"a command that waits in CI":         {"ci-still", 1, keys(waiting()), finding, "does not end"},
		"a question with no terminal":        {"piped-no-question", 1, keys(waiting()), finding, "does not end"},
		"a prompt drawn with no terminal":    {"piped-no-question", 1, errs("\x1b[1msure?"), finding, "with no terminal"},
		"a color on stderr":                  {"stream-apart", 0, errs(red + "1"), finding, "the stream that is no terminal"},
		"a color on stdout":                  {"stream-apart", 1, out(red + "1"), finding, "the stream that is no terminal"},
		"a line written over, accessible":    {"accessible-still", 1, out(drawn), finding, "in accessible mode"},
		"a cursor moved, accessible":         {"accessible-still", 1, out("a\x1b[2Kb"), finding, "in accessible mode"},
		"a line written over piped":          {"piped-still", 1, errs(drawn), finding, "with no terminal"},
		"an error on stdout":                 {"error-streams", 0, out("unknown\n"), finding, "writes to stdout"},
		"a failure in words":                 {"error-streams", 1, out("no entry\n"), finding, "not one JSON object"},
		"a mistyped flag that passes":        {"usage-exits", 1, keys(ends(0)), finding, "exits other than 2"},
		"a help that fails":                  {"usage-exits", 2, keys(ends(2)), finding, "exits other than 0"},
		"another version":                    {"version-agrees", 0, out("shelf v1.2.1 (abc1234)\n"), finding, "a text that --version does not print"},
		"another commit":                     {"version-agrees", 0, out("shelf v1.2.0 (abc1235)\n"), finding, "a text that --version does not print"},
		"a commit of six digits":             {"version-agrees", 0, out("shelf v1.2.0 (abc123)\n"), finding, "a text that --version does not print"},
		"a version that is a list":           {"version-agrees", 1, out(`["v1.2.0"]`), finding, "not one JSON object"},
		"a drawn line":                       {"drawn-line", 0, out("id\n\u2500\u2500\u253c\u2500\u2500\u2500\n1\n"), finding, "only drawn"},
		"words before the object":            {"json-object", 0, out("reading\n" + `{"v":1}`), finding, "not one JSON object"},
		"two objects on stdout":              {"json-object", 1, out(`{"v":1}` + "\n" + `{"v":1}`), finding, "not one JSON object"},
		"no key in both":                     {"json-object", 1, out(`{"version":1}`), finding, "share no key"},
	} {
		r.check(t, name)
	}
}

// TestARecordedCommandJudgeRefusesWhatShowsNothing: a command that did not run as its case needs is no proof, and
// neither is JSON that is not read here.
func TestARecordedCommandJudgeRefusesWhatShowsNothing(t *testing.T) {
	t.Parallel()
	silent := func(c typed) typed { return c.prints("", "") }
	hung := func(c typed) typed { return c.prints("", "").with(waiting()) }
	bannered := func(c typed) typed { return c.prints(banner+"\n1 rent\n", "").with(args()) }
	var many []string
	for n := range 65 {
		many = append(many, fmt.Sprintf(`"k%d":1`, n))
	}
	for name, r := range map[string]turned{
		"a silent command":           {"usage-exits", 2, silent, refusal, "printed nothing"},
		"a help that did not end":    {"usage-exits", 2, keys(waiting()), refusal, "did not end"},
		"a page that did not end":    {"pager-fails", 1, keys(waiting()), refusal, "did not end"},
		"a pointer's page":           {"help-pointer", 0, keys(waiting()), refusal, "did not end"},
		"a failure that passed":      {"error-streams", 1, keys(ends(0)), refusal, "did not fail"},
		"a version that failed":      {"version-agrees", 0, keys(ends(1)), refusal, "the command failed"},
		"a version past 64 KiB":      {"version-agrees", 0, out(strings.Repeat("a", 64<<10+1)), refusal, "more than 64 KiB"},
		"one key twice":              {"json-object", 1, out(`{"v":1,"v":1}`), refusal, "not read here"},
		"an object that failed":      {"json-object", 1, keys(ends(1)), refusal, "the command failed"},
		"a version of 65 keys":       {"version-agrees", 1, out("{" + strings.Join(many, ",") + "}"), refusal, "more than 64 keys"},
		"another program's bar":      {"piped-still", 0, keys(map[string]any{"program": "other"}), open, "a needed item is missing"},
		"a help past 64 KiB":         {"help-pointer", 0, out("See shelf help dates.\n" + strings.Repeat("a", 64<<10)), refusal, "more than 64 KiB"},
		"a page past 1 MiB":          {"pager-fails", 1, out("one two " + strings.Repeat("a", 1<<20)), refusal, "more than 1 MiB"},
		"errors past 1 MiB":          {"usage-exits", 0, errs(strings.Repeat("a", 1<<20+1)), refusal, "more than 1 MiB"},
		"a silent wait, accessible":  {"accessible-still", 1, hung, refusal, "printed nothing"},
		"a silent terminal item":     {"banner-once", 1, hung, refusal, "printed nothing"},
		"the menu's own screen":      {"banner-once", 1, bannered, open, "the case terminal with an argument"},
		"a number past what is read": {"version-agrees", 1, out(`{"v":9007199254740993}`), refusal, "not read here"},
	} {
		r.check(t, name)
	}
}

// TestARecordedCommandJudgeTakesWhatHolds: what looks like a fault and is none, an output at its bound among it.
//
// boundary: maxShort
// boundary: maxPrinted
func TestARecordedCommandJudgeTakesWhatHolds(t *testing.T) {
	t.Parallel()
	const pointer = "See shelf help dates.\n"
	for name, r := range map[string]turned{
		"a help of 64 KiB":          {"help-pointer", 0, out(pointer + strings.Repeat("a", 64<<10-len(pointer))), green, ""},
		"errors of 1 MiB":           {"usage-exits", 0, errs(strings.Repeat("a", 1<<20)), green, ""},
		"a line over 80 at 80":      {"narrow-lines", 0, out(strings.Repeat("and more words ", 8) + "\n"), green, ""},
		"one long word":             {"narrow-lines", 2, out(strings.Repeat("a", 90) + "\n"), green, ""},
		"one word far in":           {"narrow-lines", 2, out(strings.Repeat(" ", 30) + strings.Repeat("a", 20) + "\n"), green, ""},
		"a bold word with no color": {"color-switches", 0, out("\x1b[1m1 rent" + plain), green, ""},
		"two line ends":             {"piped-still", 1, out("synced 3\r\r\n"), green, ""},
		"three hyphens":             {"drawn-line", 0, out("id\n---\n1\n"), green, ""},
		"a menu left waiting":       {"banner-once", 1, keys(waiting()), green, ""},
		"two lines at a bare CR":    {"narrow-lines", 2, out(strings.Repeat("and more words ", 2) + "\r" + strings.Repeat("and more words ", 2) + "\n"), green, ""},
		"a reset of the letters":    {"no-color-words", 0, out(red + "1 rent\x1b(B\x1b[m\n"), green, ""},
		"a cursor kept":             {"no-color-words", 0, out("\x1b7" + red + "1 rent" + plain + "\x1b8\n"), green, ""},
		"a code with a mark":        {"no-color-words", 0, out("\x1b[>4;1m\x1b[2 q" + red + "1 rent" + plain + "\n"), green, ""},
	} {
		commands := slices.Clone(goodCommand(t, r.judge))
		commands[r.at] = r.to(commands[r.at])
		if v := judgeCommands(t, r.judge, commands); v.Answer != r.answer || len(v.Parts) > 0 {
			t.Errorf("%s, %s: %+v", r.judge, name, v)
		}
	}
}

// TestARecordedCommandJudgeNeedsItsOutputs judges each good side by its record alone, with no output read. Risk: a
// command whose outputs nobody read is said to print nothing wrong.
func TestARecordedCommandJudgeNeedsItsOutputs(t *testing.T) {
	t.Parallel()
	for _, s := range goodCommands() {
		var lines []string
		for n, c := range s.good {
			lines = append(lines, commandLine(t, c.name, n, c.more))
		}
		text := strings.Replace(recordOf(len(lines), lines...), `"kind":"gate"`, `"kind":"test"`, 1)
		r, err := proof.ReadRecord("r", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := proof.JudgeRecorded(s.judge, r, proof.RecordFacts{}); !ok || v.Answer != open {
			t.Errorf("%s: %+v", s.judge, v)
		}
	}
}

// TestARecordedCommandJudgeHoldsAPointerByItsLongestTopic: a pointer is held by the longest topic that ran, and by no
// shorter one beside it. Risk: a help that points at a topic that fails is said to hold.
func TestARecordedCommandJudgeHoldsAPointerByItsLongestTopic(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		long, short int
		answer      proof.RecordAnswer
	}{
		"the shorter one fails": {0, 2, green},
		"the longest one fails": {2, 0, finding},
	} {
		v := judgeCommands(t, "help-pointer", []typed{
			{"help", "See shelf help dates long.\n", "", nil},
			typed{"topic", "Long dates\n", "", args("help", "dates", "long")}.with(ends(c.long)),
			typed{"topic", "Dates\n", "", args("help", "dates")}.with(ends(c.short)),
		})
		if v.Answer != c.answer {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestARecordedCommandJudgeSaysNoWordOfTheRun: what a command was given and what it printed stand in no answer. Risk:
// a report shows what a program printed.
func TestARecordedCommandJudgeSaysNoWordOfTheRun(t *testing.T) {
	t.Parallel()
	const word = "acmeword"
	answered := 0
	for _, s := range goodCommands() {
		var commands []typed
		for _, c := range s.good {
			commands = append(commands, c.prints(red+word+"\n", red+word+"\n").with(map[string]any{"program": word}))
		}
		v := judgeCommands(t, s.judge, commands)
		if len(v.Parts) > 0 {
			answered++
		}
		labeled := slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool { return len(p.Labels) > 0 })
		if labeled || strings.Contains(fmt.Sprintf("%+v", v), word) {
			t.Errorf("%s says a word of the run: %+v", s.judge, v)
		}
	}
	if answered < 10 {
		t.Errorf("%d judges had something to say, want 10 or more", answered)
	}
}

// TestARecordedCommandJudgeHoldsEachProgramByItself: a record may hold a program and its daemon, and neither stands in
// for the other. Risk: a program that breaks a rule is said to hold it by what another one printed.
func TestARecordedCommandJudgeHoldsEachProgramByItself(t *testing.T) {
	t.Parallel()
	daemon := func(c typed) typed { return c.with(map[string]any{"program": "shelfd"}) }
	const page = "Usage: shelfd\n\n  --port  the port it listens at\n"
	bare, help := typed{"bare", helpPage, "", ends(2)}, typed{"help", helpPage, "", nil}
	bares, helps := daemon(bare.prints(page, "")), daemon(help.prints(page, ""))
	points := help.prints("See shelf help dates.\n", "")
	pointed := daemon(help.prints("See shelfd help dates.\n", ""))
	topic := typed{"topic", "Dates\n", "", args("help", "dates")}
	version := typed{"version", "shelf v1.2.0\n", "", nil}
	object := typed{"version-json", `{"version":"v1.2.0"}`, "", nil}
	versions, objects := daemon(version.prints("shelfd v2.0.0\n", "")), daemon(object.prints(`{"version":"v2.0.0"}`, ""))
	list := typed{"json", `{"v":1,"entries":[]}`, "", nil}
	show := typed{"json", `{"v":1,"entry":{}}`, "", args("show", "--json")}
	lists, shows := daemon(list.prints(`{"schema":2,"ports":[]}`, "")), daemon(show.prints(`{"schema":2,"port":{}}`, ""))
	for name, c := range map[string]struct {
		judge    string
		commands []typed
		answer   proof.RecordAnswer
	}{
		"each prints its own help":       {"bare-help", []typed{bare, help, bares, helps}, green},
		"one prints the other's help":    {"bare-help", []typed{bare.prints(page, ""), help, bares, helps}, finding},
		"a help with no bare command":    {"bare-help", []typed{bare, help, helps}, open},
		"a bare command with no help":    {"bare-help", []typed{bare, help, bares}, open},
		"each topic passes":              {"help-pointer", []typed{points, topic, pointed, daemon(topic)}, green},
		"the other's topic passes":       {"help-pointer", []typed{points, pointed, daemon(topic), topic.with(ends(2))}, finding},
		"the same topic fails once":      {"help-pointer", []typed{points, topic, topic.with(ends(2))}, finding},
		"a topic with no pointer to it":  {"help-pointer", []typed{points, topic, daemon(topic)}, open},
		"each says its own version":      {"version-agrees", []typed{version, object, versions, objects}, green},
		"one says the other's version":   {"version-agrees", []typed{version, object, versions, daemon(object)}, finding},
		"a version with no object to it": {"version-agrees", []typed{version, object, versions}, open},
		"each shares a key of its own":   {"json-object", []typed{list, show, lists, shows}, green},
		"one shares no key":              {"json-object", []typed{list, show, lists, shows.prints(`{"port":{}}`, "")}, finding},
		"one object of each":             {"json-object", []typed{list, daemon(show)}, open},
		"two objects beside one":         {"json-object", []typed{list, show, lists}, open},
	} {
		if v := judgeCommands(t, c.judge, c.commands); v.Answer != c.answer {
			t.Errorf("%s: %+v; want %v", name, v, c.answer)
		}
	}
}

// TestARecordedCommandJudgeGetsNoOutputPastItsBound: a page over 1 MiB that lacks a word is refused, and the word is
// not looked for. Risk: a run's files take a judge's memory and time.
func TestARecordedCommandJudgeGetsNoOutputPastItsBound(t *testing.T) {
	t.Parallel()
	commands := slices.Clone(goodCommand(t, "pager-fails"))
	commands[1] = commands[1].prints("one "+strings.Repeat("a", 1<<20), "")
	v := judgeCommands(t, "pager-fails", commands)
	looked := slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool { return strings.Contains(p.Why, "lacks words") })
	if !said(v, refusal, "more than 1 MiB") || looked {
		t.Errorf("%+v", v)
	}
}

// TestARecordedCommandJudgeAsksEveryItemOfTheCase: an item beside the ones that show the case is asked for a fault of
// its own. Risk: a breach that stands in the record is answered "nothing found".
func TestARecordedCommandJudgeAsksEveryItemOfTheCase(t *testing.T) {
	t.Parallel()
	const drawn = "|\r/\rsynced 3\r\n"
	for name, c := range map[string]struct {
		judge string
		more  typed
		why   string
	}{
		"a color on stderr alone":   {"stream-apart", typed{"stdout-only", "synced 3\r\n", red + "1 skipped" + plain, nil}, "no terminal"},
		"a color on stdout alone":   {"stream-apart", typed{"stderr-only", red + "synced 3" + plain, "1 skipped\r\n", nil}, "no terminal"},
		"a bar piped, no twin":      {"piped-still", typed{"piped", "", drawn, args("show")}, "with no terminal"},
		"a bar accessible, no twin": {"accessible-still", typed{"accessible", drawn, "", args("show", "--accessible")}, "in accessible mode"},
		"a bar in CI, no twin":      {"ci-still", typed{"ci", drawn, "", args("show")}, "written over with CI"},
		"a bar, no question twin":   {"piped-no-question", typed{"piped", "", drawn, args("show")}, "with no terminal"},
		"a code, no question twin":  {"piped-no-question", typed{"piped", "\x1b[1m1", "", args("show")}, "with no terminal"},
	} {
		v := judgeCommands(t, c.judge, append(slices.Clone(goodCommand(t, c.judge)), c.more))
		if v.Answer != finding || !said(v, finding, c.why) {
			t.Errorf("%s, %s: %+v", c.judge, name, v)
		}
	}
}

// TestARecordedCommandJudgeGoesOnPastAPointerWithNoTopic: a pointer whose topic did not run does not hide one whose
// topic fails.
func TestARecordedCommandJudgeGoesOnPastAPointerWithNoTopic(t *testing.T) {
	t.Parallel()
	v := judgeCommands(t, "help-pointer", []typed{
		{"help", "See shelf help gone.\nSee shelf help dates.\n", "", nil},
		typed{"topic", "Dates\n", "", args("help", "dates")}.with(ends(2)),
	})
	if v.Answer != finding || !said(v, finding, "exits other than 0") {
		t.Errorf("%+v", v)
	}
}

// TestARecordedCommandJudgeHoldsAVersionAsAWholeWord: a part of a version is not the version. A commit alone may be the
// shorter one, on either side. Risk: an object that says another version is said to agree.
func TestARecordedCommandJudgeHoldsAVersionAsAWholeWord(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		says, prints string
		answer       proof.RecordAnswer
	}{
		"a release candidate":        {"v1.2.0", "shelf v1.2.0-rc1", finding},
		"a longer patch":             {"v1.2.1", "shelf v1.2.10", finding},
		"a longer major":             {"1.2.0", "shelf 11.2.0", finding},
		"a part after a dot":         {"1.2.0", "shelf 3.1.2.0", finding},
		"a build":                    {"1.2.0", "shelf 1.2.0+dirty", finding},
		"a beta of a day":            {"20261228-beta", "built 20261228", finding},
		"a commit inside a word":     {"abc1234", "shelf xabc1234", finding},
		"a v left out by the object": {"1.2.0", "shelf v1.2.0", green},
		"a v left out by the output": {"v1.2.0", "shelf 1.2.0", green},
		"a full stop after":          {"v1.2.0", "shelf is v1.2.0.", green},
		"a comma after":              {"v1.2.0", "v1.2.0, stable", green},
		"an architecture":            {"arm64", "darwin/arm64", green},
		"a shorter commit printed":   {"abc1234def", "shelf (abc1234)", green},
		"a shorter commit said":      {"abc1234", "shelf abc1234def", green},
		"nothing said":               {"", "shelf v1.2.0", green},
		"a number before a dot":      {"7", "shelf 7.1.0", finding},
		"a number after a dot":       {"7", "shelf 1.7", finding},
		"a toolchain's patch":        {"go1.27", "shelf go1.27.1", finding},
		"a sentence's end":           {"7", "shelf is version 7.", green},
		"a text ending in a version": {"shelf 1.2.0", "shelf 1.2.0-rc1", finding},
		"a second pre-release":       {"1.2.0-beta", "shelf 1.2.0-beta.2", finding},
		"a numbered candidate":       {"v1.2.0-rc", "shelf v1.2.0-rc.1", finding},
		"a development part":         {"1.2.0", "shelf 1.2.0.dev1", finding},
		"a version inside a text":    {"shelf 1.2.0-beta", "shelf 1.2.0-beta.2", finding},
	} {
		v := judgeCommands(t, "version-agrees", []typed{
			{"version", c.prints + "\n", "", nil}, {"version-json", `{"version":"` + c.says + `"}`, "", nil},
		})
		if v.Answer != c.answer {
			t.Errorf("%s: %+v; want %v", name, v, c.answer)
		}
	}
}
