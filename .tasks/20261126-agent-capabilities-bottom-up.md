# AgentCapability: built from the two that are needed

Status: proposed. Nothing built.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

Supersedes the top-down sketch in `20261126-agent-grants.md`: same resource, but
designed from the two capabilities protonphoton actually needs. Anything the two
do not require is left out.

## The two, and what each needs

### `read-namespace` — the tutor's existing power, made explicit

Today every chat agent gets one hardcoded Role. Measured on the live agent:

```
kubectl auth can-i list secrets  →  no
kubectl auth can-i list pods     →  yes
```

So "read everything in the namespace" is **already true except Secrets**, which is
the correct default and should not change. This capability therefore grants
**nothing new**: it exists so the permission is declared rather than inherited, and
so the skill that explains it has somewhere to live.

```yaml
kind: AgentCapability
metadata: {name: read-namespace, namespace: protonphoton}
spec:
  skill: {url: ssh://git@forge/specs.git, ref: main, path: skills/read-namespace}
  grants: []            # the default Role already covers it
```

An empty `grants` is not a mistake: it says "the baseline is enough". That makes
the default legible, which is the point.

### `crud-repositories` — new, and the one that needs a decision

Needs `create`, `get`, `list`, `update`, `delete` on
`repositories.factory.chainee.org` in one namespace. Measured: the agent has
`no` today, the operator has `yes` for all three of create/update/delete, so the
operator can grant it without a ClusterRole change.

```yaml
kind: AgentCapability
metadata: {name: crud-repositories, namespace: protonphoton}
spec:
  skill: {url: ssh://git@forge/specs.git, ref: main, path: skills/crud-repositories}
  grants:
    - apiGroups: [factory.chainee.org]
      resources: [repositories]
      verbs: [create, get, list, update, delete]
```

With `delete` the agent can remove a `Repository`. Per
`20261126-matrix.md`, removing a repository does **not** delete the forge repo nor
the workspace clone. So `delete` is reversible by re-creating the object, and the
blast radius is "the project stops tracking a repository", not data loss.

## The Secret question: accepted, and coherent

The user's position, recorded: *"I don't care about the credential leaking, the
namespace is owned by people who are allowed to access the repos, and they might
even actually GIVE a token to the agent in order to add a new cloned repo."*

That is consistent, so it is not mitigated. The mechanism, stated once so nobody
is surprised later:

`Repository.spec.credentialsRef` names a Secret; the operator reads it and sends
it as basic auth to `spec.url`. An agent that can create a `Repository` can
therefore make the operator present any Secret in its namespace to any URL.

**Why that is acceptable here:** the namespace belongs to the project's members.
They already hold those Secrets, already have forge access to those repositories,
and handing a token to an agent to import a private source is a legitimate use —
it is exactly the workflow the capability exists to enable. An agent cannot reach
a Secret its own project's humans could not hand it.

What it does **not** reach: `provider-forge` lives in `factory-system`, not in a
project namespace, so the operator's own credential is out of scope for this.

**One thing worth stating in the skill:** the agent should import a private
source only when the person asked for that source, and should not invent a
`credentialsRef`. That is a spec rule, not an enforcement rule.

## The CRDs, minimal

Two additions, both generated from `api/v1/types.go`:

```yaml
# AgentCapability.spec
skill:
  url: string       # required
  ref: string       # default main
  path: string      # required: a directory containing SKILL.md
grants:
  - apiGroups: []   # verbatim PolicyRule; a webhook rejects "*"
    resources: []
    verbs: []

# AgentCapability.status
phase: pending | ready | error
message: string     # why it is not ready
hash: string        # of the resolved skill content

# Agent.spec
capabilities: []    # names, in this namespace
```

No `portability`, no `egress`, no `priority`, no `dependsOn`. Two capabilities do
not need them, and every field added later is a field that could have been
learned from use.

## Impact, by area

### Operator

| Change | Note |
|---|---|
| new kind + reconciler | resolve skill → ConfigMap, hash, publish status |
| `ensureReadAccess` splits | baseline Role stays; capability grants are **union**ed on top |
| `Role` must be updated, not only created | `ensureObject` uses `Update` on an existing object without its `resourceVersion`, which fails; this path needs the same read-modify-write as `ensureSSHService` |
| `Agent.status.revision` includes skill hashes | a changed skill restarts the workload, and retires a chat agent's conversation |
| operator ClusterRole | unchanged for these two: it already holds the verbs |

### Runtime (any harness — pi is one)

**The platform never names a runtime's path.** Specs already work this way and
skills follow: the operator mounts content at a platform-defined location, and the
harness makes it discoverable to whatever runs inside.

| | Path | Who owns it |
|---|---|---|
| specs | `/specs` | the platform |
| skills | `/skills/<name>/SKILL.md` | the platform |
| `~/.pi/agent/AGENTS.md`, `~/.pi/agent/skills/` | pi | the harness entrypoint |

Today `agent_controller.go` already does the right thing for specs — it copies
`/specs/AGENTS.md` into the pi home inside the session script. Skills get the same
treatment: `/skills` is mounted by the operator, and the harness-specific copy
lives in the entrypoint beside it.

So a `Harness` for another runtime wires `/skills` its own way, and nothing in
`AgentCapability`, the reconciler or the CRD mentions pi.

- skills are per-agent, not per-template: the same `chainee-tutor` template plus
  different `capabilities` gives two agents different powers
- mounted read-only: an agent must not rewrite its own instructions

### Specs repository

Two new directories, which is where the "does it know how?" half lives:

```
skills/read-namespace/SKILL.md
skills/crud-repositories/SKILL.md
```

The second must state the `credentialsRef` rule, or the agent will try a private
import and be refused by a webhook it cannot see.

### Cluster

- one `ServiceAccount` per agent already exists; no new identity
- the Role grows by one rule for `crud-repositories`; no cluster-wide change
- deleting a capability shrinks the Role on the next reconcile, but **the running
  process keeps the token it has** until the pod restarts — which the revision
  change triggers

### Security posture, before and after

| | today | with both |
|---|---|---|
| read namespace | yes, minus Secrets | unchanged |
| create/update/delete `Repository` | no | yes |
| read Secrets | no | **no** — the agent names a Secret, the operator reads it |
| create forge repos | via the operator | unchanged: the agent writes intent |
| reach the forge with its own credentials | yes, already | unchanged |

The one real widening is "the agent can make the platform present a namespace
Secret to a URL it chose". Accepted: the namespace's humans hold those Secrets and
may legitimately hand one to the agent.

## Steps

| # | Step | Pass |
|---|---|---|
| 1 | Types + CRD + `Agent.spec.capabilities` | applies; nothing honoured |
| 2 | Reconciler resolves the skill into a ConfigMap and hashes it | ConfigMap exists; editing the skill changes `revision` |
| 3 | Mount `/skills` read-only; wire it into the harness entrypoint | the agent lists both skills by name |
| 4 | Grants unioned onto the baseline Role | agent gets `yes` for repositories; still `no` for secrets |
| 5 | Both skills in the specs repo | the tutor creates a repo when asked, and imports a private source only when given the credential |

**Only one?** Step 4. It is the whole value, it needs no skill plumbing, and it is
verifiable with `kubectl auth can-i` in one line.

## Not doing

- no grants on the Template: powers follow the instance, not the behaviour
- no wildcards: a capability is an enumerated list or it is not a capability
- no `delete` on Secrets, ever, for any agent: reading one is delegated to the
  operator, deleting one is not a capability anyone needs
- no runtime path in the API: `/skills` is the platform's, the harness adapts
- no field without a consumer: two capabilities define the schema, not imagination
