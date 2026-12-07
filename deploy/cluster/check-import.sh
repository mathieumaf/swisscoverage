#!/usr/bin/env bash
# Checks, from outside, that the daily import loaded what it should. The API
# at the origin it is given must serve:
#
# - the newest snapshot that the archive, swisscoverage-data, held when the
#   last run of the import started, or a newer one;
# - for each operator, the latest workbook of the antenna database that the
#   archive held then (decision 45: by state date, then day received, the
#   same file sent again counted once), or a later one the archive lists
#   now; and no file for an operator the archive held none of.
#
# It also fails when the archive's index held files the import refuses
# without reading them (decision 45): two files in conflict, or dates out
# of order. Each failure names the snapshot, or the operator and the file,
# that is missing: the import failed, did not run, or refused it, or the
# API does not answer. It stays red until what makes the import succeed is
# done: the maintainer settles the conflict in the index, or loads the
# latest file, refused for its rows, with `ingest -allow-drop <sha256>`.
# An older file refused for its rows fails the import, not this check. It
# exits 0 when everything is served, and 1 otherwise. The workflow "Import
# is current" runs it every hour.
#
#   deploy/cluster/check-import.sh [--archive <directory>] <origin of the API>
#
# It reads the archive's indexes on GitHub as they were 10 minutes before
# the last run of the import that started at least 45 minutes ago (GitHub
# caches them for up to five minutes, and an import takes a few), when they
# changed with `gh` (GH_TOKEN, or gh's login), and a page of the API each;
# it writes nothing. With --archive, it reads them instead from a copy of
# the archive's repository, as they are, and takes now as the import's
# time: deploy/kind/check.sh does, with the throwaway archive.
set -euo pipefail

usage="usage: deploy/cluster/check-import.sh [--archive <directory>] <origin of the API>"
archive=""
if [[ "${1:-}" == --archive ]]; then
  archive="${2:?$usage}"
  shift 2
fi
api="${1:?$usage}"
repository=mathieumaf/swisscoverage-data
snapshots_index=ofcom/mobile-stations/snapshots.ndjson
deliveries_index=ofcom/antenna-database/deliveries.ndjson

if [[ -n "$archive" ]]; then
  run="$(jq -n -r 'now | floor | todateiso8601')"
  when="in $archive"
  snapshots="$(cat "$archive/$snapshots_index")"
  deliveries="$(cat "$archive/$deliveries_index")"
  deliveries_now="$deliveries"
else
  # The hours of the import, from the chart: "<minute> <hour>,<hour>... * * *".
  schedule="$(sed -nE 's/^  schedule: "(.*)"$/\1/p' deploy/charts/swisscoverage/values.yaml)"
  if ! [[ "$schedule" =~ ^([0-9]+)\ ([0-9,]+)\ \*\ \*\ \*$ ]]; then
    echo "The import's schedule, \"$schedule\", is not a minute and hours of every day." >&2
    exit 1
  fi
  minute="${BASH_REMATCH[1]}" hours="${BASH_REMATCH[2]}"

  # The last run of the import that started 45 minutes ago or more, at one
  # of its hours of the last three days: by then it has finished.
  run="$(jq -n -r --arg minute "$minute" --arg hours "$hours" '
    (now | floor) as $now | ($now - $now % 86400) as $today
    | [($today, $today - 86400, $today - 2 * 86400) as $day | $hours | split(",")[]
        | $day + (tonumber * 60 + ($minute | tonumber)) * 60 | select(. <= $now - 45 * 60)]
    | max | todateiso8601')"
  when="at the import of $run"
  # The archive's indexes as they were a few minutes before that run:
  # GitHub caches the files the import reads for up to five minutes. An
  # index that did not exist yet lists nothing.
  cutoff="$(jq -n -r --arg run "$run" '$run | fromdateiso8601 - 600 | todateiso8601')"
  # index <path> [<until>]: the index at its last commit before <until>, or
  # now. A failed call fails, rather than passing for an index that lists
  # nothing: set -e does not reach inside $(...).
  index() {
    local commit
    commit="$(gh api "repos/$repository/commits?sha=main&path=$1${2:+&until=$2}&per_page=1" --jq '.[0].sha // ""')" ||
      return 1
    [[ -z "$commit" ]] || curl -sSf --max-time 60 "https://raw.githubusercontent.com/$repository/$commit/$1"
  }
  snapshots="$(index "$snapshots_index" "$cutoff")"
  deliveries="$(index "$deliveries_index" "$cutoff")"
  # The files the archive lists now: a later one than expected may be
  # served, as long as the archive lists it.
  deliveries_now="$(index "$deliveries_index")"
