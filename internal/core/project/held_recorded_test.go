package project_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const allQueries = `{"audit-columns":"q/audit.sql","checks":"q/checks.sql","mandatory-columns":"q/mandatory.sql",` +
	`"names":"q/names.sql","one-of-several-kinds":"q/kinds.sql","primary-keys":"q/keys.sql","references":"q/references.sql"}`

// recordedRow parses a checks file whose one row asks for a recorded run with said.
func recordedRow(t *testing.T, said string) (*model.HeldRecorded, error) {
	t.Helper()
	got, err := project.ParseHeldChecks("checks.json", []byte(`{"checks":[{"command":"npm run crash","recorded":`+said+
		`,"rule":"a.b.1","wired":{"file":".husky/pre-push"}}],"format":1}`+"\n"))
	if err != nil {
		return nil, err
	}
	return got.Checks[0].Recorded, nil
}

// TestARowThatAsksForARecordedRunIsRead: what a row names comes back as it is written.
func TestARowThatAsksForARecordedRunIsRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		said string
		want model.HeldRecorded
	}{
		"no more than the run": {`{}`, model.HeldRecorded{}},
		"floors":               {`{"floors":{"postgres":160000}}`, model.HeldRecorded{Floors: map[string]int64{"postgres": 160000}}},
		"minimums":             {`{"minimums":{"orders":1}}`, model.HeldRecorded{Minimums: map[string]int64{"orders": 1}}},
		"design":               {`{"design":"web/design.json"}`, model.HeldRecorded{Design: "web/design.json"}},
		"folder":               {`{"folder":"notes/index"}`, model.HeldRecorded{Folder: "notes/index"}},
		"workload":             {`{"workload":"load/orders.jsonl"}`, model.HeldRecorded{Workload: "load/orders.jsonl"}},
		"days old":             {`{"days_old":30}`, model.HeldRecorded{DaysOld: 30}},
		"longest wait":         {`{"longest_wait_millis":30000}`, model.HeldRecorded{LongestWaitMillis: 30000}},
		"request budget":       {`{"request_budgets":[{"page":"jobs","requests":4,"span":"load"}]}`, model.HeldRecorded{RequestBudgets: []model.RequestBudget{{Page: "jobs", Span: "load", Requests: 4}}}},
		"factors":              {`{"factors":["desktop","phone"]}`, model.HeldRecorded{Factors: []string{"desktop", "phone"}}},
		"private":              {`{"private":"supply/private.txt"}`, model.HeldRecorded{Private: "supply/private.txt"}},
		"shared":               {`{"shared":"supply/shared.txt"}`, model.HeldRecorded{Shared: "supply/shared.txt"}},
		"forbidden":            {`{"forbidden":"arch/forbidden.txt"}`, model.HeldRecorded{Forbidden: "arch/forbidden.txt"}},
		"source own":           {`{"source":"own"}`, model.HeldRecorded{Source: "own"}},
		"source crux":          {`{"source":"crux"}`, model.HeldRecorded{Source: "crux"}},
		"a schema": {`{"migrations":["db/2.sql","db/1.sql"],"queries":` + allQueries + `}`, model.HeldRecorded{
			Migrations: []string{"db/2.sql", "db/1.sql"},
			Queries: map[string]string{
				"names": "q/names.sql", "checks": "q/checks.sql", "mandatory-columns": "q/mandatory.sql",
				"primary-keys": "q/keys.sql", "references": "q/references.sql", "audit-columns": "q/audit.sql",
				"one-of-several-kinds": "q/kinds.sql",
			},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := recordedRow(t, c.said)
			if err != nil || got == nil || !reflect.DeepEqual(*got, c.want) {
				t.Errorf("got %+v and %v, want %+v", got, err, c.want)
			}
		})
	}
}

// TestARowThatAsksForNoRecordedRunHasNone keeps a row without the member as it is.
func TestARowThatAsksForNoRecordedRunHasNone(t *testing.T) {
	t.Parallel()
	got, err := project.ParseHeldChecks("checks.json", []byte(
		`{"checks":[{"command":"npm run crash","rule":"a.b.1","wired":{"file":".husky/pre-push"}}],"format":1}`+"\n"))
	if err != nil || len(got.Checks) != 1 || got.Checks[0].Recorded != nil {
		t.Errorf("got %+v and %v, want one row that asks for no run", got, err)
	}
}

