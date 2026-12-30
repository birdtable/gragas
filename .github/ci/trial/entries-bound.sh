#!/usr/bin/env bash
# A trial that is never merged. The released gragas builds this tree's presets with the released rulebook, inside the
# released call limit. Then check runs with a gragas built from this commit, with one added line per plugin call that
# says the request's size, the most memory the instance held and the call's time.
# It approves the release's plugins, so it refuses any machine but a GitHub-hosted runner.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "entries-bound: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
: "${RELEASED:?}" "${RULEBOOK_VERSION:?}" "${GOLANGCI:?}" "${PARTS:?}" "${KINDS:?}" "${OUT:?}"

root=$PWD
work=$(mktemp -d "${RUNNER_TEMP:?}/bound.XXXXXX")
mkdir -p "$work/bin" "$work/trial" "$OUT"
from=https://github.com/birdtable/rulebook
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid

echo "================ the programs"
go_pin=go$(awk '$1 == "go" {print $2}' go.mod)
export GOTOOLCHAIN="$go_pin"
GOBIN="$work/bin" go install "github.com/birdtable/gragas/cmd/gragas@$RELEASED"
GOBIN="$work/bin" go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$GOLANGCI"

# The project, a clone of this tree with its older setup taken away.
repo=$work/tree
git clone -q "$root" "$repo"
git -C "$repo" remote set-url origin https://github.com/birdtable/gragas
git -C "$repo" checkout -q -b own-tree-run
rm -rf "${repo:?}/.gragas" "${repo:?}/.golangci.yml" "${repo:?}/sgconfig.yml" "${repo:?}/lint"
git -C "$repo" add -A
git -C "$repo" commit -q -m "trial: the old setup taken away"
git -C "$repo" branch -f base HEAD

cat > internal/host/plugin/trial_probe.go <<'GO'
package plugin

import (
	"bytes"
	"fmt"
	"os"
	"time"
)

func trialProbe(stdin []byte, peak int, took time.Duration) {
	op := "?"
	if i := bytes.Index(stdin, []byte(`"op":"`)); i >= 0 {
		op, _, _ = stringsCut(string(stdin[i+6 : min(i+30, len(stdin))]))
	}
	fmt.Fprintf(os.Stderr, "TRIALCALL op=%s request=%d memory=%d ms=%d\n", op, len(stdin), peak, took.Milliseconds())
}

func stringsCut(s string) (string, string, bool) {
	b, a, ok := bytes.Cut([]byte(s), []byte(`"`))
	return string(b), string(a), ok
}
GO
sed -i 's/^\tmod, err := instantiated(callCtx, rt, cm, cfg)$/\tstarted := time.Now()\n\tmod, err := instantiated(callCtx, rt, cm, cfg)/' internal/host/plugin/call.go
sed -i 's/^\tif err := ended(ctx, callCtx, err, mem, out, log); err != nil {$/\ttrialProbe(in.stdin, mem.peak, time.Since(started))\n&/' internal/host/plugin/call.go
[ "$(grep -cE 'started := time.Now\(\)|trialProbe\(in' internal/host/plugin/call.go)" = 2 ] ||
  { echo "::error::the probe did not go in"; exit 1; }
go build -trimpath -ldflags "-X main.version=$RELEASED" -o "$work/trial/gragas" ./cmd/gragas

goroot=$(go env GOROOT)
export PATH="$work/bin:$goroot/bin:$PATH"
# Ubuntu's AppArmor refuses the user namespace the network block needs.
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0

home=$work/home
mkdir -p "$home/.config/gragas"
(umask 022 && printf 'version: 1\nsandbox: netblock\ntool-paths:\n  %s:\n    golangci-lint@%s: %s\n' \
  "$repo" "${GOLANGCI#v}" "$work/bin/golangci-lint" >"$home/.config/gragas/settings.yaml")

gragas=$work/bin/gragas
# COLUMNS is wide because gragas wraps what it says, piped too, and lines are read from it.
gg() {
  (cd "$repo" && env -i HOME="$home" PATH="$PATH" GRAGAS_GIT="$(command -v git)" GRAGAS_BASE_REF=base COLUMNS=10000 \
    /usr/bin/time -f 'PROCESS seconds=%e peak_kib=%M' "$gragas" "$@" </dev/null)
}
init=(init --kind project --rulebook gragas-rules --from "$from" --version "$RULEBOOK_VERSION" --parts "$PARTS" --kinds "$KINDS")

echo "---------------- init, plan"
plan=$(gg "${init[@]}" 2>&1) || true
printf '%s\n' "$plan"
hash=$(tr -s '[:space:]' ' ' <<<"$plan" | grep -oE 't2:[0-9a-f]{64}' | tail -n 1) ||
  { echo "::error::init's plan gives no line to approve the release"; exit 1; }
words=(plugin approve --from "$from" --version "$RULEBOOK_VERSION" --content-hash "$hash")
shown=$(gg "${words[@]}" 2>&1) || { printf '%s\n' "$shown"; exit 1; }
digest=$(tr -s '[:space:]' ' ' <<<"$shown" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' | tail -n 1 |
  grep -oE 'sha256:[0-9a-f]{64}') || { printf '%s\n' "$shown"; echo "::error::no digest to approve"; exit 1; }
