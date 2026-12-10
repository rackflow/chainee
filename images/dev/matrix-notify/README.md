# matrix-notify

A Pi extension that puts a conversation in a project room where Pi's input and
output go.

- When a run ends, it posts Pi's last message to the room (or the error, if the
  run failed).
- When someone the agent is allowed to hear from writes in the room, the text
  becomes Pi's next input. While Pi is working, it queues as a follow-up instead
  of interrupting.

Everything else is ignored: other rooms, other senders, non-text events, and
events older than the connection.

## Configuration

Read from `$PI_DOCKER_BOT_DIR/account.json`, which the operator writes:

| Key | Meaning |
|---|---|
| `homeserver` | base URL of the messaging server |
| `access_token` | the bot's token |
| `room_id` | the room this agent speaks in |
| `user_id` | the bot's own id |
| `owner` | one allowed sender |
| `owners` | comma-separated list of allowed senders; `owner` is the first |
| `address_only` | `"true"` speaks only when mentioned or replied to |

The list is derived from the Matrix accounts on the project's `Member` objects.
No list, no input: the agent posts but never answers.

## Quiet by default

With `address_only`, the agent is addressed when a message **mentions** it — in
`m.mentions`, as its full id, or as its local part (`discuss-bot:`) standing as a
whole word. That last form matters: clients that do not build `m.mentions` send
only the name, and a person writes the name, not an id. A reply is a
conversation, not an address: in a busy room, treating a thread into the agent as
an address wakes it for every follow-up between other people.

Everything else from an allowed sender is collected as **context** and delivered
with the next mention, bounded by `contextLimit` (default 12).

So a quiet agent is not an ignorant one: it has read the room, and says so
without commenting on it. Messages it sent itself are echoed back by the sync and
are ignored, or it would answer itself forever.

## State

Two files next to `account.json` must survive a restart:

- `matrix-sync.json` — the sync token, so history is not replayed
- `matrix-crypto/` — this device's keys

The directory is `700` and `account.json` is `600`: the token is a credential, and
the only account that needs it is the one running Pi.

Only the directory in use is kept. Earlier directories describe devices that no
longer exist, and their logs are the first thing a reader finds — which is how an
agent can confidently diagnose itself from its own debris.

The crypto store belongs to exactly one device. If it is lost while the device
is kept, every login fails with `One time key ... already exists`, permanently.
That is why the operator keys the directory by token: a new token is a new
device.

## Tests

```bash
node --test 'test/*.test.ts'
```
