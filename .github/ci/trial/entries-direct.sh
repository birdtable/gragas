#!/usr/bin/env bash
# A trial that is never merged: what an entries call of the released golangci-lint module costs at 512, 768 and 1024 KiB.
# It loads code of another repository, so it refuses any machine but a GitHub-hosted runner. It opens and approves no
# plugin: a test calls the module through the host's run.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "entries-direct: refused: this loads released code, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
: "${RELEASE_COMMIT:?}" "${MODULE:?}"

go_pin=go$(awk '$1 == "go" {print $2}' go.mod)
export GOTOOLCHAIN="$go_pin"
out=$PWD/.entries-bound
work=$(mktemp -d "${RUNNER_TEMP:?}/bound.XXXXXX")
mkdir -p "$out/module"

echo "================ the released module"
git clone -q --no-checkout https://github.com/birdtable/rulebook "$work/rulebook"
git -C "$work/rulebook" checkout -q --detach "$RELEASE_COMMIT"
cp "$work/rulebook/$MODULE/plugin.wasm" "$work/rulebook/$MODULE/plugin.json" "$out/module/"
stated=$(jq -r .wasm "$out/module/plugin.json")
read -r got _ < <(sha256sum "$out/module/plugin.wasm")
echo "golangci-lint $(jq -r .version "$out/module/plugin.json"): sha256:$got, stated $stated"
[ "sha256:$got" = "$stated" ] || { echo "::error::the module is not the one its release states"; exit 1; }

# one <package> <test>: one test of the trial, by name.
one() { go test -tags entriesbound -count=1 -v -timeout 40m -run "^$2\$" "$1"; }
one ./internal/core/wire TestMakeTheEntriesBoundRequests
one ./internal/host/plugin TestRunTheEntriesBound
one ./internal/core/wire TestJudgeTheEntriesBound
