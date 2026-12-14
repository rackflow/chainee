# Agents

An agent is a principal that works: it has its own directory account, its own
forge account and key, its own chat account, and either a workspace or a
conversation.

Four objects describe it, and they answer four different questions.

| Object | Question | Kind |
|---|---|---|
| `Template` | what is it made of? | behaviour |
| `Harness` | how does it run? | execution |
| `AgentCapability` | what may it do, and does it know how? | powers |
| `Agent` | which behaviour, which execution, which powers? | the instance |

The split exists so one behaviour can run twice with different sizes and
different powers, without duplicating the behaviour.

```
Template ─┐
Harness ──┼──▶ Agent ──▶ ServiceAccount, Role, workload, chat account, room
Capability┘
```

## Template — behaviour

```yaml
kind: Template
metadata: {name: code-worker}
spec:
  model: <model id the gateway serves>
  specs:
    - {layer: company, url: ssh://git@forge/specs.git, ref: main}
    - {layer: tutor,   url: ssh://git@forge/specs.git, ref: main, path: tutor}
```

The rules an agent follows are **Markdown in git**, not text in the object. Layers
are cloned, concatenated in order, hashed, and mounted at `/specs`. A later layer
can contradict an earlier one; that is what precedence means.

### The levels

The layer list is where rules of different reach meet, from the general to the
specific:

| level | carried by | written by |
|---|---|---|
| company | the template | the platform |
| project | — not built; would slot between template and agent | — |
| agent | `agent.spec.specs` | a maintainer, or an agent holding a capability that grants it |
| human developer | — later; same mechanism, one more list | — |

The template stays the company's word. An agent's own layers come **after** the
template's — the order is the precedence, so an agent specialises what it was built
from, and the console shows the two sources marked separately. A layer name may
appear once; a list with the same name twice has no order between them.

Dynamic here means agents participate, not that rules edit themselves: an agent
holding a capability granting `update` on agents changes spec layers through the
same API a maintainer uses, reconciled and rolled like any other write. A spec
refiner is then a template plus that capability — configuration, not code. Every
such change lands in the project's audit trail.

`model` is the model the behaviour asks for. Which models the platform serves is
the gateway's business; see `docs/gateway.md`.

## Harness — execution

```yaml
kind: Harness
metadata: {name: standard}
spec:
  runtime: runtime-pi        # a Provider of capability runtime: an image
  session: shell             # shell | chat
  resources: {cpuRequest: 250m, memoryRequest: 512Mi, memoryLimit: 4Gi, storage: 5Gi}
```

| | `shell` | `chat` |
|---|---|---|
| Is | a workspace a human enters | a conversation in a room |
| Gets | 5Gi, repository clones, a git key, a published SSH port, a room of its own | 1Gi, the project's room, `/doc`, read-only namespace access |
| Does not get | — | no shell, no SSH port, no clones, no git key |

A `shell` agent runs its harness inside **tmux**, and an SSH login attaches to that
same session — several people share one conversation with the agent rather than
each starting their own. `chat` runs the runtime in the room directly.

## AgentCapability — a skill and the permission it needs

```yaml
kind: AgentCapability
metadata: {name: crud-repositories}
spec:
  skill: {url: ssh://git@forge/specs.git, ref: main, path: skills/crud-repositories}
  grants:
    - apiGroups: [factory.chainee.org]
      resources: [repositories]
      verbs: [create, get, list, update, delete]
```

Two halves in one object, because they answer one question: **what may this agent
do, and does it know how?**

- **`skill`** is content, resolved like specs and mounted at `/skills/<name>/`.
  The path must contain a `SKILL.md`.
- **`grants`** are Kubernetes policy rules, verbatim. No invented vocabulary: the
  words Kubernetes already has are the words the operator can enforce.

A capability may grant nothing. That is not a mistake — it declares that the
baseline is enough, and gives the skill somewhere to live.

**A wildcard is rejected.** A rule that asks for `*` is admin with a smaller name.

## Agent — the instance

```yaml
kind: Agent
metadata: {name: billing-lead, namespace: billing}
spec:
  template: code-worker
  harness: standard
  capabilities: [read-namespace, crud-repositories]
```

