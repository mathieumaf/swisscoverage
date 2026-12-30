#!/usr/bin/env bash
# Checks, in the throwaway cluster that deploy/kind/up.sh set up, what the
# two releases promise. The database: two instances, the schema the
# migrations wrote, each role logging in over TLS only and doing only what
# it may, a base backup and the write-ahead log in the object store, a
# database restored from them with what was written after the backup, and a
# primary replaced when it fails. The programs: the daily import loading
# the archive, the website and the API answering through the Gateway over
# HTTPS, its redirects, the check of the workflow "Import is current"
# against the throwaway archive, and network policies that keep each
# program to what it needs. Run from the root of the repository; it exits 0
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
# On standard error, which a check run inside $(...) does not capture.
fail() {
  echo "FAIL: $*" >&2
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

# The latest migration, which a restored database must have too.
schema=7
[[ "$(superuser swisscoverage 'SELECT max(version) FROM schema_migration')" == "$schema" ]] ||
  fail "the schema is not at version $schema"
[[ "$(superuser swisscoverage "SELECT extversion FROM pg_extension WHERE extname = 'postgis'")" == 3.7.* ]] ||
  fail "PostGIS 3.7 is not installed"
[[ "$(as database-api verify-full 'SELECT count(*) FROM territory')" == 2111 ]] ||
  fail "the migrations did not load the boundaries, or the API's role cannot read them"
pass "the migrations brought the schema to version $schema, with PostGIS, and loaded the boundaries"

[[ "$(as database-api verify-full 'SELECT count(*) FROM snapshot')" =~ ^[0-9]+$ ]] || fail "the API's role cannot read"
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

# The network policies' probes start here and are read further down, while
# the checks between the two run.
# probe <name> <labels> <host> <port>: starts a pod with these labels that
# tries to open a connection to host:port, and prints its name. The pod
# never reports ready, so that no Service sends it requests. Every probe
# starts before the first is read, so that they wait side by side, each
# under a name of its own.
probe() {
  local pod="check-$1-$RANDOM" image overrides
  image=ghcr.io/cloudnative-pg/postgis:18-3.7-standard-trixie@sha256:f0701e84239fc3732880529125a3a1c97cae7e57d24e77c3df9689c4c03811b3
  overrides="$(jq -c -n --arg pod "$pod" --arg image "$image" --arg target "</dev/tcp/$3/$4" '
    {spec: {
      securityContext: {runAsNonRoot: true, runAsUser: 26, seccompProfile: {type: "RuntimeDefault"}},
      containers: [{name: $pod, image: $image,
        command: ["bash", "-c", "timeout 5 bash -c \"$0\"", $target],
        readinessProbe: {exec: {command: ["false"]}},
        securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: ["ALL"]}}}]}}')" ||
    fail "the probe $pod has no manifest"
  # Called inside $(...), where a failure does not stop the script: it
  # fails on purpose.
  "${kubectl[@]}" run "$pod" --restart=Never --labels="$2" --image="$image" \
    --overrides="$overrides" >/dev/null || fail "the probe $pod did not start"
  echo "$pod"
}
# reached <pod>: whether the probe's pod opened its connection, once it
# ended. It deletes the pod.
reached() {
  local phase=""
  for _ in $(seq 60); do
    phase="$(jsonpath "pod/$1" .status.phase 2>/dev/null || true)"
    [[ "$phase" == Succeeded || "$phase" == Failed ]] && break
    sleep 1
  done
  "${kubectl[@]}" delete pod "$1" --wait=false >/dev/null
  case "$phase" in
    Succeeded) return 0 ;;
    Failed) return 1 ;;
    *) fail "the probe $1 did not end" ;;
  esac
}
program="app.kubernetes.io/name=swisscoverage,app.kubernetes.io/instance=swisscoverage,app.kubernetes.io/component"
api_database="$(probe api-database "$program=api" database-rw 5432)"
web_api="$(probe web-api "$program=web" swisscoverage-api 8080)"
web_database="$(probe web-database "$program=web" database-rw 5432)"
other_database="$(probe other-database check=other database-rw 5432)"
other_api="$(probe other-api check=other swisscoverage-api 8080)"
# The archive is on GitHub. That the import reaches nothing else on 443
# cannot be shown here: kindnet lets a pod reach the node's own addresses,
# the Kubernetes API's among them, whatever the policy says.
ingest_github="$(probe ingest-github "$program=ingest" github.com 443)"

