#!/bin/sh
# Times whole checks of a new project with the released eslint plugin of one version, on a GitHub-hosted runner alone,
# since it approves plugins.
#   usage: gate/ci-measure.sh 5.1.1|5.1.2
set -eu

# eslint 5.1.1 is what the rulebook pins. 5.1.2 is put in its place below, in the throwaway clone alone.
eslint=${1:?give 5.1.1 or 5.1.2}
case $eslint in 5.1.1 | 5.1.2) ;; *) echo "gate/ci-measure.sh: eslint is 5.1.1 or 5.1.2, not $eslint" >&2; exit 1 ;; esac

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-measure.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

# The one line that names the rulebook the try sets up. It moves with the contract the two share.
rulebook=e062bf1f131022298de753bf6d703b46b799ae9c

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

if [ "$eslint" = 5.1.2 ]; then
  released=$(mktemp -d "${RUNNER_TEMP:?}/eslint.XXXXXX")
  GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --depth 1 --branch eslint/v5.1.2 \
    https://github.com/birdtable/gragas-plugins.git "$released"
  [ "$(git -C "$released" rev-parse refs/tags/eslint/v5.1.2)" = cfdf2fd886ef9027ce4066a9d4cdaa54006d810e ]
  [ "$(git -C "$released" rev-parse HEAD)" = b9730b2f8ee4f976bc741dcc995936860bdfbb3f ]
  digest=sha256:b76b72733ade98a4c8c22af44bfaae6e7ebf247eef2d6b2f7cade0aae0e0ba3f
  cp -R "$released/plugins/eslint/5.1.2" "$dir/plugins/eslint/5.1.2"
  git -C "$dir" rm -r --quiet plugins/eslint/5.1.1
  jq --arg d "$digest" '(.plugins[] | select(.name == "eslint")) |= (.version = "5.1.2" | .digest = $d)' \
    "$dir/plugins/lock.json" >"$dir/lock.new"
  mv "$dir/lock.new" "$dir/plugins/lock.json"
  sed -i -E "s#^  eslint@5\.1\.1: .*#  eslint@5.1.2: {tag: eslint/v5.1.2, object: cfdf2fd886ef9027ce4066a9d4cdaa54006d810e, commit: b9730b2f8ee4f976bc741dcc995936860bdfbb3f, digest: \"$digest\"}#" \
    "$dir/tools.yaml"
  grep -q '^  eslint@5\.1\.2: ' "$dir/tools.yaml"
  # The release checks hold one fixed sum of each plugin's two shipped files, and name its folder by version.
  two=sha256:39fc33ca1b2fe251f23de9319c366b41efccfcb1bdaaab9f64283435e8450eae
  sed -i -E "s#^eslint@5\.1\.1 sha256:[0-9a-f]{64}\$#eslint@5.1.2 $two#" "$dir/.github/ci/release-checks-test.sh"
  grep -q "^eslint@5\.1\.2 $two\$" "$dir/.github/ci/release-checks-test.sh"
  git -C "$dir" add plugins tools.yaml .github/ci/release-checks-test.sh
  git -C "$dir" -c user.name=measure -c user.email=measure@example.invalid commit --quiet -m "trial: eslint 5.1.2"
fi

# A sandbox of gragas starts only where an unprivileged user namespace is allowed.
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
unset GOFLAGS GOTOOLCHAIN GOWORK GOPROXY GRAGAS_DEV_RELEASES
here=$PWD
cp "$here/gate/measure-inner.sh" "$dir/.github/ci/measure-inner.sh"
# The try sets up only a checkout with no local change.
echo .github/ci/measure-inner.sh >>"$dir/.git/info/exclude"
cd "$dir"
ESLINT_VERSION=$eslint exec bash .github/ci/measure-inner.sh "$sha"
