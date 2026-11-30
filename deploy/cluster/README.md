# The public cluster

The public instance runs on Infomaniak's Kubernetes Service, with the shared
control plane and two nodes of 2 vCPU and 4 GB
([decision 30](../../docs/decisions.md)). This directory holds what the
cluster has around the charts of [`deploy/charts`](../charts), and how to
set it up. The throwaway cluster of [`deploy/kind`](../kind) uses the same
namespace, Gateway settings and GitHub access, to prove them first.

| File                   | What it holds                                                                                                                                                                |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `setup.sh`             | Installs what follows, and creates the secrets the charts name.                                                                                                              |
| `public.yaml`          | The `GatewayClass` of the Gateway, behind Infomaniak's load balancer, which accepts Cloudflare alone, with two proxies; the issuers of Let's Encrypt, and a self-signed one. |
| `namespace.yaml`       | The namespace `swisscoverage`, which refuses any pod below Kubernetes' restricted security level.                                                                            |
| `gateway-policy.yaml`  | Envoy Gateway's settings for the Gateway: escaped slashes kept as they come.                                                                                                 |
| `github-access.yaml`   | GitHub's access: a service account that may upgrade the release `swisscoverage`, and whose Role reads no Secret.                                                             |
| `github-policy.yaml`   | What that access may run: the project's images, with the Secrets the programs need, and none of the database's resources.                                                    |
| `github-kubeconfig.sh` | Prints the kubeconfig of that access, for GitHub's protected environment.                                                                                                    |
| `database.yaml`        | The values of the release `database`: the backups in Infomaniak's object storage in Geneva.                                                                                  |
| `swisscoverage.yaml`   | The values of the release `swisscoverage`, which every deployment gives it: the issuer of its certificate.                                                                   |
| `deploy.sh`            | Deploys the release `swisscoverage` with GitHub's access, one image at a time, as the workflow Deploy does.                                                                  |
| `check-import.sh`      | Checks that the public API serves what the archive held at the last run of the import, as the workflow "Import is current" does.                                             |

## Access

The cluster's kubeconfig, from Infomaniak's Manager, gives full
administrator rights. It stays on the maintainer's machine, in
`~/.kube/swisscoverage-infomaniak.yaml`, readable by its owner only, with
its context named `infomaniak-swisscoverage`, and never in the repository
or in a message. Every command below names that context; `AGENTS.md` says
when a command may run against it.

## Setting it up

```sh
export KUBECONFIG=~/.kube/swisscoverage-infomaniak.yaml
deploy/cluster/setup.sh infomaniak-swisscoverage <key file> <secret file>
```

The two files hold the key and the secret of the object store, which
Infomaniak gives as EC2 credentials, for the bucket `swisscoverage-backups`
in `gva2`. They are read once, into the secret `database-backups`. The
passwords of the import's and the API's roles are random and created in the
cluster.

Then the database, as in [`deploy/charts/README.md`](../charts/README.md):

```sh
helm --kube-context infomaniak-swisscoverage -n swisscoverage \
  upgrade --install database deploy/charts/database -f deploy/cluster/database.yaml --wait
kubectl --context infomaniak-swisscoverage -n swisscoverage \
  wait cluster/database --for=condition=Ready --timeout=10m
kubectl --context infomaniak-swisscoverage -n swisscoverage get cluster database \
  -o jsonpath='{.status.managedRolesStatus.byStatus.reconciled}'
```

The last command lists `swisscoverage_ingest` and `swisscoverage_api` once
CloudNativePG has created both roles, which the first migrations need: run
it again until it names both, before going on.

And the programs, through the workflow Deploy below.

## Deploying

The workflow Deploy, of `.github/workflows/deploy.yml`, deploys the
programs of a commit of `main`, whose images CI published:

1. In the repository's Actions, under Deploy, Run workflow, on `main`,
   with the full hash of the commit, or nothing for the latest of `main`:

   ```sh
   gh workflow run deploy.yml --ref main -f commit=<commit>
   ```

2. The run waits for the maintainer's approval, in the environment
   `production`: Review deployments, then Approve and deploy.

It deploys the images by their digest, with the chart of that commit and
the values of `swisscoverage.yaml` on `main`, through `deploy.sh`: the
API's image first, then the website's, each step after the migrations of
its backend image and once its pods are ready. Its summary names the
commit and the images.

A rollback is the same workflow, with the commit that ran before, as the
summary of the deployment names it. A commit older than the one running
goes the other way: the website first, then the API. The migrations of
the older image leave the newer schema alone.

The website's errors are never kept, so that Cloudflare does not keep a
404 for a script that one build lacks while both answer, during an update.
A website image without `web/src/middleware.ts` sends no such header:
after the first deployment that replaces one, or a rollback to one, purge
Cloudflare's cache (Caching, Configuration, Purge Everything).

The environment `production` holds GitHub's access, as the secret
`KUBECONFIG`, which only a run of `main` reads, once approved. Its token
does not expire. To replace it, as after a leak, the maintainer deletes
the secret `github-deploy-token` of the namespace, which revokes it, runs
`setup.sh` again, which creates a new one, and stores that one, without it
passing through a file or the screen:

