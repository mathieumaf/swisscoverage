# The public cluster

The public instance runs on Infomaniak's Kubernetes Service, with the shared
control plane and two nodes of 2 vCPU and 4 GB
([decision 30](../../docs/decisions.md)). This directory holds what the
cluster has around the charts of [`deploy/charts`](../charts), and how to
set it up. The throwaway cluster of [`deploy/kind`](../kind) uses the same
namespace, Gateway settings and GitHub access, to prove them first.

| File                   | What it holds                                                                                                                                |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `setup.sh`             | Installs what follows, and creates the secrets the charts name.                                                                              |
| `public.yaml`          | The `GatewayClass` of the Gateway, behind Infomaniak's load balancer, with two proxies; the issuers of Let's Encrypt, and a self-signed one. |
| `namespace.yaml`       | The namespace `swisscoverage`, which refuses any pod below Kubernetes' restricted security level.                                            |
| `gateway-policy.yaml`  | Envoy Gateway's settings for the Gateway: escaped slashes kept as they come.                                                                 |
| `github-access.yaml`   | GitHub's access: a service account that may upgrade the release `swisscoverage`, and whose Role reads no Secret.                             |
| `github-policy.yaml`   | What that access may run: the project's images, with the Secrets the programs need, and none of the database's resources.                    |
| `github-kubeconfig.sh` | Prints the kubeconfig of that access, for GitHub's protected environment.                                                                    |
| `database.yaml`        | The values of the release `database`: the backups in Infomaniak's object storage in Geneva.                                                  |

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

And the programs, with GitHub's access and the images that CI published
from a commit of `main`. Until the hostnames point at the cluster (task 8
of step 6), Let's Encrypt cannot check them, so the certificate is the
self-signed one:

```sh
(
github="$(mktemp)" && trap 'rm -f "$github"' EXIT
deploy/cluster/github-kubeconfig.sh infomaniak-swisscoverage >"$github"
HELM_DRIVER=configmap helm --kubeconfig "$github" -n swisscoverage \
  upgrade --install swisscoverage deploy/charts/swisscoverage \
  --set images.backend=ghcr.io/mathieumaf/swisscoverage-backend:<commit> \
  --set images.web=ghcr.io/mathieumaf/swisscoverage-web:<commit> \
  --set images.pullPolicy=Always \
  --set gateway.issuer.name=self-signed --wait
)
kubectl --context infomaniak-swisscoverage -n swisscoverage \
  wait gateway/swisscoverage --for=condition=Programmed --timeout=10m
```

`mktemp` makes a new file that only its owner reads, and the subshell
deletes it when the upgrade ends: it holds GitHub's token.

`kubectl --context infomaniak-swisscoverage -n swisscoverage get gateway swisscoverage`
then shows the load balancer's address, where the site answers with
`curl -k --resolve swisscoverage.ch:443:<address> https://swisscoverage.ch/fr/`.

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

## Accepting only Cloudflare

Once the hostnames point at Cloudflare and Cloudflare proxies them (task 8
of step 6), the Gateway's Service accepts Cloudflare's addresses alone
([decision 36](../../docs/decisions.md)): their list, from
`https://www.cloudflare.com/ips-v4`, goes under
`envoyService.loadBalancerSourceRanges` in `public.yaml`, which
`kubectl apply` puts in place. The load balancer has an IPv4 address only,
so Cloudflare's IPv6 ranges have no place there. To serve without
Cloudflare, remove the list and apply the file again.
