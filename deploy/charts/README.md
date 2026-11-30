# The Helm charts

swisscoverage runs on Kubernetes as two Helm releases in one namespace
([decision 35](../../docs/decisions.md)):

- **`database`**, from [`database/`](database): PostgreSQL with PostGIS,
  run by CloudNativePG as a primary and a replica, the roles of the import
  and the API, and the backups to object storage.
- **`swisscoverage`**, from [`swisscoverage/`](swisscoverage): the
  programs, from the images that CI publishes. The migrations, which run
  before each installation and upgrade; the API and the website, twice
  each; the daily import; the Gateway and its routes for the public
  hostnames, with their certificate; and the network policies that keep
  each program to what it needs.

A rollback of the programs leaves the database as it is, and uninstalling
either release leaves the database, its volumes and its backups: deleting
them is done on purpose, with `kubectl`.

## What the cluster needs first

- The operators, at the versions [`deploy/operators.sh`](../operators.sh)
  pins: Envoy Gateway, with the Gateway API, cert-manager, CloudNativePG,
  and CloudNativePG's Barman Cloud plugin. `deploy/operators.sh <context>`
  installs them.
- A `GatewayClass` for Envoy Gateway, named in `gateway.className`, and an
  issuer of cert-manager, named in `gateway.issuer`, that can sign the
  public hostnames: Let's Encrypt with HTTP-01 challenges
  ([decision 33](../../docs/decisions.md)), whose solver attaches its routes
  to the Gateway `swisscoverage`, on its listener `http`. cert-manager
  acts on such a solver only with its Gateway API support enabled, which
  `deploy/operators.sh` turns on.
- Envoy Gateway's settings for that Gateway, which the chart does not hold
  since they are not the Gateway API's: a `ClientTrafficPolicy` that keeps
  escaped slashes as they come, as
  [`deploy/cluster/gateway-policy.yaml`](../cluster/gateway-policy.yaml) does. A
  station's identifier may hold a slash, as `%2F`, which Envoy otherwise
  turns into a slash and redirects.
- A network plugin that enforces network policies.
- A default storage class, or one named in `storage.storageClass`.
- In the namespace, three secrets that the charts do not create, so that
  no password passes through Helm, its releases or GitHub:

  ```sh
  kubectl -n swisscoverage create secret generic database-ingest \
    --type=kubernetes.io/basic-auth \
    --from-literal=username=swisscoverage_ingest \
    --from-literal=password="$(openssl rand -hex 32)"
  kubectl -n swisscoverage create secret generic database-api \
    --type=kubernetes.io/basic-auth \
    --from-literal=username=swisscoverage_api \
    --from-literal=password="$(openssl rand -hex 32)"
  kubectl -n swisscoverage create secret generic database-backups \
    --from-literal=ACCESS_KEY_ID=<key> \
    --from-literal=ACCESS_SECRET_KEY=<secret>
  ```

  The first two are the passwords of the import's and the API's roles,
  which CloudNativePG sets in the database, and changes when the secret
  changes. The third is the object store's key. CloudNativePG creates the
  owner's password itself, in `database-app`.

## Installing and upgrading

The settings of the database go in a file of values, `database.yaml`
below, kept for every later upgrade:

```yaml
backups:
  destinationPath: s3://<bucket>/
  endpointURL: <address of the store>
```

```sh
helm upgrade --install database deploy/charts/database -n swisscoverage \
  -f database.yaml --wait
kubectl -n swisscoverage wait cluster/database --for=condition=Ready --timeout=10m
kubectl -n swisscoverage get cluster database \
  -o jsonpath='{.status.managedRolesStatus.byStatus.reconciled}'
HELM_DRIVER=configmap helm upgrade --install swisscoverage deploy/charts/swisscoverage -n swisscoverage \
  --set images.backend=ghcr.io/mathieumaf/swisscoverage-backend:<commit> \
  --set images.web=ghcr.io/mathieumaf/swisscoverage-web:<commit> --wait
kubectl -n swisscoverage wait gateway/swisscoverage --for=condition=Programmed --timeout=5m
```

