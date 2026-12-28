#!/usr/bin/env bash
# A trial that is never merged: this repository set up as any project is, with the released gragas and the released
# rulebook, and then checked. It prints every finding, and leaves as an artifact the files init wrote, so that they
# can be read and committed. The check is shown and not judged: the run is red only where a step before it fails.
# It approves the release's plugins, so it refuses any machine but a GitHub-hosted runner.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "own-tree: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
: "${GRAGAS_VERSION:?}" "${TREE_SHA:?}" "${BASE_SHA:?}" "${RULEBOOK_VERSION:?}" "${RULEBOOK_SOURCE_SHA:?}"

root=$PWD
work=$(mktemp -d "${RUNNER_TEMP:?}/own.XXXXXX")
out=${OUT:?}
mkdir -p "$work/bin" "$out"
from=https://github.com/birdtable/rulebook
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid

fetched() {
  git init -q "$1"
  git -C "$1" fetch -q --depth 1 "$2" "$3"
  git -C "$1" checkout -q --detach FETCH_HEAD
}

echo "================ the programs"
go_pin=go$(awk '$1 == "go" {print $2}' go.mod)
GOBIN="$work/bin" GOTOOLCHAIN="$go_pin" go install "github.com/birdtable/gragas/cmd/gragas@$GRAGAS_VERSION"
gragas=$work/bin/gragas
# The release, for the versions its plugins name; its source, for the download scripts of those programs.
fetched "$work/release" "$from" "refs/tags/$RULEBOOK_VERSION"
fetched "$work/source" "$from" "$RULEBOOK_SOURCE_SHA"
# Ubuntu's AppArmor refuses the user namespace the network block needs.
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
cd "$work/source"
# shellcheck source=/dev/null
. .github/ci/pins.sh
# shellcheck source=/dev/null
. .github/ci/golangci-lint.sh
pinned_node "$work"
golangci_lint "$work/bin"
cd "$root"
install -m 755 "$(node -p process.execPath)" "$work/bin/node"
# gragas runs a tool with GOTOOLCHAIN=local, so the go on PATH has to be the pinned one itself.
goroot=$(env GOTOOLCHAIN="$go_pin" go env GOROOT)
export PATH="$work/bin:$goroot/bin:$PATH"

packages=() golangci_version="" eslint_version="" tsc_version="" astgrep_version="" markdownlint_version=""
for manifest in "$work"/release/plugins/*/*/plugin.json; do
  for word in $(jq -r '.wiring.install // [] | .[]' "$manifest"); do
    [[ $word =~ [^-]@v?[0-9]+\.[0-9]+\.[0-9]+$ ]] || continue
    case $word in
    *golangci-lint@v*) golangci_version=${word##*@v} ;;
    eslint@*) eslint_version=${word##*@} packages+=("$word") ;;
    typescript@*) tsc_version=${word##*@} packages+=("$word") ;;
    @ast-grep/cli@*) astgrep_version=${word##*@} packages+=("$word") ;;
    markdownlint-cli2@*) markdownlint_version=${word##*@} packages+=("$word") ;;
    *) packages+=("$word") ;;
    esac
  done
done
npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" "${packages[@]}"
# ast-grep's own install script only puts its platform binary in place, so that is done here.
binary=$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-linux-x64-gnu/ast-grep' -type f)
install -m 755 "$binary" "$work/bin/ast-grep"
rm "$work/npm/bin/ast-grep"

echo "================ the project"
repo=$work/tree
git clone -q "$root" "$repo"
git -C "$repo" remote set-url origin https://github.com/birdtable/gragas
git -C "$repo" checkout -q -b own-tree-run "$TREE_SHA"
git -C "$repo" branch -f base "$BASE_SHA"

# The tree's own node packages, from their lock files, with no install script run.
npm install --silent --ignore-scripts --no-audit --no-fund -g --prefix "$work/pnpm" pnpm@12.15.0
for folder in explorer tools/.node; do
  (cd "$repo/$folder" && "$work/pnpm/bin/pnpm" install --frozen-lockfile --ignore-scripts --config.engine-strict=false) ||
    echo "::warning::the node packages of $folder were not installed"
done

home=$work/home
mkdir -p "$home/.config/gragas"
settings=$home/.config/gragas/settings.yaml
(umask 022 && printf 'version: 1\nsandbox: netblock\ntool-paths:\n  %s:\n' "$repo" >"$settings")
tool() { printf '    %s@%s: %s\n' "$1" "${2:?no version for $1}" "$3" >>"$settings"; }
tool golangci-lint "$golangci_version" "$work/bin/golangci-lint"
tool eslint "$eslint_version" "$work/npm/bin/eslint"
tool tsc "$tsc_version" "$work/npm/bin/tsc"
tool ast-grep "$astgrep_version" "$work/bin/ast-grep"
tool markdownlint-cli2 "$markdownlint_version" "$work/npm/bin/markdownlint-cli2"

