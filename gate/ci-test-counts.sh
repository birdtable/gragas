#!/bin/bash
# Counts the passed, failed and skipped tests of one shard of go test, prints each failed or skipped
# test's own output, and is red on any failure and on any skip but one: a skip whose reason, the last
# line the test logged, ends "on <system> alone" or "on <system>, <system> and <system> alone"
# (Linux, macOS, Windows or FreeBSD) and names no system that is the runner's. Any other test that
# skips on a runner proves nothing there. No test is left out by -skip.
#
# It is the counts step of the old test workflow, moved here as it was for the interim shard tasks
# (Taskfile.yml's ci-test), which it serves until the shared workflow's unit and race jobs hold them.
#
# usage: ci-test-counts.sh DIR SHARD
#   DIR holds go-test.json, and go-test-mounts.json and go-test-race.json where those runs were made.
#   The environment says how each ended: TEST_OUTCOME, MOUNTS_OUTCOME and RACE_OUTCOME, each success
#   or failure (empty for a run not made); RACE is true where the race run is wanted.
set -u
dir=$1
SHARD=$2
TEST_OUTCOME=${TEST_OUTCOME:-success}
MOUNTS_OUTCOME=${MOUNTS_OUTCOME:-}
RACE_OUTCOME=${RACE_OUTCOME:-}
RACE=${RACE:-true}
case "$(uname -s)" in
  Linux) RUNNER_OS=Linux ;;
  Darwin) RUNNER_OS=macOS ;;
  *) RUNNER_OS=Windows ;;
esac
events="$dir/go-test.json"
mounts="$dir/go-test-mounts.json"
if [ -s "$mounts" ]; then
  merged="$dir/go-test-merged.json"
  jq -R -c -n --slurpfile ns "$mounts" '($ns | map(select(.Test != null and .Action == "pass") | .Package + " " + .Test)) as $ran
    | inputs | fromjson?
    | select((.Test != null and .Action == "skip" and ((.Package + " " + .Test) as $k | any($ran[]; . == $k))) | not)' "$events" > "$merged"
  cat "$mounts" >> "$merged"
  events="$merged"
fi
count() { jq -R -n --arg a "$1" '[inputs | fromjson? | select(.Test != null and .Action == $a)] | length' "$events" | tr -d '\r'; }
passed=$(count pass)
# Any failed test, and a package that failed with none of its own, is red. A go test that
# failed with no red at all, as one that wrote no events, is red too.
failed=$(count fail)
if [ "$TEST_OUTCOME" != success ] && [ "$failed" -eq 0 ]; then
  failed=1
fi
skipped=$(count skip)
elsewhere=$(jq -R -n --arg os "$RUNNER_OS" '[inputs | fromjson? | select(.Test != null)] as $e
  | ($e | map(select(.Action == "output" and (.Output | test("_test\\.go:[0-9]+: "))))
    | group_by(.Package + " " + .Test) | map(last)
    | map(select(.Output | [capture("\\bon (?<l>(?:Linux|macOS|Windows|FreeBSD)(?:(?:, and |, | and )(?:Linux|macOS|Windows|FreeBSD))*) alone\\s*$")] | any(.l | [scan("Linux|macOS|Windows|FreeBSD")] | all(. != $os))))
    | map(.Package + " " + .Test)) as $ok
  | [$e[] | select(.Action == "skip") | select((.Package + " " + .Test) as $k | any($ok[]; . == $k))] | length' "$events" | tr -d '\r')
jq -R -n -r '[inputs | fromjson? | select(.Test != null)] as $e
  | ($e | map(select(.Action == "fail" or .Action == "skip") | .Package + " " + .Test)) as $bad
  | $e[] | select(.Action == "output") | select((.Package + " " + .Test) as $k | any($bad[]; . == $k)) | .Output' "$events" | tr -d '\r'
# A package that failed with no failed test, as one past its time limit, says why only in
# output that names no test or a test that never ended: print the head of its panic, which
# names the tests still running, and the end of all it wrote, which the panic's goroutines
# can push the head out of.
ended() {
  jq -R -n -r --arg p "$2" 'inputs | fromjson? | select(.Package == $p and .Action == "output") | .Output' "$1" | tr -d '\r' > "$dir/ended.txt"
  awk '/^panic: / { on = 1 } on && n < 40 { print; n++ }' "$dir/ended.txt"
  echo "... the end of what $2 wrote:"
  tail -n 60 "$dir/ended.txt"
}
for pkg in $(jq -R -n -r 'inputs | fromjson? | select(.Test == null and .Action == "fail") | .Package' "$events" | tr -d '\r' | sort -u); do
  echo "FAIL $pkg"
  ended "$events" "$pkg"
done
line="tests ($SHARD): $passed passed, $failed failed, $skipped skipped, $elsewhere of them for another system"
# The race run, on the race shard of every run but a builder's pull request (RACE): its failures
# are printed and counted as the plain run's. Its skips are the plain run's own tests, judged there.
race="$dir/go-test-race.json"
race_red=0
if [ "$RUNNER_OS" = Linux ] && [ "$SHARD" != race ]; then
  line="$line; the race run is the race job's"
elif [ "$RUNNER_OS" = Linux ] && [ "$RACE" != true ]; then
  line="$line; no race run on a builder's pull request"
elif [ "$RUNNER_OS" = Linux ]; then
  race_failed=0
  if [ -s "$race" ]; then
    race_passed=$(jq -R -n '[inputs | fromjson? | select(.Test != null and .Action == "pass")] | length' "$race" | tr -d '\r')
    race_failed=$(jq -R -n '[inputs | fromjson? | select(.Test != null and .Action == "fail")] | length' "$race" | tr -d '\r')
    jq -R -n -r '[inputs | fromjson?] as $e
      | ($e | map(select(.Test != null and .Action == "fail") | .Package + " " + .Test)) as $bad
      | $e[] | select(.Action == "output" and .Test != null) | select((.Package + " " + .Test) as $k | any($bad[]; . == $k)) | .Output' "$race" | tr -d '\r'
    for pkg in $(jq -R -n -r 'inputs | fromjson? | select(.Test == null and .Action == "fail") | .Package' "$race" | tr -d '\r' | sort -u); do
      echo "FAIL $pkg (race)"
      ended "$race" "$pkg"
    done
    line="$line; under -race: $race_passed passed, $race_failed failed"
  else
    line="$line; the race run wrote nothing"
  fi
  if [ "$RACE_OUTCOME" != success ] || [ "$race_failed" -ne 0 ]; then
    race_red=1
  fi
fi
echo "$line"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  echo "$line" >> "$GITHUB_STEP_SUMMARY"
fi
if [ "$MOUNTS_OUTCOME" = failure ] || [ "$failed" -ne 0 ] || [ "$skipped" -ne "$elsewhere" ] || [ "$passed" -eq 0 ] || [ "$race_red" -ne 0 ]; then
  exit 1
fi
