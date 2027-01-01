#!/bin/sh
# The shared workflow runs this once in every job that runs the repository's tests or checks, on each system,
# before the job's tasks. It fails the job when any step fails.
set -eu

# GOTOOLCHAIN is the runner's own Go version, read from go itself, never from the change.
GOTOOLCHAIN=$(go env GOVERSION)
export GOTOOLCHAIN
if [ -n "${GITHUB_ENV:-}" ]; then
  echo "GOTOOLCHAIN=$GOTOOLCHAIN" >> "$GITHUB_ENV"
fi

# The rulebook release goes to a folder under the runner account's Go path, named by GRAGAS_DEV_RELEASES
# (docs/checks.md), on every system alike: the hosted Windows runner's checkout is on a volume whose root another
# account owns, so the trust walk refuses .tools/releases there. The folder named is walked as .tools/releases is;
# nothing in the walk is loosened. It is exported here too, since $GITHUB_ENV reaches the later steps and not the tools install below, which places the release in this same step.
GRAGAS_DEV_RELEASES=$(go env GOPATH)/gragas-releases
export GRAGAS_DEV_RELEASES
if [ -n "${GITHUB_ENV:-}" ]; then
  echo "GRAGAS_DEV_RELEASES=$GRAGAS_DEV_RELEASES" >> "$GITHUB_ENV"
fi

# go-lib's changes job lists packages and runs none of the tools, and no cache holds them for it.
# That job also cuts the unit jobs by each package's test time (test.yml's split). The times a long run on main measures are
# kept in a cache GitHub may evict, so gate/test-times.json holds a set of them, and gate/test-times-each.json the times of
# single tests: go-lib restores its caches after this step, and newer times from there are written over these.
if [ "${GITHUB_JOB:-}" = changes ]; then
  if [ -n "${RUNNER_TEMP:-}" ]; then
    mkdir -p "$RUNNER_TEMP/go-lib-times"
    cp gate/test-times.json "$RUNNER_TEMP/go-lib-times/times.json"
    mkdir -p "$RUNNER_TEMP/go-lib-test-times"
    cp gate/test-times-each.json "$RUNNER_TEMP/go-lib-test-times/tests.json"
  fi
  echo "changes only lists packages: no tools here"
  exit 0
fi

# The nightly's cache-write jobs restore the entry before theirs, build and save the result, so every
# entry would keep the builds of all those before it, and every job downloads and unpacks them. The
# build cache is emptied before anything is built into it. An entry restored under its own key
# (SETUP_GO_LIB_HIT, from setup-go-lib) is never written again, so it is left as it is.
case "${GITHUB_JOB:-}" in
cache-write*)
  if [ "${SETUP_GO_LIB_HIT:-}" != exact ]; then
    go clean -cache
  fi
  ;;
esac

# The tools: go-task is the release binary of tools.lock, which the shared tools folder (test.yml's tools-bin) holds from
# the nightly's cache and puts on PATH before this runs; where it is not there (a run that has no shared folder) it is built
# from its pinned module, tools/task/go.mod. Then task tools fetches the module cache, builds the go
# tools, fetches the pinned programs, runs the pnpm installs and installs the browsers. The tasks read all of it.
exe=$(go env GOEXE)
if [ ! -x ".tools/bin/task$exe" ]; then
  CGO_ENABLED=0 go build -C tools/task -o "../../.tools/bin/task$exe" github.com/go-task/task/v3/cmd/task
fi
# No Go test reads the explorer's npm packages or a browser, so a unit job installs neither.
no_explorer=
if [ "${GITHUB_JOB:-}" = unit ]; then
  no_explorer=1
fi
# The tools run from a copy of task outside the folder: tools-go replaces a task that fails the pins (the release one of tools.lock
# does, as it is not the module's build), and a system that will not delete an exe while it runs could not replace this one under its own run.
task_run=${RUNNER_TEMP:-${TMPDIR:-/tmp}}/gragas-task-run
mkdir -p "$task_run"
cp ".tools/bin/task$exe" "$task_run/task$exe"
"$task_run/task$exe" tools NO_EXPLORER="$no_explorer"
# The check that no package's tests pass with its code emptied (the root internal) runs where VACUOUS_CHECK is here
# and nowhere else, since it runs go test over the whole tree: in the ubuntu unit jobs alone.
if [ "${GITHUB_JOB:-}" = unit ] && [ "$(uname -s)" = Linux ] && [ -n "${GITHUB_ENV:-}" ]; then
  echo "VACUOUS_CHECK=here" >> "$GITHUB_ENV"
fi
go mod download
# The tools modules too: a job that restores the built tools has built none of them, so nothing else fetches their
# modules, and a test that builds one with the module proxy off finds no source (the nightly's macOS legs).
go -C tools mod download
go -C tools/task mod download
go -C tools mod download -modfile=gitleaks.mod
go -C tools/govulncheck mod download
go -C tools/go-licenses mod download
go -C tools/dupl mod download

# The tests that mount a disk of their own need a user namespace, which some Linux images restrict by default
# (AppArmor): where the setting exists it is turned off, and where it does not nothing is done.
knob=$(printf "%s/%s" /proc/sys kernel/apparmor_restrict_unprivileged_userns)
if [ -e "$knob" ]; then
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
fi
