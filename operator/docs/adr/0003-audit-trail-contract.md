# ADR 0003: the audit trail is a contract before it is a log

Date: 2026-12-14. Status: accepted.

## Context

ADR 0002 makes an audit trail a prerequisite of cluster-as-source-of-truth, and
API-server audit logging is still not configured. Meanwhile the console gained
writes that must be attributable — including spec edits, which change what an
agent runs under, and may soon be made by agents themselves, not only people.

## Decision

The trail is defined by its **read path and event shape**, not by its storage:
one event = who, what, when, which object, and a short detail line. Today the
storage is an append-only ConfigMap (`chainee-audit`) in the project's own
namespace, written by the console as the person who made the change.

- A failed append fails the action it describes: an unattributed change does not
  happen.
- RBAC follows: the maintainer and platform roles can create and patch
  configmaps, because the trail travels with the namespace and is as visible as
  the objects it describes.
- Agent-driven writes are **not yet attributed**. They join this same trail from
  API-server audit logging when it lands; until then the trail says exactly what
  it knows, and nothing more.

## Consequences

- The console's writes are attributed now; the gap is honest and visible.
- Swapping ConfigMap storage for real audit logging changes nothing that reads
  the trail.
- The ConfigMap grows without bound; retention is a decision for the real
  storage, not a problem to solve twice.
