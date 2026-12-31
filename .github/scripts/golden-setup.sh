#!/usr/bin/env bash
# golden-update.yml's prepare, run by birdtable/ci's go-golden-update after the checkout and
# Go's setup, before the goldens are written, at the checkout's top. It gives the tests the host
# the test job's ubuntu leg gives them (a user and mount namespace of their own, and tini) and
# builds the tools, after fetching the history and origin's main. It pushes nothing and reads no secret: internal/golden_update_test.go holds it.
set -euo pipefail

# The checkout has depth 1, and tests read the merge base with origin's main: fetch the history
# and main, by the public address, so with no credential.
git fetch --unshallow --no-tags "$GITHUB_SERVER_URL/$GITHUB_REPOSITORY" +refs/heads/main:refs/remotes/origin/main

sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
sudo apt-get update -qq
sudo apt-get install -y -qq --no-install-recommends tini

version=$(go env GOVERSION)
echo "GOTOOLCHAIN=$version" >> "$GITHUB_ENV"
CGO_ENABLED=0 go build -C tools/task -o "../../.tools/bin/task$(go env GOEXE)" github.com/go-task/task/v3/cmd/task
GOTOOLCHAIN=$version ./.tools/bin/task tools
go mod download
