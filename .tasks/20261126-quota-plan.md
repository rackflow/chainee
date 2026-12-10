# Quota: execution plan

Status: proposed. Nothing built.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

Stories: `20261126-quota-stories.md`. Gateway phases: `20261126-gateway.md`.

## Do this, in order

| # | Step | Pass |
|---|---|---|
| 1 | `Budget` types + generated CRD | applies, `status: {}` |
| 2 | Install rate-limit server; hand-written `rateLimit.global` | 429 for project A, not B |
| 3 | `HTTPRoute` per project, owned by the `Project` reconciler | two projects, two routes |
| 4 | Authentik client-credentials per project, `aud` = project | distinct callers at the gateway |
| 5 | Traffic → gateway; delete the upstream token; close egress | `curl` to provider from a pod fails |
| 6 | `Budget` → rate-limit config, `amount/7` daily | A blocked, B unaffected |
| 7 | Prometheus scrape → `status.consumption` | rises for A only |

**Only one? Step 2.** It proves the mechanism before any schema exists.

**Blocker:** no Prometheus in cluster. Step 7 does not exist until one is installed.

**Shape:** `Budget{amount: tokens, period: week, policy: block|alert}`,
`status.consumption` in tokens. No currency. Weekly is enforced as `amount/7` per
day — the gateway has no `week` unit.

**Constraint:** `AgentgatewayPolicy` cannot target a model, and a Gateway policy
hits every model on the listener. Per-project quota or allowlist therefore
requires one `HTTPRoute` per project. No route, no per-project anything.

Everything below is the evidence for those five lines.

## Where the CRDs belong

`operator/config/crd/`, generated — not hand-written. The historical copies in
`ai-code-factory/operator/crds/` were the pre-Kubernetes design and were removed
deliberately (`ec867c2`). They are a reference for the *schema*, not a place to
put code.

`chainee` already generates them:

```sh
controller-gen object:headerFile="" paths=./api/...
controller-gen crd paths=./api/... output:crd:dir=config/crd
```

So a new kind means: types with kubebuilder markers in `api/v1/types.go`, generate,
apply. Nothing is authored in `config/crd/` by hand.

**`Division` is `Team`.** Confirmed by the user. The historical `division.yaml`
also carried per-division default providers; `Team` does not. That is a real
difference, noted, not a rename to undo.

## What agentgateway actually provides

Read from the cost-controls page (1.7). It changes the plan.

| Need | Reality |
|---|---|
| Token budgets per caller | **global** rate limiting with `unit: Tokens` and a rate-limit server |
| Daily / monthly window | `unit: day` in the rate-limit server; `Tokens` unit for LLM tokens |
| Keying | descriptor `expression` — header, JWT claim, remote address |
| Refusal | `429` when the bucket is empty |
| Consumption | Prometheus: `agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input"\|"output"}` |

Three warnings from that page that decide the design:

1. **`rateLimit.local` counts requests, not tokens.** The doc is explicit:
   *"With `tokens: 10000`, you get ~10,000 requests, regardless of how many LLM
   tokens each request consumes."* Local limiting cannot express a budget. My
   earlier plan said "`rateLimit.local` with tokens" — **wrong**.
2. **Global needs a rate-limit server** (`backendRef` to a Service). That is a new
   component to run, or an existing external one.
3. **Local is per-instance**: three replicas with 100k = 300k total. Global is the
   only correct choice for a budget.

So a `Budget` maps onto **global** rate limiting, keyed by project, with a
rate-limit server holding the per-key limits.

## Decided: tokens, and weekly

`amount` is a **token count**. `currency` is gone: the enforcer counts tokens and
knows nothing of money. If a price is ever displayed, it is computed from usage
and a price table, and it is a view — never the enforced quantity.

`period: week` is the intended window.

**But `week` is not a unit the gateway offers.** Documented units are `hour` and
`day` (`unit: Tokens` is the descriptor type, not the window). No page mentions
week, and the underlying rate-limit service's unit enum has second/minute/hour/
day/month/year — not week.

Two honest ways to get a weekly allowance:

| Approach | What it means | Cost |
|---|---|---|
| **Daily bucket of `amount/7`** | the week's allowance spread evenly, refilled each day | not a weekly bucket: Monday's spend cannot borrow from Friday. Stricter, and it smooths cost |
| **Custom limiter with a rolling 7-day window** | a real weekly budget | a service to write and run, replacing the stock rate-limit server |

**Recommendation: daily bucket of `amount/7`, documented as such.** It is a real
enforcement, it uses the supported unit, and it never lets a runaway spend the
whole week in an hour. If a true rolling week is required later, that is a
replacement limiter, not a config change.

`Budget.spec.period: week` stays in the schema as the human intent; the
reconciler performs the division and the docs say so. A lossy translation that is
written down is acceptable; one that is hidden is not.

## Computing consumption

Prometheus metrics are named in the docs, but **no Prometheus runs here**:

```
no prometheus namespace, no servicemonitor, no prometheus-operator
```

The gateway exposes metrics on port 15020 and the docs assume a Prometheus to
scrape them. So there are two sub-options:

- **scrape and store** — install Prometheus (or VictoriaMetrics) in-cluster, and
  `Budget.status.consumption` is a query against it
- **query the gateway** — if agentgateway has an API for descriptor state, poll
  it; if not, this is not an option

`status.consumption` "reconciled from the gateway" therefore means *reconciled
from a metrics store that scrapes the gateway*. That is a dependency the plan
must name rather than assume.

## How model choosing works

Three layers, and they are separate on purpose.

### 1. The catalogue — what the gateway serves

`AgentgatewayModel`, one per client-facing model. It carries the provider and
references a Secret with the provider key. Every model attached to the same
parent aggregates into one **model router**:

