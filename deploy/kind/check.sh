#!/usr/bin/env bash
# Checks, in the throwaway cluster that deploy/kind/up.sh set up, what the
# database's release promises: two instances, the schema the migrations
# wrote, each role logging in over TLS only and doing only what it may, a
# base backup and the write-ahead log in the object store, a database
# restored from them with what was written after the backup, and a primary
# replaced when it fails. Run from the root of the repository; it exits 0
# when every check passed, and with the first failure otherwise.
#
#   deploy/kind/check.sh
#
# Like up.sh, every command names the cluster's context, kind-swisscoverage.
set -euo pipefail

context=kind-swisscoverage
namespace=swisscoverage
kubectl=(kubectl --context "$context" --namespace "$namespace")
helm=(helm --kube-context "$context" --namespace "$namespace")

pass() { echo "ok: $*"; }
fail() {
  echo "FAIL: $*"
  exit 1
}

# jsonpath <resource> <path>
jsonpath() { "${kubectl[@]}" get "$1" -o "jsonpath={$2}"; }
primary() { jsonpath cluster/database .status.currentPrimary; }

# superuser <database> <sql>: on the primary, through its local socket.
superuser() {
  "${kubectl[@]}" exec "$(primary)" -c postgres -- env PGOPTIONS="-c client_min_messages=warning" \
    psql -X -q -t -A -v ON_ERROR_STOP=1 -d "$1" -c "$2"
}

# as <role secret> <sslmode> <sql>: connects to the primary's service over
# the cluster's network, as the role of the secret, checking the server's
# certificate against the cluster's authority, from the replica's pod. The
# password goes through standard input, not the command line.
as() {
  local secret="$1" sslmode="$2" sql="$3" user password replica
  user="$(jsonpath "secret/$secret" .data.username | base64 -d)"
  password="$(jsonpath "secret/$secret" .data.password | base64 -d)"
  replica="$("${kubectl[@]}" get pods -l cnpg.io/cluster=database,cnpg.io/instanceRole=replica \
    -o jsonpath='{.items[0].metadata.name}')"
  printf '%s\n' "$password" | "${kubectl[@]}" exec -i "$replica" -c postgres -- sh -c '
    read -r PGPASSWORD && export PGPASSWORD &&
    exec psql -X -q -t -A -v ON_ERROR_STOP=1 -c "$2" \
      "host=database-rw dbname=swisscoverage user=$1 sslmode=$3 sslrootcert=/controller/certificates/server-ca.crt"
  ' sh "$user" "$sql" "$sslmode" 2>&1
}

# refused <role secret> <sql>: the statement fails for lack of privilege.
refused() {
  local output
  if output="$(as "$1" verify-full "$2")"; then
    fail "$1 may run: $2"
  fi
  [[ "$output" == *"permission denied"* ]] || fail "$1 running $2: $output"
}

# wait_for <seconds> <description> <command...>
wait_for() {
  local seconds="$1" description="$2"
  shift 2
  for _ in $(seq "$seconds"); do
    "$@" >/dev/null 2>&1 && return 0
    sleep 1
  done
  fail "$description, after ${seconds}s"
}

[[ "$(jsonpath cluster/database .status.readyInstances)" == 2 ]] || fail "the database does not run two instances"
pass "two instances, the primary $(primary)"

[[ "$(superuser swisscoverage 'SELECT max(version) FROM schema_migration')" == 4 ]] ||
  fail "the schema is not at version 4"
[[ "$(superuser swisscoverage "SELECT extversion FROM pg_extension WHERE extname = 'postgis'")" == 3.7.* ]] ||
  fail "PostGIS 3.7 is not installed"
pass "the migrations brought the schema to version 4, with PostGIS"

[[ "$(as database-api verify-full 'SELECT count(*) FROM snapshot')" == 0 ]] || fail "the API's role cannot read"
refused database-api "INSERT INTO snapshot (published_at, sha256, sites) VALUES (now(), repeat('0', 64), 0)"
pass "the API's role logs in over TLS, reads, and may not write"

[[ "$(as database-ingest verify-full "SELECT has_table_privilege('station_state', 'INSERT')")" == t ]] ||
  fail "the import's role may not add periods"
