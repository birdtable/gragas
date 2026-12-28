#!/usr/bin/env bash
# Seven whole checks of a new TypeScript project, each with a line for every timed step. It runs in a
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

jq -c '.plugins[] | select(.name == "eslint")' "$root/plugins/lock.json"
nproc

# Each check prints every timed step, then one line: its time, the ESLint runs it started and the time of the eslint
# plugin's entries calls.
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
	awk -F '\t' -v run="$1" -v ms="$ms" -v code="$code" '
		$4 == "tool" && $5 ~ /eslint/ { starts++; tool += $3 }
		$4 == "call" && $5 ~ /^eslint entries / { calls++; entries += $3 }
		END { printf "SUMMARY eslint=%s run=%s ended=%d check_ms=%d eslint_starts=%d eslint_runs_ms=%d entries_calls=%d entries_ms=%d\n", ENVIRON["ESLINT_VERSION"], run, code, ms, starts, tool, calls, entries }' "$times"
}
measure first
for n in 1 2 3 4 5; do measure "unchanged-$n"; done
printf 'export const added = 1;\n' >"$work/speed/src/added.ts"
git -C "$work/speed" add src/added.ts
measure one-file-added