fi

status=0

# The snapshot. Its time to the second, as the index and the API write it
# with different fractions of a second.
expected="$(tail -n 1 <<<"$snapshots" | jq -r .published)"
if ! page="$(curl -sSf --max-time 60 "$api/v1/snapshots?limit=1")"; then
  echo "FAIL: the API at $api does not answer." >&2
  exit 1
fi
served="$(jq -r '.snapshots[0].publishedAt // empty' <<<"$page")"
jq -n -r --arg expected "$expected" --arg served "$served" --arg when "$when" '
  def seconds: sub("\\.[0-9]+"; "") | fromdateiso8601;
  if $served == "" then
    "FAIL: the API serves no snapshot, and the archive held \($expected) \($when).\n" | halt_error(1)
  elif ($served | seconds) >= ($expected | seconds) then
    "The API serves the snapshot published at \($served), and the archive held \($expected) \($when)."
  else
    "FAIL: the API serves the snapshot published at \($served), but the archive held \($expected) \($when): that import did not load it.\n" | halt_error(1)
  end' || status=1

# The workbooks, as the import plans them (backend/cmd/swisscoverage/cellfiles.go).
if ! page="$(curl -sSf --max-time 60 "$api/v1/cells/files?limit=1")"; then
  echo "FAIL: the API at $api does not answer about the antenna database's files." >&2
  exit 1
