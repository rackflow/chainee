# Gateway: agentgateway in-cluster, from declared capability to enforced budget

Status: started. Model: minimax/minimax-latest via nanogpt (this session).

The budget page shows what each project declared; nothing measures or enforces it.
This task is the enforcement chain, from the capability being real to a budget that
refuses. The design is decided in `operator/ARCHITECTURE.md` §1 and the two local
plan files: `.tasks/20261126-gateway.md` (phases, blockers, risks) and
`.tasks/20261126-quota-plan.md` (the agentgateway reality check: global limiting
only, `amount/7` daily, one HTTPRoute per project). Those stay as the reasoning;
this file is the work.

## Gaps, measured 2026-12-17

| Gap | Evidence |
|---|---|
| gateway not installed | no namespace, no unit, not on PATH; `gateway` capability declared in `ProviderSpec` but no manifest claims it |
| rate-limit server absent | global token limiting needs `backendRef` to a Service; `rateLimit.local` counts requests, not tokens (docs explicit), and is per-instance |
| one credential everywhere | `factory-pi-auth` byte-identical across namespaces (verified: same hash in protonphoton and demo) |
| no per-project route | `AgentgatewayPolicy` on a Gateway hits every model on the listener; per-project budget needs one `HTTPRoute` per project |
| agent bypasses everything | an SSH login *is* `dev` and can read `~/.pi/agent/auth.json`; k3s CNI NetworkPolicy enforcement unverified |
| no metrics store | no Prometheus, no servicemonitor; `status.consumption` needs a scrape target |
| no week unit | decided: weekly = daily bucket of `amount/7`, documented |

What already helps: `pi-nanogpt` reads `OPENAI_BASE_URL` and `NANOGPT_API_KEY`
from the environment — pointing agents at the gateway is a config change, not an
image change.

## Sprints

| # | Sprint | Pass |
|---|---|---|
| 1 | Install agentgateway in-cluster as a brick (manifest = commit); create the `gateway` Provider | `chainee doctor` shows gateway ok; `kubectl get providers` lists it |
| 2 | Rate-limit server + one hand-written `rateLimit.global` — no Budget involved. The plan says only-one-thing? This. It proves enforcement exists before any reconciler is built | **done 2026-12-17**: demo refused at 4/minute, protonphoton unaffected, window resets |

### Sprint 2 — the limiter, hand-written

- run the rate-limit server the global limiter needs (a component, not a manifest):
  the `rls` image or a small Go service that answers the agentgateway's rateLimit
  global check
- an `AgentgatewayPolicy` with `rateLimit.global` and a descriptor keyed on the
  caller's identity — hand-written, no Budget involved: this proves the mechanism
  before any reconciler is built
- the Gateway gets the policy attached (or the policy targets the Gateway)
- Pass: a hand-written limit on one project refuses that project's calls with
  429 and not another's. Hand-written, no `Budget` involved
| 3 | Per-project identity: one Authentik client-credentials per project (`aud` = project) + one `HTTPRoute` per project owned by the Project reconciler | two projects = distinct callers, separate buckets |
| 4 | Move the traffic: agent config → `OPENAI_BASE_URL` = gateway; upstream token leaves the workspace; **NetPol dropped for now — k3s default CNI, revisit when the CNI changes** | **done 2026-12-17**: agent completes a run through the gateway; the gateway logs the request with token usage; the workspace holds the gateway key, not the upstream's |
| 5 | `Budget` → policy (`amount/7` daily, `unit: Tokens`), consumption from the gateway's token metrics into `status.consumption`, `phase: over` flip, refusal line in the room | A refused past its amount, B unaffected; consumption rises for A only |

Sprints 3–5 are bookkeeping on top of a mechanism that must hold a budget before
it is automated. If only one thing gets done, it is sprint 2.

## Sprint 1 — install agentgateway, claim the capability

- [ ] agentgateway in-cluster: controller + Gateway API, as a brick or a manifest
      under `operator/config/` — a commit, not a hand edit
- [ ] the `gateway` Provider object: capability `gateway`, endpoint its Service,
      credentialsRef its secret
- [ ] `chainee doctor` shows the gateway ok; `kubectl get providers` lists it

### Sprint 4 — what was done

- the agent's model provider points at the gateway: `OPENAI_BASE_URL` on the
  container, and the model the agent asks for carries the `nanogpt/` prefix the
  gateway's catalogue serves (`gatewayModel()` in the operator)
- the workspace's `auth.json` now holds the gateway key (`chainee-agent`), not
  the upstream's OAuth token — the upstream credential lives only in the
  gateway's secret (`provider-gateway`), where the agent cannot read it
- the gateway's catalogue was missing the model the platform's credential
  serves (minimax/minimax-latest): an explicit `AgentgatewayModel` entry lists
  it, so the agent's model discovery accepts it
- verified: the agent completes a run through the gateway; the gateway logs
  `gen_ai.usage.input_tokens=2804 output_tokens=108`; the workspace holds the
  gateway key and `OPENAI_BASE_URL`
- NetPol deferred: k3s default CNI, revisit when the CNI changes

### Notes

- agentgateway is the decided product (ARCHITECTURE §1): in-cluster, reached
  through the `gateway` capability like every other brick. A host-side model
  gateway is out of scope — removed from `bricks/` deliberately.
- The gateway needs no host address, port or config file (bricks/addresses.env.example
  says so): it is an in-cluster Service.
- Metric names confirmed 2026-12-17: the gateway exposes `agentgateway_*` on
  15020 (xds_message, config_synchronized, tokio_*, cgroup_*). **No
  `gen_ai_token_usage` metric yet** — it appears once traffic flows (sprint 4).
  The consumption source in sprint 5 is still this port; confirm the metric name
  then, with a real request behind it.
- k3s: single node, default CNI. Gateway API CRDs (gateway.networking.k8s.io) must
  be installed for HTTPRoute later; check whether k3s ships them.
