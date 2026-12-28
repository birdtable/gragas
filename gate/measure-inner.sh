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

# Every case of the rulebook proved by one engine, which GRID_ENGINE names, and the grid it wrote kept.
binary=$gragas
if [ "${GRID_ENGINE:?}" = interpreter ]; then
	(cd "$source" && GOTOOLCHAIN="go$(cd "$root" && . .github/ci/pins.sh && pin go)" GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=1 \
		go build -trimpath -ldflags "-X main.version=$engine -X main.commit=$commit -X github.com/birdtable/gragas/internal/tally.path=$times -X github.com/birdtable/gragas/internal/host/plugin.interpretOnly=1" \
		-o "$work/interpreter/gragas" ./cmd/gragas)
	binary=$work/interpreter/gragas
fi
machine "$work/home-copy"
: >"$times"
began=$(date +%s%3N)
code=0
in_project "$book" "$work/home-copy" env GRAGAS_BASE_REF=base timeout --kill-after=30 150m \
	"$binary" prove --level isolated --apply --force </dev/null >"$work/prove.out" 2>&1 || code=$?
echo "=== grid $GRID_ENGINE: $(($(date +%s%3N) - began)) ms, ended $code (124: the limit)"
echo "most memory a gragas process held: $(sed -n 's/.*peak=\([0-9]*\).*/\1/p' "$times" | sort -n | tail -n 1) kB"
echo "compiles, ms: $(awk -F'\t' '$4 == "compile" {printf "%s ", $3}' "$times")"
tail -n 60 "$work/prove.out"
mkdir -p "$RUNNER_TEMP/grid"
(cd "$book" && find . -path '*/proof/grid.json' -not -path '*/node_modules/*' | sort | while read -r f; do cp "$f" "$RUNNER_TEMP/grid/$(tr '/' '_' <<<"${f#./}")"; done)
cp "$work/prove.out" "$RUNNER_TEMP/grid/prove.out"
ls -l "$RUNNER_TEMP/grid"
