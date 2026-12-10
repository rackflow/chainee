# Agent grants and capabilities

Status: proposed. Nothing built.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

## Why

Every chat agent gets one hardcoded read-only Role (`ensureReadAccess` in
`agent_controller.go`). A skill that needs to create a repository would get a 403
and the agent would report the platform as broken.

The design already split the two halves, at `ARCHITECTURE.md:187`:

> **decided** What is not a spec: enforcement (tool permissions, egress policy).
> That is policy executed by code even when declared as data.

So: **skill = instructions, granted = permission.** A spec that says "you may
create repositories" grants nothing.

Prior art is recorded in `REFERENCES.md:189`: `AgentTemplate` carries model,
prompt, **tools**, **skills**; and an `EgressPolicy` is *"selected per Agent
rather than per template: the same template can be used by two agents with
different network grants."* That is the shape to follow — **grants belong to the
Agent, not the Template.**

## The resource

The user's proposal, recorded as given: a new kind, `AgentCapability`, that
encapsulates **the path to the skill content** (git repo, file) **and the RBAC
authorisation** (e.g. CRUD a `Repository` in a namespace).

That is the right pairing, and it matches the split above: one object carries the
instructions and the permission they need, so they cannot drift apart.

```yaml
apiVersion: factory.chainee.org/v1
kind: AgentCapability
metadata:
  name: create-repository
  namespace: protonphoton
spec:
  # what the agent is told: a git source and a path, like Template.spec.specs
  skill:
    url: ssh://git@forge/specs.git
    ref: main
    path: skills/create-repository
  # what the agent may do: Kubernetes RBAC, namespaced, no wildcards
  grants:
    - apiGroups: ["factory.chainee.org"]
      resources: ["repositories"]
      verbs: ["create", "get", "list"]
status:
  phase: pending     # pending | ready | error
  hash: ""           # of the resolved skill content, for the revision
```

`Agent.spec.capabilities: [create-repository]` attaches them.

### Decisions this shape forces

**1. Grants are RBAC, verbatim.** Not a made-up verb vocabulary. Kubernetes
already has the words, `kubectl auth can-i` already answers, and the operator
needs no translation layer. A capability that cannot be expressed as a
`PolicyRule` is not a grant.

**2. The operator must be allowed to grant it.** Kubernetes refuses to let one
identity grant permissions it does not hold — this was hit for real when building
the chat agent's Role. So the operator's ClusterRole must cover every verb any
capability grants. That is a feature: it makes the platform's reach visible.

**3. Skills are resolved like specs, at reconcile.** Cloned, hashed, into a
ConfigMap, mounted where the runtime looks. For pi that is
`~/.pi/agent/skills/` (or `.agents/skills/`), discovered recursively by
directory containing `SKILL.md`.

**4. The hash joins the revision.** A changed skill is a changed agent, and a chat
agent retires its conversation when its revision changes — same rule as specs.

## The safety question, answered before building

**Does `create` on `Repository` mean the agent creates the forge repo?**

No. It creates the **`Repository` object**; the operator reconciles it and talks
to the forge with the platform's own credentials. The agent writes intent, the
operator acts. Giving an agent forge admin would be a different and much larger
grant, and it is not needed for this.

**Consequence that must be handled:** `Repository.spec.credentialsRef` names a
Secret for a private upstream. An agent with `create` on repositories could point
that at any Secret in its namespace. So either:

- the granted capability excludes `credentialsRef`, enforced by a validating
  webhook, or
- the value is checked against the Secrets the project already holds.

Pick one before step 3; without it the grant is wider than it reads.

## Steps

| # | Step | Pass |
|---|---|---|
| 1 | `AgentCapability` types + generated CRD; `Agent.spec.capabilities` | applies, `status: {}`, nothing honoured |
| 2 | Reconciler: resolve the skill into a ConfigMap, hash it, join the revision | ConfigMap exists; changing the skill changes `Agent.status.revision` |
| 3 | Mount skills where the runtime reads them | the tutor lists the skill by name; invoking it loads the content |
| 4 | Grants → the agent's `Role`, replacing the hardcoded one | an agent with no capabilities keeps today's read-only Role exactly |
| 5 | Operator ClusterRole covers the verbs, or the Role create fails loudly | a grant the operator cannot make is `Error`, never silent |
| 6 | First real capability: `create-repository` on the discuss agent | a mention asks it to create one; `kubectl get repos` shows it; the forge repo exists |
| 7 | Refusal path | an agent without the capability says "I can't, ask for it", not "it's broken" |

**Only one?** Step 4 with a hand-written Role. It proves a per-agent grant can
differ from the default before any skill plumbing exists — the same reasoning as
the gateway's hand-written policy.

## Risks

| Risk | Consequence | Mitigation |
|---|---|---|
| wildcards creep in | a capability becomes admin | verb list is explicit; a webhook rejects `*` |
| operator cannot grant | `Role` create fails, agent `Error` | step 5, and the error names the missing verb |
| skill and grant drift | instructions for something forbidden, or permission with no instructions | one object holds both |
| `credentialsRef` reached via `create` | agent reads a Secret it should not | step 3's decision |
| skills in the workspace are editable | an agent rewrites its own skill | mount read-only, like specs |
| a capability is removed while an agent runs | the process keeps the old Role | reconcile restarts the workload on revision change |

## Not doing

- no per-template grants: one template, two agents, different powers
- no custom verb vocabulary: RBAC already has the words
- no agent with forge admin: it writes intent, the operator acts
- no capability without a skill, or a skill without a grant: they are one object
  because they answer one question — "what may this agent do, and does it know
  how?"
