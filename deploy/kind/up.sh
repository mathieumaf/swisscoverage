#!/usr/bin/env bash
# Creates the throwaway cluster of deploy/kind/cluster.yaml, if it does not
# exist, and installs in it what the public one runs: the operators, then
# the database's release, then the programs' release from the images of
# this working tree, whose migrations run before it, with a throwaway
# object store for the backups and a throwaway archive for the import. Run
# from the root of the repository; running it again upgrades both
# releases.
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
work="$(mktemp -d)"
# What still runs in the background stops with the script.
trap 'kill $(jobs -p) 2>/dev/null || true; rm -rf "$work"' EXIT

# The images, built for this machine, as docker compose builds them, side
# by side and while the cluster starts and the operators install. Each
# build's output goes to a file, printed if it fails, and its image's
# identifier to another, which the tag below names rather than the shared
# tag :local, that a build from another working tree may move meanwhile.
programs=(backend web)
builds=()
for image in "${programs[@]}"; do
  docker build --quiet --iidfile "$work/$image.id" -f "$image/Dockerfile" \
    -t "swisscoverage-$image:local" . >"$work/build-$image.log" 2>&1 &
  builds+=($!)
done

if ! kind get clusters | grep -qx "$name"; then
  kind create cluster --config deploy/kind/cluster.yaml
fi

# The images of the database, the archive and the object store, pulled by
# the cluster's node while the operators install, rather than when their
# pods start: the database's is the largest the cluster runs. Nothing waits
# for them: a pod whose image is not there yet pulls it too.
for image in $(sed -n 's/^image: //p' deploy/charts/database/values.yaml) \
  $(sed -n 's/^ *image: //p' deploy/kind/archive.yaml deploy/kind/object-store.yaml); do
  docker exec "$name-control-plane" crictl pull "$image" >/dev/null 2>&1 &
done

# The archive and the object store need no operator: they start while the
# operators install.
#
# The archive: the sample of OFCOM's public file, compressed, and its line of
# the index, which gives its checksum and the number of its features.
sample=backend/internal/ofcom/testdata/mobile-stations.sample.json
gzip -n -c "$sample" >"$work/snapshot"
jq -c -n \
  --arg sha256 "$(shasum -a 256 "$sample" | cut -d' ' -f1)" \
  --argjson sites "$(jq '.features | length' "$sample")" \
  '{published: "2026-11-23T22:01:35.611529Z", sha256: $sha256, sites: $sites,
    release: "raw-2026", file: "mobile-stations_2026-11-23.json.gz"}' >"$work/index.ndjson"
# The antenna database: the sample of Swisscom's workbook, and its line of
# the deliveries' index, which is the real one's with the sample's checksum
# and rows. The archived copy differs from the original as sent, which no
# sample has: its checksum is that of the sample after a prefix.
workbook=backend/internal/ofcom/testdata/antenna-database-swisscom.sample.xlsx
jq -c \
  --arg sha256 "$(shasum -a 256 "$workbook" | cut -d' ' -f1)" \
  --arg original "$({ printf 'as sent: '; cat "$workbook"; } | shasum -a 256 | cut -d' ' -f1)" \
  --argjson rows "$(jq .rows backend/internal/ofcom/testdata/antenna-database-swisscom.golden.json)" \
  'select(.operator == "swisscom")
    | .sha256 = $sha256 | .rows = $rows | .reference = "sample"
    | .original = {file: "antenna-database-swisscom.sample.xlsx", sha256: $original}' \
  backend/internal/archive/testdata/deliveries.ndjson >"$work/deliveries.ndjson"
[[ "$(wc -l <"$work/deliveries.ndjson")" -eq 1 ]] || {
  echo "The deliveries' index of the archive's testdata does not list one Swisscom workbook."
  exit 1
}
"${kubectl[@]}" apply -f deploy/kind/archive.yaml >/dev/null
"${kubectl[@]}" -n archive create configmap archive \
  --from-file=index.ndjson="$work/index.ndjson" --from-file=snapshot="$work/snapshot" \
  --from-file=deliveries.ndjson="$work/deliveries.ndjson" --from-file=workbook="$workbook" \
  --dry-run=client -o yaml | "${kubectl[@]}" apply -f - >/dev/null

"${kubectl[@]}" apply -f deploy/kind/object-store.yaml >/dev/null

deploy/operators.sh "$context"
"${kubectl[@]}" apply -f deploy/kind/cluster-setup.yaml >/dev/null
"${kubectl[@]}" -n cert-manager wait certificate/kind-ca --for=condition=Ready --timeout=5m

# The images, once built, tagged with what they hold: an image that changed
# replaces the pods of the one before, and one that did not leaves them.
# They take the name of the published images, the only ones GitHub's access
# may run (deploy/cluster/github-policy.yaml), with a tag the registry never
# holds: kind loads them, and nothing pushes them.
images=()
for i in "${!programs[@]}"; do
  image="${programs[i]}"
  wait "${builds[i]}" || {
    echo "The image of the $image did not build:"
    cat "$work/build-$image.log"
    exit 1
  }
  id="$(cat "$work/$image.id")"
  tag="ghcr.io/mathieumaf/swisscoverage-$image:kind-${id:7:12}"
  docker tag "$id" "$tag"
  kind load docker-image --name "$name" "$tag"
  images+=("$tag")
done

"${kubectl[@]}" -n archive rollout status deployment/archive --timeout=5m
"${kubectl[@]}" -n object-store rollout status deployment/rustfs --timeout=5m

# The namespace, the Gateway's settings and GitHub's access, as in the
# public cluster.
for manifest in namespace gateway-policy github-access github-policy; do
  "${kubectl[@]}" apply -f "deploy/cluster/$manifest.yaml" >/dev/null
done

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

# The programs, installed as GitHub's deployment workflow installs them,
# with deploy/cluster/deploy.sh: with its access, whose Role reads no
# Secret, and Helm's records in ConfigMaps. It ends with the log of the
# migrations.
deploy/cluster/github-kubeconfig.sh "$context" >"$work/github.yaml"
chmod 600 "$work/github.yaml"
deploy/cluster/deploy.sh "$work/github.yaml" forward "${images[0]}" "${images[1]}" \
  deploy/charts/swisscoverage -f deploy/kind/swisscoverage.yaml