gg "${words[@]}" --digest "$digest" --apply
gg "${init[@]}" --apply
gg fetch --apply

# The release places the file here and runs the tool with it.
conf=.gragas/presets/golangci-lint/.golangci.yml
echo "================ preset --apply, the released gragas and limit"
gg preset --apply 2>&1 | tee "$OUT/preset.txt" | tail -n 8
built=$(stat -c %s "$repo/$conf")
echo "the built $conf: $built bytes" | tee -a "$OUT/measure.txt"
git -C "$repo" add -A
git -C "$repo" commit -q -m "trial: the release's files"
git -C "$repo" branch -f base HEAD
cp "$repo/$conf" "$work/built.yml"

say() { grep -E "TRIALCALL|PROCESS|over its limit|golangci-lint.*not checked|not checked.*golangci-lint" "$1" || true; }

echo "================ check, the released gragas, the file as built"
gg check >"$OUT/released.txt" 2>&1 || true
say "$OUT/released.txt" | tee -a "$OUT/measure.txt"

# The file with n more forbidigo rows.
padded() {
  cp "$work/built.yml" "$repo/$conf"
  [ "$1" = 0 ] && return 0
  seq -f '%06g' 1 "$1" | jq -R -s '[split("\n")[] | select(. != "") |
    {pattern: ("^trialpad\\.Name" + . + "$"), msg: ("a row added to size the measured file, " + .)}]' >"$work/rows.json"
  rows="$work/rows.json" yq -i '.linters.settings.forbidigo.forbid += load(strenv(rows))' "$repo/$conf"
}
# The gragas of this commit reads the same settings as JSON and refuses the YAML file.
jq -n --arg repo "$repo" --arg pin "golangci-lint@${GOLANGCI#v}" --arg bin "$work/bin/golangci-lint" \
  '{version: 1, sandbox: "netblock", "tool-paths": {($repo): {($pin): $bin}}}' >"$home/.config/gragas/settings.json"
rm "$home/.config/gragas/settings.yaml"
gragas=$work/trial/gragas
# It does not read the pin the release wrote either, so it sets the same tree up itself, from before the release did.
git -C "$repo" reset -q --hard HEAD~1
git -C "$repo" clean -q -f -d -x
git -C "$repo" branch -f base HEAD
tags=$(tr ',' '\n' <<<"$PARTS" | sed 's/^/part:/' | paste -sd, -),$(tr ',' '\n' <<<"$KINDS" | sed 's/^/kind:/' | paste -sd, -)
init=(init --kind project --rulebook gragas-rules --from "$from" --version "$RULEBOOK_VERSION" --tags "$tags")
# step <words>: gragas's answer, shown whole where it refuses.
step() { said=$(gg "$@" 2>&1) || { printf '%s\n' "$said"; echo "::error::the built gragas refused: $1 ${2-}"; exit 1; }; }
echo "================ the built gragas sets the tree up"
plan=$(gg "${init[@]}" 2>&1) || true
printf '%s\n' "$plan"
hash=$(tr -s '[:space:]' ' ' <<<"$plan" | grep -oE 't2:[0-9a-f]{64}' | tail -n 1) ||
  { echo "::error::the built init's plan gives no line to approve the release"; exit 1; }
words=(plugin approve --from "$from" --version "$RULEBOOK_VERSION" --content-hash "$hash")
step "${words[@]}"
# The released gragas approved these plugins above: there may be no digest left to give.
if digest=$(tr -s '[:space:]' ' ' <<<"$said" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' | tail -n 1 |
  grep -oE 'sha256:[0-9a-f]{64}'); then
  step "${words[@]}" --digest "$digest" --apply
elif ! grep -q 'every plugin of the release is already approved' <<<"$said"; then
  printf '%s\n' "$said"
  echo "::error::no digest to approve"
  exit 1
fi
step "${init[@]}" --apply
step fetch --apply
step preset --apply
printf '%s\n' "$said" >"$OUT/preset-built.txt"
[ -f "$repo/$conf" ] || { echo "::error::the built gragas placed no $conf"; exit 1; }
echo "the built gragas's $conf: $(stat -c %s "$repo/$conf") bytes" | tee -a "$OUT/measure.txt"
git -C "$repo" add -A
git -C "$repo" commit -q -m "trial: the release's files, by the built gragas"
git -C "$repo" branch -f base HEAD
cp "$repo/$conf" "$work/built.yml"
# run <name> <rows>: one check, and the largest entries request it made.
run() {
  padded "$2"
  echo "================ $1: $2 rows added, file $(stat -c %s "$repo/$conf") bytes" | tee -a "$OUT/measure.txt"
  gg check >"$OUT/$1.txt" 2>&1 || true
  say "$OUT/$1.txt" | tee -a "$OUT/measure.txt"
  largest=$(grep -oE 'TRIALCALL op=entries request=[0-9]+' "$OUT/$1.txt" | sed 's/.*=//' | sort -n | tail -n 1) || true
}
run built 0
base=$largest
[ -n "$base" ] || { head -c 6000 "$OUT/built.txt"; echo "::error::no entries call was seen"; exit 1; }
run probe 1000
rows=$(((1048576 - 4096 - base) * 1000 / (largest - base)))
for n in 1 2 3; do run "near-$n" "$rows"; done
run built-2 0
run built-3 0