# The daily import, run now rather than at its hour: the first run loads
# the archive's snapshot and workbook, a second one finds nothing new.
import_once() {
  local job="ingest-check-$(date -u +%s)-$RANDOM"
  "${kubectl[@]}" create job "$job" --from=cronjob/swisscoverage-ingest >/dev/null
  "${kubectl[@]}" wait "job/$job" --for=condition=Complete --timeout=5m >/dev/null ||
    fail "the import failed: $("${kubectl[@]}" logs "job/$job" 2>&1 | tail -5)"
  "${kubectl[@]}" logs "job/$job"
  "${kubectl[@]}" delete job "$job" >/dev/null
}
output="$(import_once)"
[[ "$output" == *"Loaded 1 snapshot"* || "$output" == *"Nothing to load: the database holds the 1 snapshot"* ]] ||
  fail "the import: $output"
[[ "$output" == *"Loaded 1 workbook. The database holds 1 workbook"* ||
  "$output" == *"Nothing to load: the database holds 1 workbook"* ]] || fail "the import of the workbook: $output"
output="$(import_once)"
[[ "$output" == *"Nothing to load: the database holds the 1 snapshot of the archive."* &&
  "$output" == *"Nothing to load: the database holds 1 workbook of the antenna database."* ]] ||
  fail "the import ran again: $output"
[[ "$(superuser swisscoverage 'SELECT count(*) FROM cell_file')" == 1 &&
  "$(superuser swisscoverage 'SELECT count(*) FROM cell')" == \
  "$(jq '.cells | length' backend/internal/ofcom/testdata/antenna-database-swisscom.golden.json)" ]] ||
  fail "the database does not hold the workbook once, with each of its cells"
pass "the daily import loads the archive's snapshot and workbook, and loads nothing twice"

# The Gateway's proxy, reached from this machine through kubectl, on
# 127.0.0.1 only, with the certificate authority of cluster-setup.yaml.
work="$(mktemp -d)"
gateway="$(kubectl --context "$context" -n envoy-gateway-system get service -o name \
  -l gateway.envoyproxy.io/owning-gateway-name=swisscoverage,gateway.envoyproxy.io/owning-gateway-namespace="$namespace")"
kubectl --context "$context" -n envoy-gateway-system port-forward --address 127.0.0.1 \
  "$gateway" 18080:80 18443:443 >"$work/port-forward.log" 2>&1 &
forward=$!
# Stopped at the end, without a word from the shell.
disown "$forward"
trap 'kill "$forward" $(jobs -p) 2>/dev/null || true; rm -rf "$work"' EXIT
kubectl --context "$context" -n cert-manager get secret kind-ca -o 'jsonpath={.data.ca\.crt}' |
  base64 -d >"$work/ca.crt"

# https <host> <path> [curl options]: through the Gateway, as a browser
# that resolves the host to it. Prints the status and where it redirects.
https() {
  curl -sS --cacert "$work/ca.crt" --resolve "$1:18443:127.0.0.1" -o "$work/body" \
    -w '%{http_code} %{redirect_url}' "${@:3}" "https://$1:18443$2"
}
gateway_answers() { [[ "$(https swisscoverage.test /livez)" == "200 " ]]; }
wait_for 60 "the Gateway does not answer" gateway_answers

# HTTP redirects to HTTPS. Sent as a browser sends it to port 80, without
# a port in the Host header, so that the redirect names none either.
http="$(curl -sS -o /dev/null -w '%{http_code} %{redirect_url}' -H 'Host: swisscoverage.test' \
  http://127.0.0.1:18080/fr/)"
