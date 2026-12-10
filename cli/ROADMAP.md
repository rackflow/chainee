# chainee CLI roadmap

Ordered by what shortens the adoption curve first.

## Done

- `version` — client version, commit, build date
- `status` — projects, members, repositories, agents, with the action required
  and a deep link for the ones that are not Ready
- `--format` — `table` (default), `json`, `yaml`, behind a renderer port

- `apply` / `delete` — create, update and remove any platform object from files
  or stdin; unknown kinds and missing namespaces fail with an actionable message
- noun/verb commands with synonyms: `team|project|user|repo|agent` × `add|list|remove`
  (`member`, `create`, `ls`, `rm`, `delete` accepted)
- `project add` creates its own team when it names one

- `doctor` — cluster access, API kinds, operator, every provider (with a live
  reachability probe), templates, projects; failures carry the fix

## Next

1. **`up <order.yaml>` — probably not worth it.** The only value over
   `apply -f` is ordering plus waiting, and the operator already requeues until
   dependencies appear, so a plain apply converges anyway. If the friction shows
   up in practice, the cheaper answer is `apply -f` reporting "settled" versus
   "still waiting" instead of a new command.

## Later

4. **`init`** — idempotent platform bootstrap: operator, providers, credentials.
5. **`open <project>`** — exec into the agent session with the right flags.
7. **`demo`** — generate a complete order (two humans, one repo, one agent),
   apply it, print a next-steps checklist. The demo is a deliverable: the
   adoption curve is a product feature.
8. **`idp add-member`** — optional, uses the *human's own* directory admin token
   from the environment, never a credential belonging to the platform.

## Not planned

- talking to identity, forge or messaging directly
- caching platform state
- a config file that duplicates an order
- any behaviour that assumes a specific product behind a capability

## Open questions

- (answered) the json/yaml schema has no version of its own: the client version
  is the schema version. Conservative rule inside a major: add fields, never
  rename or repurpose them.

- kubectl plugin form (`kubectl chainee …`) in addition to the binary?
- version skew policy between client and operator: warn, or refuse?
- should kubeconfig authentication use the OIDC provider (same directory as the
  forge), so cluster access and forge access share one identity? Nothing in the
  CLI depends on the answer, but it decides how people get a kubeconfig.
- when a browser surface appears, is the front door an impersonating proxy over
  the CRDs, rather than a new API with its own storage?
