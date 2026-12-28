#!/usr/bin/env bash
# A trial that is never merged: how long `preset --apply` takes on this tree with the released rulebook, on the
# interpreter and on the compiler, with and without the project's own golangci-lint file. Both gragas are built here
# from the release's source with a long limit of one plugin call and a report of the slowest call; the second asks
# for the compiler before any plugin opens. Neither build is for a gate or a release.
# It approves the release's plugins, so it refuses any machine but a GitHub-hosted runner.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "preset-compiler: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
: "${CASES:?}" "${GRAGAS_VERSION:?}" "${TREE_SHA:?}" "${BASE_SHA:?}" "${RULEBOOK_VERSION:?}" "${RULEBOOK_SOURCE_SHA:?}"

root=$PWD
work=$(mktemp -d "${RUNNER_TEMP:?}/preset.XXXXXX")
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
echo "================ the two builds"
fetched "$work/src" https://github.com/birdtable/gragas "refs/tags/$GRAGAS_VERSION"
build() {
  (cd "$work/src" && GOTOOLCHAIN="$go_pin" go build -o "$1" \
    -ldflags "-X main.version=$GRAGAS_VERSION -X main.callLimit=10m -X main.callReport=$work/calls.txt" ./cmd/gragas)
}
build "$work/interpreter/gragas"
sed -i 's/^\t\treturn host\.Compile$/\t\t_ = host.Compile()\n\t\treturn host.Compile/' "$work/src/cmd/gragas/main.go"
git -C "$work/src" diff --stat --exit-code && { echo "::error::the compiler patch changed nothing"; exit 1; }
git -C "$work/src" diff
build "$work/compiler/gragas"

# Each case starts from the same tree and the same home, so no case reads what another left.
cp -a "$repo" "$work/tree.start"
cp -a "$home" "$work/home.start"
for case in $CASES; do
  engine=${case%-*} own_file=${case#*-}
  echo "================ $case"
  rm -rf "${repo:?}" "${home:?}"
  cp -a "$work/tree.start" "$repo"
  cp -a "$work/home.start" "$home"
  if [ "$own_file" = with ]; then
    mkdir -p "$repo/${own%/*}"
    cp "$work/project.yml" "$repo/$own"
  fi
  gragas=$work/$engine/gragas
  rm -f "$work/calls.txt"
  code=0
  started=$(date +%s%N)
  gg preset --apply >"$out/$case.txt" 2>&1 || code=$?
  took=$((($(date +%s%N) - started) / 1000000))
  tail -n 15 "$out/$case.txt"
  echo "$case: exit $code, $took ms, slowest call: $(tr '\n' ' ' <"$work/calls.txt" 2>/dev/null)" | tee -a "$out/times.txt"
  grep -i 'interpreter' "$out/$case.txt" || true
  # Every file of the tree as this case left it, to compare the two engines byte for byte.
  (cd "$repo" && find . \( -name .git -o -name node_modules \) -prune -o -type f -print0 | LC_ALL=C sort -z |
    xargs -0 sha256sum) >"$out/$case.sums"
done
echo "================ the two engines' files"
for own_file in with without; do
  if diff "$out/interpreter-$own_file.sums" "$out/compiler-$own_file.sums"; then
    echo "$own_file: the same $(wc -l <"$out/compiler-$own_file.sums") files, byte for byte" | tee -a "$out/times.txt"
  else
    echo "$own_file: the files differ" | tee -a "$out/times.txt"
  fi
done
echo "================ times"
cat "$out/times.txt"
