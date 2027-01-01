package project

// The way out of the old findings the record counts: a line for a tool and a
// rule that says who owns them, in which ticket, and the day or the stage by
// which they are zero, and one line of the stages a project goes through. They
// are lines of format 2, so that a gragas from before them says the record is
// newer and the lines of the other kinds stay as they were.

import (
	"cmp"
	"errors"
	"regexp"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// formatOfExits is the format of a line of an exit or of the stages.
const formatOfExits = 2

const (
	kindExit   = "findings-exit"
	kindStages = "stages"
)

// Exit is the way out of the old findings of one rule in one tool's reports.
// ZeroBy is a day, YYYY-MM-DD, or the name of a stage.
type Exit struct {
	Tool, Rule, Owner, Ticket, ZeroBy string
}

// Stages are the stages a project goes through, in their order, and the one it
// is in.
type Stages struct {
	Names []string
	Now   string
}

// exitRow and stagesRow are a line of each as the file holds it.
type exitRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	Owner  string `json:"owner"`
	Ticket string `json:"ticket"`
	ZeroBy string `json:"zero_by"`
}

type stagesRow struct {
	Format int      `json:"format"`
	Kind   string   `json:"kind"`
	Names  []string `json:"names"`
	Now    string   `json:"now"`
}

// ofAnExit says whether kind is one of the lines of format 2.
func ofAnExit(kind string) bool { return kind == kindExit || kind == kindStages }

// readRecordLine reads one line of the record. The two kinds of format 2 are
// read as that; a later format, and another kind in format 2, is newer.
func readRecordLine(file string, raw []byte, row *recordRow) (map[string]any, error) {
	members, err := readFile(file, recordName, recordFormat, raw, row)
	if newer, ok := errors.AsType[*NewerFile](err); ok {
		if newer.Found == formatOfExits {
			second, err := readFile(file, recordName, formatOfExits, raw, row)
			if err != nil || ofAnExit(row.Kind) {
				return second, err
			}
		}
	}
	return members, err
}

// IsTicket says whether s names a ticket: owner/repo#N, or an https link with
// no login in it.
func IsTicket(s string) bool {
	return regexp.MustCompile(`^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+#[1-9][0-9]*|https://[^/?#@\s]+([/?#]\S*)?)$`).MatchString(s)
}

