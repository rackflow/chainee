# Quota: stories and journey

Status: design input for phase 4 of `20261126-gateway.md`. Nothing is built.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

Grounded in the personas and interfaces that already exist, not invented:
`ansible-demo-env/docs/requirements.md` (personas, stories M1/M2),
`ansible-demo-env/docs/project-order.md` (`budget: {amount, period}`),
`ai-code-factory/PRODUCT_DESIGN.md` (cockpit and cabin).

## What the design already decided

| Question | Answer, and where |
|---|---|
| Who owns the budget | **Mary**, admin/exec. `requirements.md:4`, `project-order.md:32` |
| Who sees spend | Mary. Story **M2**. Samuel sees the platform, not the money |
| Who never sees it | **Isham** — "never sees quotas, providers or other projects". `PRODUCT_DESIGN.md:73` |
| Where it is set | a `Budget` object per project — see the correction below |
| Granularity | **per project**, one budget per project |
| What it is called | "the consommations et droits" — consumption *and* rights, together |

**Correction**: `project-order.md` shows `budget:` nested in the project order, but
the CRD that was written for it (`ai-code-factory/operator/crds/budget.yaml`,
since removed) makes `Budget` its own object with its own status. That is right —
consumption is reconciled state — so the order's `budget:` is the *input* and
`Budget` is the *object*, as with every other kind. Details in
`20261126-quota-plan.md`.

Two consequences I had wrong, and the design corrects:

1. **The team owner is not the actor.** I proposed a team-level story; the
   personas give budget to Mary, an exec, and the order puts it on the *project*.
   A team total is a reporting sum, not a permission boundary. That removes my
   open question "team total vs per-project sum" as an authorisation problem.
2. **Quota is not a cabin concern.** Isham does not manage or watch it. So the
   developer-facing story is not "see your budget" but "understand a refusal" —
   and only when it happens to them.

## Stories

### M2 — the exec's view (exists in the requirements)

> As Mary, who owns the budget, I want to see spend per project against the
> ceiling she set, so that she can move money to where the work is and stop a
> project that is drifting.

Interface: **cockpit → Governance**, "ownership, quotas, consumption per
project". Not a CLI. The CLI is an operator tool, which is Samuel's, not Mary's.

### M1-adjacent — setting the ceiling

> As Mary, I want to set a project's allowance for a period, so that the work is
> bounded before it starts rather than reconciled after.

Interface: cockpit, and the value lands in a `Budget` in the project namespace.
Shape decided: `amount` in **tokens** (no currency), `period: week`,
`policy` (block|alert), and omitting `amount` means unlimited.

Tokens, not money: the gateway counts tokens and cannot enforce a euro ceiling.
If Mary wants to see money, the cockpit converts from usage and a price table —
a view, never the enforced quantity. See `20261126-quota-plan.md`.

### S-something — Samuel keeps the platform standing

> As Samuel, who owns the platform, I want a runaway agent stopped in seconds
> without touching anyone's budget, so that one loop cannot take the platform
> down for every project.

This is the **rate** story, and it is a different product from M2. It is Samuel's
because it is about platform health, not about money. It does not appear in the
personas' stories today — I am proposing it, marked as mine.

### I-something — the developer hits the wall

> As Isham, when my agent stops, I want to be told it is a budget stop, what the
> allowance was, and who to ask — so that I do not spend an hour debugging a
> healthy session.

Deliberately narrow: Isham never sees quotas, so the refusal must not become a
dashboard. One message in the room, naming Mary.

### The agent answering about itself

> As a member of the project, I want to ask the project's tutor how much of the
> allowance is left, and get a real number.

This is the tutor's existing job and it currently must answer "the platform does
not track money". If quota lands without telemetry reaching the agent, that
answer stays true and the tutor stays useless on the cost question.

## Round-trip journey (Mary)

```
1. Mary, cockpit → Governance → payments
   sees consumption 312 / 500 for the period, per project

2. She raises billing to 700 — writes Project.spec.budget.amount
   … nothing happens yet, because nothing below exists

3. gateway attributes the next model call to project billing
   … blocked: one credential is shared across projects

4. agent is refused at 700
   … blocked: the agent holds the upstream credential

5. Isham's room says: budget stop, 700 of 700, ask Mary
   … blocked: no path from limiter to room, and no telemetry to the tutor

6. Mary sees consumption 700 / 700 and the spend curve
   … blocked: no consumption to read
```

Every step from 2 on is the missing middle: **identity and reach**, not
accounting. That is why the gateway task puts them in phases 2 and 3 before the
quota itself.

## What the personas leave open — genuinely unanswered

- **Does the ceiling stop the work, or only flag it?** Nothing in the design says.
  `M2` is "sees spend"; there is no story for "was stopped by". A hard stop at
  100% is predictable; a soft wall surprises people at month end.
- **What happens to work in flight?** An agent mid-task at the ceiling: fail the
  turn, or finish and refuse the next?
- **Whose money is it?** One provider account for the platform, or does each team
  get its own? If per-team accounts exist, the provider's invoice is the source of
  truth and the gateway only enforces.
- **Does `period` roll over automatically,** and does an unused allowance carry?

None of these is a technical question I can settle by reading the code.
