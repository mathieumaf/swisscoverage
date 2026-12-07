# The public cluster

Infomaniak's Kubernetes Service: shared control plane, two nodes of 2 vCPU and
4 GB ([decision 30](../../docs/decisions.md)). This directory holds what the
cluster needs around the charts of [`deploy/charts`](../charts). The
throwaway cluster of [`deploy/kind`](../kind) uses the same namespace, Gateway
settings and GitHub access, to prove them first.

| File                   | What it does                                                                                                     |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `setup.sh`             | Installs everything below and creates the secrets the charts name                                                |
| `public.yaml`          | `GatewayClass` behind the load balancer (Cloudflare only, two proxies); Let's Encrypt and self-signed issuers    |
| `namespace.yaml`       | Namespace `swisscoverage`, which refuses pods below the restricted security level                                |
| `gateway-policy.yaml`  | Envoy Gateway settings: escaped slashes kept as they come                                                        |
| `github-access.yaml`   | GitHub's service account: may upgrade the release `swisscoverage`; its Role reads no Secret                      |
| `github-policy.yaml`   | What that account may run: the project's images, the Secrets the programs need, none of the database's resources |
| `github-kubeconfig.sh` | Prints that account's kubeconfig, for the environment `production`                                               |
| `database.yaml`        | Values of the release `database`: backups to Infomaniak's object storage in Geneva                               |
| `swisscoverage.yaml`   | Values of the release `swisscoverage`: the certificate issuer                                                    |
| `deploy.sh`            | Deploys `swisscoverage` with GitHub's access, one image at a time, as the workflow Deploy does                   |
| `check-import.sh`      | Checks that the public API serves what the archive held at the last import, as "Import is current" does          |

## Access

The kubeconfig from Infomaniak's Manager has full admin rights. It stays on
the maintainer's machine, in `~/.kube/swisscoverage-infomaniak.yaml`, readable
by its owner only, context `infomaniak-swisscoverage`, never in the repository
or a message. Every command below names that context. `AGENTS.md` says when a
command may run against it.

## Set up

```sh
export KUBECONFIG=~/.kube/swisscoverage-infomaniak.yaml
deploy/cluster/setup.sh infomaniak-swisscoverage <key file> <secret file>
```

The two files hold the object store's EC2 key and secret, for the bucket
`swisscoverage-backups` in `gva2`, read once into the secret
`database-backups`. The roles' passwords are random and created in the
cluster.

Then the database ([`deploy/charts/README.md`](../charts/README.md)):

```sh
helm --kube-context infomaniak-swisscoverage -n swisscoverage \
  upgrade --install database deploy/charts/database -f deploy/cluster/database.yaml --wait
kubectl --context infomaniak-swisscoverage -n swisscoverage \
  wait cluster/database --for=condition=Ready --timeout=10m
kubectl --context infomaniak-swisscoverage -n swisscoverage get cluster database \
  -o jsonpath='{.status.managedRolesStatus.byStatus.reconciled}'
```

Repeat the last command until it lists both `swisscoverage_ingest` and
`swisscoverage_api`: the first migrations need them. Then deploy the programs
with the workflow below.

## Deploy

1. Run the workflow Deploy (`.github/workflows/deploy.yml`) on `main`, with a
   full commit hash, or none for the latest:

   ```sh
   gh workflow run deploy.yml --ref main -f commit=<commit>
   ```

2. The maintainer approves it in the environment `production`: Review
   deployments, then Approve and deploy.

It deploys that commit's images by digest, with that commit's chart and the
values of `swisscoverage.yaml` on `main`, through `deploy.sh`: the API first,
then the website, each after its migrations and once its pods are ready. Its
summary names the commit and the images.

**Rollback:** the same workflow with the earlier commit. An older commit goes
the other way, website first. Older migrations leave a newer schema alone.

**Cloudflare cache:** the website's errors are never cached, so a script
missing during an update is not kept. A website image without
`web/src/middleware.ts` lacks that header: after the first deploy that
replaces one, or a rollback to one, purge Cloudflare's cache (Caching,
Configuration, Purge Everything).

**GitHub's token** is the secret `KUBECONFIG` of `production`, read only by an
approved run of `main`. It does not expire. To replace it (after a leak, for
example): delete the namespace's secret `github-deploy-token`, which revokes
it, run `setup.sh` again, then store the new one without a file or the screen:

```sh
deploy/cluster/github-kubeconfig.sh infomaniak-swisscoverage |
  gh secret set KUBECONFIG --env production --repo mathieumaf/swisscoverage
```

The load balancer's address
(`kubectl --context infomaniak-swisscoverage -n swisscoverage get gateway swisscoverage`)
answers Cloudflare alone.

## Watch the import

The workflow "Import is current" (`.github/workflows/import.yml`) runs
`check-import.sh` against `https://api.swisscoverage.ch` every hour, at
minute 15 ([decision 38](../../docs/decisions.md)). GitHub starts scheduled
runs hours late and drops many: whenever a run starts, it checks the last
scheduled import that started 45 minutes before it or more, against the
archive's indexes as they were 10 minutes before that import's time. It
fails when the API does not serve:

