# Operator architecture

Status: design. Nothing coded yet.

Every statement is marked **decided** (agreed in discussion) or **proposed**
(my proposal, not yet accepted). Anything not marked is not decided.

---

## 1. Context and constraints

- **decided** Go, controller-runtime, on k3s. The Python CLI (`factory/`) stays as
  the reference implementation of the API calls.
- **decided** The operator is the only privileged actor in the subsystems it
  manages (identity, forge, gateway, messaging). Agents never hold admin.
- **decided** Bricks: Authentik (identity), Forgejo (forge), agentgateway
  (gateway), Synapse (messaging), k8s pods (compute).
- **decided** The gateway is **agentgateway**, in-cluster, reached through the
  `gateway` capability like every other brick. A host-side model gateway is out
  of scope: it was the pre-Kubernetes shape and has been removed from `bricks/`.
  The capability is declared and no `Provider` claims it until the gateway is
  installed: an absent Provider says "not installed", a stub one says
  "configured" and lies.
- **decided** No Ansible, no Coder.
- **decided** Every resource is an API. Status is written only by reconcilers.
- **decided** The cluster is the source of truth for tenancy; YAML files are an
  input, not the record, and there is no GitOps controller for it. See
  `docs/adr/0002-cluster-is-the-source-of-truth.md`. This makes an API server audit
  trail a prerequisite: without git there is no other record of who changed what.
- **decided** No transactions across subsystems; steps are idempotent and
  retry-able; partial readiness is a normal state.

## 2. Solution strategy

- **decided** Declarative input: one project order per project, reconciled.
- **decided** Scope chain: operator → team → project → subproject. Scope is the
  selector; there is no separate matching rule.
- **decided** Capabilities are addressed through `Provider`, never by product
  name: `identity`, `forge`, `gateway`, `messaging`, `compute`, `runtime`.
- **decided** Textual knowledge is a spec, in git, layered by scope. A prompt is
  a spec.
- **decided** Governance: ownership, cartography, cost. Costs are deferred to the
  Budget reconciler; ownership is a field on every resource.
- **decided** Model choice is three separate things, and they must not be merged:
  the **catalogue** (which models the gateway serves, `AgentgatewayModel`), the
  **choice** (which model a behaviour uses, `Template.spec.model`) and the
  **allowance** (which models a project may reach). The first is the gateway
  brick's, the second is behaviour, the third is governance.
- **decided** A project is a route, not just a namespace. Agentgateway scopes a
  policy to a Gateway or an `HTTPRoute`, and a Gateway policy applies to every
  model on the listener — so a per-project budget or allowlist requires one
  `HTTPRoute` per project. Both fall out of that one object.
- **decided** Cost is enforced **at the gateway**, not invented elsewhere.
  agentgateway offers per-caller token limits and cost-aware descriptors in
  `AgentgatewayPolicy`; a `Quota` object should translate into that, not into a
  second accounting system.
- **decided** Identity precedes limits, and reach precedes policy. A rate limit
  is only meaningful per tenant, so every project needs its own identity at the
  gateway before any limit exists; and a policy that an agent can walk around by
  reaching a provider directly is decoration, so the agent must hold a gateway
  credential and nothing upstream. Both are prerequisites of the limit, not
  refinements of it.

## 3. Building blocks

### Kinds

