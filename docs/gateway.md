# The gateway

For budgets themselves — the object, the weekly-to-daily translation, the
security model — see `docs/budgets.md`.

The gateway is agentgateway, in-cluster, reached through the `gateway`
capability like every other brick. It is the one place that sees the tokens
being spent, so it is where cost is enforced — not invented elsewhere.

An agent asks the gateway for a model; the gateway authenticates the caller,
applies the budget, forwards to the provider, and holds the provider credential.
The agent never reaches the provider directly and never holds its key.

```
agent ──▶ gateway ──▶ provider
          │  │
          │  └── rate-limit server (token buckets, per caller)
          └─── holds the provider credential
```

## What it is made of

| Piece | Where | What it is |
|---|---|---|
| Control plane + proxy | `agentgateway-system`, helm charts `agentgateway-crds` + `agentgateway` (v1.8.1) | the gateway itself, its CRDs (`AgentgatewayModel`, `AgentgatewayPolicy`, `AgentgatewayBackend`), and the proxy pod |
| `Gateway` | `operator/config/deploy/agentgateway.yaml` | the listener the platform routes through; allows `HTTPRoute` and `AgentgatewayModel` from all namespaces |
| `Provider` `gateway-main` | same file | the capability claimed: the gateway's Service address, `credentialsRef` = its credential secret |
| Model catalogue | `operator/config/deploy/agentgateway-model.yaml` | `AgentgatewayModel` entries: the provider, the base URL, the credential, and the model-name transformation |
| Rate-limit server | `operator/config/deploy/ratelimit.yaml` | `envoyproxy/ratelimit` + redis; the global limiter's token buckets, configured by a ConfigMap |
| Budget policy | `operator/config/deploy/agentgateway-policy.yaml` | `rateLimit.global`, `unit: Tokens`: every request is charged its token count against the caller's project |
| Caller policy | reconciled by the operator | `AgentgatewayPolicy chainee-caller`: validates each project's token against the issuer's JWKS, labels the token metrics with `chainee_project`, and sets the bucket key |
| Metrics | `agentgateway-system/chainee-gateway-metrics` | the proxy's Prometheus endpoint on port 15020; the budget reconciler reads the per-project token counters there |

Everything is a commit: the chart install is documented in the file header, the
limits are a ConfigMap, the policy is YAML. Nothing about the gateway is a hand
edit on a server.

## How an agent reaches a model

1. The agent's container gets `OPENAI_BASE_URL` pointing at the gateway's
   Service. The pi-nanogpt extension reads it; no image change is needed.
2. The agent's `settings.json` names the model with the `nanogpt/` prefix the
   gateway's catalogue serves (`gatewayModel()` in the operator prefixes the
   template's model). The agent asks for `nanogpt/<model>`.
3. The gateway's `AgentgatewayModel` matches `nanogpt/*`, strips the prefix
   (`llmRequest.model.stripPrefix("nanogpt/")`), and forwards the rest to the
   provider's base URL.
4. The gateway authenticates the caller and applies the budget, then sends the
   request upstream with **its own** credential — the one in the
   `provider-gateway` secret, which the agent never holds.
5. The workspace's `auth.json` holds the **project's gateway token**, not the
   upstream's: the agent exchanges its project credential for a token at the
   directory's token endpoint at startup, and presents that token to the
   gateway. The upstream credential stays in the gateway's secret.

The result: an SSH login into the agent's workspace reads a credential for the
gateway, scoped to its own project, not the provider's key. The bypass that
made every policy decoration is gone.

## How to configure it

### Adding a model

The catalogue is `AgentgatewayModel` entries. For an OpenAI-compatible provider:

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayModel
metadata:
  name: <name>
  namespace: agentgateway-system
spec:
  parentRefs:
    - group: gateway.networking.k8s.io
      kind: Gateway
      name: chainee-gateway
      sectionName: http
  match:
    model: "<prefix>/*"        # what the agent asks for
  provider: OpenAI
  baseURL: https://<provider>/api/v1
  policies:
    auth:
      secretRef:
        name: provider-gateway
        key: Authorization
    transformations:
      - field: model
        expression: 'llmRequest.model.stripPrefix("<prefix>/")'