```sh
deploy/cluster/github-kubeconfig.sh infomaniak-swisscoverage |
  gh secret set KUBECONFIG --env production --repo mathieumaf/swisscoverage
```

The site answers on its hostnames, through Cloudflare. The load balancer's
address, which
`kubectl --context infomaniak-swisscoverage -n swisscoverage get gateway swisscoverage`
shows, answers Cloudflare alone.

## Watching the import

The workflow "Import is current", of `.github/workflows/import.yml`, runs
`check-import.sh` against `https://api.swisscoverage.ch` and fails when
the API does not serve the newest snapshot the archive held at the last
run of the import ([decision 38](../../docs/decisions.md)). GitHub
e-mails a failed run to whoever started it, and, for a scheduled run, to
whoever last changed its schedule, as long as their notifications for
Actions are on. It runs at 06:15, 12:15 and 18:15 UTC, 45 minutes after
each run of the import.

To find what failed, as the maintainer:

```sh
kubectl --context infomaniak-swisscoverage -n swisscoverage get cronjob,jobs
kubectl --context infomaniak-swisscoverage -n swisscoverage logs job/<the latest swisscoverage-ingest job>
```

## What the cluster showed

Set up on 29 November 2026, in Geneva's Data Center 3, with Kubernetes
1.37 and two nodes `a2-ram4-disk20-perf1`. The backups go to the bucket
`swisscoverage-backups`, in Data Center 4.

- **Network.** Cilium, which enforces the network policies. The cluster's
  DNS carries the label `k8s-app=coredns`, not `kube-dns` as in kind: the
  chart's policies accept both (`networkPolicy.dnsPods`).
- **Memory.** Each node leaves 2.4 GiB to the pods, of its 4 GB. The
  database's instances use about 220 MiB and the Gateway's proxies about
  130 MiB, so their requests in `database.yaml` and `public.yaml` match
  that: with the defaults, the second proxy found no room.
- **Volumes.** Cinder, of the class `csi-cinder-sc-retain`, whose volumes
  outlive their claim, and which can grow.
- **Load balancer.** Its address appears on the Gateway. It applies a list
  of allowed sources (`loadBalancerSourceRanges` on the Gateway's Service):
  within 20 seconds, an address left out gets no answer. It does not pass
  on the client's address: Envoy sees the load balancer's own. Its first
  creation failed once at Infomaniak (HTTP 500) and succeeded when the
  cloud controller tried again.
- **A drain.** Draining the primary's node took 39 seconds. CloudNativePG
  switched the primary to the other instance first; the API answered 500,
  then 503 while it was not ready, for about 30 seconds, and the website 3
  times in one second; everything else went on, on the other node. The
  replica waited for its node, and came back once it was uncordoned. The
  programs stay on the node that held them until the next deployment
  replaces them.
- **Deployments.** On 30 November 2026, the workflow Deploy deployed
  `9d31232`, the API first, in 54 seconds; rolled back to `4d193e7`, the
  website first, in 46 seconds; and deployed `9d31232` again, in 51
  seconds: the durations of each run's job, which starts once approved. The migrations had nothing
  to do. Through Cloudflare, a request to the website and one to the API
  about every second, 2,504 in all, answered 200 throughout.

## Accepting only Cloudflare

Cloudflare proxies the hostnames, and the Gateway's Service accepts
Cloudflare's addresses alone ([decision 36](../../docs/decisions.md)):
their list, from `https://www.cloudflare.com/ips-v4`, is under
`envoyService.loadBalancerSourceRanges` in `public.yaml`, which `setup.sh`
applies. The load balancer has an IPv4 address only, so Cloudflare's IPv6
ranges have no place there. When Cloudflare changes its list, the file
follows, and `setup.sh` runs again. To serve without Cloudflare, remove
the list, run `setup.sh` again, and point the DNS at the load balancer.

## Cloudflare

The domain's DNS and its proxy are set in Cloudflare's dashboard, not in
this repository ([decisions 32 and 33](../../docs/decisions.md)). On 30
November 2026, on the free plan:

| Where                               | What                                                                                                                     |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| DNS                                 | `A` records for `swisscoverage.ch`, `www` and `api` to the load balancer's address, proxied                              |
| DNS                                 | `TXT` `v=spf1 -all` and, on `_dmarc`, `v=DMARC1; p=reject; sp=reject; adkim=s; aspf=s`: the domain sends no e-mail       |
| SSL/TLS                             | Full (strict); minimum TLS 1.2; Always Use HTTPS off, since the origin redirects; Certificate Transparency Monitoring on |
| Caching, Browser Cache TTL          | Respect Existing Headers                                                                                                 |
| Security, Email Address Obfuscation | Off: it rewrites the pages                                                                                               |
| Security rules, rate limiting       | `API per address`: URI path starts with `/v1/`, 30 requests in 10 seconds per address, blocked 10 seconds                |

Rocket Loader and the other features that rewrite pages stay off, and no
AI crawler is blocked.
