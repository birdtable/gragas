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

# prove of one new rule of ESLint and of golangci-lint, in a copy of the rulebook's source, each ended after 300 s.
book=$work/copy
git clone -q "$root" "$book"
git -C "$book" switch -q -c trial
git -C "$book" config user.name measure
git -C "$book" config user.email measure@example.invalid
. .github/ci/pins.sh
pinned_node "$work"
install -m 755 "$(command -v node)" "$work/bin/node"
goroot=$(GOTOOLCHAIN="go$(pin go)" go env GOROOT)
export PATH="$work/bin:$goroot/bin:$PATH"
mapfile -t packages < <(for name in eslint ast-grep; do
	jq -r '.wiring.install // [] | .[]' "$book/plugins/$name/$(jq -r --arg n "$name" '.plugins[] | select(.name == $n) | .version' "$book/plugins/lock.json")/plugin.json" |
		grep -E '[^-]@[0-9]+\.[0-9]+\.[0-9]+$'
done)
(cd "$book" && npm install --silent --save-exact --legacy-peer-deps --ignore-scripts --no-audit --no-fund "${packages[@]}")
printf '%s\n' node_modules package.json package-lock.json >>"$book/.git/info/exclude"
for name in $(jq -r '.plugins[].name' "$book/plugins/lock.json"); do
	shown=$(gg "$book" plugin approve "$name" 2>&1) || { echo "$shown"; exit 1; }
	digest=$(tr -s '[:space:]' ' ' <<<"$shown" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' | tail -n 1 |
		grep -oE 'sha256:[0-9a-f]{64}') || { echo "$shown"; exit 1; }
	gg "$book" plugin approve "$name" --digest "$digest" --apply
done
git -C "$book" add -A
git -C "$book" commit -q --allow-empty -m "as approved"
git -C "$book" branch base
git -C "$book" branch approved

pairs=$work/pairs
mkdir -p "$pairs"/{eslint,golangci-lint}/{bad,good}/src
printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/eslint/bad/src/stop.ts"
printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/eslint/good/src/stop.ts"
printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) {\n\tos.Remove(name)\n}\n' >"$pairs/golangci-lint/bad.go"
printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) error {\n\treturn os.Remove(name)\n}\n' >"$pairs/golangci-lint/good.go"

# one_rule <tool> <entry> <concern> <statement> <pair extension>
one_rule() {
	local tool=$1 entry=$2 concern=$3 statement=$4 ext=$5 id code=0 began ms
	git -C "$book" switch -q -c "prove-$tool" approved
	gg "$book" rule new --concern "$concern" --statement "$statement" --strength must --apply
	id=$(git -C "$book" diff -U0 -- '*/rules/*.jsonl' | sed -n 's/^+{/{/p' | jq -r '.id // empty' | tail -n 1)
	[ -n "$id" ] || { echo "::error::rule new wrote no rule for $tool"; return 1; }
	git -C "$book" add -A
	git -C "$book" commit -q -m "the rule"
	gg "$book" bind "$id" "$tool" "$entry" --rung 1 --run-point commit --bad "$pairs/$tool/bad$ext" --good "$pairs/$tool/good$ext" --apply
	git -C "$book" add -A
	git -C "$book" commit -q -m "bound"
	machine "$work/home-copy"
	: >"$times"
	began=$(date +%s%3N)
	in_project "$book" "$work/home-copy" env GRAGAS_BASE_REF=base timeout --kill-after=30 300 \
		"$gragas" prove "$id" --level isolated --apply </dev/null >"$work/prove-$tool.out" 2>&1 || code=$?
	ms=$(($(date +%s%3N) - began))
	echo "=== prove $tool: $ms ms, ended $code (124: the limit), began at $began"
	echo "pid	start_ms	ms	kind	what"
	sort -k2,2n "$times"
	echo "--- prove $tool: the last lines"
	tail -n 25 "$work/prove-$tool.out"
}
one_rule golangci-lint errcheck go.errors "Check the error of every call that returns one." .go
one_rule eslint no-debugger ts.errors "Leave no debugger statement in the source." ""
