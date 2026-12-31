package proof

// waitSlack is how long past its lock timeout a blocked migration may be seen to end: the time to start the statement
// and to read the answer.
const waitSlack = 1000

func engineJudges() []RecordedJudge {
	return []RecordedJudge{
		{"each-engine", []string{"port-engines", "engine-run"}, judgeEachEngine},
		{"migration-timed", []string{"session", "blocked", "retried", "blocked-wait"}, judgeMigrationTimed},
	}
}

// judgeEachEngine holds the suite to pass on each engine the port names, none of them under its floor or known bad.
func judgeEachEngine(b *bench) {
	list, ok := b.one("port-engines")
	runs := b.all("engine-run")
	for _, it := range runs {
		labels := labelled("engine", it.Values.Text("engine"))
		tests, failed := whole(it, "tests"), whole(it, "failed")
		b.engine(it)
		b.ran(tests > 0, it, labels, "the engine's run ran no test")
		b.ran(failed <= tests, it, labels, "more tests failed than ran")
		b.finds(yes(it, "known_bad"), it, labels, "the engine's version is known-bad", whole(it, "version"))
		b.finds(failed > 0, it, labels, "the engine's suite failed", failed)
	}
	b.judged(runs)
	if ok {
		b.enumerated(list, "engines", "engine", runs)
	}
}

// judgeMigrationTimed is migration-lock, and holds the blocked migration to give up within its lock timeout.
func judgeMigrationTimed(b *bench) {
	judgeMigrationLock(b)
	wait, waited := b.one("blocked-wait")
	session, held := b.held("session")
	if !waited || !held {
		return
	}
	ms := whole(wait, "waited_ms")
	if blocked, ok := b.held("blocked"); ok && blocked.Values.Text("outcome") == "lock-timeout" {
		b.ran(ms > 0, wait, nil, "no wait was measured")
	}
	b.finds(ms > whole(session, "lock_timeout")+waitSlack, wait, nil,
		"the blocked migration waited longer than its lock timeout", ms)
}
