#!/usr/bin/env bash
# Three whole checks of a new TypeScript project, each with a line for every timed step. It runs in a
# checkout of birdtable/rulebook, on a GitHub-hosted runner alone.
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard measure-inner.sh
. .github/ci/gragas-project.sh

work=$(mktemp -d "${RUNNER_TEMP:?}/measure.XXXXXX")
root=$PWD
: >"$work/steps"
: >"$work/got"
build_gragas "$1"
source=$work/build/source
rulebook_source
engine=v$(jq -er .min_engine "$work/rulebook/rulebook.json")
times=$work/times.tsv
commit=$(git -C "$source" rev-parse HEAD)
(cd "$source" && GOTOOLCHAIN="go$(cd "$root" && . .github/ci/pins.sh && pin go)" GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=1 \
	go build -trimpath -ldflags "-X main.version=$engine -X main.commit=$commit -X github.com/birdtable/gragas/internal/tally.path=$times" \
	-o "$work/stamped/gragas" ./cmd/gragas)
gragas=$work/stamped/gragas
fetch_tools
set_up "$work/speed" ts all

# Trial code, on a branch that is never merged: in place of the timed checks, what one entries call of the released
# eslint plugin costs with and without the host's listener and its end of a call by context.
. .github/ci/pins.sh
pinned_node "$work"
released=$work/released
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --depth 1 --branch eslint/v5.1.1 \
	https://github.com/birdtable/gragas-plugins.git "$released"
module=$released/plugins/eslint/5.1.1/plugin.wasm
echo "8e0998ceb45c5b7a145e04f47c91bf5897e576c039bc577d022b7e56bddc68ce  $module" | sha256sum -c -
nproc
cd "$source"
GOTOOLCHAIN="go$(cd "$root" && . .github/ci/pins.sh && pin go)" GOWORK=off GOFLAGS=-mod=readonly \
	go test -count=1 -v -timeout 20m -run '^TestTrialListenerCost$' ./internal/host/plugin \
	-args -trial.wasm="$module" -trial.project="$work/speed" -trial.path="$PATH"
