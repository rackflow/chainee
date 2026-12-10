# Graph agents

Status: undecided. Blocked on one question, below.
Model: minimax/minimax-latest via nanogpt, in pi (this session).

Roadmap entry: `ai-code-factory/ROADMAP.md` §"Graph agents".

## The case

The user's words: *"a cron agent which retrieves informations (secrets required)
and acts upon it by following a number of steps."*

Concretely: on a schedule, read something from a system that needs a credential,
then do several things with what was read, in order, and report.

Today this is a prompt in a `chat` or `shell` agent plus a hope. Nothing
guarantees:

- the steps happen in order, or that step 3 does not run when step 2 failed
- the credential is only reachable at the step that needs it
- a run that dies at step 2 resumes rather than repeating step 1
- anyone can tell which step a run reached

## The question that decides everything

**Is a "graph" a procedure one agent follows, or an orchestration of several
executors?**

The platform already has a bias, at `ARCHITECTURE.md:102`: *"The prompt is a spec,
not a field; so are skills and conventions."* If the steps are instructions, the
graph is a spec — a file in git — and no new kind is needed.

That reading is cheap and may be sufficient. It stops being sufficient the moment
any of these is required:

| Requirement | Needs execution state |
|---|---|
| step N+1 must not run if step N failed | yes |
| a credential visible only to one step | yes |
| resume after a crash without repeating side effects | yes |
| per-step visibility: "it is on step 3, waiting" | yes |
| an operator can retry just step 2 | yes |

So the honest framing: **a graph agent is a spec until you need guarantees, and
then it is a run.** Both may be right at different sizes, and the platform has
already made that split once — `Template` is behaviour, `Harness` is execution.

## What exists to build on

| Thing | State |
|---|---|
| `Agent`, `Template`, `Harness` | built; one pod, one behaviour, one execution |
| `AgentCapability` | built; a skill plus the RBAC grant it needs |
| `CronJob` trigger | **not built**; the roadmap chose to wrap Kubernetes, not a queue |
| secret access for an agent | **denied by design**; a capability grants API access, never Secrets |
| run state, steps, retries | nothing |

The second row matters most. The default Role denies Secrets, and that is
deliberate. A step that needs a credential therefore needs a decision, not a
workaround:

- the operator injects the value into the step's environment or a file, from a
  Secret it resolves — the agent never holds a Secret-read grant
- or a capability grants `get` on **one named Secret** — narrower than `list`,
  but it is still the agent reading a credential

The first is consistent with everything else here: credentials are referenced and
resolved by the platform, never held by the agent. It is also the only one that
makes "only reachable at the step that needs it" true.

## Prior art to read before designing

Already catalogued in `REFERENCES.md`, and the assessment stands:

- **Conductor** — durable, resumable execution graphs; "patterns over adoption",
  heavy (JVM) for one host. Read for the state model: what a run is, what a step
  is, how retry and cancellation are expressed.
- **kagent** — agent as a CRD, no graph. Read for what is *not* there and whether
  we would miss it.

Not yet catalogued, worth adding when this is picked up:

- **Argo Workflows** — a DAG of pods in Kubernetes. The closest thing to a first
  implementation here, and it answers the same question we would: how does step N
  pass an artifact to step N+1 without a shared filesystem.
- **LangGraph** — checkpointed state around a single agent's loop. The closest
  thing to the "procedure" reading, and its checkpointer is the feature that turns
  a prompt into something resumable.
- **Temporal** — durable execution as a service. Read for vocabulary (workflow,
  activity, retry policy) even if the dependency is never taken.

## Three ways to run the steps, and what each costs

The user's framing, recorded: *"Argo, we can add this to the task, this is the
expensive option: a real DAG, full executor. Might be overengineered for us."*

