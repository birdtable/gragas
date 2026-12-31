#!/bin/sh
# The night's try of this commit in empty projects runs this (the ci-try-empty target of the Taskfile): the whole check of a new
# project within its speed rows, then a good and some bad states of a TypeScript, a Go and an ast-grep project. The script
# that does it is birdtable/rulebook's, at the one commit named below, and what each row asks is written there. release.yml
# checks this try through nightly-jobs: a tag fails unless it passed in the newest full night on main.
# It approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone.
#   usage: gate/ci-try-empty.sh
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-try-empty.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

# The one line that names the rulebook the try sets up. It moves with the contract the two share.
rulebook=b7cf0fdfb6b6c8c08729611cb950ce8694d4a742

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
exec bash .github/ci/gragas-try-empty.sh "$sha"