- the client sends `{"model": "..."}` in the body; the gateway extracts it and
  routes to that model's provider
- `/v1/models` discovery is served for free
- an unknown model gets an OpenAI-compatible error

This is where the provider credential lives. It never reaches a project.

### 2. The choice — which model a behaviour uses

`Template.spec.model` already exists and is the chainee-level decision: a
template names a model, and the agent's `settings.json` gets
`defaultProvider`/`defaultModel` from it. So "the tutor uses X, the coder uses Y"
is a template property today, with no change needed.

`Harness` can override the image but not the model, and `Agent` names a template.
So model choice is behaviour, not execution — which is consistent.

### 3. The allowance — which models a project may reach

The historical design gives `Project` "budget, **allowed models**, members". That
is a third thing, and it is not the same as the template's choice: the template
says what the agent asks for, the project says what it is allowed to get.

**This is where the constraint bites.** From the docs:

> An `AgentgatewayPolicy` cannot target an `AgentgatewayModel`. Policies that you
> attach to the Gateway apply to every model on that listener.

So a policy on the Gateway is a *platform-wide* limit, not a project one. To scope
a policy to one project, there are three options, and only one of them also
scopes the model set:

| Approach | Scopes quota to | Scopes allowed models |
|---|---|---|
| Policy on the Gateway | everything on the listener | no |
| Inline `spec.policies` on an `AgentgatewayModel` | per model, not per project | per model |
| **`AgentgatewayModel` on an `HTTPRoute` parent** | **per route, i.e. per project** | **yes — the models on that route** |

The docs describe exactly the tenant shape: *"serve LLM paths under a path
prefix, such as `/tenant-a/v1/chat/completions`"*.

So: **one `HTTPRoute` per project**, models attached to it, and the quota policy
targets that route. Both the budget and the model allowlist fall out of the same
structure. Without it, neither can be per project.

Consequence for chainee: the `gateway` brick gains a per-project object —
something like a `HTTPRoute` (or an `AgentgatewayModel` set) that the `Project`
reconciler creates and owns. That is a new derived object, like the room and the
namespace, and it should be named as one.

## Execution order

### 0. Decided

Tokens, weekly, expressed as a daily bucket of `amount/7`. Step 0 is done; it is
recorded above so it is not re-litigated.

### 1. Model the kind

`BudgetSpec`: `amount` (tokens, omit = unlimited), `period` (`day|week`, default
`week`), `policy` (`block|alert`). No `currency`.
`BudgetStatus`: `phase`, `consumption` (tokens), `periodStart`.

**Pass:** applies, `status: {}`, nothing reconciles.

### 2. Rate-limit server + gateway wiring

- run the rate-limit server the global limiter needs (it is a component, not a
  manifest)
- an `AgentgatewayPolicy` with `rateLimit.global` and a descriptor keyed on the
  project's identity

**Pass:** a hand-written limit on one project refuses that project's calls with
429 and not another's. Hand-written, no `Budget` involved — this proves the
mechanism before it is automated.

### 3. Per-project route + identity (gateway task phase 2)

Verified available: Authentik advertises `client_credentials` and a JWKS;
agentgateway's policy takes `jwt.issuer`, `jwks.remote`, `audiences`.

- one `HTTPRoute` per project, path prefix `/<project>/v1/...`, carrying the
  project's allowed models
- one Authentik client-credentials app per project; the `aud` is the project
- descriptor expression keys on the JWT claim

**Pass:** two projects present distinct identities, reach only their own models,
and the limiter buckets them separately.

### 4. Traffic through the gateway (gateway task phase 3)

- agent model config → gateway; workspace loses the upstream token
- egress to provider addresses closed

**Pass:** an agent runs; `curl` to the provider from a pod fails.

### 5. Reconcile `Budget` → policy

- `amount` (tokens) and `period: week` → a daily limit of `amount/7` for that
  project's key in the rate-limit server
- `policy: alert` = a high ceiling; `policy: block` = the ceiling

**Pass:** project A past its `amount` is refused; B unaffected.

### 6. Metrics store + consumption

- scrape the gateway
- `status.consumption` = the query, `phase: over` past `amount`

**Pass:** consumption rises for A, static for B, `phase` flips.

### 7. Tell the people

- refusal → one line in the room: budget stop, allowance, who to ask
- tutor answers "how much is left" from `status`

**Pass:** both observed.

## If only one thing can be done

**Step 2.** It is the only step that proves the enforcement mechanism exists and
works, and it needs no `Budget`, no identity work and no metrics store. Steps 1
and 5 are bookkeeping on top of a mechanism; if the mechanism does not hold a
monthly budget, the whole schema is wrong and it is better to learn that with a
hand-written policy than after building a reconciler.

## Risks, updated by the docs

| Risk | Consequence | Mitigation |
|---|---|---|
| `local` limiting used by mistake | a "budget" that is actually a request count; 10k tiny calls and 10k huge calls are the same | global only, and a test that distinguishes them |
| no Prometheus in-cluster | `consumption` cannot be reconciled | install one, or `consumption` stays empty and the schema must not promise it |
| no rate-limit server | global limiting cannot run at all | it is a prerequisite, not a detail |
| `week` is not a unit | the weekly allowance becomes seven daily ones | division by 7, written down, not hidden |
| `day` is the finest documented window above hours | a burst can still empty one day's bucket in a minute | acceptable: the day refills, the week does not |
| policy conflict | overlapping `AgentgatewayPolicy` on the same target: one silently wins | one policy per area per target, stated in the docs |

## Not doing

- no local rate limiting for a budget, ever: it counts requests
- no euro amount sent to a token counter
- no `consumption` field that nothing fills
- no second identity system: Authentik does client-credentials already
