#!/bin/sh
# The trial's measures (.github/workflows/trial-cache.yml), never merged.
#   usage: gate/trial-cache.sh parts|mark|share N|used
set -eu
mod=$(go env GOMODCACHE)
build=$(go env GOCACHE)
built=$(go env GOPATH)/setup-go-lib
mark=$RUNNER_TEMP/trial-mark

sizes() {
  for d in "$mod" "$mod/cache/download" "$build" "$built" "$PWD/.tools/bin"; do
    [ -d "$d" ] && du -sm "$d"
  done
}

case $1 in
parts)
  sizes
  for d in "$mod" "$build" "$built"; do
    [ -d "$d" ] && echo "packed $d $(tar -C "$d" -cf - . | zstd -T0 -q | wc -c)"
  done
  touch "$mark"
  ;;
mark)
  sizes
  touch "$mark"
  ;;
share)
  start=$(date +%s)
  if [ "$2" = 1 ]; then
    go test -count=1 -timeout 20m -run 'TestTheGeneratedCopyBuildsVetsLintsAndFailsItsStubs' ./cmd/gragas-new
  else
    # Every package and its tests, compiled and not run: the most a share can have to build.
    go test -count=1 -timeout 20m -run '^$' ./...
  fi
  echo "share $2 test seconds $(($(date +%s) - start))"
  ;;
used)
  sizes
  # Go sets a used entry's time anew where it is over an hour old, and a restored entry keeps main's.
  echo "build cache used or written, MB: $(find "$build" -type f -newer "$mark" -printf '%s\n' | awk '{s+=$1} END {print int(s/1048576)}')"
  echo "build cache older and untouched, MB: $(find "$build" -type f ! -newer "$mark" -printf '%s\n' | awk '{s+=$1} END {print int(s/1048576)}')"
  echo "modules the packages and tests import, MB: $(go list -deps -test -f '{{with .Module}}{{.Dir}}{{end}}' ./... | sort -u | grep "^$mod" | xargs du -sm | awk '{s+=$1} END {print s}')"
  ;;
esac
