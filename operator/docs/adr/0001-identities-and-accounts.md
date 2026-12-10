# ADR 0001 — Identity is not the same thing as reachability

Status: accepted. Date: 2026-11.

## Context

`Member` carries a principal `{type, handle}` where a human handle is an email.
That email does double duty: it authenticates the person in the directory and it
is where we would notify them. As soon as a person must be reachable somewhere
else — a Matrix account they already own on another homeserver, a Slack account
in a customer workspace — the single field stops being sufficient, and there is
nowhere to say "reach them here" without overloading the handle.

## Decision

**`principal` is how someone authenticates. `accounts` is where they can be
reached.** They are separate fields on `Member`.

```yaml
spec:
  principal: {type: human, handle: alice@example.org}   # authentication
  accounts:                                             # reachability
    - {service: matrix, id: "@alice:matrix.org", provider: messaging}
    - {service: slack,  id: "U0ABC123",          provider: slack-main}
```

An account has three properties:

| Property | Required | Meaning |
|---|---|---|
| `service` | yes | the addressing scheme: `matrix`, `email`, `slack`, `teams` |
| `id` | yes | the address as that service writes it |
| `provider` | conditional | the `Provider` that knows how to reach it and holds the credentials |

**Rule: `provider` is optional exactly when the id is self-locating.**

- `@alice:matrix.org` names its homeserver → provider optional, federation routes it
- `alice@example.org` names its domain → provider optional
- `U0ABC123` names nothing outside one workspace → **provider required**, and its
  absence is rejected at admission rather than failing silently at invite time

## What is deliberately not in the account

| Not included | Where it belongs | Why |
|---|---|---|
| URL, base URL, tenant | `Provider.spec.endpoint` | the account must not be a second place an endpoint can be wrong |
| credentials, tokens | `Provider.spec.credentialsRef`, a Secret | a CRD that carries secrets leaks them into `kubectl get -o yaml` |
| resolved state, verification | `Member.status` | spec is intent, status is what happened |
| which account is preferred | the notification policy | multi-valued addressing is honest; priority belongs to the sender |

## Consequences

- There is no `Provider.spec.mode`. It was declared `managed|referenced` and read
  by nothing, so it could not change behaviour; a field that cannot change
  behaviour invites the belief that it did. Whether an account may be created
  stays a property of the integration, decided where the integration is wired,
  not a flag on the object.

- The forge account, the Matrix account and any future Slack account of one
  human are siblings, not a special case each time.
- Adding a service means adding a `Provider`, not changing the account schema —
  provided the new service's ids are either self-locating or come with a provider.
- `Member.spec.principal.handle` stops being a notification address. Anything
  that wants to email a person must read `accounts`, and that is a breaking
  change to make now, before rooms and notifications depend on the old reading.
- An account whose `id` cannot be parsed for its `service` is a schema error, not
  a runtime failure: the reason is legible in one place.
