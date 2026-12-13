# Administration of a project: members, repositories, agents, budgets

The console can create and delete a project. This is the pass that makes a project
usable: who is in it, what code it holds, what agents work on it, what it may spend.

## What "user" means here

The identity provider owns people. The console has no write access to it and will
not get any: a second place to create a person is a second place to forget one.
`docs/adr/0001-identities-and-accounts.md` already says a principal authenticates
and accounts reach.

So "users" is **membership**: which principal is in this project, with which role.
Adding someone who does not exist in the directory is refused with the directory's
answer, not a new person.

## Roles become permissions

`Member.spec.role` was a label nothing read — I said as much when reverting a
maintainer-only gate. It now decides one thing: whether this member can change the
project's objects or only look at them.

| role | may |
|---|---|
| `maintainer` | read the namespace, and create/change/delete members, repositories, agents, budgets |
| `developer` | read the namespace |
| anything else | read the namespace |

That is a deliberate reversal, recorded here so it is not a surprise: the label was
useless, and the alternative — a second field saying the same thing — is worse.

## The console adds no policy

Every write is made as the signed-in person, with their token, exactly like every
read. The four screens are only usable by someone the cluster already lets write;
for everyone else the cluster refuses and the console repeats the refusal.

Which means the operator must give maintainers something to be bound to:
`chainee-project-maintainer`, a ClusterRole in the project namespace.

## Budget

A `Budget` object, namespaced, one per project is the common case but the kind does
not forbid several.

```yaml
spec:
  amount: 200000      # tokens per week; omitted means unlimited
  policy: block       # block | alert
status:
  phase: Ready        # Pending | Ready | Invalid
  consumption: 0      # filled by the gateway when there is one
  periodStart: null
```

Tokens, weekly, no currency — the decision already recorded. Nothing enforces it
yet: there is no gateway and no Prometheus in the cluster, so `consumption` stays 0
and the console says so on the page rather than presenting a number that means
nothing.

The controller validates and reports. It does not enforce, and it says that in its
status message.

## FILES

| file | change |
|---|---|
| `api/v1/types.go` | `Budget`, `BudgetSpec`, `BudgetStatus`, `DeepCopy` |
| `operator/config/crd/` | regenerated |
| `operator/internal/controllers/budget_controller.go` | validate, set phase |
| `operator/config/deploy/rbac-project-maintainer.yaml` | new ClusterRole |
| `operator/internal/controllers/member_controller.go` | bind by role |
| `web/internal/core/admin.go` + test | types, validation, use cases |
| `web/internal/core/ports.go` | `ProjectEditor` interface |
| `web/internal/adapters/kube/admin.go` + test | create/update/delete per kind |
| `web/internal/adapters/kube/catalog.go` | templates and harnesses, for the agent form |
| `web/internal/adapters/httpapi/api.go` + test | `/api/projects/{p}/{kind}[/{name}]`, `/api/catalog` |
| `web/ui/pages/projects/[name].vue` | forms and per-row actions |
| `web/ui/composables/api.ts` | the calls |

## STRATEGY

Vertical, one kind at a time, tests first: core, then adapter, then route, then
screen. Members first because the others' permissions depend on them.

Names are the object names: a repository called `api` is `api` in the namespace, and
the URL is where it comes from. No name is derived from a display string.

## What running it found

Three faults the tests could not see, and one they could:

- **A member's principal needs its type.** The cluster refused every new member with
  `spec.principal.type: Required value`. Fixed, and a test now asserts the body says
  `"type":"human"` — the console only ever adds people.
- **A number input is not a string.** `v-model` on `type="number"` hands back a
  number as soon as there is one, so `.trim()` on it threw and the budget form failed
  without saying why. Read through `String()`, which is true whatever the input holds.
- **A write without `resourceVersion` is refused as stale.** Caught by a test before
  it ran: the adapter's metadata had no such field, so the read-modify-write for a
  role change dropped it.
- **The event in a template handler is not a DOM event** until narrowed. `($event
  .target as HTMLSelectElement)` compiled into something that read `.value` off the
  wrong thing; the narrowing now happens in one function per component.

## RISKS

1. **A maintainer can grant an agent powers inside their own namespace.** Bounded by
   the namespace, but it is escalation: a maintainer can read that namespace's
   secrets through an agent. Accepted for now — a maintainer of a project is trusted
   with that project — and the reason capability editing is *not* in this pass.
2. **Deleting an agent destroys its workspace.** The clone lives in the agent's
   volume. The console asks for confirmation and says what goes.
3. **A budget nothing enforces reads as a promise.** Mitigated by saying so on the
   page, in the status message, and here.
4. **Partial writes.** Creating a member writes one object, so there is no rollback
   problem; creating a project already had one and keeps its compensating delete.
