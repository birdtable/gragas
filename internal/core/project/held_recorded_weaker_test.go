package project_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// askingRow is a row of a.b.1 with command that asks for r.
func askingRow(command string, r *model.HeldRecorded) model.HeldCheck {
	return model.HeldCheck{Rule: "a.b.1", Command: command, Recorded: r}
}

// wholeLine is a line that names one of each thing, changed by with.
func wholeLine(with func(*model.HeldRecorded)) *model.HeldRecorded {
	r := &model.HeldRecorded{
		Floors:     map[string]int64{"mysql": 80400, "postgres": 160000},
		Migrations: []string{"db/1.sql", "db/2.sql"},
		Minimums:   map[string]int64{"orders": 10},
		Queries:    map[string]string{"checks": "q/checks.sql", "names": "q/names.sql"},
		Workload:   "load/orders.jsonl",
		Design:     "web/design.json",
		Folder:     "notes",
		DaysOld:    30,

		LongestWaitMillis: 30000,
		Factors:           []string{"phone", "desktop"},
		Private:           "supply/private.txt",
		Shared:            "supply/shared.txt",
		Forbidden:         "arch/forbidden.txt",
		Source:            "own",
		RequestBudgets:    []model.RequestBudget{{Page: "jobs", Span: "load", Requests: 4}},
	}
	with(r)
	return r
}

