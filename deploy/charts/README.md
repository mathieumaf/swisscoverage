# The Helm charts

swisscoverage runs on Kubernetes as two Helm releases in one namespace
([decision 35](../../docs/decisions.md)):

- **`database`**, from [`database/`](database): PostgreSQL with PostGIS,
  run by CloudNativePG as a primary and a replica, the roles of the import
  and the API, and the backups to object storage.
- **`swisscoverage`**, from [`swisscoverage/`](swisscoverage): the
  programs, from the images that CI publishes. Today, the migrations, which
  run before each installation and upgrade. The API, the website and the
  daily import join it next (step 6 of the [roadmap](../../docs/roadmap.md)).

A rollback of the programs leaves the database as it is, and uninstalling
either release leaves the database, its volumes and its backups: deleting
them is done on purpose, with `kubectl`.

## What the cluster needs first

- The operators, at the versions [`deploy/operators.sh`](../operators.sh)
  pins: cert-manager, CloudNativePG, and CloudNativePG's Barman Cloud
  plugin. `deploy/operators.sh <context>` installs them.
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

```sh
helm upgrade --install database deploy/charts/database -n swisscoverage \
  --set backups.destinationPath=s3://<bucket>/ \
  --set backups.endpointURL=<address of the store> --wait
helm upgrade --install swisscoverage deploy/charts/swisscoverage -n swisscoverage \
  --set images.backend=ghcr.io/mathieumaf/swisscoverage-backend:<commit> --wait
```

Install the database first: the migrations of the second release connect to
it, as its owner, over TLS checked against the cluster's own authority, and
need the roles of the import and the API, which CloudNativePG creates once
the database is ready. Each upgrade of `swisscoverage` runs the migrations
of its image first, in the job `swisscoverage-migrate`, whose logs stay
until the next upgrade; when they fail, Helm stops, and nothing else of the
release changes. `helm rollback swisscoverage` runs none: the schema stays
compatible with the previous version of the program.

A new PostGIS image, in `image`, or new `parameters`, restart the replica
first, then switch the primary to it, and restart the former primary as a
replica. CloudNativePG does that after Helm has returned, which waits only
for the cluster to be ready, and `kubectl get cluster database` shows it.
Migrations that run during the switch are tried again. Change the image and
the parameters in separate upgrades: CloudNativePG refuses both at once. A
new major version of PostgreSQL is another procedure, which stops the
database: read CloudNativePG's documentation on major upgrades first.

## Restoring from the backups

The backups of a cluster are under its name in the object store: the
release's, `database`, unless `backups.serverName` says otherwise. A new
cluster restored from them archives under a name of its own, since the one
it was restored from already holds a history:

```sh
helm upgrade --install database deploy/charts/database -n swisscoverage \
  --set backups.destinationPath=s3://<bucket>/ \
  --set backups.endpointURL=<address of the store> \
  --set recovery.enabled=true,recovery.serverName=database \
  --set backups.serverName=database-2 --wait
```

That restores up to the last write-ahead log archived. Then run the
`swisscoverage` release again, which applies any migration the backup
lacks.

## The throwaway cluster

[`deploy/kind/`](../kind) holds a cluster for this machine and for CI, in
Docker: `deploy/kind/up.sh` creates it and installs both releases, with an
object store of its own for the backups, and `deploy/kind/check.sh` checks
what the database promises, a restore and a failover included. `AGENTS.md`,
under Proof, says how to run them.