| Kind | Decided | Notes |
|---|---|---|
| `Team` | **decided** | renamed from Division. Cluster-scoped. Holds defaults, providers, membership policy. Not a namespace. |
| `Project` | **decided** | namespaced, one namespace per project. Short: team, name, owner, phase. Empty project is valid. |
| `Provider` | **decided** | capability + protocol + endpoint + credentials ref. Lives in the platform namespace. |
| `Member` | **decided** | principal `{type, idpRef, handle}` + role. Resolved subject ids live in status. |
| `Repository` | **decided** | binding of a forge repo to a scope, `mode: work \| reference`. |
| `Agent` | **decided** | internal principal; references a `Template` and a `Harness`; scoped to a project. |
| `Template` | **decided** | behaviour: model, prompt reference, spec layers. Thin by design: no content. |
| `AgentCapability` | **proposed** | one skill and the RBAC grant it needs, in one object: a git path for the instructions, `PolicyRule`s for the permission. Attached by `Agent.spec.capabilities`. |
| `Harness` | **decided** | execution: runtime provider, `session` shape (`shell` \| `chat`), resource limits, workspace size. |
| `Room` | **decided** | derived by the operator: one per project, one per subproject. Members plus the scope agent invited. Not E2E encrypted for now. |
| `SubProject` | **proposed** | scope object carrying its own spec layers, agent and room. |
| `Session` | **rejected** | a session is a pod, not a kind: k8s already owns that lifecycle |
| `Budget` | **decided deferred** | `amount` in **tokens** (omit = unlimited), `period` (`day`\|`week`, default `week`), `policy` (`block`\|`alert`); `status.consumption` in tokens, reconciled from the gateway. No currency: the enforcer counts tokens, and a euro ceiling it cannot enforce would be a lie. |
| `Quota` | **merged into `Budget`** | a second kind would duplicate `amount` + `policy`; the historical schema had one object, and one is enough |
| `SpecLayer` | **decided deferred** | specs get their own dedicated pass. |
| `WorkItem` | **decided deferred** | external ticket reference only. |
| `GraphAgent`, `GraphRun` | **proposed, undecided** | a sequence of steps rather than a conversation. Blocked on whether a graph is a procedure (a spec) or an orchestration (a kind with run state). See `.tasks/20261126-graph-agents.md`. |

### Template and Harness

**decided** Behaviour and execution are separate kinds, so one behaviour can run
with different resources, images or lifetimes.

```yaml
kind: Template                      # what the agent is made of
metadata: {name: code-worker}
spec:
  model: minimax/minimax-latest
  specs: [{layer: company, url: …, ref: main}]

kind: Harness                       # how it runs
metadata: {name: standard}
spec:
  runtime: runtime-pi               # a Provider of capability `runtime`
  session: shell                    # default; see below
  resources: {cpuRequest: 250m, memoryRequest: 512Mi, memoryLimit: 4Gi, storage: 5Gi}
```

The prompt is a spec, not a field; so are skills and conventions.

### Session shape

**decided** `Harness.spec.session` says what the agent is *for*, which decides
what the operator builds.

| Session | Entrypoint | Gets | Does not get |
|---|---|---|---|
| `shell` (default) | sshd, then an idle shell | a workspace PVC (5Gi default), repository clones, a git key, a NodePort so a human can `ssh -p <port>` | — |
| `chat` | `pi --mode rpc` with the Matrix extension | a 1Gi volume for the conversation and the Matrix crypto store | no sshd, no NodePort, no clones, no git credential |

**Every agent waits to be mentioned.** No agent speaks unprompted: an agent that
can talk to a room on its own initiative cannot be trusted with a workspace, a
token or a namespace role. There is no setting for this.

**A shell agent is reachable in one place.** It is invited only to its own room,
never the project's, because it holds a workspace, a git key and a namespace role,
and being steerable by anyone who can post in a shared room would undo those
restrictions.

Within that room it listens to the project's members, the same list every agent
uses. `Member.spec.role` is deliberately *not* consulted: it is a label, read by
nothing else in the platform, so gating reach on it would invent an access rule
that exists nowhere else. If roles are to mean something, that is a decision for
the whole platform — forge permissions, RBAC, invitations — not a rule slipped
into one allow-list.

A chat agent's only way in is its project room, so it opens no port and needs no
firewall rule. Its state is small and must survive a restart: the session
directory (its history) and the Matrix crypto store (its device identity).

Two properties of that store are worth knowing before changing it. It belongs to
exactly one Matrix device, and a device that loses it can never log in again —
the homeserver still holds the one-time keys. So the store is keyed by token: a
new token is a new device, always.

`chat` is the whole of the delegation story today: an agent can take part in a
conversation. It cannot create other agents.

### A chat agent's rights

**decided** A chat agent gets its own `ServiceAccount` and a namespaced,
read-only `Role`: pods, services, configmaps, PVCs, events, nodes, workloads,
jobs, the platform's own objects and live usage from the metrics API.

