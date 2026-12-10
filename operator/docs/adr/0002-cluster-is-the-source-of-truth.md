# ADR 0002 — The cluster is the source of truth for tenancy

Status: accepted. Date: 2026-12.

## Context

A project is declared as a YAML order and applied with `chainee apply`. Today those
orders live in files — some in `operator/examples/`, at least one in a local git
repository with no remote.

A webapp is now planned, and its first persona is Samuel, whose journey is *"create
new teams, register a project"*. That is a **hot write**: a form, a person, an
object created in seconds.

Git-as-source-of-truth and hot creation do not compose. Two writers with no
reconciliation means git says one thing, the cluster says another, and nothing
decides which is right.

## Decision

**The cluster is the source of truth for tenancy objects** — `Team`, `Project`,
`Member`, `Repository`, `Agent`, `Room`, `AgentCapability`.

- The webapp writes to the cluster, as the person, through the cluster's own RBAC.
- YAML files remain an **input**: `chainee apply` creates what does not exist and
  leaves what matches. A file is a way to declare, not the record.
- There is no GitOps controller and no git-as-source for this layer. An IaC
  solution is deferred, not rejected.

## Why

1. **Hot creation is a requirement, not a convenience.** Making it commit to git
   and wait for a pipeline would make the platform slower than `kubectl`, which is
   the opposite of what a webapp is for.
2. **One writer is worth more than a review trail.** With the cluster authoritative
   there is exactly one place a change can happen, and it is the place that
   enforces permission.
3. **The platform was already built this way.** Status is written only by
   reconcilers, every object is an API, and `apply` is idempotent. Nothing needs to
   change to accept this decision; it names what is already true.

## Consequences

- **Review moves.** A pull request on a YAML file gave a diff, a comment and an
  approver. The cluster gives an object and, if asked, an audit event. This ADR
  therefore makes an audit trail a prerequisite rather than a nicety — see below.
- **No drift detection between a file and the cluster.** `apply` reports what it
  changed, and that is the whole story.
- **`chainee apply` keeps its meaning** and gains a second role: bringing a project
  up from a file remains the fastest way to bootstrap, and the file stays a
  convenient starting point.
- **Export is possible but never authoritative.** Reading objects back into YAML is
  a snapshot; re-applying it is a create-or-update like any other.
- **`operator/examples/` stays examples.** It is not a tenancy record and should
  not be treated as one.

## What this requires before it is safe

**An audit trail.** Without git there is no record of who changed what, and
`kubectl`/the webapp will not supply one by itself:

- Kubernetes audit logging is **not configured on this cluster** — no audit policy,
  no log destination. That is the gap this decision creates.
- Until it exists, a change to a project is attributable only by the object's
  `managedFields`, which is not an audit trail and is not meant to be one.

So: enabling API server audit logging, with a policy that records writes to
`factory.chainee.org`, is part of this decision, not a follow-up to it.

## Not doing

- no GitOps controller for tenancy
- no two-way sync between files and the cluster
- no git commit from the webapp
- no second record of what exists
