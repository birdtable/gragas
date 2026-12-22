package project

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/model"
)

// NotCheckedWithdrawn is what a run that could not read the withdrawn list
// says, before why.
const NotCheckedWithdrawn = "withdrawn: not checked on this machine"

// Stale answers why the state file's last fetch no longer speaks for the
// withdrawn list, "" while it is recent enough, which a date after today is
// not: present says whether the file is there,
// today is the date, YYYY-MM-DD, and days how old a fetch may be. A date that
// is not known is a reason of its own.
func Stale(file string, s model.ProjectState, present bool, today string, days int) string {
	switch {
	case !present:
		return file + " is not there"
	case s.LastFetch == "":
		return file + " records no fetch"
	}
	now, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return "the date is not known, so the age of the last fetch is not"
	}
	then, err := time.Parse(time.DateOnly, s.LastFetch)
	if err != nil {
		return file + " records a last fetch that is no date"
	}
	if then.After(now) {
		return fmt.Sprintf("the last fetch, %s, is dated after today", s.LastFetch)
	}
	if now.Sub(then) > time.Duration(days)*24*time.Hour {
		return fmt.Sprintf("the last fetch, %s, is older than %s", s.LastFetch, model.Plural(days, "day"))
	}
	return ""
}

// ToolRow is the state file's row for the tool name as a run found it, and
// whether there is one: a tool whose version the run could not establish has
// none (it is not guessed), and a step the file cannot hold is left out of the
// row, never written. tested is the release's tested set, nil where there is
// none, which makes the row untested.
func ToolRow(name string, f model.Found, tested *model.Tested) (model.StateTool, bool) {
	if name == "" || f.Version == "" {
		return model.StateTool{}, false
	}
	row := model.StateTool{Name: name, Version: f.Version}
	if slices.Contains(locateSteps(), f.Step) {
		row.Step = f.Step
	}
	if tested != nil {
		row.Tested = slices.Contains(tested.Tools, model.Version{Name: name, Version: f.Version})
	}
	return row, true
}

// Found is s with the tools a run found recorded: each replaces the row of
// its name, the other rows stay, and the rows are sorted by name.
func Found(s model.ProjectState, tools []model.StateTool) model.ProjectState {
	rows := slices.Clone(s.Tools)
	for _, t := range tools {
		if i := slices.IndexFunc(rows, func(r model.StateTool) bool { return r.Name == t.Name }); i >= 0 {
			rows[i] = t
		} else {
			rows = append(rows, t)
		}
	}
	slices.SortFunc(rows, func(a, b model.StateTool) int { return strings.Compare(a.Name, b.Name) })
	s.Tools = rows
	return s
}

// StateWrite answers the bytes to replace the state file with so that it
// holds next, and whether there is anything to write: current is the file's
// bytes now, present whether it is there. A file that already holds what next
// says, however it is written, is left alone. A file refused is written
// over, since the next fetch rebuilds it; one in a newer format is never
// written over, and its *NewerFile is the error.
func StateWrite(file string, current []byte, present bool, next model.ProjectState) ([]byte, bool, error) {
	next.Format = StateFormat
	data, err := RenderState(next)
	if err != nil {
		return nil, false, err
	}
	if !present {
		return data, true, nil
	}
	held, err := ParseState(file, current)
	if _, newer := errors.AsType[*NewerFile](err); newer {
		return nil, false, err
	}
	if err == nil {
		same, err := RenderState(held)
		if err != nil {
			return nil, false, err
		}
		if bytes.Equal(same, data) {
			return nil, false, nil
		}
	}
	return data, true, nil
}