fi
jq -n -r --arg deliveries "$deliveries" --arg now "$deliveries_now" --arg run "$run" --arg when "$when" \
  --argjson page "$page" '
  def workbooks: split("\n") | map(select(length > 0) | fromjson | select(.content == "cells"));
  def sums: [.sha256, .original.sha256] | unique;
  def shares($a; $b): any(($a | sums)[]; IN(($b | sums)[]));
  def name: "\(.release)/\(.file)";
  def describe: "\(.name) (state of \(.state), received \(.received), SHA-256 \(.sha256))";
  def later($a; $b): [$a.state, $a.received] > [$b.state, $b.received];
  def day: . + "T00:00:00Z" | fromdateiso8601;
  # The first line of the file of each line: lines of one operator and
  # state that share a SHA-256, of the archived copy or of the file as
  # sent, are one file, received on the day of the first.
  def firsts:
    . as $lines | length as $n
    | reduce (range($n) as $i | range($i + 1; $n) as $j | $lines[$i] as $a | $lines[$j] as $b
          | select($a.operator == $b.operator and $a.state == $b.state and shares($a; $b)) | [$i, $j])
        as [$i, $j] ([range($n)];
      .[$i] as $a | .[$j] as $b | ([$a, $b] | min) as $m
      | map(if . == $a or . == $b then $m else . end));
  # Whether the API serves the file whose first line is $f, as the import
  # loads it: the archived copy of any of its lines, received on the day of
  # the first.
  def serves($s; $lines; $first; $f):
    $s.state == $lines[$f].state and $s.received == $lines[$f].received
    and any(range($lines | length); $first[.] == $f and $lines[.].sha256 == $s.sha256);

  if ($page.latestFiles | type) != "array" then
    "FAIL: the API does not list the latest file of each operator.\n" | halt_error(1)
  else . end
  | ($deliveries | workbooks) as $lines
  | ($lines | length) as $n
  | [range($n) as $i | range($i + 1; $n) as $j | [$i, $j]] as $pairs
  | ($lines | firsts) as $first
  | [range($n) | select($first[.] == .)] as $files
  # What the import refuses from the index alone: a SHA-256 under two
  # operators or states; two files of one operator, state and day
  # received; a state after the day received, or a day received more than
  # a day after the import.
  | ([$pairs[] as [$i, $j] | $lines[$i] as $a | $lines[$j] as $b
        | select(($a.operator != $b.operator or $a.state != $b.state) and shares($a; $b))
        | {files: [$first[$i], $first[$j]],
           why: "\($a | name) and \($b | name) have a SHA-256 in common, \([$a | sums[] | select(IN($b | sums[]))] | first), for two operators or states"}]
     + [$files[] as $i | $files[] as $j | select($i < $j) | [$lines[$i], $lines[$j]] as [$a, $b]
          | select($a.operator == $b.operator and $a.state == $b.state and $a.received == $b.received)
          | {files: [$i, $j],
             why: "\($a | name) (SHA-256 \($a.sha256)) and \($b | name) (SHA-256 \($b.sha256)) are two files of the state of \($a.state) of \($a.operator), both received on \($a.received)"}]) as $conflicts
  | [$files[] | $lines[.] as $f
      | if $f.state > $f.received then
          {files: [.], why: "\($f | name) describes the state of \($f.state), after the day it was received, \($f.received)"}
        elif ($f.received | day) > ($run | fromdateiso8601) + 86400 then
          {files: [.], why: "\($f | name) was received on \($f.received), more than a day after the import"}
        else empty end] as $dates
  | [($conflicts + $dates)[].files[]] as $refused
  # The files the archive lists now.
  | ($now | workbooks) as $now_lines
  | ($now_lines | firsts) as $now_first
  | [
      (($conflicts + $dates)[]
        | {ok: false, text: "the archive held files that the import refuses \($when): \(.why). The import loads no such file that is not loaded yet, and fails, until the maintainer settles it in the index."}),
      (("swisscom", "sunrise", "salt") as $operator
      | [$page.latestFiles[] | select(.operator == $operator)] as $entries
      | ($entries | first | .file) as $served
        | ([$files[] | select(IN($refused[]) | not) | select($lines[.].operator == $operator)]
            | max_by($lines[.] | [.state, .received])) as $latest
        | (if $latest == null then null else $lines[$latest] end) as $expected
        | if ($entries | length) != 1 or ($entries[0] | has("file") | not) then
            {ok: false, text: "\($operator): the API does not give its latest file, or none, once."}
          elif $expected == null and $served == null then
            {ok: true, text: "\($operator): the API serves no file, and the archive held none \($when)."}
          elif $expected != null and $served != null and serves($served; $lines; $first; $latest) then
            {ok: true, text: "\($operator): the API serves \($served | describe), the latest file the archive held \($when)."}
          elif $served != null and ($expected == null or later($served; $expected))
              and any(range($now_lines | length); $now_first[.] == . and $now_lines[.].operator == $operator
                and serves($served; $now_lines; $now_first; .)) then
            {ok: true, text: "\($operator): the API serves \($served | describe), \(if $expected == null then "while the archive held no file of \($operator) that the import loads" else "later than the latest file the archive held" end) \($when); the archive lists it now."}
          elif $expected == null then
            {ok: false, text: "\($operator): the API serves \($served | describe), but the archive held no file of \($operator) \($when), and does not list that one now."}
          else
            {ok: false, text: "\($operator): the API serves \(if $served == null then "no file" else $served | describe end), but the archive held \($expected | name) (state of \($expected.state), SHA-256 \($expected.sha256)) \($when): that import did not load it. If the import refused it for its rows, check the file, then run ingest -allow-drop \($expected.sha256)."}
          end)
    ]
  | (.[] | select(.ok) | .text),
    (map(select(.ok | not) | "FAIL: \(.text)\n") | add // empty | halt_error(1))' || status=1

exit "$status"