- the last snapshot of `snapshots.ndjson`, or a newer one;
- for Swisscom, Sunrise and Salt, the latest workbook of `deliveries.ndjson`
  ([decision 45](../../docs/decisions.md): state date, then day received, a
  file sent again counted once), compared with `latestFiles` of
  `GET /v1/cells/files` by state and SHA-256, or a later one the index lists
  now; and no file (`null`) for an operator without one, Salt today.

It also fails when the index holds what the import refuses without reading
the file: two files in conflict, or dates out of order. Each failure names
the snapshot, or the operator and the file. It stays red, as the import's
job does, until the maintainer acts:

| It names                      | The maintainer                                                                                                                                                                                                                                     |
| ----------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a file the API does not serve | reads the import's log (below). The latest file, refused for its rows: check it, then load it with `ingest -allow-drop <sha256>`. GitHub's access may not run the import with that argument (`github-policy.yaml`): no procedure for it exists yet |
| files in conflict             | keeps one in the archive's index; keeping the one not loaded means reloading the archive                                                                                                                                                           |
| dates out of order            | corrects the line in the archive's index                                                                                                                                                                                                           |

GitHub e-mails a failed run to whoever started it, or, for a scheduled run,
to whoever last changed its schedule, if their Actions notifications are on:
once a run, up to once an hour, while it lasts. To check by hand, it reads
only:

```sh
deploy/cluster/check-import.sh https://api.swisscoverage.ch
```

To find what failed:

```sh
kubectl --context infomaniak-swisscoverage -n swisscoverage get cronjob,jobs
kubectl --context infomaniak-swisscoverage -n swisscoverage logs job/<the latest swisscoverage-ingest job>
```

## Accept only Cloudflare

The Gateway's Service accepts Cloudflare's IPv4 ranges only
([decision 36](../../docs/decisions.md)): the list, from
`https://www.cloudflare.com/ips-v4`, is under
`envoyService.loadBalancerSourceRanges` in `public.yaml`. The load balancer
has no IPv6. When Cloudflare changes its list, update the file and run
`setup.sh` again. To serve without Cloudflare: remove the list, run `setup.sh`,
and point the DNS at the load balancer.

## Cloudflare settings

Set in Cloudflare's dashboard, free plan, as of 7 Dec 2026
([decisions 32, 33 and 49](../../docs/decisions.md)):

| Where                               | What                                                                                                         |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| DNS                                 | `A` for `swisscoverage.ch`, `www` and `api` to the load balancer, proxied                                    |
| DNS                                 | `TXT` `v=spf1 -all`; on `_dmarc`, `v=DMARC1; p=reject; sp=reject; adkim=s; aspf=s`: the domain sends no mail |
| SSL/TLS                             | Full (strict); TLS 1.2 minimum; Always Use HTTPS off (the origin redirects); CT monitoring on                |
| Caching, Browser Cache TTL          | Respect Existing Headers                                                                                     |
| Caching, Cache Rules                | `API tiles`, below                                                                                           |
| Security, Email Address Obfuscation | Off: it rewrites pages                                                                                       |
| Security rules, rate limiting       | `API per address`, below: 30 requests in 10 s per address, blocked 10 s                                      |

- **`API per address`** matches every path under `/v1/` except the cells'
  tiles. Its expression, as the dashboard's editor shows it:

  ```text
  (starts_with(http.request.uri.path, "/v1/") and not starts_with(http.request.uri.path, "/v1/cells/tiles/"))
  ```

- **`API tiles`** matches hostname `api.swisscoverage.ch` and a path that
  starts with `/v1/cells/tiles/`: eligible for cache; Edge TTL "Use
  cache-control header if present, bypass cache if not"; Browser TTL "Respect
  origin TTL".

A map loads a dozen tiles per view, and more while it moves: under the rate
limit, a visitor panning would be blocked
([decision 49](../../docs/decisions.md#49-cells-tiles-a-point-per-cell-then-per-position)).
Cloudflare keeps each tile the 5 minutes its `Cache-Control` allows.

Rocket Loader and other page-rewriting features stay off. No AI crawler is
blocked.

## What the cluster is like

Set up on 29 Nov 2026 in Geneva (Data Center 3), Kubernetes 1.37, two nodes
`a2-ram4-disk20-perf1`; backups in Data Center 4.

| Topic         | What to know                                                                                                                                         |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Network       | Cilium enforces the policies. DNS pods are labelled `k8s-app=coredns`, not `kube-dns`: the chart accepts both (`networkPolicy.dnsPods`)              |
| Memory        | 2.4 GiB per node for pods. Database instances use ~220 MiB, Gateway proxies ~130 MiB; their requests match, or the second proxy does not fit         |
| Volumes       | Cinder, class `csi-cinder-sc-retain`: volumes outlive their claim and can grow                                                                       |
| Load balancer | Applies `loadBalancerSourceRanges` within 20 s. Does not pass the client's address. Its first creation once failed (HTTP 500) and succeeded on retry |
| Node drain    | 39 s. The primary moved first; the API answered 500/503 for ~30 s, the website failed 3 times in one second. Programs stay put until the next deploy |
| Deployments   | 30 Nov 2026: deploy 54 s, rollback 46 s, redeploy 51 s; 2,504 requests through Cloudflare during them, all 200                                       |