// TestARowForARecordedRunRefusals: each thing a row may not say of its run.
//
// Risk: a row that sets no bar, or names a file outside the project, taken as one that asks for a run.
func TestARowForARecordedRunRefusals(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ said, want string }{
		"null":                      {`null`, "recorded is null"},
		"null inside":               {`{"floors":null}`, "recorded.floors holds nothing"},
		"no migration":              {`{"migrations":[],"queries":` + allQueries + `}`, "recorded.migrations holds nothing"},
		"no floor":                  {`{"floors":{}}`, "recorded.floors holds nothing"},
		"blank design":              {`{"design":" "}`, "recorded.design holds nothing"},
		"blank workload":            {`{"workload":" "}`, "recorded.workload holds nothing"},
		"a key it does not have":    {`{"floor":{"postgres":1}}`, "is not the checks file"},
		"floor 0":                   {`{"floors":{"postgres":0}}`, `recorded.floors: "postgres" is under 1`},
		"minimum 0":                 {`{"minimums":{"orders":0}}`, `recorded.minimums: "orders" is under 1`},
		"minimum below 0":           {`{"minimums":{"orders":-1}}`, `recorded.minimums: "orders" is under 1`},
		"a floor with a blank name": {`{"floors":{" ":1}}`, "recorded.floors holds a blank name"},
		"a floor as text":           {`{"floors":{"postgres":"16"}}`, "is not the checks file"},
		"a migration twice":         {`{"migrations":["db/1.sql","db/1.sql"],"queries":` + allQueries + `}`, "names db/1.sql twice"},
		"a migration outside":       {`{"migrations":["../1.sql"],"queries":` + allQueries + `}`, "is not a path in the project"},
		"migrations alone":          {`{"migrations":["db/1.sql"]}`, "go together"},
		"queries alone":             {`{"queries":` + allQueries + `}`, "go together"},
		"a query left out": {
			`{"migrations":["db/1.sql"],"queries":` + strings.Replace(allQueries, `"names":"q/names.sql",`, "", 1) + `}`,
			"recorded.queries has no names",
		},
		"a query of another name": {
			`{"migrations":["db/1.sql"],"queries":` + strings.Replace(allQueries, `{`, `{"all":"q/all.sql",`, 1) + `}`,
			`"all" is not one of`,
		},
		"a query outside": {
			`{"migrations":["db/1.sql"],"queries":` + strings.Replace(allQueries, `q/names.sql`, `/q/names.sql`, 1) + `}`,
			"is not a path in the project",
		},
		"design outside":                     {`{"design":"../design.json"}`, "is not a path in the project"},
		"design of a run":                    {`{"design":".gragas/runs/acme/design.json"}`, "is in the folder of the recorded runs"},
		"folder that is the root":            {`{"folder":"."}`, "is not a path in the project"},
		"folder above the root":              {`{"folder":"../notes"}`, "is not a path in the project"},
		"folder from the disk's root":        {`{"folder":"/notes"}`, "is not a path in the project"},
		"folder not clean":                   {`{"folder":"notes/"}`, "is not a path in the project"},
		"blank folder":                       {`{"folder":" "}`, "recorded.folder holds nothing"},
		"workload outside":                   {`{"workload":"/load.jsonl"}`, "is not a path in the project"},
		"workload of a run":                  {`{"workload":".gragas/runs/acme/load.jsonl"}`, "is in the folder of the recorded runs"},
		"workload of a run below a folder":   {`{"workload":"shop/.gragas/runs/acme/load.jsonl"}`, "is in the folder of the recorded runs"},
		"workload of a run in other letters": {`{"workload":".Gragas/RUNS/acme/load.jsonl"}`, "is in the folder of the recorded runs"},
		"days old 0":                         {`{"days_old":0}`, "recorded.days_old is under 1"},
		"longest wait 0":                     {`{"longest_wait_millis":0}`, "recorded.longest_wait_millis is under 1"},
		"a budget with no page":              {`{"request_budgets":[{"page":" ","requests":4,"span":"load"}]}`, "a row with no page"},
		"a budget of another span":           {`{"request_budgets":[{"page":"jobs","requests":4,"span":"hour"}]}`, `"hour" is not one of`},
		"a budget of 0":                      {`{"request_budgets":[{"page":"jobs","requests":0,"span":"load"}]}`, `"jobs" is under 1`},
		"a budget twice":                     {`{"request_budgets":[{"page":"jobs","requests":4,"span":"load"},{"page":"jobs","requests":9,"span":"load"}]}`, "two rows of"},
		"days old below 0":                   {`{"days_old":-1}`, "recorded.days_old is under 1"},
		"no days old":                        {`{"days_old":null}`, "recorded.days_old holds nothing"},
		"no factor":                          {`{"factors":[]}`, "recorded.factors holds nothing"},
		"another factor":                     {`{"factors":["phone","tablet"]}`, `recorded.factors: "tablet" is not one of`},
		"a factor twice":                     {`{"factors":["phone","phone"]}`, "names phone twice"},
		"another source":                     {`{"source":"lab"}`, `recorded.source: "lab" is not one of`},
		"blank source":                       {`{"source":" "}`, "recorded.source holds nothing"},
		"private outside":                    {`{"private":"../private.txt"}`, "is not a path in the project"},
		"private of a run":                   {`{"private":".gragas/runs/acme/private.txt"}`, "is in the folder of the recorded runs"},
		"shared outside":                     {`{"shared":"/shared.txt"}`, "is not a path in the project"},
		"shared of a run":                    {`{"shared":".gragas/runs/acme/shared.txt"}`, "is in the folder of the recorded runs"},
		"a migration of a run": {
			`{"migrations":[".gragas/runs/acme/1.sql"],"queries":` + allQueries + `}`, "is in the folder of the recorded runs",
		},
		"a query of a run": {
			`{"migrations":["db/1.sql"],"queries":` + strings.Replace(allQueries, `q/names.sql`, `.gragas/runs/acme/names.sql`, 1) + `}`,
			"is in the folder of the recorded runs",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got, err := recordedRow(t, c.said); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %+v and %v, want a refusal with %q", got, err, c.want)
			}
		})
	}
}