Helm keeps the records of the release `swisscoverage` in ConfigMaps, as
GitHub's access, whose Role reads no Secret, requires: every `helm` command on
that release says `HELM_DRIVER=configmap`, or it finds no release, and
would install a second one beside it. The release `database` keeps its
records in Secrets, as Helm does by default, and only the maintainer's
access touches it. A throwaway cluster made before the records moved
holds the programs' release in Secrets: `kind delete cluster --name
swisscoverage` and `deploy/kind/up.sh` start it again.

Install the database first: the migrations of the second release connect to
it, as its owner, over TLS checked against the cluster's own authority. The
first time, they also need the roles of the import and the API, which
CloudNativePG creates once the database is ready: start the second release
once the third command lists both, `swisscoverage_ingest` and
`swisscoverage_api`, as `deploy/kind/up.sh` does. Each upgrade of `swisscoverage` runs the migrations
of its image first, in the job `swisscoverage-migrate`, whose logs stay
until the next upgrade; when they fail, Helm stops, and nothing else of the
release changes. `HELM_DRIVER=configmap helm rollback swisscoverage` runs
none: the schema stays
compatible with the previous version of the program.

A new PostGIS image, in `image`, or new `parameters`, restart the replica
first, then switch the primary to it, and restart the former primary as a
replica. CloudNativePG does that after Helm has returned, which waits only
for the cluster to be ready, and `kubectl get cluster database` shows it.
Migrations that run during the switch are tried again. Change the image and
the parameters in separate upgrades: CloudNativePG refuses both at once. A
new major version of PostgreSQL is another procedure, which stops the
database: read CloudNativePG's documentation on major upgrades first.

## The programs

- **What is public.** The Gateway answers on ports 80 and 443 for the
  hostnames of `hosts`. HTTP redirects to HTTPS. The website's hostname
  reaches the website; the API's reaches the API under `/v1`, the paths of
  its contract, and its probes stay inside the cluster; the hostnames of
  `hosts.redirects` redirect to the website's, at the same path. The
  certificate covers every hostname, in the secret `swisscoverage-tls`,
  signed by the issuer of `gateway.issuer`.
- **The order of an upgrade.** The API goes first and the website after,
  so that the website never calls an API older than the one it was built
  for, and in the other order for a rollback: upgrade with the new
  `images.backend` and the website's image unchanged, then again with the
  new `images.web`. The migrations run before the first.
  [`deploy/cluster/deploy.sh`](../cluster/deploy.sh) upgrades in that
  order, which the workflow Deploy uses.
- **The import** runs at the hours of `ingest.schedule`, in UTC, and loads
  what the archive holds that the database does not: a run with nothing new
  changes nothing. To run it now:
  `kubectl -n swisscoverage create job --from=cronjob/swisscoverage-ingest ingest-now`,
  then `kubectl -n swisscoverage logs -f job/ingest-now`.
- **Network policies.** The Gateway's proxies reach the website and the
  API; the website reaches the API; the API, the import and the migrations
  reach the database, which admits them and nothing else of the namespace;
  the import also reaches HTTPS outside the private ranges, for the archive. Every program
  reaches the cluster's DNS. Nothing else goes in or out of the programs.

## Restoring from the backups

The backups of a cluster are under its name in the object store: the
release's, `database`, unless `backups.serverName` says otherwise.
CloudNativePG restores only when it creates a cluster, so the cluster
`database` must be gone first, if it is not already, and its daily backup
with it, which then takes a first backup of the restored cluster as soon as
it is created again:

```sh
kubectl -n swisscoverage delete cluster database
kubectl -n swisscoverage delete scheduledbackup database-daily
```

The first deletes the cluster with its volumes. Then `database.yaml`
becomes, for this upgrade and every later one:

```yaml
backups:
  destinationPath: s3://<bucket>/
  endpointURL: <address of the store>
  # A name of its own, since the one it is restored from already holds a
  # history.
  serverName: database-2
recovery:
  enabled: true
  # The name the backups to restore are under.
  serverName: database
```

```sh
helm upgrade --install database deploy/charts/database -n swisscoverage \
  -f database.yaml --wait
kubectl -n swisscoverage wait cluster/database --for=condition=Ready --timeout=10m
```

That restores up to the last write-ahead log archived, and gives the owner
a new password. Keep these values: without them, the next upgrade would
archive under `database` again, on top of the history the cluster came
from. Then run the `swisscoverage` release again, which applies
any migration the backup lacks.

## The throwaway cluster

[`deploy/kind/`](../kind) holds a cluster for this machine and for CI, in
Docker: `deploy/kind/up.sh` creates it and installs both releases, with an
object store of its own for the backups, an archive of its own for the
import, a `GatewayClass` reached inside the cluster only and a certificate
authority of its own, and `deploy/kind/check.sh` checks what both releases
promise, a restore, the network policies and a failover included. `AGENTS.md`,
under Proof, says how to run them.