`secrets` is deliberately absent. They hold every other agent's Matrix token and
git key, and a model that can read them is a model that can impersonate the
platform. Writes are absent for the same reason: it answers questions, it does
not change the cluster.

The token is `0600 root:root` inside the pod, so reading it needs
`fsGroup` matching the account Pi runs as — no process runs as root for this.

Kubernetes refuses to let one identity grant permissions it does not hold, so the
operator's own ClusterRole must also cover what a chat agent may read. That
refusal is a feature: it makes the operator's reach visible.

### The platform's own documentation is a capability

**decided** `docs` is a `Provider` capability. A chat agent gets the repository
cloned into a `factory-doc` ConfigMap, mounted read-only at `/doc`, refreshed on
each reconcile.

Specs say how an agent behaves; docs say what the platform is. An agent asked to
explain the platform must be given the explanation — otherwise it answers from
general Kubernetes knowledge and invents the rest. The material is written for
someone who has never seen the cluster: no addresses, no hostnames, no local
names.

One `Provider` names the source, so the docs can live anywhere git does.

### A conversation outlives its spec

A chat agent resumes one session so a restart continues the conversation. That
memory is behaviour-shaped: it records what the agent concluded it *could* do
under the specs it had at the time. After a permission or spec change it will
argue from the old conclusion and deny a permission it now has.

So the session is retired when the revision changes — kept on the volume, no
longer resumed.

**decided** Runtime is a Provider capability, so swapping pi for another agent
runtime is a template change, not a code change.

**decided** What is not a spec: enforcement (tool permissions, egress policy).
That is policy executed by code even when declared as data.

**proposed** A skill and its permission are one object, `AgentCapability`, because
they answer one question: what may this agent do, and does it know how? Grants are
Kubernetes `PolicyRule`s verbatim — no invented verb vocabulary — and they attach
to the `Agent`, never the `Template`, so one behaviour can run with two different
sets of powers.

### Controllers

**proposed** One controller per kind that owns an external system or an
independent lifecycle:

| Controller | External system | Slice |
|---|---|---|
| `Provider` | connectivity/authn check per capability | 1 |
| `Project` | readiness, aggregation, derived child creation | 1 |
| `Member` | Authentik user + group; Forgejo user + team | 1 |
| `Repository` | Forgejo repo, grants, team access | 1 |
| `Agent` | Authentik principal, Forgejo account + key, session secret, and once the gateway exists: a per-agent gateway credential instead of an upstream one | 1 |
| `Session` | rejected: pods are the session | — |
| `Room` | Synapse room, invitations | 2 |
| `SubProject` | scope object, spec layers | 2 |
| `Team` | defaults, validation | 2 |
| `Budget`, `SpecLayer`, `WorkItem` | deferred | — |
| `Division` | not adopted: shipped as `Team` | tenancy is `Team`; the historical `Division` also carried per-division default providers |

Rationale: Project, Member, Repository and Agent each mutate a different
external system with different failure modes; merging them produces one
reconciler that half-fails in four places and cannot retry selectively. Team and
SubProject own no external system, so they are validation and defaulting.

### Not controllers, needed day one

- **Client layer**: `identity`, `forge`, `gateway`, `messaging` interfaces with
  one implementation each, plus a `ProviderRegistry` resolving a `Provider` CR to
  a live client. Controllers never speak HTTP directly.
- **Conditions convention**: `Ready`, `Progressing`, `Degraded` on every kind.

## 4. Kubernetes mapping

**decided**

| Platform concept | Kubernetes |
|---|---|
| `Team` | cluster-scoped CR |
| `Project` | CR in a namespace named after the project, labelled `factory/team` |
| provider admin credentials | Secret in the platform namespace `factory-system` |
| agent credentials, session config | Secret in the project namespace |
| session | Pod + PVC in the project namespace, owned by the Agent |
| specs | ConfigMap `factory-spec-<hash>`, mounted read-only |
| limits | `ResourceQuota` + `LimitRange` per project namespace |
| egress | `NetworkPolicy` per project namespace (forge, gateway, messaging) |
| garbage collection | `ownerReferences` for derived objects; finalizers for external teardown |
| pod identity | `ServiceAccount` per project namespace, not per agent |
| input validation | validating webhook |

