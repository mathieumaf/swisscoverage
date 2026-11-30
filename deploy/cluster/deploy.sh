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
}

# running <program>: the image of the program's Deployment, empty when it
# does not exist. Not Helm's values: its latest revision may be an upgrade
# that failed before it changed anything, such as at the migrations.
running() {
  "${kubectl[@]}" get deployment "$release-$1" --ignore-not-found \
    -o "jsonpath={.spec.template.spec.containers[?(@.name==\"$1\")].image}"
}
running_backend="$(running api)"
running_web="$(running web)"

# The image that goes first, with the other as it runs. Helm waits for
# every pod of the release, those it did not change included, so the
# second step starts once the first image is ready.
if [[ "$direction" == forward && -n "$running_web" && "$web" != "$running_web" ]]; then
  upgrade "$backend" "$running_web"
elif [[ "$direction" == back && -n "$running_backend" && "$backend" != "$running_backend" ]]; then
  upgrade "$running_backend" "$web"
fi
upgrade "$backend" "$web"

# Helm does not wait for the Gateway's proxies.
"${kubectl[@]}" wait gateway/swisscoverage --for=condition=Programmed --timeout=5m