// TestARowThatAsksLessOfItsRunIsWeaker: each thing taken out of a row, or set lower, is named.
//
// Risk: a change that lowers what its own recorded run is held to, with nobody told.
func TestARowThatAsksLessOfItsRunIsWeaker(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		with func(*model.HeldRecorded)
		want []string
	}{
		"a floor lowered":        {func(r *model.HeldRecorded) { r.Floors["postgres"] = 150000 }, []string{`recorded.floors: "postgres" was 160000 and is 150000`}},
		"a floor gone":           {func(r *model.HeldRecorded) { delete(r.Floors, "mysql") }, []string{`recorded.floors: "mysql" is gone`}},
		"a minimum lowered":      {func(r *model.HeldRecorded) { r.Minimums["orders"] = 9 }, []string{`recorded.minimums: "orders" was 10 and is 9`}},
		"the minimums gone":      {func(r *model.HeldRecorded) { r.Minimums = nil }, []string{`recorded.minimums: "orders" is gone`}},
		"a migration gone":       {func(r *model.HeldRecorded) { r.Migrations = []string{"db/2.sql"} }, []string{`recorded.migrations: "db/1.sql" is gone`}},
		"a migration replaced":   {func(r *model.HeldRecorded) { r.Migrations[0] = "db/0.sql" }, []string{`recorded.migrations: "db/1.sql" is gone`}},
		"a query gone":           {func(r *model.HeldRecorded) { delete(r.Queries, "names") }, []string{`recorded.queries.names: "q/names.sql" is gone`}},
		"a query replaced":       {func(r *model.HeldRecorded) { r.Queries["checks"] = "q/none.sql" }, []string{`recorded.queries.checks: "q/checks.sql" is gone`}},
		"the design gone":        {func(r *model.HeldRecorded) { r.Design = "" }, []string{`recorded.design: "web/design.json" is gone`}},
		"the design replaced":    {func(r *model.HeldRecorded) { r.Design = "web/other.json" }, []string{`recorded.design: "web/design.json" is gone`}},
		"the folder gone":        {func(r *model.HeldRecorded) { r.Folder = "" }, []string{`recorded.folder: "notes" is gone`}},
		"the folder replaced":    {func(r *model.HeldRecorded) { r.Folder = "docs" }, []string{`recorded.folder: "notes" is gone`}},
		"the workload gone":      {func(r *model.HeldRecorded) { r.Workload = "" }, []string{`recorded.workload: "load/orders.jsonl" is gone`}},
		"the workload replaced":  {func(r *model.HeldRecorded) { r.Workload = "load/one.jsonl" }, []string{`recorded.workload: "load/orders.jsonl" is gone`}},
		"two things":             {func(r *model.HeldRecorded) { r.Floors, r.Workload = nil, "" }, []string{`recorded.floors: "mysql" is gone`, `recorded.floors: "postgres" is gone`, `recorded.workload: "load/orders.jsonl" is gone`}},
		"older data":             {func(r *model.HeldRecorded) { r.DaysOld = 31 }, []string{`recorded.days_old was 30 and is 31`}},
		"the days old gone":      {func(r *model.HeldRecorded) { r.DaysOld = 0 }, []string{`recorded.days_old is gone`}},
		"a higher budget":        {func(r *model.HeldRecorded) { r.RequestBudgets[0].Requests = 5 }, []string{`recorded.request_budgets: "jobs" in load was 4 and is 5`}},
		"a budget gone":          {func(r *model.HeldRecorded) { r.RequestBudgets[0].Span = "journey" }, []string{`recorded.request_budgets: "jobs" in load is gone`}},
		"a lower budget":         {func(r *model.HeldRecorded) { r.RequestBudgets[0].Requests = 3 }, nil},
		"a longer wait":          {func(r *model.HeldRecorded) { r.LongestWaitMillis = 30001 }, []string{`recorded.longest_wait_millis was 30000 and is 30001`}},
		"the longest wait gone":  {func(r *model.HeldRecorded) { r.LongestWaitMillis = 0 }, []string{`recorded.longest_wait_millis is gone`}},
		"a factor gone":          {func(r *model.HeldRecorded) { r.Factors = []string{"desktop"} }, []string{`recorded.factors: "phone" is gone`}},
		"another source":         {func(r *model.HeldRecorded) { r.Source = "crux" }, []string{`recorded.source: "own" is gone`}},
		"the source gone":        {func(r *model.HeldRecorded) { r.Source = "" }, []string{`recorded.source: "own" is gone`}},
		"the private replaced":   {func(r *model.HeldRecorded) { r.Private = "supply/all.txt" }, []string{`recorded.private: "supply/private.txt" is gone`}},
		"the private gone":       {func(r *model.HeldRecorded) { r.Private = "" }, []string{`recorded.private: "supply/private.txt" is gone`}},
		"the shared replaced":    {func(r *model.HeldRecorded) { r.Shared = "supply/none.txt" }, []string{`recorded.shared: "supply/shared.txt" is gone`}},
		"the shared gone":        {func(r *model.HeldRecorded) { r.Shared = "" }, []string{`recorded.shared: "supply/shared.txt" is gone`}},
		"the forbidden replaced": {func(r *model.HeldRecorded) { r.Forbidden = "arch/none.txt" }, []string{`recorded.forbidden: "arch/forbidden.txt" is gone`}},
		"the forbidden gone":     {func(r *model.HeldRecorded) { r.Forbidden = "" }, []string{`recorded.forbidden: "arch/forbidden.txt" is gone`}},
		"newer data":             {func(r *model.HeldRecorded) { r.DaysOld = 29 }, nil},
		"a shorter wait":         {func(r *model.HeldRecorded) { r.LongestWaitMillis = 29999 }, nil},
		"factors left out":       {func(r *model.HeldRecorded) { r.Factors = nil }, nil},
		"factors in an order":    {func(r *model.HeldRecorded) { r.Factors = []string{"desktop", "phone"} }, nil},
		"nothing changed":        {func(*model.HeldRecorded) {}, nil},
		"a floor raised":         {func(r *model.HeldRecorded) { r.Floors["postgres"] = 170000 }, nil},
		"a minimum added":        {func(r *model.HeldRecorded) { r.Minimums["users"] = 1 }, nil},
		"a migration added":      {func(r *model.HeldRecorded) { r.Migrations = append(r.Migrations, "db/3.sql") }, nil},
		"migrations in an order": {func(r *model.HeldRecorded) { r.Migrations = []string{"db/2.sql", "db/1.sql"} }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			was := askingRow("npm run crash", wholeLine(func(*model.HeldRecorded) {}))
			var want []project.WeakerRow
			if c.want != nil {
				want = []project.WeakerRow{{Rule: "a.b.1", Command: "npm run crash", Lost: c.want}}
			}
			got := project.WeakerRecorded([]model.HeldCheck{was}, []model.HeldCheck{askingRow("npm run crash", wholeLine(c.with))})
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// TestAListThatARowNamesForTheFirstTime: a private list passes over what was asked after, and a shared one asks for more.
//
// Risk: a project's first private list takes dependencies out of the judging with nobody told.
func TestAListThatARowNamesForTheFirstTime(t *testing.T) {
	t.Parallel()
	none := &model.HeldRecorded{Source: "own"}
	for name, c := range map[string]struct {
		now  model.HeldRecorded
		want []string
	}{
		"private": {model.HeldRecorded{Source: "own", Private: "supply/private.txt"}, []string{`recorded.private: "supply/private.txt" is new, and what it lists is no longer asked after`}},
		"shared":  {model.HeldRecorded{Source: "own", Shared: "supply/shared.txt"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var want []project.WeakerRow
			if c.want != nil {
				want = []project.WeakerRow{{Rule: "a.b.1", Command: "npm run supply", Lost: c.want}}
			}
			got := project.WeakerRecorded([]model.HeldCheck{askingRow("npm run supply", none)}, []model.HeldCheck{askingRow("npm run supply", &c.now)})
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// TestARowThatNoLongerAsksForItsRunIsWeaker: a row, or its whole line, that is gone, and rows beside it.
//
// Risk: a rule's run asked for by one engine's row taken as asked for by another's.
func TestARowThatNoLongerAsksForItsRunIsWeaker(t *testing.T) {
	t.Parallel()
	at := func(n int64) *model.HeldRecorded {
		return &model.HeldRecorded{Floors: map[string]int64{"postgres": n}}
	}
	other := askingRow("npm run crash", at(160000))
	other.Rule = "a.b.2"
	was := askingRow("npm run crash", at(160000))
	for name, c := range map[string]struct {
		was  model.HeldCheck
		now  []model.HeldCheck
		want []string
	}{
		"no row":                        {was, nil, []string{"the row is gone"}},
		"another rule":                  {was, []model.HeldCheck{other}, []string{"the row is gone"}},
		"no line":                       {was, []model.HeldCheck{askingRow("npm run crash", nil)}, []string{"recorded is gone"}},
		"no line, and none named":       {askingRow("npm run crash", &model.HeldRecorded{}), []model.HeldCheck{askingRow("npm run crash", nil)}, []string{"recorded is gone"}},
		"the same words":                {was, []model.HeldCheck{askingRow("npm  run crash ", at(160000))}, nil},
		"a weaker row before its equal": {was, []model.HeldCheck{askingRow("npm run crash", at(150000)), askingRow("npm run crash", at(160000))}, nil},
		"two weaker rows":               {was, []model.HeldCheck{askingRow("npm run crash", at(150000)), askingRow("npm run crash", nil)}, []string{`recorded.floors: "postgres" was 160000 and is 150000`}},
		"no factor named, then one":     {askingRow("npm run crash", &model.HeldRecorded{}), []model.HeldCheck{askingRow("npm run crash", &model.HeldRecorded{Factors: []string{"phone"}})}, []string{`recorded.factors: "desktop" is gone`}},
		"a row that asked for no run":   {askingRow("npm run crash", nil), nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var want []project.WeakerRow
			if c.want != nil {
				want = []project.WeakerRow{{Rule: "a.b.1", Command: "npm run crash", Lost: c.want}}
			}
			if got := project.WeakerRecorded([]model.HeldCheck{c.was}, c.now); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// TestARowUnderAnotherCommandNamesBoth: where one row of the rule is left over on each side, the command was changed.
//
// Risk: a reader sent to look for a row that is there, or a line made weaker behind a new command.
func TestARowUnderAnotherCommandNamesBoth(t *testing.T) {
	t.Parallel()
	at := func(command string, n int64) model.HeldCheck {
		return askingRow(command, &model.HeldRecorded{Floors: map[string]int64{"postgres": n}})
	}
	gone := []string{"the row is gone"}
	for name, c := range map[string]struct {
		was, now []model.HeldCheck
		want     []project.WeakerRow
	}{
		"as much": {[]model.HeldCheck{at("run old", 160000)}, []model.HeldCheck{at("run new", 160000)},
			[]project.WeakerRow{{Rule: "a.b.1", Command: "run old", Now: "run new"}}},
		"less": {[]model.HeldCheck{at("run old", 160000)}, []model.HeldCheck{at("run new", 150000)},
			[]project.WeakerRow{{Rule: "a.b.1", Command: "run old", Now: "run new", Lost: []string{`recorded.floors: "postgres" was 160000 and is 150000`}}}},
		"no line": {[]model.HeldCheck{at("run old", 160000)}, []model.HeldCheck{askingRow("run new", nil)},
			[]project.WeakerRow{{Rule: "a.b.1", Command: "run old", Now: "run new", Lost: []string{"recorded is gone"}}}},
		"beside one that stayed": {[]model.HeldCheck{at("run old", 160000), at("run both", 160000)}, []model.HeldCheck{at("run both", 160000), at("run new", 160000)},
			[]project.WeakerRow{{Rule: "a.b.1", Command: "run old", Now: "run new"}}},
		"two came": {[]model.HeldCheck{at("run old", 160000)}, []model.HeldCheck{at("run new", 160000), at("run newer", 160000)},
			[]project.WeakerRow{{Rule: "a.b.1", Command: "run old", Lost: gone}}},
		"two went": {[]model.HeldCheck{at("run old", 160000), at("run older", 160000)}, []model.HeldCheck{at("run new", 160000)},
			[]project.WeakerRow{{Rule: "a.b.1", Command: "run old", Lost: gone}, {Rule: "a.b.1", Command: "run older", Lost: gone}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := project.WeakerRecorded(c.was, c.now); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestARowIsNoWeakerForWhatItGains: a file named where there was none.
//
// Risk: a project told that it asks less, for a row that asks more.
func TestARowIsNoWeakerForWhatItGains(t *testing.T) {
	t.Parallel()
	was := []model.HeldCheck{askingRow("npm run crash", &model.HeldRecorded{})}
	for name, now := range map[string]model.HeldRecorded{
		"a workload": {Workload: "load/orders.jsonl"},
		"a design":   {Design: "web/design.json"},
		"a folder":   {Folder: "notes"},
	} {
		if got := project.WeakerRecorded(was, []model.HeldCheck{askingRow("npm run crash", &now)}); got != nil {
			t.Errorf("%s: got %+v, want none", name, got)
		}
	}
}

// TestTheSecondWeakerRowIsNamedToo: a row that asked for no run ends nothing, and each weaker one is named in its order.
//
// Risk: the second row a change makes weaker, told to nobody.
func TestTheSecondWeakerRowIsNamedToo(t *testing.T) {
	t.Parallel()
	was := []model.HeldCheck{askingRow("run lint", nil), askingRow("run zeta", &model.HeldRecorded{}), askingRow("run alpha", &model.HeldRecorded{})}
	now := []model.HeldCheck{askingRow("run lint", nil), askingRow("run zeta", nil), askingRow("run alpha", nil)}
	lost := []string{"recorded is gone"}
	want := []project.WeakerRow{{Rule: "a.b.1", Command: "run zeta", Lost: lost}, {Rule: "a.b.1", Command: "run alpha", Lost: lost}}
	if got := project.WeakerRecorded(was, now); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
