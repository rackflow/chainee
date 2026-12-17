# The gateway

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
| Rate-limit server | `operator/config/deploy/ratelimit.yaml` | `envoyproxy/ratelimit` + redis; the global limiter's buckets, configured by a ConfigMap |
| Policy | `operator/config/deploy/agentgateway-policy.yaml` | `rateLimit.global`: the refusal, keyed on the caller's project |
| Route | `operator/config/deploy/agentgateway-route.yaml` | the HTTPRoute the policy guards (the echo backend is a stand-in until real routes exist) |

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
5. The workspace's `auth.json` holds the **gateway key**, not the upstream's:
   the agent presents a credential the gateway understands, and the upstream
   credential stays in the gateway's secret.

The result: an SSH login into the agent's workspace reads a key that opens the
gateway, not the provider. The bypass that made every policy decoration is gone.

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

The limits live in the rate-limit server's ConfigMap
(`operator/config/deploy/ratelimit.yaml`, key `ratelimit-config`):

```yaml
descriptors:
  - key: x-chainee-project
    rate_limit:
      unit: minute
      requests_per_unit: 3
```

`unit` is the window (`second`, `minute`, `hour`, `day`, `month`, `year` — the
gateway's rate-limit service has no `week`; a weekly budget is a daily bucket
of `amount/7`, documented as such). `requests_per_unit` is the ceiling per
window. Change the ConfigMap and the server picks it up on its next check.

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
| One caller is refused, another unaffected | **proven** — the hand-written policy refuses the demo project at its limit and leaves others alone |
| Token budgets per project | **next** — `Budget.spec.amount` (tokens/week) becomes the rate-limit descriptor (`unit: Tokens`, `amount/7` daily); consumption is scraped from the gateway's `gen_ai.usage.*` metrics into `status.consumption` |
| Per-project identity | **next** — one Authentik client-credentials per project (`aud` = project); the descriptor keys on the project's JWT claim instead of a header |
| Egress closed (NetworkPolicy) | **deferred** — k3s default CNI; revisit when the CNI changes |
| Weekly budget | expressed as a daily bucket of `amount/7`, documented as such — the gateway has no `week` unit |

## Metrics

The gateway exposes `agentgateway_*` on port 15020. The token-usage metrics
(`gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`) appear per request
once traffic flows; they are the consumption source the budget reconciler reads
in the next sprint. Confirm the exact metric names against a real request before
wiring the reconciler.
