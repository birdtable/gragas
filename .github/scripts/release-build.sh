#!/usr/bin/env bash
# The tag's build, in four parts, each one of release.yml's commands to birdtable/ci's go-release:
#   engine    one target's binary, built with cgo on a runner of that system (go-release's engine job,
#             once for the build and once for the rebuild, on TARGET, <os>_<arch>): DuckDB needs cgo and
#             cgo has no cross build, so build and rebuild only join the four binaries into the archives
#             (engine-copy.sh). The flags that make two builds of one commit the same bytes are set here.
#   prebuild  goreleaser, held to its pin; the modules of every system, the one step with the network
#             open, each zip held to go.sum and the unpacked folders to it after (the Taskfile's
#             release-fetch); and the sources held to be plain files, since goreleaser follows a
#             link and ships what it points to.
#   build     the tree held to its commit, then goreleaser, the tag's build with publishing skipped and
#             the module proxy off. go-release
#             runs it twice, in its build and rebuild jobs, each on a runner of its own from a clean
#             checkout, and holds the two checksum files to each other; the rebuild builds with a
#             cold build cache, so the two differ in their cache as well as their runner.
#   check     the build's folder held to its checksum file both ways with the pinned hatch, an
#             archive for each system of SYSTEMS, then gragas-release verify: each archive unpacked,
#             the licence and notices held to the tree's, each binary to the one built, and the
#             host's started behind the network block (supply.release.6).
# hatch is run by go tool at the version tools/go.mod pins, as the hooks run it, and it fetches
# goreleaser held to the sha256 tools.yaml pins. No cache is restored.
# Run from the root of the tag's checkout, with VERSION and TAG set as go-release sets them (below).
# internal/release_workflow_test.go holds this file.
set -euo pipefail

# The Taskfile's CROSS, the systems an archive is built for; the test holds the two the same.
SYSTEMS=linux/amd64,linux/arm64,darwin/arm64,windows/amd64
GOFLAGS=-mod=readonly
GOWORK=off
GOTOOLCHAIN=local
export SYSTEMS GOFLAGS GOWORK GOTOOLCHAIN

# The version, read here and nowhere below, in the two forms go-release gives it. On a tag VERSION is the
# tag itself, v and all: vX.Y.Z or vX.Y.Z-rc.N. A dry run (go-release's dry-run input) has no tag: DRY_RUN
# is set and VERSION is 0.0.0-dry.<sha7>, the version goreleaser's snapshot names its archives with
# (.goreleaser.yaml's snapshot.version_template). Any other form is refused. TAG is what the binary calls
# itself, with one v. go-release may run engine in a container that is not given TAG, so engine alone does
# without one; a TAG that VERSION does not name is refused. go-release also takes a test tag,
# vX.Y.Z-ci-test, and gives VERSION without that ending: gragas builds none, since a pushed tag stays for
# good and long-runs.yml's dry run proves the same build and install with no tag.
: "${VERSION:?VERSION is not set}"
if [ -n "${DRY_RUN:-}" ]; then
  [[ $VERSION =~ ^0\.0\.0-dry\.[0-9a-f]{7}$ ]] || { echo "release-build.sh: a dry run's VERSION is $VERSION, not 0.0.0-dry.<sha7>"; exit 1; }
  TAG="v$VERSION"
else
  [[ $VERSION =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]] || { echo "release-build.sh: a tag's VERSION is $VERSION, not vX.Y.Z or vX.Y.Z-rc.N"; exit 1; }
  case "${TAG:-}" in *-ci-test | *-ci-test.*) echo "release-build.sh: $TAG is a test tag, and gragas builds none: dispatch long-runs.yml, whose dry run builds and installs with no tag"; exit 1 ;; esac
  [ "${1:-}" != engine ] || TAG=${TAG:-$VERSION}
  : "${TAG:?TAG names no tag}"
  [ "$TAG" = "$VERSION" ] || { echo "release-build.sh: TAG is $TAG and VERSION is $VERSION"; exit 1; }
fi

case "${1:-}" in
  engine)
    : "${TARGET:?TARGET names no target}"
    here="$(go env GOOS)_$(go env GOARCH)"
    [ "$TARGET" = "$here" ] || { echo "release-build.sh: $TAG: the engine of $TARGET runs on a runner of $TARGET, not $here"; exit 1; }
    root=$(pwd)
    case "$here" in
      windows_*) root=$(pwd -W 2>/dev/null || pwd) ;;
    esac
    SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
    ZERO_AR_DATE=1
    CGO_ENABLED=1
    CGO_CFLAGS="-O2 -ffile-prefix-map=$root=."
    CGO_CXXFLAGS="-O2 -ffile-prefix-map=$root=."
    export SOURCE_DATE_EPOCH ZERO_AR_DATE CGO_ENABLED CGO_CFLAGS CGO_CXXFLAGS
    # With cgo, Apple's linker takes the timestamps and paths of the objects into the UUID it writes, so two
    # builds of one commit differ. Go writes its own over it only when it has a value, and -buildid= gives it
    # none (Go 1.27.5, cmd/link: main.go:302 and macho_update_uuid.go). So on darwin -B gives one, the same in
    # both builds and another for each release, and Go signs the binary after it.
    uuid=""
    case "$here" in
      linux_*) ext="-Wl,--build-id=none"; ldd --version | sed -n 1p ;; # sed reads it all: head leaves early, and pipefail reds ldd's SIGPIPE
      darwin_*)
        ext=""
        id=$(printf '%s' "$TAG $(git rev-parse HEAD) $here" | shasum -a 256)
        uuid="-B 0x${id:0:32}"
        ;;
      windows_*) ext="-Wl,--no-insert-timestamp" ;;
    esac
    out=".tools/engine/$here/gragas$(go env GOEXE)"
    go build -trimpath -buildvcs=false \
      -ldflags "-buildid= $uuid -X main.version=$TAG -X main.commit=$(git rev-parse --short=7 HEAD) -extldflags '$ext'" \
      -o "$out" ./cmd/gragas
    # Started once, on its own system: a binary the system will not load is red here, on a dry run as on
    # a tag, before anything is archived or published.
    "$out" version
    ;;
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
    # goreleaser refuses a tag's tree with a file changed or added, and reads no snapshot's, so both are held
    # here: what a tag would be refused for is red in the dry run first.
    dirty=$(git status --porcelain)
    [ -z "$dirty" ] || { echo "release-build.sh: the tree is not its commit's before the build:"; echo "$dirty"; exit 1; }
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
    go run -trimpath ./cmd/gragas-release verify -C . -dist dist -tag "$TAG" -systems "$SYSTEMS" -engine .tools/engine -record "$RUNNER_TEMP/unpack.json"
    ;;
  *)
    echo "release-build.sh: engine, prebuild, build or check, not '${1:-}'"
    exit 2
    ;;
esac
