package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// callReportName is the name of the file run-gragas stamps as main's
// callReport, in its own build folder: the gragas it builds writes the run's
// slowest plugin call there. No product source holds the name, so
// gragas-release refuses a binary whose bytes hold it (its callReportMark,
// held to this one by its test).
const callReportName = "gragas-call-report.json"

// productCallLimit is the plugin host's TimeLimit, the time a person's run
// gives one call (internal/host/plugin, held to it by the test): a CI run
// holds a call longer, so a call past this lands green, and is warned of.
const productCallLimit = 5 * time.Second

// stamps are what buildGragas stamps on main: the call limit, none at zero,
// and the call report's path, none when empty.
type stamps struct {
	limit  time.Duration
	report string
}

// ldflags is the linker's flags for st, or "" for none. The path is quoted
// as the go command splits ldflags, so a folder with a space stays one word.
func (st stamps) ldflags() string {
	var x []string
	if st.limit > 0 {
		x = append(x, "-X main.callLimit="+st.limit.String())
	}
	if st.report != "" {
		x = append(x, `-X "main.callReport=`+st.report+`"`)
	}
	return strings.Join(x, " ")
}

// reportWord is a plugin's name as a manifest may spell it, and an operation's
// as the contract spells one: the two words of a report. A report that holds any
// other is not one gragas writes, so neither line run-gragas prints carries a
// byte the report chose: a newline or a % in it would be a workflow command of
// GitHub's, or change the ::warning's text.
var reportWord = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// slowestLines is what run-gragas says of the report it read: raw, nil when
// gragas wrote none, and err, the read's. The report is cmd/gragas's
// reportLine: the plugin, the operation and the time in nanoseconds, a tab
// between each, and a newline. It names the slowest call's plugin,
// operation and time, and adds a GitHub ::warning when the time is past the
// product's limit. It is never red: a report that is missing or unread is
// said and the run's code stands.
func slowestLines(raw []byte, err error) []string {
	const lead = "gragas-dev run-gragas: "
	if err != nil {
		return []string{lead + "the slowest plugin call was not read: " + err.Error()}
	}
	if raw == nil {
		return []string{lead + "no slowest plugin call was reported: none was made, or gragas could not write it"}
	}
	f := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\t")
	ns, err := strconv.ParseInt(f[len(f)-1], 10, 64)
	if len(f) != 3 || !reportWord.MatchString(f[0]) || !reportWord.MatchString(f[1]) || err != nil || ns < 0 {
		return []string{lead + "the slowest plugin call's report is not one gragas writes"}
	}
	plugin, op, took := f[0], f[1], time.Duration(ns)
	lines := []string{fmt.Sprintf("%sslowest plugin call: %s %s took %s", lead, plugin, op, took)}
	if took > productCallLimit {
		lines = append(lines, fmt.Sprintf("::warning title=slow plugin call::%s's %s call took %s, past the %s a person's run gives one call", plugin, op, took, productCallLimit))
	}
	return lines
}
