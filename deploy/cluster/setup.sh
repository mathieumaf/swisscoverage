#!/usr/bin/env bash
# Sets up the public cluster for the charts of deploy/charts: the operators
# of deploy/operators.sh, its GatewayClass and the issuers of Let's Encrypt
# (public.yaml), the application's namespace, the Gateway's settings,
# GitHub's access, and the secrets the charts name. Running it again
# changes nothing that exists: a secret already there is left alone.
#
#   deploy/cluster/setup.sh <kubectl context> [<file with the key> <file with the secret>]
#
# The two files hold the object store's key and secret, for the backups,
# and are read only when the secret database-backups does not exist yet.
# It acts on the cluster of the context it is given, which AGENTS.md says
# who may name.
set -euo pipefail

context="${1:?usage: deploy/cluster/setup.sh <kubectl context> [<key file> <secret file>]}"
kubectl=(kubectl --context "$context")
namespace=swisscoverage

deploy/operators.sh "$context"
"${kubectl[@]}" apply -f deploy/cluster/public.yaml

for manifest in namespace gateway-policy github-access github-policy; do
  "${kubectl[@]}" apply -f "deploy/cluster/$manifest.yaml"
done

exists() { "${kubectl[@]}" -n "$namespace" get secret "$1" >/dev/null 2>&1; }

# The passwords of the import's and the API's roles: random, created here,
# and read by nobody but CloudNativePG and the programs.
for role in ingest api; do
  if ! exists "database-$role"; then
    "${kubectl[@]}" -n "$namespace" create secret generic "database-$role" \
      --type=kubernetes.io/basic-auth \
      --from-literal=username="swisscoverage_$role" \
      --from-file=password=<(openssl rand -hex 32 | tr -d "\n")
  fi
done

if ! exists database-backups; then
  # No apostrophe in these messages: bash 3.2, which macOS has, reads one
  # inside ${...:?...} as the start of a quotation.
  key="${2:?the secret database-backups does not exist: give the files with the key and the secret of the object store}"
  secret="${3:?give the file with the secret of the object store}"
  [[ -n "$(tr -d '\r\n' <"$key")" && -n "$(tr -d '\r\n' <"$secret")" ]] ||
    { echo "the files of the key and the secret must hold them" >&2; exit 1; }
  # Without the line break an editor may have left: it would sign every
  # request to the store wrong.
  "${kubectl[@]}" -n "$namespace" create secret generic database-backups \
    --from-file=ACCESS_KEY_ID=<(tr -d '\r\n' <"$key") \
    --from-file=ACCESS_SECRET_KEY=<(tr -d '\r\n' <"$secret")
fi

echo "The cluster of $context is set up. deploy/cluster/README.md says what comes next."