```

The model the platform's credential serves must have an **explicit entry** (or
be covered by the wildcard and listed), because the agent's model discovery
only accepts what the gateway's catalogue lists. A model the gateway does not
list is a 404 from the agent's side even though the gateway would route it.

### Changing a limit

A project's limit is its `Budget` object: `spec.amount` is tokens per week. The
operator writes every budget into the rate-limit server's ConfigMap
(`ratelimit/ratelimit-config`) as a per-caller daily ceiling — `amount/7`,
because the limiter has no `week` unit — and rolls the limiter, whose
configuration file is a `subPath` mount and does not see ConfigMap updates.
Raise the budget by changing the object; nothing is hand-edited.

A caller with no declared budget gets a catch-all ceiling large enough to be
no ceiling. Where a project declares several budgets the strictest one is
enforced.

The ConfigMap's shape is the limiter's own:

```yaml
descriptors:
  - key: x-chainee-project
    value: "<the caller's client_id>"
    rate_limit:
      unit: day
      requests_per_unit: <daily tokens>
```

`unit` is the limiter's window (`second`, `minute`, `hour`, `day`, `month`,
`year`).

### Changing the credential

The provider credential is the `provider-gateway` secret in
`agentgateway-system` (the gateway's copy) and `factory-system` (the platform's
copy, referenced by the `gateway` Provider). Rotate both; the gateway reads its
own.

### Installing a fresh cluster

```sh
# the control plane and CRDs (the chart is the product's own manifest)
helm upgrade -i agentgateway-crds oci://cr.agentgateway.dev/charts/agentgateway-crds \
  --create-namespace --namespace agentgateway-system --version v1.8.1
helm upgrade -i agentgateway oci://cr.agentgateway.dev/charts/agentgateway \
  --namespace agentgateway-system --version v1.8.1 --set controller.image.pullPolicy=Always --wait
# the platform's objects
kubectl apply -f operator/config/deploy/agentgateway.yaml
kubectl apply -f operator/config/deploy/agentgateway-model.yaml
kubectl apply -f operator/config/deploy/ratelimit.yaml
kubectl apply -f operator/config/deploy/agentgateway-policy.yaml
kubectl apply -f operator/config/deploy/agentgateway-route.yaml
```

`chainee doctor` checks the gateway capability is claimed and Ready. The
gateway's endpoint is an in-cluster Service: the doctor does not probe it from
the host — the operator verifies it from inside.

## What is enforced, and what is not

| Thing | Status |
|---|---|
| The agent reaches the provider through the gateway | **enforced** — the workspace holds the gateway key, the upstream credential is the gateway's |
| Per-project identity | **enforced** — one client-credentials client per project, its credential in the project's namespace; the gateway validates the token and buckets on the client |
| Token budgets per project | **enforced** — `Budget.spec.amount` becomes a daily token ceiling (`amount/7`); consumption is the gateway's token counters for that caller, read into `status.consumption`; `status.phase` turns `Over` at the amount and one message goes to the project room |
| One caller refused, another unaffected | **enforced** — buckets are keyed on the caller's client, so each project spends its own |
| `policy: alert` vs `policy: block` | **not yet** — both block at the gateway today; `alert` is recorded but does not exempt the caller |
| Warning before the limit | **not yet** — only the overrun is reported |
| Egress closed (NetworkPolicy) | **deferred** — k3s default CNI; revisit when the CNI changes |
| Weekly budget | expressed as a daily bucket of `amount/7`, documented as such — the limiter has no `week` unit; a weekly amount is therefore spent evenly, not spent-then-stopped |

## Metrics

The gateway exposes `agentgateway_*` on port 15020, through the
`chainee-gateway-metrics` Service. The token counters are
`agentgateway_gen_ai_client_token_usage_sum`, one series per
`gen_ai_token_type` and per `chainee_project` (the caller's client identity).
Input and output are the tokens a budget is counted in; the cached types are
part of input and must not be added again. The budget reconciler scrapes these
counters every minute and accumulates them into the budget's consumption — the
counter is per process, so a gateway restart starts it again and the
reconciler carries the total forward.
