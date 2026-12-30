#!/usr/bin/env bash
# One leg of the install run, on the runner it runs on: gragas installed from a release archive,
# never from a go build of the tree, from a new, empty home; the golangci-lint plugin added by path,
# approved by digest on the command line; a one-rule rulebook released and tagged by it; the plugin as
# that release ships it approved from the release itself, before the project
# can be pinned to it; and `gragas check` over that project, pinned to the release, ending green,
# then ending on a finding with govet switched off.
# release.yml and install-run.yml run it as birdtable/ci go-release's install-command on Linux and
# macOS, over the archives go-release's build made.
#
# Run from the root of the tree's checkout (it reads tools.yaml and plugins/), with bash.
# Environment:
#   DIR      the folder holding checksums.txt and the archives at its root
#   TAG      the v* tag whose archive is installed; empty for the snapshot archives
#   ARCHIVE  optional: <os>_<arch>.tar.gz, the system the caller expects this runner to be;
#            a runner of another system is refused
#   DIGEST_FILE optional: where the approved digest is written, one line, as go-release's
#            install-digest reads it
#   RUNNER_OS, RUNNER_ARCH, RUNNER_TEMP, GITHUB_STEP_SUMMARY: the runner's
# Out: the leg's record in the step summary, written once the archive is installed, however the leg
# ends after it, and the bundle's approved digest, the one tools.yaml pins, in DIGEST_FILE, once the
# plugin is approved.
set -euo pipefail
# gragas refuses a source, a release or a tool below a folder its group or others can write, and a
# runner's own umask may leave one so.
umask 022

fail() { echo "$1"; exit 1; }

# A wide screen, so each table shows in the log whole where it fits. Each XDG folder is set empty,
# which names no folder (gragas reads an empty or relative one as not set), so the new home below is
# the only state. The hosted ubuntu image sets XDG_CONFIG_HOME to the runner's own config folder.
export COLUMNS=300 XDG_STATE_HOME='' XDG_CONFIG_HOME='' XDG_DATA_HOME='' XDG_CACHE_HOME=''

: "${DIR:?DIR names no folder of archives}"
TAG=${TAG:-}
ARCHIVE=${ARCHIVE:-}

# The folder that holds the binary, the project, the plugin's bundle, the home and on Windows
# LOCALAPPDATA. gragas refuses a settings file, a tool or a state file below a folder another
# account can change, and on the hosted Windows image D:\, where RUNNER_TEMP is, is owned by
# NETWORK SERVICE ("D:\ is owned by S-1-5-20, which is not trusted here"). So on Windows the
# folder is in the runner account's own profile on C:, in the mixed form bash and gragas both
# read; elsewhere it is RUNNER_TEMP.
if [ "$RUNNER_OS" = Windows ]; then
  work="$(cygpath -m "$USERPROFILE")/install-run"
else
  work="$RUNNER_TEMP"
fi
mkdir -p "$work"

# The archive for the runner's system, held to its line of the checksum file, unpacked into a new
# folder that goes first on the PATH: every later command runs that binary. A tag's archive is named
# by its version, the tag without its v; the snapshot's by VERSION, a dry run's 0.0.0-dry.<sha7>, else 0.0.0-snapshot.
case "$RUNNER_OS" in
  Linux) os=linux ;;
  macOS) os=darwin ;;
  Windows) os=windows ;;
  *) fail "no release archive for $RUNNER_OS" ;;
esac
case "$RUNNER_ARCH" in
  X64) arch=amd64 ;;
  ARM64) arch=arm64 ;;
  *) fail "no release archive for $RUNNER_ARCH" ;;
esac
if [ -n "$ARCHIVE" ] && [ "$ARCHIVE" != "${os}_${arch}.tar.gz" ]; then
  fail "this runner is ${os}_${arch}, and the caller named $ARCHIVE for it, so nothing is installed"
