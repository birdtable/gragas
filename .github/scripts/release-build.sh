#!/usr/bin/env bash
# The tag's build, in four parts, each one of release.yml's commands to birdtable/ci's go-release:
#   engine    one target's binary, built with cgo (go-release's engine job, on TARGET, <os>_<arch>): DuckDB
#             needs cgo, so build and rebuild only join the four binaries into the archives
#             (engine-copy.sh). Each is built on a runner of its own system, but windows_amd64, which is
#             built on a linux_amd64 one with go-release's MinGW. The flags that make two builds of one
#             commit the same bytes are set here. The explorer's copy the binary embeds is built here first.
#             A binary built on its own system is started, and one that does not say it holds a marked copy
#             is refused; the Windows one, which Linux cannot start, is read for the copy's manifest.
#   prebuild  goreleaser, held to its pin; the modules of every system, the one step of the archives' build
#             with the network open, each zip held to go.sum and the unpacked folders to it after (the Taskfile's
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
    # here is the runner's system, and says what is built to run on the way; TARGET says what is built to ship.
    # One pair may differ: go-release gives a windows_amd64 row on Linux MinGW's compilers and the flags for them.
    build_env=(env)
    if [ "$TARGET" != "$here" ]; then
      [ "$TARGET $here" = "windows_amd64 linux_amd64" ] || { echo "release-build.sh: $TAG: the engine of $TARGET runs on a runner of $TARGET, not $here"; exit 1; }
      : "${CC_FOR_TARGET:?names no C compiler for windows_amd64}" "${CXX_FOR_TARGET:?names no C++ compiler for windows_amd64}"
      # Set on the one go build, never exported: Linux's linker refuses a flag that is for Windows alone.
      build_env+=(GOOS=windows GOARCH=amd64 "CC=$CC_FOR_TARGET" "CXX=$CXX_FOR_TARGET" "CGO_LDFLAGS=${CGO_LDFLAGS_FOR_TARGET?is not set}")
    fi
    root=$(pwd)
    case "$here" in
      windows_*) root=$(pwd -W 2>/dev/null || pwd) ;;
      # go-release's engine container has its HOME on another filesystem than the checkout, so pnpm would
      # put its store at the checkout's root, and the tree would not be its commit's.
      linux_*) export pnpm_config_store_dir="$HOME/.pnpm-store" ;;
    esac
    # The explorer's copy, which go build embeds. What needs the network comes first: node and pnpm at
    # tools.yaml's pins, this system's modules, the two programs that run the build, and the explorer's
    # packages, frozen to their lock with no lifecycle script. The copy and go build then run with the
    # module proxy off.
    exe=$(go env GOEXE)
    go tool -modfile=tools/go.mod hatch tools fetch --pins tools.yaml --bin .tools/bin --platform "$(go env GOOS)/$(go env GOARCH)" node pnpm
    go mod download
    go build -C tools/task -o "../../.tools/bin/task$exe" github.com/go-task/task/v3/cmd/task
    go build -trimpath -o ".tools/bin/gragas-dev$exe" ./cmd/gragas-dev
    ".tools/bin/gragas-dev$exe" pnpm -C explorer --tools "$root/.tools/bin" -- install --frozen-lockfile --ignore-scripts
    export GOPROXY=off
    ".tools/bin/task$exe" explorer-copy EXPLORER_COPY_VERSION="$TAG"
    # A marked copy says only that it has a manifest, so the manifest's version is held to the tag here.
    manifest=internal/host/assets/explorer-copy/manifest.json
    grep -qxF "  \"version\": \"$TAG\"," "$manifest" || { echo "release-build.sh: $TAG: the explorer's copy is not of $TAG: $manifest says$(grep -m1 '"version"' "$manifest")"; exit 1; }
    # The page refuses rows of another version than its own, so each packaging's scripts are read for the tag.
    for p in standalone embed element; do
      grep -rqF --include='*.js' -- "$TAG" "internal/host/assets/explorer-copy/$p" || { echo "release-build.sh: $TAG: no script of the explorer's $p page holds $TAG"; exit 1; }
    done
    # The build steps ran over this tree and the module cache, and both are writable. Held before go build:
    # the tree is its commit's, and the modules are go.sum's.
    dirty=$(git status --porcelain)
    [ -z "$dirty" ] || { echo "release-build.sh: the tree is not its commit's before go build:"; echo "$dirty"; exit 1; }
    go mod verify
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
    case "$TARGET" in
      linux_*) ext="-Wl,--build-id=none"; ldd --version | sed -n 1p ;; # sed reads it all: head leaves early, and pipefail reds ldd's SIGPIPE
      darwin_*)
        ext=""
        id=$(printf '%s' "$TAG $(git rev-parse HEAD) $here" | shasum -a 256)
        uuid="-B 0x${id:0:32}"
        ;;
      # -static: go-release is red on a MinGW DLL that is not beside the program.
      windows_*) ext="-static -Wl,--no-insert-timestamp" ;;
    esac
    out=".tools/engine/$TARGET/gragas"
    case "$TARGET" in windows_*) out+=".exe" ;; esac
    "${build_env[@]}" go build -trimpath -buildvcs=false \
      -ldflags "-buildid= $uuid -X main.version=$TAG -X main.commit=$(git rev-parse --short=7 HEAD) -extldflags '$ext'" \
      -o "$out" ./cmd/gragas
    if [ "$TARGET" = "$here" ]; then
      # Started once, on its own system: a binary the system will not load is red here, on a dry run as on
      # a tag, before anything is archived or published.
      "$out" version
      # The placeholder page is in every binary, so what the program says of itself is what is held.
      said=$("$out" version --json)
      case "$said" in
        *'"explorer": "marked"'*) ;;
        *) echo "release-build.sh: $TAG: the binary of $here does not say it holds a marked explorer: $said"; exit 1 ;;
      esac
    else
      # Not started here: go-release's dry run starts it on Windows, and a tag does not. go build embeds the
      # manifest byte for byte, so its line with the tag is looked for in the file.
      LC_ALL=C grep -qaxF "  \"version\": \"$TAG\"," "$out" || { echo "release-build.sh: $TAG: the binary of $TARGET does not hold the manifest of the explorer's copy of $TAG"; exit 1; }
    fi
    ;;
  prebuild)
    go tool -modfile=tools/go.mod hatch tools fetch --pins tools.yaml --bin .tools/bin --platform "$(go env GOOS)/$(go env GOARCH)" goreleaser
    go tool -modfile=tools/go.mod hatch tools fetch --pins tools.yaml --bin .tools/bin --platform "$(go env GOOS)/$(go env GOARCH)" cyclonedx-gomod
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
    # goreleaser's sboms runs this cyclonedx-gomod, as prebuild fetched it
    export GRAGAS_CYCLONEDX="$PWD/.tools/bin/cyclonedx-gomod"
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
      archive="gragas_${v}_${s%/*}_${s#*/}.tar.gz"
      names+=("$archive" "$archive.cdx.json")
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
