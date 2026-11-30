#!/usr/bin/env bash
# Prints, on standard output, a kubeconfig that acts as the service account
# of deploy/cluster/github-access.yaml in the cluster of the kubectl context
# it is given: the address and the authority of that cluster, and the
# account's token. It is what GitHub's deployment workflow connects with.
# It holds a credential: write it to a file only this user reads, or
# straight into GitHub's protected environment, never into the repository.
#
#   deploy/cluster/github-kubeconfig.sh <kubectl context> > <file>
set -euo pipefail

context="${1:?usage: deploy/cluster/github-kubeconfig.sh <kubectl context>}"
kubectl=(kubectl --context "$context" --namespace swisscoverage)

# Kubernetes fills the token in shortly after the Secret is created.
for _ in $(seq 30); do
  token="$("${kubectl[@]}" get secret github-deploy-token -o 'jsonpath={.data.token}')"
  [[ -n "$token" ]] && break
  sleep 1
done
[[ -n "$token" ]] || { echo "the secret github-deploy-token holds no token" >&2; exit 1; }

server="$(kubectl config view --minify --context "$context" -o 'jsonpath={.clusters[0].cluster.server}')"
authority="$("${kubectl[@]}" get secret github-deploy-token -o 'jsonpath={.data.ca\.crt}')"

cat <<KUBECONFIG
apiVersion: v1
kind: Config
clusters:
  - name: swisscoverage
    cluster:
      server: $server
      certificate-authority-data: $authority
users:
  - name: github-deploy
    user:
      token: $(printf '%s' "$token" | base64 -d)
contexts:
  - name: github-deploy
    context:
      cluster: swisscoverage
      user: github-deploy
      namespace: swisscoverage
current-context: github-deploy
KUBECONFIG
