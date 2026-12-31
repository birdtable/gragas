// Package configtest is the environment every gragas test runs in, and what
// it never inherits from the run that started it: each test package's
// TestMain is configtest.Main, and a test that starts a child hands it
// Inherited. Both are the call into go-testkit, the one package of the
// module that imports it, and nothing more: no environment work of gragas's
// own is kept beside it (tests.isolation.1), but the go
// setting of GOWORK, set before testenv.Main keeps it, so a test's go
// never fetches and reads no workspace. It is a test-only
// stand-in for config's environment and imports nothing of the module.
package configtest

import (
	"fmt"
	"os"

	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/contain"
)

// Main is a test package's TestMain: testenv.Main with gragas's options. It
// runs the tests in the isolated environment and returns their exit code; an
// error of the isolation fails the run and is printed.
func Main(m interface{ Run() int }) int { return mainKeeping(m, nil) }

// MainCrash is Main for internal/journeys alone: it keeps the crash
// settings, CrashSeedVar and CrashPointsVar, GITHUB_ACTIONS, by which a
// journey that approves a plugin is held to a CI runner, and JourneyPluginVar,
// the folder one such journey takes its plugin from, besides the shared list,
// and nothing else; internal/testmain_test.go refuses it in any other TestMain.
func MainCrash(m interface{ Run() int }) int {
	return mainKeeping(m, nil, CrashSeedVar, CrashPointsVar, "GITHUB_ACTIONS", JourneyPluginVar)
}

// MainVacuous is Main for the root internal alone: it keeps
// VacuousCheckVar besides the shared list, and nothing else;
// internal/testmain_test.go refuses it in any other TestMain.
func MainVacuous(m interface{ Run() int }) int {
	return mainKeeping(m, nil, VacuousCheckVar)
}

// MainActions is Main for internal/repo/tools alone: it keeps the two
// variables that say the run is GitHub Actions' or CI besides the shared list,
// for the generated-presets member's test, which holds what the member does
// on each side of that line.
func MainActions(m interface{ Run() int }) int {
	return mainKeeping(m, nil, "GITHUB_ACTIONS", "CI")
}

// MainHosted is Main for cmd/gragas alone: it keeps GITHUB_ACTIONS besides the
// shared list, and nothing else, so its tests of the block are red on a hosted
// Linux runner that gives none. internal/testmain_test.go refuses it in any
// other TestMain.
func MainHosted(m interface{ Run() int }) int {
	return mainKeeping(m, nil, "GITHUB_ACTIONS")
}

// MainContained is Main with go-testkit's contain: the test binary is run
// again in a user and PID namespace that maps this account to itself and not
// root, so a / shows as the overflow account's and a signal a test sends
// reaches no process outside. It is for a package whose one purpose is a test
// that needs that namespace, internal/journeys/overflow: the whole package runs
// in it, and a test that needs the host's own / does not belong there.
// A host that refuses the namespace runs the tests uncontained,
// where such a test is red, never skipped.
func MainContained(m interface{ Run() int }) int {
	return mainKeeping(m, []testenv.Option{contain.Contain()})
}

// mainKeeping is Main, with the options extra beside gragas's own and the
// variables keep names let through to the package's tests besides the shared
// list. It sets GOWORK=off first, so testenv keeps that value whatever the
// run had.
//
// Every package's tests run on a plain token: go-files' trusttest.First,
// before isolation and before any test, disables the backup and restore
// privileges where the process's token holds them enabled (a Windows hosted
// runner's does), and changes nothing elsewhere. With either enabled, Go's
// read-only open takes backup semantics and passes over the empty access list
// trusttest.Deny sets, so a Deny test would skip. A token it can't make plain
// ends the run red before any test. It is a Before of Main's alone, not of
// options, since testenv.Build refuses a Before.
func mainKeeping(m interface{ Run() int }, extra []testenv.Option, keep ...string) int {
	if err := os.Setenv(noWorkspaceVar, "off"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	opts := append(options(keep...), testenv.Before(trusttest.First))
	code, err := testenv.Main(m, append(opts, extra...)...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return code
}

// Inherited is the environment for a child a test starts: the isolated
// process's, cleaned of what leaks.
func Inherited() []string { return testenv.Clean(os.Environ()) }