// TestARecordedRunIsHeldToOnePlainCommand: the words of a plain command, and none of one a shell would change.
//
// Risk: a run of another command taken as the row's, since a word was compared as it is written.
func TestARecordedRunIsHeldToOnePlainCommand(t *testing.T) {
	t.Parallel()
	for command, want := range map[string][]string{
		"npm run crash":                {"npm", "run", "crash"},
		"  go   test ./store  -run=^A": {"go", "test", "./store", "-run=^A"},
		"MODE=soft npm run crash":      nil,
		"npm run crash && true":        nil,
		"npm run crash; true":          nil,
		"npm run crash | tee out":      nil,
		"npm run crash > out":          nil,
		"npm run crash < in":           nil,
		"npm run crash\u00a0x":         nil,
		"npm run crash\u2003x":         nil,
		"npm run crash\vx":             nil,
		"npm run crash\x00":            nil,
		"npm\trun crash":               {"npm", "run", "crash"},
		"npm run crash &":              nil,
		"npm run $NAME":                nil,
		"npm run `cat name`":           nil,
		"npm run (crash)":              nil,
		"npm run {a,b}":                nil,
		"npm run cras*":                nil,
		"npm run cras?":                nil,
		"npm run cras[h]":              nil,
		"npm run ~/crash":              nil,
		"! npm run crash":              nil,
		"npm run crash # soft":         nil,
		"npm run 'crash'":              nil,
		"npm run \"crash\"":            nil,
		"npm run cra\\sh":              nil,
		"npm run crash\nnpm run more":  nil,
		"npm run crash\r":              nil,
	} {
		words, ok := project.RecordedWords(command)
		if ok != (want != nil) || !slices.Equal(words, want) {
			t.Errorf("%q: got %q, %v, want %q", command, words, ok, want)
		}
	}
	if words, ok := project.RecordedWords(""); ok || words != nil {
		t.Errorf("an empty command: got %q, %v, want none", words, ok)
	}
	_, err := project.ParseHeldChecks("checks.json", []byte(
		`{"checks":[{"command":"npm run crash || true","recorded":{},"rule":"a.b.1","wired":{"file":".husky/pre-push"}}],"format":1}`+"\n"))
	if err == nil || !strings.Contains(err.Error(), "command is not one plain command") {
		t.Errorf("got %v, want the row refused for its command", err)
	}
}
