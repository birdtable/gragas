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
rulebook=9c556d1be8c991656f17a006bec53ab45ae78cc5

sha=$(git rev-parse HEAD)
dir=$(mktemp -d "${RUNNER_TEMP:?}/rulebook.XXXXXX")
# The whole history: the release the try builds asks what the commit shares with origin/main. The repository is public, so no
# credential is offered and none is asked for.
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --no-checkout https://github.com/birdtable/rulebook.git "$dir"
git -C "$dir" checkout --quiet --detach "$rulebook"
got=$(git -C "$dir" rev-parse HEAD)
[ "$got" = "$rulebook" ] || { echo "gate/ci-try-empty.sh: the rulebook is at $got, not $rulebook" >&2; exit 1; }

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
