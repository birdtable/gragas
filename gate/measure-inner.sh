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

measure() {
	local began ms code=0
	: >"$times"
	began=$(date +%s%3N)
	gg "$work/speed" check >"$work/$1.out" 2>&1 || code=$?
	ms=$(($(date +%s%3N) - began))
	echo "=== $1: $ms ms, ended $code, began at $began"
	echo "pid	start_ms	ms	kind	what"
	sort -k2,2n "$times"
	echo "--- $1: the check's last lines"
	tail -n 25 "$work/$1.out"
}
measure first
measure second-nothing-changed
printf 'export const added = 1;\n' >"$work/speed/src/added.ts"
git -C "$work/speed" add src/added.ts
measure third-one-file-added
