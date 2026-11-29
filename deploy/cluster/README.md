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
| `github-access.yaml`   | GitHub's access: a service account that may upgrade the release `swisscoverage`, and reads no secret.                                        |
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
```

And the programs, with GitHub's access and the images that CI published
from a commit of `main`. Until the hostnames point at the cluster (task 8
of step 6), Let's Encrypt cannot check them, so the certificate is the
self-signed one:

```sh
deploy/cluster/github-kubeconfig.sh infomaniak-swisscoverage > <file only you read>
HELM_DRIVER=configmap helm --kubeconfig <that file> -n swisscoverage \
  upgrade --install swisscoverage deploy/charts/swisscoverage \
  --set images.backend=ghcr.io/mathieumaf/swisscoverage-backend:<commit> \
  --set images.web=ghcr.io/mathieumaf/swisscoverage-web:<commit> \
  --set images.pullPolicy=Always \
  --set gateway.issuer.name=self-signed --wait
```

`kubectl --context infomaniak-swisscoverage -n swisscoverage get gateway swisscoverage`
then shows the load balancer's address, where the site answers with
`curl -k --resolve swisscoverage.ch:443:<address> https://swisscoverage.ch/fr/`.
