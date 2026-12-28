#!/bin/sh
# Times three whole checks of a new project, on a GitHub-hosted runner alone, since it approves plugins.
#   usage: gate/ci-measure.sh
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-measure.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

# The one line that names the rulebook the try sets up. It moves with the contract the two share.
rulebook=08df3e606fafd41daad8d165039df60d01c98cf0

sha=$(git rev-parse HEAD)
dir=$(mktemp -d "${RUNNER_TEMP:?}/rulebook.XXXXXX")
# The whole history: the release the try builds asks what the commit shares with origin/main. The repository is public, so no
# credential is offered and none is asked for.
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --no-checkout https://github.com/birdtable/rulebook.git "$dir"
git -C "$dir" checkout --quiet --detach "$rulebook"
got=$(git -C "$dir" rev-parse HEAD)
[ "$got" = "$rulebook" ] || { echo "gate/ci-measure.sh: the rulebook is at $got, not $rulebook" >&2; exit 1; }

# The release the try builds takes the highest vX.Y.Z tag of this clone for the last one. A tag above the version the
# pinned commit declares was made after the pin: it is dropped, in this throwaway clone alone. Git's list and jq's answer
# are taken on lines of their own, so that a failure of either ends the script.
declared=$(jq -r .version "$dir/rulebook/rulebook.json")
printf '%s\n' "$declared" | grep -qxE '[0-9]+\.[0-9]+\.[0-9]+' ||
  { echo "gate/ci-measure.sh: the rulebook's rulebook.json declares no version X.Y.Z: $declared" >&2; exit 1; }
tags=$(git -C "$dir" tag --list 'v*')
for tag in $tags; do
  printf '%s\n' "$tag" | grep -qxE 'v[0-9]+\.[0-9]+\.[0-9]+' || continue
  highest=$(printf '%s\n%s\n' "v$declared" "$tag" | sort -V | tail -n 1)
  [ "$highest" = "v$declared" ] || git -C "$dir" tag -d "$tag"
done
tags=$(git -C "$dir" tag --list 'v*')
last=$(printf '%s\n' "$tags" | grep -xE 'v[0-9]+\.[0-9]+\.[0-9]+' | sort -V | tail -n 1)
[ "$last" = "v$declared" ] ||
  { echo "gate/ci-measure.sh: the last release tag of the rulebook is '$last', not v$declared" >&2; exit 1; }

# A sandbox of gragas starts only where an unprivileged user namespace is allowed.
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
unset GOFLAGS GOTOOLCHAIN GOWORK GOPROXY GRAGAS_DEV_RELEASES
here=$PWD
cp "$here/gate/measure-inner.sh" "$dir/.github/ci/measure-inner.sh"
# The try sets up only a checkout with no local change.
echo .github/ci/measure-inner.sh >>"$dir/.git/info/exclude"
cd "$dir"
exec bash .github/ci/measure-inner.sh "$sha"
