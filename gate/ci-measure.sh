#!/bin/sh
# Times three whole checks of a new project, on a GitHub-hosted runner alone, since it approves plugins.
#   usage: gate/ci-measure.sh
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-measure.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

# The one line that names the rulebook the try sets up. It moves with the contract the two share.
rulebook=e5317af153d9e41eed92e2bd889ba6eb8d9a13c9

sha=$(git rev-parse HEAD)
dir=$(mktemp -d "${RUNNER_TEMP:?}/rulebook.XXXXXX")
# The whole history: the release the try builds asks what the commit shares with origin/main. The repository is public, so no
# credential is offered and none is asked for.
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --no-checkout https://github.com/birdtable/rulebook.git "$dir"
git -C "$dir" checkout --quiet --detach "$rulebook"
got=$(git -C "$dir" rev-parse HEAD)
[ "$got" = "$rulebook" ] || { echo "gate/ci-measure.sh: the rulebook is at $got, not $rulebook" >&2; exit 1; }

unset GOFLAGS GOTOOLCHAIN GOWORK GOPROXY GRAGAS_DEV_RELEASES
here=$PWD
cp "$here/gate/measure-inner.sh" "$dir/.github/ci/measure-inner.sh"
# The try sets up only a checkout with no local change.
echo .github/ci/measure-inner.sh >>"$dir/.git/info/exclude"
cd "$dir"
exec bash .github/ci/measure-inner.sh "$sha"