// IsDayShaped says whether s is written as a day, a real one or not.
func IsDayShaped(s string) bool {
	return regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`).MatchString(s)
}

// exitLine puts the line row holds, of format 2, into out.
func (c *faults) exitLine(row recordRow, members map[string]any, out *WeakerRecord) {
	if row.Format != formatOfExits {
		c.fail("", `a %s line is written with "format":%d`, row.Kind, formatOfExits)
	}
	has := []string{"format", "kind", "owner", "rule", "ticket", "tool", "zero_by"}
	if row.Kind == kindStages {
		has = []string{"format", "kind", "names", "now"}
	}
	var more []string
	for k := range members {
		if !slices.Contains(has, k) {
			more = append(more, k)
		}
	}
	if len(more) > 0 {
		c.fail("", "a %s line has no %s: take it out", row.Kind, plainWord(slices.Min(more)))
	}
	if row.Kind == kindStages {
		c.stages(row, out)
		return
	}
	e := Exit{Tool: row.Tool, Rule: row.Rule, Owner: row.Owner, Ticket: row.Ticket, ZeroBy: row.ZeroBy}
	c.exit(e)
	if slices.ContainsFunc(out.Exits, func(o Exit) bool { return o.Tool == e.Tool && o.Rule == e.Rule }) {
		c.fail("", "the tool and rule of this line are written twice")
	}
	out.Exits = append(out.Exits, e)
}

// exit holds each member of e to what a line may say.
func (c *faults) exit(e Exit) {
	c.str("", "tool", e.Tool)
	c.str("", "rule", e.Rule)
	c.str("", "owner", e.Owner)
	c.str("", "zero_by", e.ZeroBy)
	if !IsTicket(e.Ticket) {
		c.fail("", "ticket %q names no ticket: write owner/repo#N or an https link", plainWord(e.Ticket))
	}
	if IsDayShaped(e.ZeroBy) {
		c.date("", "zero_by", e.ZeroBy)
	}
}

// ExitFault says why a line of e could not be written beside stages, "" where
// it could. A name that is no day has to be a stage.
func ExitFault(e Exit, stages *Stages) string {
	c := &faults{}
	c.exit(e)
	if fe, ok := errors.AsType[*FileError](c.err); ok {
		return fe.Msg
	}
	if !IsDayShaped(e.ZeroBy) && (stages == nil || !slices.Contains(stages.Names, e.ZeroBy)) {
		return "zero_by is no day, YYYY-MM-DD, and no stage of the record"
	}
	return ""
}

// CountedExits is exits as a record that counted have and now counts next holds
// them, for the rules of tool: that of a rule with no count left goes, and with
// way, each rule with a count and no line gets one of it. Without way, lacking
// are the rules newly counted that have no line.
func CountedExits(exits []Exit, have, next []model.BaselineRow, tool string, way Exit) (out []Exit, lacking []string) {
	counted := func(rows []model.BaselineRow) map[string]bool {
		rules := map[string]bool{}
		for _, row := range rows {
			if row.Tool == tool && row.Count > 0 {
				rules[row.Rule] = true
			}
		}
		return rules
	}
	was, now := counted(have), counted(next)
	has := map[string]bool{}
	for _, e := range exits {
		if e.Tool == tool {
			if was[e.Rule] && !now[e.Rule] {
				continue
			}
			has[e.Rule] = true
		}
		out = append(out, e)
	}
	for _, row := range next {
		rule := row.Rule
		if !now[rule] || has[rule] || row.Tool != tool {
			continue
		}
		has[rule] = true
		switch {
		case way != (Exit{}):
			out = append(out, Exit{Tool: tool, Rule: rule, Owner: way.Owner, Ticket: way.Ticket, ZeroBy: way.ZeroBy})
		case !was[rule]:
			lacking = append(lacking, rule)
		}
	}
	return out, lacking
}

// stages puts the line of the stages into out.
func (c *faults) stages(row recordRow, out *WeakerRecord) {
	if out.Stages != nil {
		c.fail("", "the stages are written twice: keep one line")
	}
	if len(row.Names) == 0 {
		c.fail("", "has no names: write the stages in their order")
	}
	c.names("", "names", row.Names)
	if slices.ContainsFunc(row.Names, IsDayShaped) {
		c.fail("", "a stage is not named as a day is written")
	}
	c.oneOf("", "now", row.Now, row.Names)
	out.Stages = &Stages{Names: row.Names, Now: row.Now}
}

// exitRows are the lines of r's exits by tool and rule, and then its stages.
func exitRows(r WeakerRecord) []any {
	var rows []any
	for _, e := range slices.SortedFunc(slices.Values(r.Exits), byExit) {
		rows = append(rows, exitRow{formatOfExits, kindExit, e.Tool, e.Rule, e.Owner, e.Ticket, e.ZeroBy})
	}
	if r.Stages != nil {
		rows = append(rows, stagesRow{formatOfExits, kindStages, r.Stages.Names, r.Stages.Now})
	}
	return rows
}

func byExit(a, b Exit) int { return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Rule, b.Rule)) }

// movedExits is exits with each rule as to writes it, "" for one that goes. Of
// two that meet under one tool and rule the one due first stays.
func movedExits(exits []Exit, stages *Stages, to func(string) string) []Exit {
	at := map[[2]string]int{}
	var out []Exit
	for _, e := range exits {
		if e.Rule = to(e.Rule); e.Rule == "" {
			continue
		}
		i, met := at[[2]string{e.Tool, e.Rule}]
		switch {
		case !met:
			at[[2]string{e.Tool, e.Rule}] = len(out)
			out = append(out, e)
		case dueBefore(e.ZeroBy, out[i].ZeroBy, stages):
			out[i] = e
		}
	}
	return out
}

// dueBefore says whether a is due before b: of two days the earlier, of two
// stages the one the project comes to first, and a day before a stage.
func dueBefore(a, b string, stages *Stages) bool {
	switch dayA, dayB := IsDayShaped(a), IsDayShaped(b); {
	case dayA && dayB:
		return a < b
	case dayA || dayB:
		return dayA
	case stages == nil:
		return false
	}
	return slices.Index(stages.Names, a) < slices.Index(stages.Names, b)
}
