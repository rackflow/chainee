# chainee

A platform that turns a project into a ready-to-work space: identity, forge
access, specs, an agent and a chat room, all wired before anyone asks.

Kubernetes operator (Go), a client (Go), and configuration for the services it
drives.

## Start here

| If you want to | Read |
|---|---|
| run it on a machine, from nothing to a working project | `operator/docs/CRASH-COURSE.md` |
| know what gets created and who can reach it | `operator/docs/END-TO-END.md` |
| understand why it is built this way | `operator/ARCHITECTURE.md` and `operator/docs/adr/` |
| use the client | `cli/README.md` |
| change a service's configuration | `operator/bricks/README.md` |
| understand the agent model: templates, harnesses, capabilities | `docs/agents.md` |
| understand budgets: specifying one, what is enforced, the security model | `docs/budgets.md` |
| see what work is open on this deployment | `.tasks/` |
| change the host: firewall, unwanted services | `provision/README.md` |

## Layout

```
api/         the kinds, and nothing else
operator/    reconcilers and service clients
cli/         the client
web/         the console: a browser front door over the cluster
images/      the workspace image agents run in
operator/bricks/    configuration of the services the platform drives
provision/          machine state: firewall, absent services
scripts/            maintenance
docs/               the design, for readers outside this repository

One Go module at the root (`chainee.org/chainee`), so `go build ./...`,
`go vet ./...` and `go test ./...` work from the top and CI is one job rather than
four.

`api` is the only shared package. The CLI reads and writes platform objects; it
never talks to the services directly. The operator is the only writer.

## Requirements

- a host with Kubernetes (k3s is enough)
- the services the platform uses: a forge, an identity provider, a messaging
  server, and agentgateway for model access
- Go to build, `kubectl` to deploy

## Build

```sh
go build ./...        # everything
go vet ./...          # everything
go test ./...         # everything
cd cli && make build  # the client, with a version stamped in
```

## Deploy

```sh
kubectl apply -f operator/config/crd/
export NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' | awk '{print $1}')
export REGISTRY_IP=$(kubectl -n factory-system get svc registry -o jsonpath='{.spec.clusterIP}')
# the public base the bricks were configured with, and the credentials the
# platform presents to them: see operator/docs/END-TO-END.md, "Addresses"
export PUBLIC_SCHEME=https
export FORGE_HOST=forge.example.org IDENTITY_HOST=auth.example.org CHAT_HOST=chat.example.org
export IDENTITY_TOKEN=<identity provider token>
export FORGE_ADMIN_USER=<forge admin> FORGE_ADMIN_PASSWORD=<its password>
envsubst < operator/examples/platform.yaml | kubectl apply -f -
envsubst < operator/config/deploy/operator.yaml | kubectl apply -f -
```

The full sequence, including the services and the images, is in the crash
course.
