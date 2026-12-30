#!/bin/sh
# The night's try of this commit in empty projects runs this (the ci-try-empty target of the Taskfile): the whole check of a new
# project within its speed rows, then a good and some bad states of a TypeScript, a Go and an ast-grep project. The script
# that does it is birdtable/rulebook's, at the one commit named below, and what each row asks is written there. Whoever makes
# a tag reads this try at the commit first; release.yml does not check it.
# It approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone.
#   usage: gate/ci-try-empty.sh
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-try-empty.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

# The one line that names the rulebook the try sets up. It moves with the contract the two share.
rulebook=a5144a06f7b08756811c188a9d579abdb8168964

sha=$(git rev-parse HEAD)
dir=$(mktemp -d "${RUNNER_TEMP:?}/rulebook.XXXXXX")
# The whole history: the release the try builds asks what the commit shares with origin/main. The repository is public, so no
# credential is offered and none is asked for.
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --no-checkout https://github.com/birdtable/rulebook.git "$dir"
git -C "$dir" checkout --quiet --detach "$rulebook"
got=$(git -C "$dir" rev-parse HEAD)
[ "$got" = "$rulebook" ] || { echo "gate/ci-try-empty.sh: the rulebook is at $got, not $rulebook" >&2; exit 1; }

# The release the try builds takes the highest vX.Y.Z tag of this clone for the last one. A tag above the version the
# pinned commit declares was made after the pin: it is dropped, in this throwaway clone alone. Git's list and jq's answer
# are taken on lines of their own, so that a failure of either ends the script.
declared=$(jq -r .version "$dir/rulebook/rulebook.json")
printf '%s\n' "$declared" | grep -qxE '[0-9]+\.[0-9]+\.[0-9]+' ||
  { echo "gate/ci-try-empty.sh: the rulebook's rulebook.json declares no version X.Y.Z: $declared" >&2; exit 1; }
tags=$(git -C "$dir" tag --list 'v*')
for tag in $tags; do
  printf '%s\n' "$tag" | grep -qxE 'v[0-9]+\.[0-9]+\.[0-9]+' || continue
  highest=$(printf '%s\n%s\n' "v$declared" "$tag" | sort -V | tail -n 1)
  [ "$highest" = "v$declared" ] || git -C "$dir" tag -d "$tag"
done
tags=$(git -C "$dir" tag --list 'v*')
last=$(printf '%s\n' "$tags" | grep -xE 'v[0-9]+\.[0-9]+\.[0-9]+' | sort -V | tail -n 1)
[ "$last" = "v$declared" ] ||
  { echo "gate/ci-try-empty.sh: the last release tag of the rulebook is '$last', not v$declared" >&2; exit 1; }

# The rulebook's script starts as it does in the rulebook's own runs: without the Taskfile's Go settings, and without this
# repository's .tools/bin on PATH, so that its Go version and its tools are its own.
unset GOFLAGS GOTOOLCHAIN GOWORK GOPROXY GRAGAS_DEV_RELEASES
tools=$PWD/.tools/bin
path=
set -f
IFS=:
for d in $PATH; do
  [ "$d" = "$tools" ] || path=${path:+$path:}$d
done
unset IFS
PATH=$path
cd "$dir"

# This throwaway branch alone: two more rows, the check of a project that has no CI file. Every project of the rulebook's
# script gets a workflow, so none of its rows is that case. They use its Go and TypeScript projects, after its own rows.
cat >"$dir.rows" <<'ROWS'
step go-no-ci 0 - "Go, good state with no CI file: check's own end code"
step ts-no-ci 0 - "TypeScript, good state with no CI file: check's own end code"

# no_ci <step> <folder>: what check says of a locked tool is printed in the note and does not change the end code.
no_ci() {
	local code red took
	git -C "$2" reset -q --hard base
	git -C "$2" rm -q -r .github
	[ ! -e "$2/.github" ] || { echo "the project still has a .github folder"; return 1; }
	committed "$2" no-ci
	git -C "$2" branch -f base
	judged "$2"
	got "$1" "$code" - "$took ms${red:+; $red}"
}
go_no_ci() { no_ci go-no-ci "$work/go"; }
ts_no_ci() { no_ci ts-no-ci "$work/ts"; }
try_no_ci() (
	set -e
	row go-no-ci go_no_ci
	row ts-no-ci ts_no_ci
)

ROWS
try=.github/ci/gragas-try-empty.sh
awk -v rows="$dir.rows" '
  /^for block in / { while ((getline line <rows) > 0) print line; sub(/ try_page;/, " try_page try_no_ci;") }
  { print }' "$try" >"$dir.try"
grep -q '^for block in .* try_no_ci; do$' "$dir.try" && grep -q '^step go-no-ci ' "$dir.try" ||
  { echo "gate/ci-try-empty.sh: the two rows with no CI file did not get into the rulebook's script" >&2; exit 1; }
# The rulebook's release.sh refuses a clone with a local change, so the script with the rows stays beside the clone and is
# started from inside it: it finds its files by the folder it is started in.
changed=$(git status --porcelain)
[ -z "$changed" ] || { echo "gate/ci-try-empty.sh: the rulebook's clone is changed: $changed" >&2; exit 1; }
exec bash "$dir.try" "$sha"
