#!/usr/bin/env bash
# Creates the throwaway cluster of deploy/kind/cluster.yaml, if it does not
# exist, and installs in it what the public one runs: the operators, then
# the database's release, then the programs' release from the backend image
# of this working tree, whose migrations run before it. Run from the root of
# the repository; running it again upgrades both releases.
#
#   deploy/kind/up.sh
#
# Every command names the cluster's context, kind-swisscoverage: nothing
# here acts on another cluster. `kind delete cluster --name swisscoverage`
# throws it all away.
set -euo pipefail

name=swisscoverage
context="kind-$name"
namespace=swisscoverage
kubectl=(kubectl --context "$context")
helm=(helm --kube-context "$context" --namespace "$namespace")

if ! kind get clusters | grep -qx "$name"; then
  kind create cluster --config deploy/kind/cluster.yaml
fi

deploy/operators.sh "$context"

# The backend image, built for this machine, as docker compose builds it.
docker build --quiet -f backend/Dockerfile -t swisscoverage-backend:local . >/dev/null
kind load docker-image --name "$name" swisscoverage-backend:local

"${kubectl[@]}" apply -f deploy/kind/object-store.yaml >/dev/null
"${kubectl[@]}" -n object-store rollout status deployment/rustfs --timeout=5m

"${kubectl[@]}" create namespace "$namespace" --dry-run=client -o yaml | "${kubectl[@]}" apply -f - >/dev/null

# secret <name> <type> <key=value>...: creates the secret if it is missing,
# and leaves it alone otherwise, as the setup of the public cluster does.
secret() {
  local secret="$1" type="$2"
  shift 2
  if ! "${kubectl[@]}" -n "$namespace" get secret "$secret" >/dev/null 2>&1; then
    local literals=()
    for pair in "$@"; do literals+=(--from-literal="$pair"); done
    "${kubectl[@]}" -n "$namespace" create secret generic "$secret" --type="$type" "${literals[@]}" >/dev/null
  fi
}
# The roles' passwords, random, created in the cluster and kept there.
secret database-ingest kubernetes.io/basic-auth username=swisscoverage_ingest "password=$(openssl rand -hex 32)"
secret database-api kubernetes.io/basic-auth username=swisscoverage_api "password=$(openssl rand -hex 32)"
# The throwaway object store's credentials, from deploy/kind/object-store.yaml.
secret database-backups Opaque ACCESS_KEY_ID=swisscoverage ACCESS_SECRET_KEY=swisscoverage-local

"${helm[@]}" upgrade --install database deploy/charts/database \
  -f deploy/kind/database.yaml --wait --timeout 10m
"${kubectl[@]}" -n "$namespace" wait cluster/database --for=condition=Ready --timeout=10m
# The migrations create the roles of the import and the API where they are
# missing, which the owner they run as may not do: they start once
# CloudNativePG has created both.
roles_ready() {
  local reconciled
  reconciled="$("${kubectl[@]}" -n "$namespace" get cluster database \
    -o jsonpath='{.status.managedRolesStatus.byStatus.reconciled}')"
  [[ "$reconciled" == *'"swisscoverage_api"'* && "$reconciled" == *'"swisscoverage_ingest"'* ]]
}
for _ in $(seq 60); do roles_ready && break || sleep 2; done
roles_ready || { echo "CloudNativePG has not created the roles of the import and the API"; exit 1; }

"${helm[@]}" upgrade --install swisscoverage deploy/charts/swisscoverage \
  --set images.backend=swisscoverage-backend:local --wait --timeout 10m
"${kubectl[@]}" -n "$namespace" logs job/swisscoverage-migrate
