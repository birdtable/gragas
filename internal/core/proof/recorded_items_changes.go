package proof

// changeItems is what a run writes of its generators, of the commits marked refactor or move and the mutants on the
// changed lines, and of each test's runs.
func changeItems() []itemRow {
	row := func(name, per string, keys map[string]recordKey) itemRow {
		return itemRow{name, per != "", per, "test", keys}
	}
	once := func(name string, keys map[string]recordKey) itemRow { return itemRow{name, true, "", "test", keys} }
	return []itemRow{
		once("generators", map[string]recordKey{"names": setKey()}),
		// written is how many files the generator wrote; exit is its own, and gate that of lint, types and the layer rule.
		row("generator-run", "generator name", map[string]recordKey{
			"generator": textKey(), "name": textKey(), "written": wholeKey(), "exit": wholeKey(), "gate": wholeKey(),
		}),
		row("refactor-commit", "commit", map[string]recordKey{
			"commit": textKey(), "marked": wordKey("refactor", "move"), "tests": setKey(),
		}),
		// changed_lines counts only the lines the tool can mutate.
		once("mutant-run", map[string]recordKey{"changed_lines": wholeKey(), "mutants": wholeKey(), "survivors": setKey()}),
		// Each of tests is a commit and a path with a space between.
		once("admission-report", map[string]recordKey{"tests": setKey(), "survivors": setKey()}),
		// The outcomes stand in the order the runs were made, and two may say the same. load is the machine's load
		// times 100.
		row("test-outcome", "", map[string]recordKey{
			"test": textKey(), "tree": textKey(), "result": wordKey("pass", "fail"), "load": wholeKey(),
		}),
		row("flake-row", "test", map[string]recordKey{
			"test": textKey(), "runs": wholeKey(), "flakes": wholeKey(), "loads": listKey(),
		}),
	}
}
