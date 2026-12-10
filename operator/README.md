# Operator

Watches the platform's objects and makes the services match them. One reconciler
per kind that touches an external service; everything else is a field.

## What it reconciles

| Kind | What it does |
|---|---|
| `Provider` | checks a capability is reachable and its credentials exist |
| `Project` | owns the namespace, copies platform secrets, reports readiness |
| `Member` | verifies the person exists in the directory, grants forge access |
| `Repository` | creates or imports a repository, grants the team access |
| `Agent` | identity, credentials, spec bundle, workspace |
| `Room` | creates the chat room, invites members and the agent's bot |
| `Template` / `Harness` | behaviour and execution, consumed by `Agent` |

## Layout

```
cmd/                   entrypoint, flags, wiring
internal/controllers/  one file per kind
internal/clients/      identity, forge, messaging, platform resolver
config/crd/            generated from api/v1
config/deploy/         namespace, RBAC, deployment
config/registry/       in-cluster image registry
bricks/                configuration of the services it drives
docs/                  crash course, end-to-end, ADRs, task plans
examples/              platform objects and a sample project
```

## Build and deploy

```sh
# from the repository root, so the api module resolves
docker build -t chainee/operator:v0.5.4 .
kubectl apply -f operator/config/crd/
envsubst < operator/config/deploy/operator.yaml | kubectl apply -f -
```

Version pins live in `config/deploy/operator.yaml` and
`examples/platform.yaml`; nothing else hardcodes an image tag.

## Changing the API

`config/crd/` is generated, never hand-written. A new kind or field is a change to
`api/v1/types.go` with its kubebuilder markers, then:

```sh
controller-gen object:headerFile="" paths=./api/...
controller-gen crd paths=./api/... output:crd:dir=config/crd
```

Then re-apply the CRDs. A field that becomes required will show up as an error on
every existing object that lacks it — that is intended.

Do not copy CRDs in from elsewhere: `ai-code-factory/operator/crds/` holds the
pre-Kubernetes drafts, useful as a record of the schemas that were considered and
wrong as a source.

## Where the design is written

- `ARCHITECTURE.md` — kinds, controllers, the mapping to Kubernetes, decisions
- `docs/adr/` — decisions with their reasoning and what they exclude
- `docs/END-TO-END.md` — the chain from a project to a working session
- `docs/CRASH-COURSE.md` — commands only
