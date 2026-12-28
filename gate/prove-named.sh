#!/usr/bin/env bash
# A trial on the branch trial/prove-named-time, never merged: one new ESLint rule with its pair goes into a
# throwaway checkout of the public rulebook, and "gragas prove <rule>" is timed, step by step.
#
# APPROVES the plugins the book locks, so it refuses any machine but a GitHub-hosted runner, which is thrown away.
# Nothing is pushed from the copy.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "prove-named: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail

RULEBOOK_SOURCE=4d9d4c70060f887c2ecafa8c60ccb9595bd607f9
here=$PWD
work=$(mktemp -d "${RUNNER_TEMP:?}/trial.XXXXXX")
times=$work/times.tsv
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid
stamp() { echo "================ $(date -u +%H:%M:%S) $*"; }

sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0

stamp "the book's source"
book=$work/copy
git clone -q https://github.com/birdtable/rulebook.git "$book"
git -C "$book" checkout -q -b trial "$RULEBOOK_SOURCE"

stamp "gragas of this checkout, with the timing file stamped in"
engine=v$(jq -er .min_engine "$book/rulebook/rulebook.json")
gragas=$work/gragas
CGO_ENABLED=1 go build -trimpath \
  -ldflags "-X main.version=$engine -X main.commit=$(git rev-parse HEAD) -X github.com/birdtable/gragas/internal/tally.path=$times" \
  -o "$gragas" ./cmd/gragas

stamp "eslint"
home=$work/home
mkdir -p "$home/.config/gragas" "$work/bin"
cd "$book"
# shellcheck source=/dev/null
. .github/ci/pins.sh
pinned_node "$work"
install -m 755 "$(node -p process.execPath)" "$work/bin/node"
export PATH="$work/bin:$PATH"
plugin=plugins/eslint/$(jq -r '.plugins[] | select(.name == "eslint") | .version' plugins/lock.json)
packages=()
while read -r word; do
  [[ $word =~ [^-]@[0-9]+\.[0-9]+\.[0-9]+$ ]] && packages+=("$word")
done < <(jq -r '.wiring.install // [] | .[]' "$plugin/plugin.json")
version=
for word in "${packages[@]}"; do
  [ "${word%@*}" != eslint ] || version=${word##*@}
done
npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" "${packages[@]}"
printf '%s\n' node_modules package.json package-lock.json >>.git/info/exclude
npm install --silent --save-exact --legacy-peer-deps --ignore-scripts --no-audit --no-fund "${packages[@]}"
program=$work/npm/bin/eslint
echo "eslint $version: $("$program" --version)"
printf '[user]\n\tname = trial\n\temail = trial@example.invalid\n' >"$home/.gitconfig"
(umask 022 && printf "version: 1\nsandbox: netblock\nprograms:\n  git: %s\ntool-paths:\n  '%s':\n    eslint@%s: '%s'\n" \
  "$(command -v git)" "$book" "$version" "$program" >"$home/.config/gragas/settings.yaml")

gg() {
  env -i HOME="$home" PATH="$PATH" GRAGAS_BASE_REF=base GOTOOLCHAIN=auto COLUMNS=10000 "$gragas" "$@" </dev/null
}
# shown <title> <command>...: the whole output, the exit code in $code, and the time it took.
shown() {
  stamp "$1"
  shift
  local began
  began=$(date +%s%3N)
  code=0
  "$@" 2>&1 || code=$?
  echo "---------------- ended $code after $(($(date +%s%3N) - began)) ms"
}
committed() {
  git add -A
  git commit -q --allow-empty -m "$1"
}

git branch base
while read -r name locked digest; do
  shown "the approval of $name@$locked, on this runner alone" gg plugin approve "$name@$locked" --digest "$digest" --apply
  [ "$code" = 0 ] || { echo "VERDICT: red, $name@$locked is not approved"; exit 1; }
done < <(jq -r '.plugins[] | "\(.name) \(.version) \(.digest)"' plugins/lock.json)
committed "as approved"

pairs=$work/pairs
mkdir -p "$pairs"
printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/bad.ts"
printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/good.ts"
shown "rule new" gg rule new --concern ts.errors --statement "Leave no debugger statement in the source." --strength must --apply
id=$(git diff -U0 -- '*/rules/*.jsonl' | sed -n 's/^+{/{/p' | jq -r '.id // empty' | tail -n 1)
if [ "$code" != 0 ] || [ -z "$id" ]; then
  echo "VERDICT: red, rule new made no rule"
  exit 1
fi
committed "the rule"
shown "bind --apply" gg bind "$id" eslint no-debugger --rung 1 --run-point commit --bad "$pairs/bad.ts" --good "$pairs/good.ts" --apply
[ "$code" = 0 ] || { echo "VERDICT: red, bind ended $code"; exit 1; }
committed "bound"

file=$(grep -l -F "\"id\":\"$id\"" rulebook/*/*/rules/*.jsonl)
awk -v id="\"id\":\"$id\"" 'index($0, id) { sub(/^\{/, "{\"sources\":[{\"ref\":\"eslint-docs\",\"backs\":\"statement\"}],") } 1' \
  "$file" >"$work/rules.jsonl"
cp "$work/rules.jsonl" "$file"
decision=$(jq -r 'select(.decision_id | startswith("decide-promote-ts-")) | .decision_id' rulebook/decisions.jsonl | head -n 1)
shown "promote" gg rule promote "$id" --decision "$decision" --apply
[ "$code" = 0 ] || { echo "VERDICT: red, rule promote ended $code"; exit 1; }
committed "in trial"

# The measure: prove with the one rule named, the book whole, as a person meets it.
: >"$times"
began=$(date +%s%3N)
shown "prove, the one rule named" timeout --signal=QUIT --kill-after=30 20m \
  env -i HOME="$home" PATH="$PATH" GRAGAS_BASE_REF=base GOTOOLCHAIN=auto COLUMNS=10000 \
  "$gragas" prove "$id" --level isolated --apply
total=$(($(date +%s%3N) - began))
proved=$code
stamp "every timed step of that prove"
echo "pid	start_ms	ms	kind	what"
sort -k2,2n "$times"
awk -F '\t' -v total="$total" '
  { n[$4]++; ms[$4] += $3 }
  END {
    printf "SUMMARY total_ms=%d", total
    for (k in n) printf " %s_count=%d %s_ms=%d", k, n[k], k, ms[k]
    printf "\n"
  }' "$times"
stamp "the grid's cells of $id"
jq -c --arg p "$id#" '.cells[] | select(.binding | startswith($p))' rulebook/proof/grid.json
if [ "$proved" = 124 ] || [ "$proved" = 137 ]; then
  echo "VERDICT: not shown, prove ended at its limit"
  exit 1
fi
jq -e --arg p "$id#" '[.cells[] | select(.binding | startswith($p))] | length > 0 and all(.result == "pass")' \
  rulebook/proof/grid.json >/dev/null || { echo "VERDICT: red, the rule's cells do not all pass"; exit 1; }
echo "VERDICT: green, prove of $id took $total ms"
cd "$here"
