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

# The tools: go-task is the release binary of tools.lock, which the shared tools folder (test.yml's tools-bin) holds from
# the nightly's cache and puts on PATH before this runs; where it is not there (a run that has no shared folder) it is built
# from the pinned tools module, as before. Then task tools fetches the module cache, builds the go
# tools, fetches the pinned programs, runs the pnpm installs and installs the browsers. The tasks read all of it.
exe=$(go env GOEXE)
if [ ! -x ".tools/bin/task$exe" ]; then
  CGO_ENABLED=0 go build -C tools -o "../.tools/bin/task$exe" github.com/go-task/task/v3/cmd/task
fi
./.tools/bin/task tools
go mod download

# The tests that mount a disk of their own need a user namespace, which some Linux images restrict by default
# (AppArmor): where the setting exists it is turned off, and where it does not nothing is done.
knob=$(printf "%s/%s" /proc/sys kernel/apparmor_restrict_unprivileged_userns)
if [ -e "$knob" ]; then
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
fi
