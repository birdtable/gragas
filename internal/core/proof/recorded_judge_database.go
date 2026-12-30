package proof

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// judgeSchema refuses a record that holds some of the items it needs and not all of them. A record with none of them is
// not checked. Without the refusal, a test that drops the one item that would be refused is answered "not checked".
func judgeSchema(b *bench) {
	needs := []string{"empty", "migration", "replayed", "query"}
	lacks := slices.DeleteFunc(slices.Clone(needs), func(name string) bool { return len(b.each(name)) > 0 })
	if len(lacks) == len(needs) {
		for _, name := range needs {
			b.missing(name, nil, "")
		}
		return
	}
	for _, name := range lacks {
		b.ran(false, RecordItem{Name: name}, nil, "a needed item is missing")
	}
	if it, ok := b.held("empty"); ok {
		b.ran(whole(it, "tables") == 0, it, nil, "the database was not empty before the migrations")
	}
	if it, ok := b.held("replayed"); ok {
		b.ran(whole(it, "tables") > 0, it, nil, "no table after the migrations")
	}
	b.migrations()
	b.queries()
}

func (b *bench) migrations() {
	all := b.each("migration")
	seen := map[RecordedFile]bool{}
	for _, it := range all {
		f := RecordedFile{it.Values.Text("path"), it.Values.Text("file")}
		b.ran(slices.Contains(b.facts.Migrations, f), it, labelled("path", f.Path),
			"not a migration of the project, or its file has another digest")
		seen[f] = true
	}
	for _, f := range b.facts.Migrations {
		b.ran(seen[f], RecordItem{Name: "migration"}, labelled("path", f.Path), "a migration of the project did not run")
	}
}

// queries holds the queries of a schema, all of which have to have run.
func (b *bench) queries() {
	all := b.each("query")
	seen := map[string]bool{}
	for _, it := range all {
		name := it.Values.Text("query")
		seen[name] = true
		digest, named := b.facts.Queries[name]
		b.ran(named && digest == it.Values.Text("file"), it, nil, "not the project's file for the query "+name)
		b.ran(whole(it, "planted") > 0, it, nil, "no planted fault found by the query "+name)
		rows := whole(it, "rows")
		b.finds(rows > 0, it, nil, "faults found by the query "+name, rows)
	}
	for _, name := range model.SchemaQueries() {
		b.ran(seen[name], RecordItem{Name: "query"}, nil, "a named query did not run: "+name)
	}
}

func judgeMigrationLock(b *bench) {
	if it, ok := b.one("session"); ok {
		b.finds(whole(it, "lock_timeout") == 0, it, nil, "the session has no lock timeout", 0)
		b.finds(whole(it, "statement_timeout") == 0, it, nil, "the session has no statement timeout", 0)
	}
	if it, ok := b.one("blocked"); ok {
		outcome := it.Values.Text("outcome")
		b.ran(yes(it, "held"), it, nil, "no lock was held when the migration began")
		b.ran(outcome != "other", it, nil, "the migration ended for another reason than the lock or a limit")
		b.finds(outcome == "applied" || outcome == "waiting", it, nil, "the migration did not give up on a held lock", 0)
	}
	if it, ok := b.one("retried"); ok {
		b.ran(it.Values.Text("outcome") == "applied", it, nil, "the migration did not apply with the lock let go")
	}
}

// engine holds an engine's version to its floor. Where the project names floors and none for this engine, the run's
// own floor is not taken.
func (b *bench) engine(it RecordItem) {
	label := it.Values.Text("engine")
	engine := labelled("engine", label)
	if _, named := b.facts.Floors[label]; !named && len(b.facts.Floors) > 0 {
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "the project names no floor for this engine", Item: it.Name, Line: it.Line,
			Labels: engine,
		})
		return
	}
	version := whole(it, "version")
	b.finds(version < b.bound(b.facts.Floors, it, engine, "floor"), it, engine, "the engine is under the floor", version)
}

func judgeStorePort(b *bench) {
	if it, ok := b.one("engine"); ok {
		b.engine(it)
	}
	if it, ok := b.one("writers"); ok {
		sessions, wrote, found := whole(it, "sessions"), whole(it, "wrote"), whole(it, "found")
		b.ran(sessions >= 2, it, nil, "fewer than two sessions wrote")
		b.ran(wrote >= 1, it, nil, "nothing was written")
		b.finds(found != wrote, it, nil, "what was written is not what was found", found)
	}
	if it, ok := b.one("retry"); ok {
		b.ran(whole(it, "conflicts") >= 1, it, nil, "no conflict was met")
		b.finds(!yes(it, "landed"), it, nil, "the retried write did not land", 0)
	}
	for _, name := range []string{"order", "time", "width"} {
		if it, ok := b.one(name); ok {
			b.finds(it.Values.Text("want") != it.Values.Text("got"), it, nil, "not what the port promises", 0)
		}
	}
}
