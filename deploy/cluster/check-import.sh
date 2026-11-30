#!/usr/bin/env bash
# Checks, from outside, that the daily import loaded what it should: the
# API at the origin it is given serves the newest snapshot that the
# archive, swisscoverage-data, held when the last run of the import
# started. It exits 0 when it does, and 1 otherwise, saying which snapshot
# is missing: the import failed, did not run, or refused a snapshot, or the
# API does not answer. The workflow "Import is current" runs it after each
# run of the import.
#
#   deploy/cluster/check-import.sh <origin of the API>
#
# It reads the archive's index on GitHub, when it last changed with `gh`
# (GH_TOKEN, or gh's login), and one page of the API; it writes nothing.
set -euo pipefail

api="${1:?usage: deploy/cluster/check-import.sh <origin of the API>}"
repository=mathieumaf/swisscoverage-data
index=ofcom/mobile-stations/snapshots.ndjson

# The hours of the import, from the chart: "<minute> <hour>,<hour>... * * *".
schedule="$(sed -nE 's/^  schedule: "(.*)"$/\1/p' deploy/charts/swisscoverage/values.yaml)"
if ! [[ "$schedule" =~ ^([0-9]+)\ ([0-9,]+)\ \*\ \*\ \*$ ]]; then
  echo "The import's schedule, \"$schedule\", is not a minute and hours of every day." >&2
  exit 1
fi
minute="${BASH_REMATCH[1]}" hours="${BASH_REMATCH[2]}"

# The two newest snapshots of the archive, and when its index last changed.
snapshots="$(curl -sSf --max-time 60 "https://raw.githubusercontent.com/$repository/main/$index" | tail -n 2)"
changed="$(gh api "repos/$repository/commits?path=$index&per_page=1" --jq '.[0].commit.committer.date')"
if ! page="$(curl -sSf --max-time 60 "$api/v1/snapshots?limit=1")"; then
  echo "FAIL: the API at $api does not answer." >&2
  exit 1
fi
served="$(jq -r '.snapshots[0].publishedAt // empty' <<<"$page")"

# The time of a snapshot to the second, as the index and the API write it
# with different fractions of a second.
jq -n -r \
  --arg minute "$minute" --arg hours "$hours" --arg changed "$changed" --arg served "$served" \
  --arg snapshots "$snapshots" '
  def seconds: sub("\\.[0-9]+"; "") | fromdateiso8601;
  ($snapshots | split("\n") | map(select(. != "") | fromjson | .published)) as $published
  # The last run of the import, today or yesterday at one of its hours. A
  # change to the index a few minutes before it may not have reached it:
  # GitHub caches the file it reads for up to five minutes.
  | (now | floor) as $now
  | ($now - $now % 86400) as $today
  | [($today, $today - 86400) as $day | $hours | split(",")[] | $day + (tonumber * 60 + ($minute | tonumber)) * 60
      | select(. <= $now)] | max as $run
  | (if ($changed | seconds) <= $run - 600 then $published[-1] else $published[0] end) as $expected
  | ($run | todateiso8601) as $at
  | if $served == "" then
      "FAIL: the API at its origin serves no snapshot. The archive held \($expected) at the import of \($at).\n" | halt_error(1)
    elif ($served | seconds) >= ($expected | seconds) then
      "The API serves the snapshot published at \($served), and the archive held \($expected) at the import of \($at)."
    else
      "FAIL: the API serves the snapshot published at \($served), but the archive held \($expected) at the import of \($at): that import did not load it.\n" | halt_error(1)
    end'
