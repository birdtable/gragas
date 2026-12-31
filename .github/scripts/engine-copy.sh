#!/usr/bin/env bash
# goreleaser's tool (.goreleaser.yaml): in place of go, it places the binary the engine job built
# for GOOS and GOARCH at the -o path, and compiles nothing. DuckDB needs cgo, which goreleaser is
# not set up for here, so each target's binary is built on a runner of its own (release-build.sh engine) into
# .tools/engine/<os>_<arch>/, and goreleaser only joins the four into the archives (the prebuilt
# builder that would do it is GoReleaser Pro's).
# It refuses what it does not expect: an argument other than build, -trimpath, -buildvcs=false,
# -ldflags=..., -o <path> and ./cmd/gragas; a missing binary; and a binary that is not a cgo
# build of the system it is placed for (go version -m names its GOOS, GOARCH and CGO_ENABLED=1).
# internal/release_workflow_test.go holds this file.
set -euo pipefail

die() {
  echo "engine-copy.sh: $*" >&2
  exit 1
}

[ "${1:-}" = build ] || die "its first argument is build, not '${1:-}'"
shift
out=""
main=""
while [ $# -gt 0 ]; do
  case "$1" in
    -trimpath | -buildvcs=false | -ldflags=*) shift ;;
    -o)
      [ -n "${2:-}" ] || die "-o names no path"
      out=$2
      shift 2
      ;;
    ./cmd/gragas)
      main=$1
      shift
      ;;
    *) die "unexpected argument '$1'" ;;
  esac
done
[ -n "$out" ] || die "no -o path"
[ "$main" = ./cmd/gragas ] || die "the program is not ./cmd/gragas"
goos=${GOOS:?GOOS is not set}
goarch=${GOARCH:?GOARCH is not set}

src="${GRAGAS_ENGINE_DIR:-.tools/engine}/${goos}_${goarch}/gragas"
[ "$goos" = windows ] && src+=".exe"
[ -f "$src" ] || die "$src is not there: the engine job of ${goos}/${goarch} did not build it"
info=$(go version -m "$src")
for want in "GOOS=$goos" "GOARCH=$goarch" "CGO_ENABLED=1"; do
  grep -qx "$(printf '\tbuild\t%s' "$want")" <<<"$info" || die "$src is not built with $want"
done

mkdir -p "$(dirname "$out")"
cp "$src" "$out"