[[ "$http" == "301 https://swisscoverage.test/fr/" ]] || fail "HTTP answered $http"
pass "HTTP redirects to HTTPS"

[[ "$(https www.swisscoverage.test /fr/)" == "301 https://swisscoverage.test/fr/" ]] ||
  fail "www does not redirect to the website"
pass "www redirects to the website, at the same path"

[[ "$(https api.swisscoverage.test /v1/snapshots)" == "200 " ]] || fail "the API does not answer"
[[ "$(jq '.snapshots | length' "$work/body")" -ge 1 ]] || fail "the API serves no snapshot: $(cat "$work/body")"
[[ "$(https api.swisscoverage.test /v1/stations)" == "200 " ]] || fail "the API serves no stations"
station="$(jq -r '.features[0].id | @uri' "$work/body")"
[[ "$(https api.swisscoverage.test /readyz)" == "404 " ]] || fail "the API's probes are public"
pass "the API answers over HTTPS under /v1, and its probes stay inside"

# The check of the workflow "Import is current", against the throwaway
# archive: its indexes, from the ConfigMap up.sh wrote, where the archive's
# repository keeps them; and the API through the Gateway, which curl
# reaches with the address and the authority of a .curlrc of its own. Then
# the same with an index whose workbook the API does not serve.
archive="$work/archive/ofcom"
mkdir -p "$archive/mobile-stations" "$archive/antenna-database" "$work/tampered/ofcom/antenna-database"
kubectl --context "$context" -n archive get configmap archive -o 'jsonpath={.data.index\.ndjson}' \
  >"$archive/mobile-stations/snapshots.ndjson"
kubectl --context "$context" -n archive get configmap archive -o 'jsonpath={.data.deliveries\.ndjson}' \
  >"$archive/antenna-database/deliveries.ndjson"
