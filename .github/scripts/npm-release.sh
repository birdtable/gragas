#!/usr/bin/env bash
# The tag's npm packages, in two parts that release.yml's npm job has birdtable/ci's npm-release.yml call:
#   pack     installs the explorer, builds the four packages other code imports and writes their
#            archives, each with the release's versions, to $RUNNER_TEMP/npm-archives
#            (explorer/scripts/npm-pack.ts). It needs no credential to publish with.
#   publish  publishes those archives (explorer/scripts/npm-publish.ts). Its job needs id-token:
#            write, which npm trades for the right to publish, so it installs no package and builds
#            nothing: it fetches the pinned node and npm alone, by the part below.
#   tools    <folder> <os>/<arch>: the node of tools.yaml's row, held to its sha256, and the npm of
#            tools/.node, held to the lockfile's sha512, unpacked into the folder's node and npm.
# Run from the root of the tag's checkout. internal/release_workflow_test.go holds this file.
set -euo pipefail

die() {
  echo "npm-release.sh: $*" >&2
  exit 1
}

# node_pin <os>/<arch> <key>: url or archive, the archive's digest, of tools.yaml's node row.
node_pin() {
  awk -v sys="$1:" -v key="$2:" '
    $1 == "-" && $2 == "id:" { node = $3 == "node" }
    node && /^      [^ ]+:$/ { here = $1 == sys }
    node && here && $1 == key { print $2 }' tools.yaml
}

tools() {
  local dir=$1 system=$2 url sha version integrity got
  url=$(node_pin "$system" url)
  sha=$(node_pin "$system" archive)
  [ -n "$url" ] && [ -n "$sha" ] || die "tools.yaml pins no node for $system"
  version=$(sed -n 's/^ *"npm": "\([^"]*\)",\{0,1\}$/\1/p' tools/.node/package.json)
  [ -n "$version" ] || die "tools/.node/package.json pins no npm"
  integrity=$(awk -v row="  npm@$version:" '$0 == row { found = 1; next } found { print; exit }' tools/.node/pnpm-lock.yaml |
    sed -n 's/.*integrity: sha512-\([^}]*\)}.*/\1/p')
  [ -n "$integrity" ] || die "tools/.node/pnpm-lock.yaml holds no digest of npm $version"
  mkdir -p "$dir/node" "$dir/npm"
  curl -fsSL --proto '=https' -o "$dir/node.tar.gz" "$url"
  # sha256sum where there is one, as not every runner's bash finds shasum. The archive is read from
  # stdin, so the sum's line names no file, and the sum is the line's leading hex digits.
  if command -v sha256sum >/dev/null; then
    got=$(sha256sum <"$dir/node.tar.gz")
  else
    got=$(shasum -a 256 <"$dir/node.tar.gz")
  fi
  got=${got%%[!0-9a-f]*}
  [ -n "$got" ] && [ "$got" = "$sha" ] || die "the node archive is not the one tools.yaml pins"
  curl -fsSL --proto '=https' -o "$dir/npm.tgz" "https://registry.npmjs.org/npm/-/npm-$version.tgz"
  got=$(openssl dgst -sha512 -binary "$dir/npm.tgz" | openssl base64 -A)
  [ "$got" = "$integrity" ] || die "the npm $version archive is not the one tools/.node/pnpm-lock.yaml holds"
  tar -xzf "$dir/node.tar.gz" -C "$dir/node" --strip-components=1
  tar -xzf "$dir/npm.tgz" -C "$dir/npm" --strip-components=1
}

case "${1:-}" in
  pack)
    export GOFLAGS=-mod=readonly GOWORK=off GOTOOLCHAIN=local
    root=$PWD
    platform="$(go env GOOS)/$(go env GOARCH)"
    go tool -modfile=tools/go.mod hatch tools fetch --pins tools.yaml --bin .tools/bin --platform "$platform" node pnpm
    go build -trimpath -o .tools/bin/gragas-dev ./cmd/gragas-dev
    .tools/bin/gragas-dev pnpm -C explorer --tools "$root/.tools/bin" -- install --frozen-lockfile --ignore-scripts
    .tools/bin/gragas-dev pnpm -C explorer --tools "$root/.tools/bin" --program node -- \
      scripts/npm-pack.ts --tag "$GITHUB_REF_NAME" --out "$RUNNER_TEMP/npm-archives"
    ;;
  publish)
    tools "$RUNNER_TEMP/npm-tools" linux/amd64
    "$RUNNER_TEMP/npm-tools/node/bin/node" explorer/scripts/npm-publish.ts \
      --in "$RUNNER_TEMP/npm-archives" --npm "$RUNNER_TEMP/npm-tools/npm/bin/npm-cli.js"
    ;;
  tools)
    [ $# -eq 3 ] || die "tools takes a folder and an <os>/<arch>"
    tools "$2" "$3"
    ;;
  *) die "usage: npm-release.sh pack|publish|tools <folder> <os>/<arch>" ;;
esac
