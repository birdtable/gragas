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

# The tools: go-task is built from the pinned tools module, then task tools fetches the module cache, builds the go
# tools, fetches the pinned programs, runs the pnpm installs and installs the browsers. The tasks read all of it.
exe=$(go env GOEXE)
CGO_ENABLED=0 go build -C tools -o "../.tools/bin/task$exe" github.com/go-task/task/v3/cmd/task
./.tools/bin/task tools
go mod download

# The tests that mount a disk of their own need a user namespace, which some Linux images restrict by default
# (AppArmor): where the setting exists it is turned off, and where it does not nothing is done.
knob=$(printf "%s/%s" /proc/sys kernel/apparmor_restrict_unprivileged_userns)
if [ -e "$knob" ]; then
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
fi
