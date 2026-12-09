#!/usr/bin/env bash
# A fake gh for the nightly read's test: it answers an API path from the fixture's
# files in $FIXTURES and applies the --jq filter with jq, as gh does.
set -eu
path=$2
filter=${4:-.}
case "$path" in
  *runs?event=schedule*) file=schedule.json ;;
  *runs?event=workflow_dispatch*) file=dispatch.json ;;
  *runs?event=*) echo "an event the read must not ask for: $path" >&2; exit 1 ;;
  */jobs\?*) file=jobs.json ;;
  */actions/runs/*) file=run.json ;;
  */contents/*) f=${path#*contents/}; ref=${f#*ref=}; f=${f%%\?*}
    file="blob-$(printf %s "$f-$ref" | tr '/' '_')"
    [ -f "$FIXTURES/$file" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; } ;;
  *) echo "unexpected path $path" >&2; exit 1 ;;
esac
jq -r "$filter" "$FIXTURES/$file"
