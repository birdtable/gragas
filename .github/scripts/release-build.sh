#!/usr/bin/env bash
# The tag's build, in three parts, each one of release.yml's commands to birdtable/ci's go-release:
#   prebuild  goreleaser, held to its pin; the modules of every system, the one step with the network
#             open, each zip held to go.sum and the unpacked folders to it after (the Taskfile's
#             release-fetch); and the sources held to be plain files, since goreleaser follows a
#             link and ships what it points to.
#   build     goreleaser, the tag's build with publishing skipped and the module proxy off. go-release
#             runs it twice, in its build and rebuild jobs, each on a runner of its own from a clean
#             checkout, and holds the two checksum files to each other; the rebuild builds with a
#             cold build cache, so the two differ in their cache as well as their runner.
#   check     the build's folder held to its checksum file both ways with the pinned hatch, an
#             archive for each system of SYSTEMS, then gragas-release verify: each archive unpacked,
#             the licence and notices held to the tree's, each binary to the one built, and the
#             host's started behind the network block (supply.release.6).
# hatch is run by go tool at the version tools/go.mod pins, as the hooks run it, and it fetches
# goreleaser held to the sha256 tools.yaml pins. No cache is restored.
# Run from the root of the tag's checkout, with TAG (the v* tag) set, as go-release sets it.
# internal/release_workflow_test.go holds this file.
set -euo pipefail

# The Taskfile's CROSS, the systems an archive is built for; the test holds the two the same.
SYSTEMS=linux/amd64,linux/arm64,darwin/arm64,windows/amd64,freebsd/amd64
GOFLAGS=-mod=readonly
GOWORK=off
GOTOOLCHAIN=local
export SYSTEMS GOFLAGS GOWORK GOTOOLCHAIN

# A dry run (go-release's dry-run input) has no tag: DRY_RUN is set and VERSION is 0.0.0-dry.<sha7>, the
# version goreleaser's snapshot names its archives with (.goreleaser.yaml's snapshot.version_template).
if [ -n "${DRY_RUN:-}" ]; then
  TAG="v${VERSION:?a dry run names no VERSION}"
else
  : "${TAG:?TAG names no tag}"
fi

case "${1:-}" in
  prebuild)
    go tool -modfile=tools/go.mod hatch tools fetch --pins tools.yaml --bin .tools/bin --platform "$(go env GOOS)/$(go env GOARCH)" goreleaser
    for s in ${SYSTEMS//,/ }; do
      GOOS=${s%/*} GOARCH=${s#*/} go mod download
    done
    go mod verify
    go run -trimpath ./cmd/gragas-release sources -C .
    ;;
  build)
    # go-release's rebuild job: a build cache of its own, empty.
    if [ "${GITHUB_JOB:-}" = rebuild ]; then
      GOCACHE="$RUNNER_TEMP/cache-rebuild"
      export GOCACHE
    fi
    if [ -n "${DRY_RUN:-}" ]; then
      GOPROXY=off ./.tools/bin/goreleaser release --snapshot --clean --skip=publish
    else
      GOPROXY=off GORELEASER_CURRENT_TAG="$TAG" ./.tools/bin/goreleaser release --clean --skip=publish
    fi
    ;;
  check)
    v=${TAG#v}
    names=()
    for s in ${SYSTEMS//,/ }; do
      names+=("gragas_${v}_${s%/*}_${s#*/}.tar.gz")
    done
    go tool -modfile=tools/go.mod hatch release check --dist dist --wrapped "${names[@]}"
    sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
    go run -trimpath ./cmd/gragas-release verify -C . -dist dist -tag "$TAG" -systems "$SYSTEMS" -record "$RUNNER_TEMP/unpack.json"
    ;;
  *)
    echo "release-build.sh: prebuild, build or check, not '${1:-}'"
    exit 2
    ;;
esac
