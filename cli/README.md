# chainee CLI

Client for a chainee platform. One binary, one job: make the platform usable
without knowing Kubernetes.

## Status

`version`, `status`, `doctor`, `apply`/`delete` and the noun/verb write commands
work. Nothing depends on a specific deployment.

## Install

```sh
make build        # bin/chainee
./bin/chainee --help
```

## Commands

```
chainee version                      # client version, commit, build date

chainee team add payments --owner samuel@factory.local
chainee project add gamma --team payments --owner samuel@factory.local   # team must exist
chainee project add demo --owner samuel@factory.local                   # creates team demo
chainee user add alban@factory.local gamma          # synonym: member add
chainee agent add gamma-lead gamma --template code-worker --harness standard
chainee repo add web gamma                          # synonym: repository add
chainee repo add https://github.com/owner/project gamma   # imports the history
chainee repo add https://github.com/me/private gamma \
  --credentials my-token                                   # Secret with username and password
                                                          # forge path: gamma/project
chainee team ls / project ls / user ls gamma / repo ls gamma / agent ls
chainee project show gamma                          # people, repos, agents, actions
chainee user rm alban@factory.local gamma           # synonym: member rm
chainee status                       # every project, with the action required
chainee status gamma --kubeconfig …  # one project
chainee status -o json               # machine-readable (also: -o yaml)

chainee apply -f order.yaml          # create or update every object in a file
chainee apply -f - -n gamma < x.yaml  # from stdin, namespacing the documents
chainee delete -f order.yaml         # delete; absent objects are reported, not fatal
chainee doctor                       # is the platform reachable and coherent
chainee doctor -o json               # machine-readable diagnosis
```

The json and yaml outputs are a contract: their shape follows the client version,
additive only within a major. Scripts pin the binary and get a stable schema.

Nouns accept synonyms so either vocabulary works: `user` = `member`,
`repo` = `repository`, `add` = `create`, `remove` = `rm` = `delete`,
`list` = `ls`.

`status` renders what the operator reconciled and adds the verb and the link for
anything that is not Ready:

```
KIND          NAME        PHASE    ACTION
Project       gamma       Ready
  Member      ghost       Pending  create ghost@factory.local in the directory -> http://…/if/admin/#/identity/user
  Member      isham       Pending  add isham@factory.local to group gamma-devs -> http://…/if/admin/#/identity/group
  Repository  web         Ready    gamma/web
  Agent       gamma-lead  Ready    spec a0a019588f75
```

## Design rules

1. **The CLI is a client of the platform API.** It reads and writes CRDs and
   renders what the operator reconciled. It never talks to the identity
   provider, the forge or the messaging server — those have exactly one writer,
   and it is the operator.
2. **It shares vocabulary, not machinery.** The only shared module is
   `chainee.org/api` (kinds, scheme, constants). Brick clients and reconcilers are
   internal to the operator and must not be imported here.
3. **No state of its own.** No cache, no config file duplicating the order, no
   local database. Everything it shows comes from the cluster.
4. **Every refusal is actionable.** When something is not ready, the CLI says
   why and what a human must do, with the URL where applicable.

## Transport

The CLI speaks Kubernetes, and only Kubernetes: one connection, taken from
`$KUBECONFIG`, reading and writing the `factory.chainee.org/v1` resources.

What that buys:

- **one source of truth** — the CLI sees exactly what the operator wrote, because
  it is the same object
- **no authentication to build** — whoever the kubeconfig says you are, is who
  you are; k3s accepts OIDC, so that identity can come from the same directory
  used for the forge
- **RBAC is the ACL** — namespace scope and per-resource permissions are enforced
  by Kubernetes, with no parallel permission system to keep in sync
- **kubectl always works** — anything the CLI shows can be inspected directly,
  which keeps the CLI honest about being a view over cluster state

What it costs:

- the CLI is an **operator tool, not a customer surface**: using it requires
  cluster credentials, which is right for a platform owner and wrong for a
  customer's developer
- **no server-side aggregation** — listing across projects is a client-side join,
  with no paging or permission filtering done by a server
- a **web UI cannot use this path**, since a browser cannot hold cluster
  credentials

If that ever stops being enough, the answer is not a second database: it is a
thin HTTP front door that holds one credential and **impersonates** the end user
(`Impersonate-User` / `Impersonate-Group`), so Kubernetes keeps making the
authorization decision and the operator remains the only writer.

## Layout

```
main.go             entrypoint, version variables
internal/cmd/       command tree: parses flags, nothing else
internal/status/    gathers state and derives actions (no output code)
internal/doctor/    checks: cluster, API, operator, providers, templates, projects
internal/render/    output port and its adapters: table, json, yaml
internal/resource/  the only writer: apply and delete documents
internal/platform/  the kubeconfig client
```

Hexagonal, concretely: `status` produces a `Report` and knows nothing about
terminals; each renderer is an adapter behind the `Renderer` interface. A new
format is a new file in `internal/render`, never a change to the command or the
collector. The same shape applies to every future command.
