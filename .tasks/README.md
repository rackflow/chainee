# Tasks

One file per task: `.tasks/YYYYMMDD-<topic>.md`.

**A task holds local context.** This deployment, this cluster, what is installed,
what was measured, what is still open. It is disposable.

**Documentation holds global, non-local, production-relevant information.**
`operator/ARCHITECTURE.md`, `operator/docs/END-TO-END.md`, `operator/bricks/README.md`.
Anything true of any installation, and nothing that depends on this machine.

When a task is done, delete the file. A task file that outlives its work is a
stale claim that a reader — or an agent — will treat as current.

Model and tooling, per AGENTS.md rule 9: recorded in the commit, and in the
`Model` line of the task while it is open.