**decided** One namespace per project keeps resource names short
(`agent-beta`, `session-beta-beta-lead`), which is what the MVP already does.

**open** Team-level quota cannot be one `ResourceQuota` when namespaces are per
project. Either per-project quotas summed by the Budget reconciler, or one
namespace per team with prefixed names.

## 5. Runtime view

### Apply a project order

1. `Project` validates owner and members resolve, sets `Progressing`.
2. `Member` reconciles Authentik user + group membership, then the Forgejo
   account and team membership; status holds both subject ids.
3. `Repository` ensures the repo exists or is linked, grants team access
   (write for work repos, read for the rest of the team's repos).
4. Derived objects are created by their scope with owner references: one `Room`,
   one main `Agent` per project; per subproject one room and one worker agent.
5. `Project.status.phase` becomes `Ready` when at least one `Member` exists and
   its providers resolve. Budget is a condition (`BudgetNotSet`), not a blocker.

### Start a session

1. `Session` resolves the `Agent` → `Template` → runtime provider and spec layers.
2. It creates the PVC (per agent) and the pod, mounts the spec ConfigMap
   read-only, injects credentials from the agent secret, sets TTL.
3. Prepares the workspace: clone, git identity, pi/runtime configuration,
   instruction file materialised from the resolved specs.
4. The program reports its own status; the operator does not parse output.

### Specs

**decided** Git is the source; layers are org → team → project → subproject;
later layers may tighten but not loosen; locked keys cannot be overridden; every
resolved key carries provenance; a resolved spec is derived and never
authoritative. The materialised result is a ConfigMap whose name carries the
content hash, so refresh and pinning are the same mechanism.

## 6. Deployment view

- k3s, single node for now.
- Operator runs in `factory-system`, single replica; leader election coded anyway.
- Bricks: in-cluster (decided target) — the current host-native installs are the
  MVP state, not the target.
- CRDs installed cluster-wide; namespaces and quotas created per project.

## 7. Decisions (append-only)

| Date | Decision | Rationale |
|---|---|---|
| 2026-11 | Go + controller-runtime on k3s | CRDs are real; Python CLI stays as reference |
| 2026-11 | Drop Ansible and Coder | k8s replaces install; Coder gates governance behind Premium |
| 2026-11 | Division renamed `Team` | more agnostic and friendly, avoids conflict |
| 2026-11 | `Template` = runtime × specs | prompt and skills are specs; swap runtime by provider |
| 2026-11 | Rooms derived per project and per subproject | operator owns creation, no manual invites |
| 2026-11 | One namespace per project | short names, per-project isolation and quota |
| 2026-11 | Budget deferred | long-term feature; readiness uses members + providers |
| 2026-11 | SpecLayer deferred | precedence, locked keys and provenance need their own pass |
| 2026-11 | identity ≠ reachability | `principal` authenticates, `accounts` reach ([ADR 0001](docs/adr/0001-identities-and-accounts.md)) |

## 8. Risks and technical debt

- **No transactions across four external systems.** Partial state is normal;
  every step must be idempotent and status must say what succeeded.
- **Provider admin credentials are the crown jewels.** One per capability, in
  `factory-system`, never logged, never rendered into a session.
- **Specs are the least anchored part.** Everything else maps to an existing
  API; specs map to nothing yet. Deferred deliberately.
- **Identity duplication risk.** Both Authentik and any compute product may want
  to own users; Authentik stays the only source.
- **Team-level quota** is unresolved (see §4).

## 9. Glossary

- **Principal** — `{type, handle}`: `human` (external, referenced) or `agent`
  (internal, owned).
- **Scope** — operator, team, project, subproject.
- **Envelope vs configuration** — governance (owner, budget, access, quality)
  governs; configuration (repos, agents, specs) declares.
- **Session** — a running workspace for one agent; pod plus volume.
- **Spec layer** — a reviewable body of rules at one scope.
