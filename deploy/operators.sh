#!/usr/bin/env bash
# Installs, in the cluster of the kubectl context it is given, the operators
# the charts of deploy/charts need: Envoy Gateway, with the Gateway API it
# serves (decision 34), cert-manager, CloudNativePG, and CloudNativePG's
# Barman Cloud plugin, which cert-manager's certificates secure. Running it again changes nothing, and installs a new version once
# its line below changes.
#
#   deploy/operators.sh kind-swisscoverage
#
# Each manifest is the one its project publishes with the release, checked
# against the checksum below before it is applied.
set -euo pipefail

context="${1:?usage: deploy/operators.sh <kubectl context>}"
kubectl=(kubectl --context "$context")

# The version, the address and the SHA-256 of each manifest.
envoy_gateway=(v1.10.0 https://github.com/envoyproxy/gateway/releases/download/v1.10.0/install.yaml
  f87f4d59b983aa760da52a2a0002c612028106fe69beefdf3d30cfb03905944e)
cert_manager=(v1.21.3 https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml
  c04a51295adda2b1a775146751f973e787190778c7f35180861d9678876e5c74)
cloudnative_pg=(1.30.2 https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v1.30.2/cnpg-1.30.2.yaml
  ea4cc355b394e10661d30c6b409cefb19029dd973bccb76b1ed8c789985bc68c)
barman_cloud=(v0.16.0 https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/v0.16.0/manifest.yaml
  aee614683892dd4b44ff9f7afaca55254f1c28de17abbaa0552bf2e1228f7155)

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# enable_gateway_api <manifest>: cert-manager solves the HTTP-01 challenges
# of Let's Encrypt with routes it attaches to a Gateway (decision 33), once
# its controller is told to. The flag goes into the manifest itself, after
# its checksum is checked, so that applying it again keeps the flag.
enable_gateway_api() {
  local flag='- --max-concurrent-challenges=60'
  [[ "$(grep -c -- "^ *$flag\$" "$1")" == 1 ]] || {
    echo "cert-manager's manifest no longer has one line '$flag'"
    exit 1
  }
  sed -i.orig "s|^\( *\)$flag\$|&\n\1- --enable-gateway-api|" "$1"
  [[ "$(grep -c -- '- --enable-gateway-api$' "$1")" == 1 ]] || {
    echo "the Gateway API was not enabled in cert-manager's manifest"
    exit 1
  }
}

# apply <name> <version> <address> <sha256>
apply() {
  echo "Installing $1 $2"
  curl -sSfL --retry 3 -o "$work/$1.yaml" "$3"
  echo "$4  $work/$1.yaml" | shasum -a 256 -c --quiet -
  if [[ "$1" == cert-manager ]]; then
    enable_gateway_api "$work/$1.yaml"
  fi
  # Server-side: CloudNativePG's definitions are too large for the
  # annotation a client-side apply keeps. Tried again for a while: the
  # plugin's certificates need cert-manager's webhook, which may refuse them
  # for a few seconds after it is available.
  for _ in $(seq 12); do
    "${kubectl[@]}" apply --server-side --force-conflicts -f "$work/$1.yaml" >/dev/null && return 0
    sleep 5
  done
  "${kubectl[@]}" apply --server-side --force-conflicts -f "$work/$1.yaml" >/dev/null
}

# Envoy Gateway's manifest comes first: it holds the Gateway API that
# cert-manager looks for when it starts. The three then start side by side,
# and the plugin once cert-manager and CloudNativePG, which it needs, run.
apply envoy-gateway "${envoy_gateway[@]}"
apply cert-manager "${cert_manager[@]}"
apply cloudnative-pg "${cloudnative_pg[@]}"
"${kubectl[@]}" -n cert-manager wait --for=condition=Available deployment --all --timeout=5m
"${kubectl[@]}" -n cnpg-system rollout status deployment/cnpg-controller-manager --timeout=5m

apply barman-cloud "${barman_cloud[@]}"
"${kubectl[@]}" -n envoy-gateway-system rollout status deployment/envoy-gateway --timeout=5m
"${kubectl[@]}" -n cnpg-system rollout status deployment/barman-cloud --timeout=5m