fi
version=${VERSION:-0.0.0-snapshot} # a dry run names its VERSION, 0.0.0-dry.<sha7>
if [ -n "$TAG" ]; then
  if ! [[ $TAG =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
    fail "the tag $TAG is not v<major>.<minor>.<patch>, so no archive is named"
  fi
  version=${TAG#v}
fi
archive="gragas_${version}_${os}_${arch}.tar.gz"
if [ ! -f "$DIR/$archive" ]; then
  fail "the release offers no $archive for this runner, so nothing is installed"
fi
want=$(grep -E "^[0-9a-f]{64}  ${archive//./\\.}$" "$DIR/checksums.txt" | cut -c1-64 || true)
if [ "$(printf '%s\n' "$want" | grep -c .)" -ne 1 ]; then
  fail "checksums.txt holds no one line for $archive"
fi
# The archive is read from stdin, so the sum's line names no file: GNU sha256sum escapes a name with
# a backslash, a Windows path among them, and starts its line with one. The sum is the line's
# leading hex digits, so a CR or anything else after it is dropped.
if command -v sha256sum > /dev/null; then
  got=$(sha256sum < "$DIR/$archive")
else
  got=$(shasum -a 256 < "$DIR/$archive")
fi
got=${got%%[!0-9a-f]*}
if [ "$got" != "$want" ]; then
  fail "$archive is sha256 $got, and checksums.txt says $want"
fi
bin="$work/gragas-release"
mkdir "$bin"
# tar is given no path at all: it reads the archive from stdin and writes in the folder it starts
# in. GNU tar on Windows takes a name with a drive letter for a remote host, and -C "$bin" failed so
# ("D:\a\_temp/gragas-release: Cannot open").
(cd "$bin" && tar -xzf -) < "$DIR/$archive"
exe="$bin/${archive%.tar.gz}/gragas"
if [ "$os" = windows ]; then exe="$exe.exe"; fi
[ -f "$exe" ] || fail "$archive holds no ${archive%.tar.gz}/gragas"
gragas_dir=$(cd "$bin/${archive%.tar.gz}" && pwd)
PATH="$gragas_dir:$PATH"
export PATH

# The record, once the archive is installed, however the leg ends after it.
commit=$(git rev-parse HEAD)
digest='' code='' word='' plugin_version='' off=''
record() {
  # A red leg lists what the release and the project hold, so that one run says more.
  if [ "$?" -ne 0 ]; then
    find "$work/releases" "$work/project/.gragas" -maxdepth 6 2>/dev/null || true
  fi
  {
    echo "### $RUNNER_OS $RUNNER_ARCH"
    echo
    echo "| | |"
    echo "|---|---|"
    echo "| release archive | \`$archive\` |"
    echo "| its sha256 | \`$got\` |"
    echo "| commit | \`$commit\` |"
    echo "| home | a new, empty folder |"
    echo "| plugin | golangci-lint@${plugin_version:-unknown}, from plugins/golangci-lint/${plugin_version:-unknown} |"
    echo "| approved digest | \`${digest:-none}\` |"
    echo "| gragas check | ${word:-not run}, exit ${code:-none} |"
    echo "| gragas check, govet off | exit ${off:-not run} |"
  } >> "$GITHUB_STEP_SUMMARY"
  if [ -n "${DIGEST_FILE:-}" ] && [ -n "$digest" ]; then
    printf '%s\n' "$digest" > "$DIGEST_FILE"
  fi
}
trap record EXIT

# The release binary is the one on the PATH.
where=$(command -v gragas)
echo "gragas is $where"
[ "$(dirname "$where")" = "$gragas_dir" ] || fail "gragas on the PATH is not the release archive's, which is in $gragas_dir"
gragas version

# The project the check runs over: a repository with no .golangci.yml of its own, a module of one file
# the four tiers' Taskfile and hook, and a workflow that runs golangci-lint, pinned to a release made
# below of one part, go, with one active rule bound to golangci-lint at target source. Its golangci-lint is the plugin manifest's own install
# line, into a folder of the run's outside the project: every find of a release binary is pinned, so
# a place below the project is never taken, and the settings name this one under tool-paths for the
# project's root.
project="$work/project"
mkdir "$project"
git init -q -b main "$project"
# The rulebook the project follows, released below by the installed gragas: init's skeleton, and
# one active rule bound to golangci-lint's govet.
book="$work/book"
mkdir "$book"
git init -q -b main "$book"
git -C "$book" config user.name 'install leg'
git -C "$book" config user.email 'install-leg@example.test'
printf 'module example.test/project\n\ngo 1.25\n' > "$project/go.mod"
printf 'package project\n\n// Answer is the answer.\nconst Answer = 42\n' > "$project/project.go"
# A go.mod at the root asks for the four tiers' Taskfile and its hook, taken whole from the fixture
# check's own tests read, so the two cannot drift. So is the workflow, which takes two steps more:
# one that runs gragas check --ci, and one that runs golangci-lint over the placed preset, as the must
# rule bound to it asks.
tiers=internal/core/api/testdata/tiers/clean
cp "$tiers/Taskfile.yml" "$project/Taskfile.yml"
cp -R "$tiers/hooks" "$project/hooks"
chmod +x "$project/hooks/pre-push"
mkdir -p "$project/.github/workflows"
cp "$tiers/.github/workflows/ci.yml" "$project/.github/workflows/ci.yml"
printf '      - run: gragas check --ci\n      - run: golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml\n' >> "$project/.github/workflows/ci.yml"
pin=$(grep -E '^  golangci-lint@[0-9]+\.[0-9]+\.[0-9]+: \{' tools.yaml || true)
[ "$(printf '%s\n' "$pin" | grep -c .)" -eq 1 ] || fail "tools.yaml pins no one golangci-lint plugin"
plugin_version=$(printf '%s\n' "$pin" | sed -E 's/^  golangci-lint@([0-9.]+): .*/\1/')
pinned=$(printf '%s\n' "$pin" | sed -nE 's/.* digest: "(sha256:[0-9a-f]{64})"\}$/\1/p')
[ -n "$pinned" ] || fail "tools.yaml's golangci-lint@$plugin_version pin holds no digest"
# The bundle is the tree's folder of the pinned version, holding its contract 3 manifest.
source="plugins/golangci-lint/$plugin_version"
[ -d "$source" ] || fail "tools.yaml pins golangci-lint@$plugin_version, and the tree holds no folder $source"
[ -f "$source/plugin.json" ] || fail "$source holds no plugin.json, so it is no bundle of contract 3"
# It is added by path from the run's folder, as a person adds one from a folder of their own; a
# byte-for-byte copy, so its digest is the checkout's.
mkdir -p "$work/plugins/golangci-lint"
cp -R "$source" "$work/plugins/golangci-lint/$plugin_version"
bundle="$work/plugins/golangci-lint/$plugin_version"
install=()
while IFS= read -r w; do install+=("$w"); done < <(jq -r '.wiring.install[]?' "$bundle/plugin.json" | tr -d '\r')
if [ "${#install[@]}" -ne 3 ] || [ "${install[0]}" != go ] || [ "${install[1]}" != install ]; then
  fail "the manifest's install line is not the three words go, install and <module>@<version>: ${install[*]-}"
fi
tool_version=${install[2]##*@v}
[[ $tool_version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "the manifest's install line names no version vX.Y.Z: ${install[2]}"
mkdir "$work/tools"
CGO_ENABLED=0 GOBIN="$work/tools" go install "${install[2]}"
tool_exe=golangci-lint
if [ "$RUNNER_OS" = Windows ]; then tool_exe="$tool_exe.exe"; fi
# The settings name both by their physical path, as pwd -P prints it: a root written through a
# link matches no project (docs/settings.md, tool-paths).
root=$(cd "$project" && pwd -P)
toolpath="$(cd "$work/tools" && pwd -P)/$tool_exe"

# A new, empty home, and on Windows a new, empty LOCALAPPDATA, where the approvals live
# (docs/settings.md); no XDG folder is set, so the state folder is the new home's. The settings file
# that names git, and golangci-lint under tool-paths for the project's root, is written below the new
# home, on Windows below the new LOCALAPPDATA with the system's own paths and no sandbox key, since
# Windows has no network block; it is not state and holds no approval.
home="$work/home"
mkdir "$home"
export HOME="$home"
if [ "$RUNNER_OS" = Windows ]; then
  mkdir "$work/localappdata"
  export LOCALAPPDATA="$work/localappdata"
  mkdir "$LOCALAPPDATA/gragas"
  # jq writes each backslash as JSON wants it. Git Bash prints git with no .exe.
  jq -n --arg git "$(cygpath -w "$(command -v git).exe")" --arg root "$(cygpath -w "$root")" \
    --arg row "golangci-lint@$tool_version" --arg tool "$(cygpath -w "$toolpath")" \
    '{version: 1, programs: {git: $git}, "tool-paths": {($root): {($row): $tool}}}' > "$LOCALAPPDATA/gragas/settings.json"
  cat "$LOCALAPPDATA/gragas/settings.json"
else
  (umask 022 && mkdir -p "$home/.config/gragas" && printf '{\n  "version": 1,\n  "sandbox": "netblock",\n  "programs": {"git": "%s"},\n  "tool-paths": {"%s": {"%s": "%s"}}\n}\n' "$(command -v git)" "$root" "golangci-lint@$tool_version" "$toolpath" > "$home/.config/gragas/settings.json")
  cat "$home/.config/gragas/settings.json"
fi

cd "$book"
gragas init --kind rulebook --name example --owner team-a --layer language --part go --apply
printf '%s\n' '{"description":"golangci-lint","hand_written_presets":false,"tool_id":"golangci-lint"}' > tools.jsonl
printf '%s\n' '{"attribution":"The Go authors","kind":"guide","locator":"https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go","verified":"2026-11-01"}' > sources.jsonl
printf '%s\n' '{"description":"General","dimension_id":"concern","position":1,"tag_id":"go.general"}' >> tags.jsonl
printf '%s\n' '{"related_tag_id":"go","relation":"implies","tag_id":"go.general"}' >> tag_relations.jsonl
printf '%s\n' '{"id":"go.general.1","statement":"Run go vet.","strength":"must","status":"active","review_by":"2028-01-01","origin":"authored","tags":["go","go.general","language"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"golangci-lint","target":"source","entry":"govet","severity":"error","rung":1,"run_point":"commit"}]}' > language/go/rules/general.jsonl
# The plugin's manifest names settings.yml as a preset input, so the release needs the book to have
# it. No linter in it: govet comes from the rule alone.
mkdir -p presets/golangci-lint
printf 'run:\n  tests: true\n' > presets/golangci-lint/settings.yml

# plugin add, by path, in the book, whose release takes its preset from the plugin: the dry run
# ends 6, then --apply.
c=0
gragas plugin add "$bundle" || c=$?
[ "$c" -eq 6 ] || fail "the dry run of plugin add ended $c, not 6"
gragas plugin add "$bundle" --apply

# Nothing is approved before the approval below: a leg where the plugin, or any other, reads as
# approved now does not count.
gragas plugin list
list=$(gragas plugin list --json)
rows=$(printf '%s' "$list" | jq '.rows | length' | tr -d '\r')
approved=$(printf '%s' "$list" | jq '[.rows[] | select(.approved)] | length' | tr -d '\r')
if [ "$rows" -ne 1 ] || [ "$approved" -ne 0 ]; then
  fail "plugin list holds $rows plugins, $approved approved; the run needs golangci-lint alone, not approved"
fi

# The approval screen ends on the line to type; its digest must be the one the lock and tools.yaml
# pin, and that line, with --apply, records it. Off a terminal gragas breaks that line at a space
# whatever COLUMNS says ("--digest" ends one line, "sha256:..." starts the next), so the screen's
# lines are joined before the line is read.
shown=$(gragas plugin approve "golangci-lint@$plugin_version")
printf '%s\n' "$shown"
line=$(printf '%s\n' "$shown" | tr -d '\r' | tr '\n' ' ' | tr -s ' ' | grep -oE "gragas plugin approve golangci-lint@${plugin_version//./\\.} --digest sha256:[0-9a-f]{64} --apply" || true)
[ "$(printf '%s\n' "$line" | grep -c .)" -eq 1 ] || fail "the approval screen ends on no one line to type"
shown_digest=$(printf '%s\n' "$line" | grep -oE 'sha256:[0-9a-f]{64}')
[ "$shown_digest" = "$pinned" ] || fail "the screen shows $shown_digest, and tools.yaml pins $pinned, so nothing is approved"
gragas plugin approve "golangci-lint@$plugin_version" --digest "$shown_digest" --apply
digest=$shown_digest

gragas plugin list
approved=$(gragas plugin list --json | jq '[.rows[] | select(.name == "golangci-lint" and .approved)] | length' | tr -d '\r')
[ "$approved" -eq 1 ] || fail "golangci-lint is not approved after the approval"

# The release, its tag, a bare repository holding the tag, and the project pinned to it. The
# project's plugin is the one the release ships, so none is added to it. A release ships a plugin's
# manifest and module alone, and an approval is of the digest over every file of a bundle, so the one
# above does not hold for the release's: it gets an approval of its own below.
git add -A
git commit -q -m 'the book'
mkdir "$work/releases"
gragas release --releases "$work/releases" --apply
gragas release tag "$work/releases/1.0.0" --apply
# The release's own preset holds govet, or a green check would have been held to nothing.
preset="$work/releases/1.0.0/presets/golangci-lint/.golangci.yml"
[ -f "$preset" ] || fail "the release made no golangci-lint preset"
cat "$preset"
grep -qw govet "$preset" || fail "the release's golangci-lint preset holds no govet"
git clone -q --bare "$book" "$work/book.git"
git -C "$work/book.git" fetch -q "$book" refs/tags/v1.0.0:refs/tags/v1.0.0
cd "$project"
# The release ships a plugin, and init builds no file of one this machine has not approved: the first
# init ends 4 and writes nothing of the project, and leaves the release in the releases cache, which
# the approval below reads.
# The lock's gragas row is written from the checksums.txt the archive was held to above.
pin_to_book=(init --kind project --rulebook example --from "$work/book.git" --version 1.0.0 --tags part:go --gragas-checksums "$DIR/checksums.txt" --apply)
c=0
refused=$(gragas "${pin_to_book[@]}" 2>&1) || c=$?
printf '%s\n' "$refused"
[ "$c" -eq 4 ] || fail "the first init ended $c, not 4"
said=$(printf '%s\n' "$refused" | tr -d '\r' | tr '\n' ' ' | tr -s ' ')
grep -qF 'release 1.0.0 of example has 1 plugin not approved on this machine' <<<"$said" ||
  fail "the first init ended 4 for another reason than one plugin not approved"
# Of its text the content hash and the digest are read, one of each; the command below is this
# script's own, and the printed line is never run. The text also shows a CI workflow that approves
# with its own --digest, so the digest is read beside the content hash.
hash=$(grep -oE -- '--content-hash t2:[0-9a-f]{64}' <<<"$said" | grep -oE 't2:[0-9a-f]{64}' || true)
[ "$(printf '%s\n' "$hash" | grep -c .)" -eq 1 ] || fail "the first init names no one content hash"
rows_digest=$(grep -oE -- '--content-hash t2:[0-9a-f]{64} --digest sha256:[0-9a-f]{64}' <<<"$said" | grep -oE 'sha256:[0-9a-f]{64}' || true)
[ "$(printf '%s\n' "$rows_digest" | grep -c .)" -eq 1 ] || fail "the first init names no one digest"
[ -z "$(grep -oE -- '--digest sha256:[0-9a-f]{64}' <<<"$said" | grep -vxF -- "--digest $rows_digest")" ] ||
  fail "the first init names a second digest"
# What is compared is what gets approved: the release's plugins as the tag holds them in the
# repository init reads from. They are two plain files, byte for byte the pinned bundle's, before they
# are approved: no other bytes are approved than the pinned ones.
shipped="plugins/golangci-lint/$plugin_version"
tree=$(git -C "$work/book.git" ls-tree -r refs/tags/v1.0.0 -- plugins)
if [ "$(printf '%s\n' "$tree" | grep -c .)" -ne 2 ] || [ "$(printf '%s\n' "$tree" | grep -c '^100644 blob ')" -ne 2 ]; then
  printf '%s\n' "$tree"
  fail "the release ships something else of its plugins than two plain files"
fi
for f in plugin.json plugin.wasm; do
  git -C "$work/book.git" cat-file blob "refs/tags/v1.0.0:$shipped/$f" | cmp - "$bundle/$f" ||
    fail "the release's $f of golangci-lint is not the pinned bundle's, so nothing is approved"
done
# Without --apply first, so what the plugin may do stands in the log; its closing line must carry the
# digest init named.
from=(plugin approve --from "$work/book.git" --version 1.0.0 --content-hash "$hash")
shown=$(gragas "${from[@]}")
printf '%s\n' "$shown"
closing=$(printf '%s\n' "$shown" | tr -d '\r' | tr '\n' ' ' | tr -s ' ' | grep -oE -- '--digest sha256:[0-9a-f]{64} --apply' || true)
[ "$closing" = "--digest $rows_digest --apply" ] ||
  fail "the approval screen of the release ends on another digest than init named, so nothing is approved"
gragas "${from[@]}" --digest "$rows_digest" --apply
gragas "${pin_to_book[@]}"
list=$(gragas plugin list --json)
rows=$(printf '%s' "$list" | jq '.rows | length' | tr -d '\r')
approved=$(printf '%s' "$list" | jq '[.rows[] | select(.name == "golangci-lint" and .approved)] | length' | tr -d '\r')
if [ "$rows" -ne 1 ] || [ "$approved" -ne 1 ]; then
  fail "the project's plugin list holds $rows plugins, golangci-lint approved $approved times; the run needs it alone, approved"
fi
# On a runner, where CI is set, a project with no merge base is a finding. The project is committed
# on main and main is named as the base, so the merge base is HEAD, which is no finding.
git config user.name 'install leg'
git config user.email 'install-leg@example.test'
git add -A
git commit -q -m 'the project'
export GRAGAS_BASE_REF=main

# gragas check, run in the project with no -C: check's -C names a repository holding rulebook/ and
# takes the old rulebook check. Below the pin, a bare check is the project's.
# Both checks run and print whole before either is judged, so one red run shows every cause.
placed="$project/.gragas/presets/golangci-lint/.golangci.yml"
held=1
cat "$placed" || held=0
code=0
out=$(gragas check 2>&1) || code=$?
printf '%s\n' "$out"
word=$(printf '%s\n' "$out" | tr -d '\r' | grep -oE '\b(done|clean|findings|not ready|refused|failed)\b' | tail -n 1 || true)

# One case more: govet switched off in the placed .golangci.yml is the rule's own finding, so the
# green above was judged by the real golangci-lint against the release's preset, not passed over.
mkdir -p "$(dirname "$placed")"
printf 'version: "2"\nlinters:\n  default: standard\n  disable:\n    - govet\n' > "$placed"
off=0
out=$(gragas check 2>&1) || off=$?
printf '%s\n' "$out"

red=0
bad() { echo "$1"; red=1; }
[ "$held" -eq 1 ] || bad "the project holds no placed golangci-lint preset"
[ "$code" -eq 0 ] || bad "gragas check ended $code ($word), not green"
[ "$off" -eq 1 ] || bad "with govet off, gragas check ended $off, not 1 (findings)"
# The screen may break the finding's line at a space, so the output is joined first.
screen=$(printf '%s\n' "$out" | tr -d '\r' | tr '\n' ' ' | tr -s ' ')
grep -q 'go\.general\.1 (golangci-lint govet)' <<<"$screen" || bad "with govet off, gragas check names no go.general.1 (golangci-lint govet)"
[ "$red" -eq 0 ] || exit 1