# COLUMNS is wide because gragas wraps what it says, piped too, and lines are read from it.
gg() {
  (cd "$repo" && env -i HOME="$home" PATH="$PATH" GRAGAS_GIT="$(command -v git)" GRAGAS_BASE_REF=base COLUMNS=10000 \
    "$gragas" "$@" </dev/null)
}

# The older setup and the root lint files are taken away whole, and the repository set up anew. The project's own lines for golangci-lint are
# set aside and put back before the presets are built.
own=.gragas/presets/golangci-lint/project.yml
cp "$repo/$own" "$work/project.yml"
git -C "$repo" rm -q -r --ignore-unmatch .gragas sgconfig.yml .golangci.yml lint presets/golangci-lint
rm -rf "${repo:?}/.gragas"
git -C "$repo" commit -q -m "trial: the old setup taken away"
init=(init --kind project --rulebook gragas-rules --from "$from" --version "${RULEBOOK_VERSION#v}"
  --parts "$PARTS" --kinds "$KINDS")

echo "---------------- init, plan"
plan=$(gg "${init[@]}" 2>&1) || true
printf '%s\n' "$plan"
joined=$(tr -s '[:space:]' ' ' <<<"$plan")
hash=$(grep -oE 't2:[0-9a-f]{64}' <<<"$joined" | tail -n 1) ||
  { echo "::error::init's plan gives no line to approve the release"; exit 1; }
words=(plugin approve --from "$from" --version "${RULEBOOK_VERSION#v}" --content-hash "$hash")
shown=$(gg "${words[@]}" 2>&1) || { printf '%s\n' "$shown"; exit 1; }
printf '%s\n' "$shown"
digest=$(tr -s '[:space:]' ' ' <<<"$shown" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' | tail -n 1 |
  grep -oE 'sha256:[0-9a-f]{64}') || { echo "::error::no line with a digest to approve the release"; exit 1; }
gg "${words[@]}" --digest "$digest" --apply

echo "---------------- init --apply"
gg "${init[@]}" --apply
gg fetch --apply
mkdir -p "$repo/${own%/*}"
cp "$work/project.yml" "$repo/$own"
echo "---------------- preset --apply"
# The released gragas first, timed. Where it fails, the same version is built here with a longer limit of one plugin
# call and a report of the slowest call, and it makes the files and the check. That build is for a trial alone, never
# for a gate or a release. A failure of the second is shown too, and the check and the upload still go on.
made="the released gragas $GRAGAS_VERSION, at the product's limit of one plugin call"
started=$SECONDS
if gg preset --apply; then
  echo "preset --apply ended 0 after $((SECONDS - started)) s"
else
  echo "::warning::preset --apply failed after $((SECONDS - started)) s with the released gragas"
  GOBIN="$work/slow" GOTOOLCHAIN="$go_pin" go install -ldflags "-X main.callLimit=10m -X main.callReport=$work/calls.txt" \
    "github.com/birdtable/gragas/cmd/gragas@$GRAGAS_VERSION"
  gragas=$work/slow/gragas
  made="gragas $GRAGAS_VERSION built in this run with a 10 minute limit of one plugin call, a trial's build alone"
  started=$SECONDS
  code=0
  gg preset --apply || code=$?
  echo "preset --apply ended $code after $((SECONDS - started)) s with the built gragas"
  # Each run of gragas writes its own slowest call over this file, so it is read before the check.
  if [ -f "$work/calls.txt" ]; then
    echo "slowest plugin call (plugin, operation, nanoseconds):"
    tee "$out/slowest-call.txt" <"$work/calls.txt"
  fi
fi
echo "preset and check were run by $made" | tee "$out/made-by.txt"

echo "================ what was written"
git -C "$repo" add -A
git -C "$repo" status --short | tee "$out/status.txt"
git -C "$repo" diff --cached --name-only --diff-filter=d -z | (cd "$repo" && xargs -0 tar -cf "$out/written.tar" --)
git -C "$repo" commit -q --allow-empty -m "trial: set up"

echo "================ check"
code=0
gg check >"$out/check.txt" 2>&1 || code=$?
cat "$out/check.txt"
echo "check ended $code"
gg check --json >"$out/check.json" 2>"$out/check.err" || true
cat "$out/check.err"
