#!/usr/bin/env bash
# Deploys the release swisscoverage, as the workflow Deploy of
# .github/workflows/deploy.yml does: with GitHub's access, of the kubeconfig
# it is given, and Helm's records in ConfigMaps. The two images change one
# at a time, in the order that keeps the website from calling an API older
# than the one it was built for: forward, the API's first; back, to an
# earlier version, the website's first. Each step runs the migrations of
# its backend image first, waits for its pods, and prints the migrations'
# log. A release that does not exist yet is installed in one step.
#
#   deploy/cluster/deploy.sh <kubeconfig> <forward|back> <backend image> <web image> <chart> [<helm upgrade arguments>...]
#
# It acts on the cluster of that kubeconfig, which AGENTS.md says who may
# name.
set -euo pipefail

usage="usage: deploy/cluster/deploy.sh <kubeconfig> <forward|back> <backend image> <web image> <chart> [<helm upgrade arguments>...]"
kubeconfig="${1:?$usage}"
direction="${2:?$usage}"
backend="${3:?$usage}"
web="${4:?$usage}"
chart="${5:?$usage}"
shift 5
case "$direction" in
  forward | back) ;;
  *) echo "$usage" >&2; exit 2 ;;
esac

release=swisscoverage
namespace=swisscoverage
extra=("$@")
# GitHub's access reads no Secret: Helm keeps this release's records in
# ConfigMaps.
export HELM_DRIVER=configmap
helm=(helm --kubeconfig "$kubeconfig" --namespace "$namespace")
kubectl=(kubectl --kubeconfig "$kubeconfig" --namespace "$namespace")

# upgrade <backend image> <web image>
upgrade() {
  echo "Deploying the backend's image $1 and the website's $2."
  "${helm[@]}" upgrade --install "$release" "$chart" ${extra[@]+"${extra[@]}"} \
    --set "images.backend=$1" --set "images.web=$2" --wait --timeout 10m
  "${kubectl[@]}" logs job/swisscoverage-migrate
  deployed_backend="$1" deployed_web="$2"
}

# The images that run now, when the release exists; an error here stops
# the deployment rather than changing both images at once. The first step
# changes one of them.
deployed_backend="" deployed_web=""
if [[ -n "$("${helm[@]}" list --all --filter "^$release\$" --short)" ]]; then
  values="$("${helm[@]}" get values "$release" --all --output json)"
  current_backend="$(jq -r .images.backend <<<"$values")"
  current_web="$(jq -r .images.web <<<"$values")"
  if [[ "$direction" == forward && "$backend" != "$current_backend" ]]; then
    upgrade "$backend" "$current_web"
  elif [[ "$direction" == back && "$web" != "$current_web" ]]; then
    upgrade "$current_backend" "$web"
  fi
fi

# The other image, or the chart and its values when neither image changed.
if [[ "$backend" != "$deployed_backend" || "$web" != "$deployed_web" ]]; then
  upgrade "$backend" "$web"
fi

# Helm does not wait for the Gateway's proxies.
"${kubectl[@]}" wait gateway/swisscoverage --for=condition=Programmed --timeout=5m