| Executor | Gives | Costs |
|---|---|---|
| **initContainers + emptyDir** | order, per-step status (`status.initContainerStatuses`), one Secret mounted per step, artifacts through a shared volume | linear only; the pod spec is immutable; a *replaced* pod loses the volume |
| **one `Job` per step** | the same, plus a completed step is not repeated, and a single step can be retried | a `GraphRun` kind, a reconciler that tracks steps, artifacts passed between pods, and a decision about who owns the run state |
| **Argo Workflows** | a real DAG: fan-out, conditions, retries, an artifact repository, a UI | a controller, its CRDs, an artifact store, a second workflow vocabulary, and a dependency to operate |

**Argo is two separable things**, and conflating them makes it look cheaper or
dearer than it is:

- the **pattern** — one pod per step, artifacts between them, state in an object.
  We can take that with a reconciler of our own.
- the **product** — the controller, CRDs, artifact repository and UI. That is the
  part that is overengineered here, and the part that has to be operated.

So "Argo" is the expensive option as a product, and the middle row as a pattern.

### Measured: a Job changes what a failure costs

The user's note, recorded: *"what if initContainers are in a job? This offers a
layer of resilience."* It does, and it is bigger than it sounds.

Tested on this cluster — a Job, `restartPolicy: OnFailure`, two init containers
where the second fails once on purpose:

```
pod/init-probe-qjgfd          same pod, not recreated
step1  restarts=0  Completed  ran once
step2  restarts=1  Completed  retried in place, then succeeded
main   count: 1               step1 executed exactly once
```

So, precisely:

| Event | What re-runs |
|---|---|
| a step fails | **that step only**, in the same pod, with the `emptyDir` intact |
| a step fails with `restartPolicy: Never` | the Job makes a **new pod**; every step runs again, volume lost |
| the pod is replaced (eviction, node loss, deletion) | everything, volume lost |

Two consequences that decide the design:

- **Earlier successful steps are not repeated.** The thing I claimed made
  initContainers unusable for side effects does not happen inside a Job.
- **The failing step repeats**, which is correct behaviour and moves the
  requirement onto the step: it must be idempotent. That is a property worth
  having regardless, and it is cheaper than any DAG.

The residual risk is a pod *replacement*, which re-runs everything. It is rare
and it is the same risk any single-pod design has.

### What that means in practice

1. **Start at the top row.** It needs no kind, no reconciler and no dependency,
   and it answers ordering and per-step status with what Kubernetes already does.
2. **Move to the middle row when a step cannot be made idempotent**, or when a
   completed step's output is too expensive to recompute. Not merely because a
   step has a side effect: inside a Job, a failed step retries alone.
3. **The bottom row only if fan-out, conditions or a UI are actually needed.**
   Nothing in the case requires them.

A cheaper answer worth trying before the middle row: make the acting step
**idempotent** (an idempotency key the target honours) and stay on initContainers.
That is a property of the step, not of the platform, and it costs nothing to
operate.

## Proposed: CronJob → Job → initContainers → one agent container

The user's design, recorded: *"Is even Cronjob + Job + init + emptyDir. Design
would be: first steps are deterministic e.g. a container with a command line, last
or more are probabilistic e.g. an Agent with harness, specs, repos, task, etc.
which takes care of the output."*

That is the strongest shape proposed so far, and it maps onto the platform's
existing split rather than inventing one:

| Layer | Is | Existing thing it reuses |
|---|---|---|
| `CronJob` | the schedule | nothing; new |
| `Job` | one run, retry budget, completion record | nothing; new |
| init containers | the deterministic steps: fetch, transform, validate | a container with a command; each mounts only its own Secret |
| `emptyDir` | artifacts between steps | nothing; the volume is the contract |
| main container | the probabilistic step: judgement, writing, reporting | `Template` + `Harness` — the same pod the `Agent` reconciler already builds |

The insight worth keeping: **do not make a model do what a shell command does
reliably, and do not make a shell script do what needs judgement.** The boundary
between them is the interesting part of the design, not the schedule.

### What it costs, in code

1. **A third session shape.** `Harness.spec.session` has `shell` and `chat`.
   Neither fits: a batch agent needs **repos and specs, no shell, no SSH port,
   runs once and exits**. That is a `batch` value, and `chat` is the wrong reuse
   because it deliberately has no repositories.