refused database-ingest "DELETE FROM snapshot"
pass "the import's role logs in over TLS, may add, and may not delete"

if output="$(as database-api disable 'SELECT 1')"; then
  fail "a connection without TLS is accepted"
fi
[[ "$output" == *"pg_hba.conf rejects connection"* ]] || fail "a connection without TLS: $output"
pass "a connection without TLS is refused"

# The base backup that the release asks for once installed runs on its own.
archiving() {
  [[ "$(jsonpath cluster/database '.status.conditions[?(@.type=="ContinuousArchiving")].status')" == True ]]
}
backed_up() {
  [[ "$("${kubectl[@]}" get backups -l cnpg.io/cluster=database \
    -o jsonpath='{range .items[*]}{.status.phase}{"\n"}{end}')" == *completed* ]]
}
wait_for 180 "the write-ahead log is not archived" archiving
wait_for 300 "no base backup completed" backed_up
pass "a base backup completed, and the write-ahead log is archived"

# Something written after the base backup, which only the archived
# write-ahead log holds.
marker="$(date -u +%Y%m%dT%H%M%SZ)"
superuser postgres "CREATE TABLE IF NOT EXISTS restore_check (marker text)"
superuser postgres "INSERT INTO restore_check VALUES ('$marker')"
segment="$(superuser postgres 'SELECT pg_walfile_name(pg_current_wal_lsn())')"
superuser postgres 'SELECT pg_switch_wal()' >/dev/null
archived() {
  local last
  last="$(superuser postgres 'SELECT last_archived_wal FROM pg_stat_archiver')"
  [[ -n "$last" && ! "$last" < "$segment" ]]
}
wait_for 120 "the write-ahead log holding the marker is not archived" archived
pass "written after the backup, and archived: $marker"

# A second database, created from the backups of the first. It archives
# under a name of its own, new at each run, to the same object store, and its
# roles log in with the first one's passwords. CloudNativePG restores only
# when it creates a cluster: one left by an earlier run goes first. The
# release keeps its database and its object store, which go on purpose.
drop_restore() {
  "${helm[@]}" uninstall restore --ignore-not-found --wait >/dev/null
  "${kubectl[@]}" delete cluster/restore objectstore/restore --ignore-not-found --wait >/dev/null
}
drop_restore
"${helm[@]}" install restore deploy/charts/database \
  -f deploy/kind/database.yaml \
  --set instances=1 \
  --set recovery.enabled=true,recovery.serverName=database \
  --set backups.serverName="restore-$marker",backups.credentialsSecret=database-backups \
  --set roles.apiSecret=database-api,roles.ingestSecret=database-ingest \
  --wait --timeout 5m >/dev/null
"${kubectl[@]}" wait cluster/restore --for=condition=Ready --timeout=5m >/dev/null
restored() {
  "${kubectl[@]}" exec restore-1 -c postgres -- psql -X -q -t -A -d "$1" -c "$2"
}
[[ "$(restored postgres "SELECT count(*) FROM restore_check WHERE marker = '$marker'")" == 1 ]] ||
  fail "the restored database lacks what was written after the backup"
[[ "$(restored swisscoverage 'SELECT max(version) FROM schema_migration')" == 4 ]] ||
  fail "the restored database lacks the schema"
pass "restored from the backups, up to what was written after them"
drop_restore

# The primary fails: the replica takes its place, and the service that the
# programs connect to follows it.
old="$(primary)"
"${kubectl[@]}" delete pod "$old" --wait=false >/dev/null
new_primary() {
  local current
  current="$(primary)" && [[ -n "$current" && "$current" != "$old" ]]
}
wait_for 180 "the replica did not replace the primary" new_primary
"${kubectl[@]}" wait cluster/database --for=condition=Ready --timeout=5m >/dev/null
api_reads() { [[ "$(as database-api verify-full 'SELECT count(*) FROM snapshot')" == 0 ]]; }
wait_for 120 "the API's role cannot read from the new primary" api_reads
pass "the primary $old failed, and $(primary) replaced it"

echo "Every check passed."
