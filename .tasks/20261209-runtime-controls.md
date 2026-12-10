# Runtime controls for a running agent

Status: proposed, low priority.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

## What is true today

A `chat` agent runs `pi --mode rpc`, and its entrypoint keeps stdin open with a
FIFO at `/run/pi-input`. That FIFO is a command channel to the live process.

Verified on the discuss agent:

```
echo '{"type":"set_thinking_level","level":"high"}' > /run/pi-input
→ {"command":"set_thinking_level","success":true}

echo '{"type":"get_state"}' > /run/pi-input
→ "thinkingLevel":"high"
```

So a running agent's thinking level, and its model, can be changed without a
restart and without tmux. The limitation was never the plumbing: nothing in the
platform exposes it.

## What is missing

1. **A declarative default.** The platform writes `settings.json` with three keys
   (`defaultProvider`, `defaultModel`, `packages`). `defaultThinkingLevel` is a real
   pi setting and is not exposed, so every pod starts at `medium` and a restart
   silently reverts whatever was set at runtime.
2. **A way to change it while it runs** — three candidates, below.

## The options

| Option | What it costs | Who it serves |
|---|---|---|
| **A. `Template.spec.thinking`** → `defaultThinkingLevel` | one field, joins `revisionHash` | everyone: the default is per behaviour |
| **B. A skill that writes the FIFO** | a `SKILL.md` and a capability granting nothing | the agent, asked in the room: "think harder" |
| **C. The console writes the FIFO via `pods/exec`** | a dropdown, and a new grant | a person, from the cockpit |

**A is the one to do first** and is barely a task: without it, B and C are undone
by the next restart. It belongs on `Template`, next to `model`, because "how this
behaviour thinks" is the same kind of statement as "which model this behaviour
uses".

B is worth doing because it is nearly free: the FIFO already exists and the agent
already has a shell in its own pod.

C is the one to be careful with. `pods/exec` is effectively shell access to a
running agent, and a grant that hands it out is larger than it reads. It also needs
a decision about *which* fields a person may change — thinking level is harmless,
`set_model` sends the bill somewhere else.

## Limits to record, whichever is built

- **the setting is in-memory.** A pod restart returns to `settings.json`. The
  declarative default is therefore not optional.
- **only RPC agents have this channel.** A `shell` agent runs pi inside tmux, so
  there the lever is `/thinking` at the keyboard — which is fine, because someone
  is at a keyboard.
- **the FIFO is a shared pipe.** Every line written to it is a command to a live
  agent. Anything that can write to it can drive the agent, so access to the pod is
  the real boundary, not the FIFO.

## Shape of A, if it is done

```yaml
kind: Template
spec:
  model: <model id>
  thinking: low      # off|minimal|low|medium|high|xhigh|max
```

Written into `settings.json` as `defaultThinkingLevel`, and added to
`revisionHash` so a change replaces the pod rather than being noticed later.