printf '%s\n' "cacert = \"$work/ca.crt\"" 'resolve = "api.swisscoverage.test:18443:127.0.0.1"' >"$work/.curlrc"
check_import() { CURL_HOME="$work" deploy/cluster/check-import.sh --archive "$1" https://api.swisscoverage.test:18443 2>&1; }
output="$(check_import "$work/archive")" || fail "check-import.sh: $output"
[[ "$output" == *"swisscom: the API serves antenna-database_swisscom_2026-10-12.xlsx"*"the latest file the archive held"* &&
  "$output" == *"sunrise: the API serves no file, and the archive held none"* &&
  "$output" == *"salt: the API serves no file, and the archive held none"* ]] || fail "check-import.sh: $output"
cp -R "$archive/mobile-stations" "$work/tampered/ofcom/"
jq -c '.sha256 = "'"$(printf '0%.0s' {1..64})"'"' "$archive/antenna-database/deliveries.ndjson" \
  >"$work/tampered/ofcom/antenna-database/deliveries.ndjson"
! output="$(check_import "$work/tampered")" &&
  [[ "$output" == *"FAIL: swisscom: the API serves antenna-database_swisscom_2026-10-12.xlsx"*"that import did not load it"* ]] ||
  fail "check-import.sh, with a workbook the API does not serve: $output"
pass "the check of \"Import is current\" finds the archive's snapshot and workbook served, and names a workbook that is not"

[[ "$(https swisscoverage.test /fr/)" == "200 " ]] || fail "the website does not answer"
grep -q 'id="snapshot"' "$work/body" || fail "the home page shows no snapshot"
[[ "$(https swisscoverage.test "/fr/stations/$station")" == "200 " ]] ||
  fail "the website does not render the station $station"
pass "the website answers over HTTPS, and renders a station with what the API says"

# An identifier may hold a slash, as %2F: it reaches the API and the
# website as it was sent, rather than the Gateway redirecting to another
# path, or passing on two segments, which the API's routes do not know.
# The API says it knows no station with that identifier, and the website,
# behind the same listener, answers its page for a missing one.
[[ "$(https api.swisscoverage.test '/v1/stations/1_2_A%2FB')" == "404 " ]] &&
  grep -q 'no station has this identifier' "$work/body" ||
  fail "the Gateway changes an identifier that holds a slash, for the API"
[[ "$(https swisscoverage.test '/fr/stations/1_2_A%2FB')" == "404 " ]] ||
  fail "the Gateway changes an identifier that holds a slash, for the website"
pass "an identifier that holds a slash reaches the API and the website as it was sent"

reached "$api_database" || fail "the API cannot reach the database"
reached "$web_api" || fail "the website cannot reach the API"
! reached "$web_database" || fail "the website reaches the database"
! reached "$other_database" || fail "any pod reaches the database"
! reached "$other_api" || fail "any pod reaches the API"
reached "$ingest_github" || fail "the import cannot reach GitHub over HTTPS"
"${kubectl[@]}" get networkpolicy swisscoverage-migrate >/dev/null || fail "the migrations have no network policy"
pass "the database admits the API, not the website nor any other pod; the API admits the website only; the import reaches GitHub"

# GitHub's access installs the programs, as up.sh did with it. Its Role
# reads no Secret, changes no database resource, and acts nowhere else; and
# the workloads it creates may not read the namespace's other Secrets, nor
# run anything but the project's images (deploy/cluster/github-policy.yaml).
github=system:serviceaccount:swisscoverage:github-deploy
can() { kubectl --context "$context" auth can-i --as="$github" "$@" >/dev/null 2>&1; }
can patch deployments -n "$namespace" || fail "GitHub's access cannot upgrade the programs"
! can get secrets -n "$namespace" || fail "GitHub's access reads secrets"
! can patch clusters.postgresql.cnpg.io -n "$namespace" || fail "GitHub's access changes the database"
! can create rolebindings -n "$namespace" || fail "GitHub's access grants rights"
! can patch deployments -n kube-system || fail "GitHub's access acts in another namespace"
[[ "$(kubectl --context "$context" -n "$namespace" get configmaps -l owner=helm,name=swisscoverage -o name | wc -l)" -ge 1 ]] ||
  fail "Helm's records of the programs are not in ConfigMaps"
# as_github <description> <kubectl arguments>: what the account asks, tried
# without being done. Prints the refusal, or nothing when it is allowed.
as_github() {
  local output
  if output="$(kubectl --context "$context" -n "$namespace" --as="$github" "$@" --dry-run=server 2>&1)"; then
    return 0
  fi
  [[ "$output" == *"denied request"* ]] || fail "asking as GitHub's access failed otherwise: $output"
  return 1
}
# job <container lines> [<pod labels>] [<deployment>]: a Job of the image
# of the API, which runs the migrations, or of another deployment, labelled
# as the release's, which meets the namespace's security level.
job() {
  cat <<JOB
apiVersion: batch/v1
kind: Job
metadata:
  name: check-github
  labels: {app.kubernetes.io/instance: swisscoverage}
spec:
  template:
    metadata:
      labels: {app.kubernetes.io/instance: swisscoverage, app.kubernetes.io/component: $([[ "${3:-}" == swisscoverage-web ]] && echo web || echo migrate)${2:+, $2}}
    spec:
      restartPolicy: Never
      automountServiceAccountToken: false
      securityContext: {runAsNonRoot: true, runAsUser: 65532, seccompProfile: {type: RuntimeDefault}}
      containers:
        - name: check
          image: $(jsonpath "deployment/${3:-swisscoverage-api}" '.spec.template.spec.containers[0].image')
$([[ "${3:-}" == swisscoverage-web ]] || echo "          args: [migrate]")
          securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
$1
JOB
}
as_github create -f <(job "          env: [{name: PGPASSWORD, valueFrom: {secretKeyRef: {name: database-app, key: password}}}]") ||
  fail "GitHub's access cannot run the migrations with the owner's password"
! as_github create -f <(job "          env: [{name: PGUSER, valueFrom: {secretKeyRef: {name: database-app, key: password}}}]") ||
  fail "a workload of GitHub's access puts a password where it would be printed"
! as_github create -f <(job "          env: [{name: PGPASSWORD, valueFrom: {secretKeyRef: {name: database-api, key: password}}}]") ||
  fail "a workload of GitHub's access runs the migrations with another role's password"
! as_github create -f <(job "          env: [{name: KEY, valueFrom: {secretKeyRef: {name: database-backups, key: ACCESS_SECRET_KEY}}}]") ||
  fail "a workload of GitHub's access reads the backups' key"
! as_github create -f <(job "          volumeMounts: [{name: s, mountPath: /s}]
      volumes: [{name: s, secret: {secretName: database-ca}}]") ||
  fail "a workload of GitHub's access mounts the private key of the database's authority"
! as_github create -f <(job "          command: [/swisscoverage, openapi]") ||
  fail "a workload of GitHub's access replaces its command"
! as_github patch service database-rw -p '{"metadata":{"annotations":{"check":"github"}}}' ||
  fail "GitHub's access changes the database's service"
! as_github delete networkpolicy database || fail "GitHub's access removes the database's network policy"
! as_github create -f <(job "" | sed 's/^      containers:/      priorityClassName: system-cluster-critical\n      containers:/') ||
  fail "a workload of GitHub's access may evict the database's pods"
! as_github create -f <(job "" "cnpg.io/cluster: database") ||
  fail "a workload of GitHub's access passes for one of the database's instances"
! as_github create -f <(job "          readinessProbe: {exec: {command: [/swisscoverage, openapi]}}") ||
  fail "a workload of GitHub's access runs a program in a probe"
! as_github create -f <(job "          env: [{name: DATABASE_URL, value: 'postgres://database-rw:5432/swisscoverage?sslmode=disable'}]") ||
  fail "a workload of GitHub's access reaches the database without checking its certificate"
! as_github create -f <(job "" | sed 's/^      containers:/      hostAliases: [{ip: 192.0.2.1, hostnames: [swisscoverage-api]}]\n      containers:/') ||
  fail "a workload of GitHub's access resolves the API's name elsewhere"
! as_github create -f <(job "" | sed 's/args: \[migrate\]/args: [ingest, -index, https:\/\/example.org\/index.ndjson]/') ||
  fail "a workload of GitHub's access imports another archive"
! as_github create -f <(job "          env: [{name: BUN_OPTIONS, value: --eval=process.exit(0)}]" "" swisscoverage-web) ||
  fail "a workload of GitHub's access runs code its image did not ship"
! as_github create -f <(printf '%s\n' 'apiVersion: v1' 'kind: Service' \
  'metadata: {name: check-github, labels: {app.kubernetes.io/instance: swisscoverage}}' \
  'spec: {type: LoadBalancer, selector: {app.kubernetes.io/instance: swisscoverage}, ports: [{port: 443}]}') ||
  fail "GitHub's access publishes a Service outside the Gateway"
route() {
  printf '%s\n' 'apiVersion: gateway.networking.k8s.io/v1' 'kind: HTTPRoute' \
    'metadata: {name: check-github, labels: {app.kubernetes.io/instance: swisscoverage}}' \
    "spec: {parentRefs: [{name: swisscoverage, sectionName: $1}], hostnames: [api.swisscoverage.test], rules: [{matches: [{path: {type: PathPrefix, value: $2}}], backendRefs: [{name: swisscoverage-api, port: 8080}]}]}"
}
as_github create -f <(route https /v1) || fail "GitHub's access cannot route the API under /v1"
! as_github create -f <(route http /v1) || fail "a route of GitHub's access serves the API over HTTP"
! as_github create -f <(route https /readyz) || fail "a route of GitHub's access publishes the API's probes"
! as_github create -f <(job "" | sed 's/args: \[migrate\]/args: [serve, -listen, ":8080"]/') ||
  fail "a pod of GitHub's access runs the API under another component's name"
! as_github create -f <(printf '%s\n' 'apiVersion: v1' 'kind: Service' \
  'metadata: {name: check-github, labels: {app.kubernetes.io/instance: swisscoverage}}' \
  'spec: {selector: {app.kubernetes.io/instance: swisscoverage, app.kubernetes.io/component: api}, ports: [{port: 8080}]}') ||
  fail "GitHub's access adds a Service over the API, which a route could publish whole"
! as_github patch httproute swisscoverage-redirects --type=json \
  -p '[{"op":"replace","path":"/spec/rules/0/filters/0/requestRedirect/hostname","value":"example.org"}]' ||
  fail "a route of GitHub's access redirects the visitors elsewhere"
! as_github patch gateway swisscoverage --type=json \
  -p '[{"op":"replace","path":"/spec/listeners/1/protocol","value":"HTTP"},{"op":"remove","path":"/spec/listeners/1/tls"}]' ||
  fail "GitHub's access serves port 443 without TLS"
! as_github create -f <(printf '%s\n' 'apiVersion: gateway.networking.k8s.io/v1' 'kind: Gateway' \
  'metadata: {name: check-github, labels: {app.kubernetes.io/instance: swisscoverage}}' \
  'spec: {gatewayClassName: envoy, listeners: [{name: http, protocol: HTTP, port: 80}]}') ||
  fail "GitHub's access adds a Gateway, with a load balancer of its own"
! as_github create -f <(printf '%s\n' 'apiVersion: cert-manager.io/v1' 'kind: Certificate' \
  'metadata: {name: check-github, labels: {app.kubernetes.io/instance: swisscoverage}}' \
  'spec: {secretName: database-ca, dnsNames: [check.test], issuerRef: {kind: ClusterIssuer, name: kind-ca}}') ||
  fail "a certificate of GitHub's access writes into the database's authority"
! as_github create -f <(printf '%s\n' 'apiVersion: policy/v1' 'kind: PodDisruptionBudget' \
  'metadata: {name: check-github, labels: {app.kubernetes.io/instance: swisscoverage}}' \
  'spec: {minAvailable: 2, selector: {matchLabels: {cnpg.io/cluster: database}}}') ||
  fail "a disruption budget of GitHub's access holds the database's instances"
pass "GitHub's access installs the programs; it and its workloads read no other secret, and leave the database alone"

# The public cluster's own setup is valid against the operators' resources,
# though it is not applied here.
kubectl --context "$context" apply --dry-run=server --validate=strict -f deploy/cluster/public.yaml >/dev/null ||
  fail "deploy/cluster/public.yaml is not valid"
pass "the public cluster's GatewayClass and issuers are valid"

# A pod that runs as root is refused in the namespace, and for that alone:
# it meets the namespace's security level otherwise.
if output="$("${kubectl[@]}" run check-root --restart=Never --dry-run=server \
  --image=ghcr.io/cloudnative-pg/postgis:18-3.7-standard-trixie@sha256:f0701e84239fc3732880529125a3a1c97cae7e57d24e77c3df9689c4c03811b3 \
  --overrides='{"spec":{"securityContext":{"runAsNonRoot":true,"runAsUser":0,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"check-root","image":"ghcr.io/cloudnative-pg/postgis:18-3.7-standard-trixie@sha256:f0701e84239fc3732880529125a3a1c97cae7e57d24e77c3df9689c4c03811b3","securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' 2>&1)"; then
  fail "the namespace admits a pod that runs as root"
fi
[[ "$output" == *PodSecurity* && "$output" == *runAsUser=0* ]] || fail "a pod that runs as root was refused for another reason: $output"
pass "the namespace refuses a pod that runs as root"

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
restore() {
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
[[ "$(restored swisscoverage 'SELECT max(version) FROM schema_migration')" == "$schema" ]] ||
  fail "the restored database lacks the schema"
pass "restored from the backups, up to what was written after them"
drop_restore
}
# Beside the deployments below, which leave the backups alone, and ended
# before the failover.
restore >"$work/restore.log" 2>&1 &
restore=$!

api_serves() { [[ "$(https api.swisscoverage.test /v1/snapshots)" == "200 " ]]; }
# A deployment, as the workflow Deploy makes one with deploy/cluster/deploy.sh
# and GitHub's access: to other images, the API's goes first, and back to
# the earlier ones, the website's goes first. The other images are the same
# ones under another tag, which is enough to replace every pod.
images_at() {
  HELM_DRIVER=configmap "${helm[@]}" get values swisscoverage --all --output json ${1:+--revision "$1"} |
    jq -r '"\(.images.backend) \(.images.web)"'
}
read -r backend web <<<"$(images_at)"
next_backend="${backend%%:*}:kind-next" next_web="${web%%:*}:kind-next"
for pair in "$backend $next_backend" "$web $next_web"; do
  read -r from to <<<"$pair"
  docker tag "$from" "$to"
  kind load docker-image --name swisscoverage "$to" >/dev/null
done
deploy/cluster/github-kubeconfig.sh "$context" >"$work/github.yaml"
chmod 600 "$work/github.yaml"
# deploy <forward|back> <backend image> <web image>: prints the images of
# each revision it made.
deploy() {
  local before revision
  before="$(HELM_DRIVER=configmap "${helm[@]}" history swisscoverage --output json | jq 'map(.revision) | max')"
  deploy/cluster/deploy.sh "$work/github.yaml" "$@" deploy/charts/swisscoverage \
    -f deploy/kind/swisscoverage.yaml >"$work/deploy.log" 2>&1 ||
    fail "deploy/cluster/deploy.sh $1 failed: $(cat "$work/deploy.log")"
  for revision in $(HELM_DRIVER=configmap "${helm[@]}" history swisscoverage --output json |
    jq --argjson before "$before" '.[] | select(.revision > $before) | .revision'); do
    images_at "$revision"
  done
}
[[ "$(deploy forward "$next_backend" "$next_web")" == "$next_backend $web"$'\n'"$next_backend $next_web" ]] ||
  fail "a deployment did not change the API's image first, then the website's"
pass "a deployment changes the API's image first, then the website's"
[[ "$(deploy back "$backend" "$web")" == "$next_backend $web"$'\n'"$backend $web" ]] ||
  fail "a return to earlier images did not change the website's first, then the API's"
wait_for 60 "the API does not answer through the Gateway after the return" api_serves
pass "a return to earlier images changes the website's first, then the API's, and the API answers"

wait "$restore" || fail "the restore: $(cat "$work/restore.log")"
cat "$work/restore.log"

# The primary fails: the replica takes its place, and the service that the
# programs connect to follows it. Its pod is killed, with a grace period of
# one second, as a crash or a lost node stops it: deleted with the default
# one, it would shut down cleanly, after waiting up to three minutes
# (CloudNativePG's smartShutdownTimeout) for the API's connections to end.
old="$(primary)"
"${kubectl[@]}" delete pod "$old" --grace-period=1 --wait=false >/dev/null
new_primary() {
  local current
  current="$(primary)" && [[ -n "$current" && "$current" != "$old" ]]
}
wait_for 180 "the replica did not replace the primary" new_primary
"${kubectl[@]}" wait cluster/database --for=condition=Ready --timeout=5m >/dev/null
api_reads() { [[ "$(as database-api verify-full 'SELECT count(*) FROM snapshot')" =~ ^[0-9]+$ ]]; }
wait_for 120 "the API's role cannot read from the new primary" api_reads
pass "the primary $old failed, and $(primary) replaced it"
wait_for 60 "the API does not answer through the Gateway after the failover" api_serves
pass "the API answers through the Gateway after the failover"

echo "Every check passed."
