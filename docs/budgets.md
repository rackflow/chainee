# Budgets

A budget is what a project may spend, in tokens per week. It is a declaration
on the cluster and an enforcement at the gateway; the two are kept in step by
the operator.

```
Budget ──▶ rate-limit server (token bucket per caller) ──▶ the gateway refuses
   ▲                                                           the caller
   └── status.consumption ◀── gateway token counters ◀── traffic
```

## The object

```yaml
apiVersion: factory.chainee.org/v1
kind: Budget
metadata: {name: weekly, namespace: <project>}
spec:
  amount: 2000000      # tokens per week; omitted means unlimited
  policy: block        # block | alert (default alert)
  unit: tokens         # the unit; absent means tokens
status:
  phase: Ready         # Ready | Over | Error | Pending
  consumption: 3417    # tokens counted this week
  periodStart: "2026-12-14T00:00:00Z"
  message: "3417 of 2000000 tokens this week"
```

| Field | Meaning |
|---|---|
| `spec.amount` | **tokens per week.** Absent is unlimited; `0` is a project that may do nothing — they are different declarations |
| `spec.policy` | `block` or `alert`. Both enforce today (see "What is not yet enforced") |
| `spec.unit` | `tokens`; absent means tokens |
| `spec.weekly` / `monthly` / `yearly` | optional **dollar** declarations, a view only: nothing enforces a currency |
| `spec.owner` | the project whose spending this bounds, derived from the namespace — never set by hand |
| `status.consumption` | tokens counted this week |
| `status.periodStart` | the Monday 00:00 UTC of the current week |
| `status.phase` | ready, over the amount, error, or pending (no credential yet) |

**Owner is the namespace.** A project is a namespace, so a budget names no
project: the one it lives in is the one it bounds. Two places to say who owns a
budget is one place too many.

## Specifying one

A budget is declared next to the project it bounds — in the console
(`/projects/<name>`, Budget card, or the declaration modal), or as YAML.

- **a token amount** is `spec.amount`, in tokens per week.
- **unlimited** is an omitted `amount`.
- **zero** is a declared `0`: the project may spend nothing.
- **dollar figures** (`weekly`, `monthly`, `yearly`) are the project putting a
  price on its own spend. Nothing enforces them; they are shown beside the
  consumption for a human to read.

A project may carry several budgets, and the **strictest one is what is
enforced**: if two budgets declare different token amounts for the same project,
the smaller daily allowance is the one the gateway applies. Deleting every
budget leaves the project on the catch-all ceiling.

## What a weekly budget becomes

The gateway's rate-limit service has no `week` unit. A weekly allowance is
**expressed as a daily bucket of `amount/7`**: the week's tokens are spread
evenly and the bucket refills each day.

Consequences, stated rather than hidden:

- a project spends its week's allowance at ~1/7 a day; Monday cannot borrow
  from Friday
- the exact figure is `amount / 7` truncated, minimum 1 token per day — a
  positive weekly amount never becomes "no allowance"
- `spec.amount` stays the human declaration; the division is the reconciler's
  doing and it is documented

A true rolling week would be a replacement limiter, not a configuration change.

## Consumption and the overrun

The gateway charges each request its token count against the caller's bucket.
Separately, it counts the same tokens into per-project counters
(`agentgateway_gen_ai_client_token_usage_sum` labelled with the caller's
identity). The budget reconciler scrapes those counters every minute and
accumulates them into `status.consumption`:

- **input and output only** — the cached token types are part of input and are
  not added again
- the gateway's counter is per process: a restart starts it at zero, so the
  reconciler carries a rise and treats a fall as a fresh counter
- `status.periodStart` is the Monday of the current week; a new week resets the
  consumption to zero (the allowance starts again with the period)

When `consumption >= amount`, the budget turns `phase: Over` and says so:

- `status.message` becomes `over: <spent> of <amount> tokens this week`
- **one** message in the project's general room, naming the spent amount, the
  allowance and the consequence (the gateway refuses its model calls until the
  allowance is raised or the week turns)
- a `Normal OverBudget` Kubernetes event on the Budget

The announcement is once per period; the record is the status.

## Security

A budget is an authorisation boundary on **who spends whose allowance**, not a
permission of its own. The properties it rests on:

| Property | How it holds |
|---|---|
| The caller is the project, not a header | the gateway validates each project's token against the issuer's published keys (`strict` mode); the bucket is the token's `client_id` (or `azp` where a broker omits it) — a forged header is not trusted |
| Credentials stay in the project | each project has one client-credentials client; its credential lives in the namespace's own `chainee-gateway-credentials` secret and nowhere else |
| The upstream key never reaches a project | the provider credential lives in the gateway's `provider-gateway` secret; the workspace holds only the project's token for the gateway |
| The limit cannot be edited by the caller | limits live in the rate-limit server's ConfigMap, written by the operator from the Budget objects; a project's members cannot write the ConfigMap |
| A budget cannot be widened by whoever spends it | a maintainer may change the project's Budgets, so the project's own maintainers can raise the allowance — the declaration is theirs; the enforcement is the operator's |
| The enforced amount is the declared one | the operator rebuilds the whole limit table from every Budget, so a removed budget cannot leave a stale ceiling, and it rolls the limiter when the table changes |

Who may declare a budget: project maintainers (`budgets` is in the project
maintainer ClusterRole), through the console or the API. The platform admin can
likewise: the operator is the only writer of the budget's status and of the
limit table.

**Not a secret:** a budget's amount is not sensitive and its `status.message`
is shown to the project. Tokens are the unit precisely because money is a price
list the platform would be wrong to enforce.

**Not enforced by a budget:**

- **model choice** — a budget bounds how much a project may spend, not which
  models it may reach (`Template.spec.model` is the choice; a per-project model
  allowlist is not built)
- **egress** — a workspace can still reach the provider's host directly if it
  can route there; a NetworkPolicy is deferred (k3s default CNI)
- **a currency** — dollar declarations are a view

## What is not yet enforced

| Thing | Today |
|---|---|
| `policy: alert` vs `policy: block` | both block at the gateway; `alert` records the overrun but does not exempt the caller |
| a warning before the limit | only the overrun is reported; there is no threshold |
| a per-project model allowlist | not built |
| egress closed | deferred |
| a rolling weekly window | `amount/7` daily |

## Operating it

- **raise the allowance**: change `spec.amount` (console or `kubectl`); the
  operator rewrites the limit table and rolls the limiter, which loads the new
  ceiling
- **see what is enforced right now**: the rate-limit server's ConfigMap
  (`ratelimit/ratelimit-config`) holds one descriptor per project caller with
  its daily token ceiling
- **the gateway refuses with HTTP 429**; unauthenticated callers get 401
- **where the evidence is**: the operator's logs (`-log-level info|debug`),
  Kubernetes events on the Budget (`OverBudget`, `LimitWriteFailed`,
  `GatewayUnreachable`, `AnnounceFailed`, `InvalidAmount`), and the project room