`status.revision` hashes everything that shapes it: template, harness, resolved
specs (template's and the agent's own), resolved skills, the entrypoint, the image.
When it changes the workload is replaced. A `chat` agent also **retires its conversation** on a revision change,
because a conversation remembers what it concluded under the behaviour it had at
the time.

## Rights

Every agent gets a baseline `Role` in its namespace:

| | |
|---|---|
| reads | pods, services, configmaps, PVCs, events, nodes, workloads, jobs, the platform's objects, live usage |
| does not read | **Secrets** |
| writes | nothing |

Capabilities are a **union on top of that baseline**, never a replacement. An
agent with no capabilities has exactly the baseline.

Two hard limits worth knowing:

- **Kubernetes refuses to let the operator grant what it does not hold.** A
  capability the operator cannot grant fails loudly rather than silently.
- **Secrets stay unreadable.** No capability should change that; an agent that
  needs a credential is given a *reference* the operator resolves, not the value.

## The baseline behaviour

**Every agent waits to be mentioned.** No agent speaks unprompted, and there is no
setting for it. In a room it hears everything and answers only when addressed,
handing the rest to its runtime as context.

A `shell` agent is additionally kept out of shared rooms: it holds a workspace and
a git key, so being steerable by anyone who can post would undo those
restrictions. It is reachable only in its own room.

## Building a normal agent

No capabilities. Nothing to decide.

```yaml
kind: Agent
metadata: {name: billing-lead, namespace: billing}
spec: {template: code-worker, harness: standard}
```

It can read its namespace, clone its project's repositories, work in a shared
shell, and answer in its own room. That is the default, and it is the right shape
for most work.

For a project tutor — a conversation rather than a workspace, the whole project's
room rather than its own:

```yaml
kind: Agent
metadata: {name: billing-tutor, namespace: billing}
spec: {template: chainee-tutor, harness: chat}
```

## Building a special one

Add what it needs, and nothing else.

**1. Write the skill.** A directory with `SKILL.md`, in the specs repository:

```
skills/create-repository/SKILL.md
```

It must say what the agent may do, what it must ask first, and how to tell whether
it worked. A skill that only describes an API is not enough — the agent needs the
rules of engagement.

**2. Declare the capability.** The grant is the minimum the skill needs:

```yaml
kind: AgentCapability
metadata: {name: create-repository, namespace: billing}
spec:
  skill: {url: ssh://git@forge/specs.git, ref: main, path: skills/create-repository}
  grants:
    - apiGroups: [factory.chainee.org]
      resources: [repositories]
      verbs: [create, get, list]
```

`create` and `get` and `list`, not `*`, and no `delete` unless the skill needs it.

**3. Attach it:**

```yaml
kind: Agent
metadata: {name: billing-tutor, namespace: billing}
spec:
  template: chainee-tutor
  harness: chat
  capabilities: [create-repository]
```

**4. Watch it land.** `Agent.status.revision` changes, the pod is replaced, and
`kubectl auth can-i` confirms the grant:

```bash
kubectl auth can-i create repositories.factory.chainee.org -n billing \
  --as=system:serviceaccount:billing:billing-tutor
```

## What a capability must not do

- **Name a Secret.** `Repository.spec.credentialsRef` makes the operator present a
  namespace Secret to a URL the agent chose. That is a deliberate workflow — a
  human hands the agent a token for a private source — but the agent must never
  invent the name. Say so in the skill.
- **Grant a wildcard.** Rejected at reconcile.
- **Assume a runtime path.** The platform mounts `/skills`; the harness decides
  where its runtime looks. Nothing in a capability may mention pi, or any other
  runtime.
- **Replace the baseline.** Capabilities add reach. They never take away reading
  the namespace, and they never make a conversation public.

## Writing a skill

A `SKILL.md` is loaded only when the agent decides it is relevant, so its
`description` is the whole advertisement:

```markdown
---
name: create-repository
description: Create a Repository object so the platform imports it. Use when asked
  to add a repository or change where one comes from.
---

You may create Repository objects in this namespace. You do not create the
repository on the forge: the platform reconciles it.

- Ask for the name and the source URL before creating anything.
- Never set `credentialsRef` unless the person names a Secret that exists.
- `mode: reference` is the safe default for a repository you do not own.
- Report `status.phase`; do not claim success before it is `Ready`.
```