2. **The agent container builder is not separable today.** `ensureStatefulSet`
   builds the container and the StatefulSet in one function. A `Job` needs the
   same container inside a different wrapper, so the container construction has to
   come out as its own function — the same refactor `cloneSource` needed when
   skills arrived. Roughly half of that function is container, half wrapper.
3. **A new kind.** The Job's pod spec is generated by the operator from something:
   the steps, their images, their Secrets, and which template/harness the agent
   uses. That is a `GraphAgent` (desired state) and a run object (one execution),
   or one object with a `status` per run.

### Ordering: any step can be either kind

I first wrote that the agent must come last. That was wrong. An init container is
just a container with a command, and nothing stops that command from being the
agent runtime, so a sequence can mix the two freely:

```
init: fetch (deterministic)
init: decide (agent, one shot)
init: apply (deterministic)
main: report (agent)
```

The real rule is Kubernetes', not this design's: **init containers run one at a
time in order; main containers run concurrently.** So a linear sequence of N steps
is N−1 init containers plus one main container, and which of them is deterministic
and which is an agent is free.

What is genuinely out of reach:

- **fan-out and parallel branches** — main containers run concurrently, but you
  cannot join their results before another step
- **looping back to an earlier step**
- **a step that waits for a human** — the pod is not interactive

Interleaving is not on that list.

### Details that decide whether it holds up

| Concern | What it means here |
|---|---|
| a step's credential | each init container mounts only its own Secret; the agent container mounts none. This is the scoping we wanted, free |
| a failed step | retried in the same pod, earlier steps not repeated — measured above |
| the agent failing | retried too, and it costs tokens. `backoffLimit` must be small for the agent, larger for the deterministic steps, and the Job cannot distinguish them |
| run time | `activeDeadlineSeconds` on the Job; the agent must be told it has a budget or it will be killed mid-thought |
| overlap | `concurrencyPolicy: Forbid`, or two runs act at once |
| history | `successfulJobsHistoryLimit` / `failedJobsHistoryLimit`, or completed runs pile up |
| the agent's output | a report to the project room, a branch and pull request, a file in a volume — decide which, and it decides whether the agent needs repos at all |
| the agent's task | a spec, like every other behaviour: the Job tells it where `/work` is and what the goal is |
| several agent steps | each is its own container and its own model call; they share only the volume, not the conversation |

## A shape worth costing, not deciding

If it turns out to be orchestration, the smallest thing consistent with this
platform:

```
CronJob ──▶ creates a GraphRun (a kind, namespaced)
                │
                ├─ status.steps[]: {name, phase, startedAt, message}
                ├─ one Job per step, or one pod running the steps
                └─ secrets resolved by the operator per step, never by the agent
```

Two sub-questions that decide the cost:

- **one pod running all steps, or one pod per step?** One pod is cheap and
  loses resumption across steps. One pod per step is Argo's answer and needs
  artifacts passed between pods.
- **who owns the state?** A `GraphRun` object means the operator reconciles
  progress. A file in a volume means the agent owns it and the operator sees
  nothing.

## Order of work

1. **Decide procedure or orchestration.** Nothing below is worth doing before it.
2. If procedure: write it as a spec and run it once by hand. If the guarantees
   hold well enough, there is no feature — that is a finding, not a failure.
3. If orchestration: `CronJob` trigger first, one step, no graph. A scheduled
   agent that runs one step is useful on its own and proves the trigger.
4. Then step sequencing, then per-step secrets, then resumption.

## Not doing

- no workflow engine as a dependency before Kubernetes has been tried
- no graph kind that cannot report which step it is on
- no agent holding a Secret-read grant to reach a credential
- no new kind while a spec would do

## Open

- procedure or orchestration (the blocker)
- one pod per run, or one per step
- is the schedule part of the object, or a separate `CronJob` the operator writes
- does a failed run notify the room, and does it retry before it notifies
- is a graph agent a `Harness` shape, a `Template` property, or its own kind
