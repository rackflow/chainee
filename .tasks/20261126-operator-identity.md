# The operator's forge account should be its own

Status: proposed. Nothing built.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

## What is true now

The operator authenticates to the forge as **`samuel`**, a human, with
`is_admin: true`:

```
provider-forge  user: samuel
GET /api/v1/user → login: samuel, is_admin: true
```

An admin account for the operator is **by design** — the user's position: *"The
operator needs an admin account, that's by design. The problem is for now that
it's being 'samuel' and not 'chainee-operator'."*

So the defect is not the privilege, it is **who it is attributed to**.

## Why it matters

Every platform action lands in the forge audit trail under a human's name:

- creating the project organisation and team
- creating each agent's forge account
- importing repositories
- adding members to teams

A forge audit that says `samuel` did all of it is wrong in two directions: it
credits a person with machine actions, and it hides the platform's own activity.
When an incident needs "what did the platform do", the answer is currently
indistinguishable from "what did samuel do".

## What to change

| Where | From | To |
|---|---|---|
| forge account | `samuel` (human, admin) | `chainee-operator` (service, admin) |
| `provider-forge` Secret | `user: samuel` | `user: chainee-operator` |
| `FORGE_ADMIN_USER` at deploy time | a human's login | `chainee-operator` |

`samuel` keeps his own account, as a human admin who logs into the web UI. Nothing
about his access changes; only the platform stops borrowing his identity.

## Steps

| # | Step | Pass |
|---|---|---|
| 1 | create `chainee-operator` in the forge, admin, `prohibit_login: false` so it can hold a password, no email login path | `GET /api/v1/users/chainee-operator` → `is_admin: true` |
| 2 | put it in the bricks: `FORGE_ADMIN_USER=chainee-operator`, password in `secrets.env` | `bootstrap.sh` renders it; no human name in any committed file |
| 3 | point `provider-forge` at it and reconcile | `chainee doctor` ok |
| 4 | confirm attribution | create a throwaway project; the forge audit shows `chainee-operator`, not a person |

## Consequences to expect

- **Existing objects keep their creator.** Orgs, teams and accounts created by
  `samuel` stay attributed to him. Rewriting history is not worth it; the point is
  what happens next.
- **Agent accounts are created by `chainee-operator`** from now on, which is more
  truthful: they are platform-created service accounts.
- **The password is a shared credential in `secrets.env`**, like every other brick
  secret. That is the accepted model here — the user's position is that a
  namespace's humans may hold such credentials. The gain is attribution, not
  secrecy.

## Not doing

- no scoped token instead of an admin account: an admin account is the design
- no per-action forge accounts: one platform identity, one audit trail
- no rewrite of existing attribution
