# Changelog

Every release, what changed and why. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versioning: [semantic](https://semver.org/spec/v2.0.0.html).

## Unreleased

### Added

- Budgets are enforced by the gateway: `Budget.spec.amount` (tokens per week)
  becomes a per-caller daily token ceiling in the rate-limit server (`amount/7`
  — the limiter has no `week`), keyed on the project's client identity, so one
  project is refused at its limit and another is unaffected. The gateway charges
  each request its token count; consumption is read from the gateway's token
  counters into `status.consumption`. A budget that reaches its amount turns
  `phase: Over`, says so once in the project room, and emits an `OverBudget`
  event. If a project declares several budgets the strictest one is enforced;
  a project with no budget gets the catch-all ceiling.
- `docs/budgets.md`: how a budget is specified (tokens per week, unlimited vs
  zero, the optional dollar declarations), what a weekly allowance becomes
  (a daily bucket of `amount/7`), how consumption is counted and the overrun
  announced, and the security model (who spends whose allowance, what holds the
  caller to its project, what a budget does not enforce).

- The operator logs what it does and emits Kubernetes events: a `-log-level`
  flag (debug, info, warn, error; default info), info lines for the decisions
  that change state (limit written, limiter rolled, overrun announced, status
  written), error lines with the cause on every failure path, and Warning
  events for the failures (`LimitWriteFailed`, `GatewayUnreachable`,
  `AnnounceFailed`, `InvalidAmount`).

### Fixed

- The budget reconciler no longer loops on an overrun or writes a stale status:
  the status it computed is kept aside across the annotation update (a
  subresource-bearing Update returns the server's old status), the status is
  written against the object as it stands after the annotation update, and the
  room announcement happens once per period.
- The rate-limit server now actually loads the limits the operator writes: its
  configuration is a `subPath` mount, which never sees a ConfigMap update, so
  the operator rolls the Deployment when the configuration's checksum changes.
- Project gateway credentials are read from the right application: the
  directory's application list is filtered here, because the query string is
  not an exact filter there — every project had been handed the first
  application's client id. Signing keys are reused when they already exist, and
  an application whose provider is gone is given a new one instead of staying
  unusable.

### Changed

- The forge no longer offers an open sign-up form: accounts arrive from the
  identity provider only (`ALLOW_ONLY_EXTERNAL_REGISTRATION`), so the brick
  behind SSO cannot be used to create accounts the platform never asked for.

### Added

- Per-project identity at the gateway: each project gets one client-credentials
  client from the directory (its own signing key, its own issuer), a route the
  gateway serves it on, and its credential in its own namespace. The agent
  exchanges it for a token at startup; the gateway validates the token against
  the issuer's published keys and uses the token's client (`client_id`, or
  `azp`) as the caller's bucket, so two projects are two bucket keys and one may
  be refused alone. The issuer and JWKS come from each provider's discovery
  document — no broker is hardcoded; the gateway's caller policy is kept in step
  by the operator from the projects that exist.

- `docs/gateway.md`: the gateway documented from outside — what it is made of,
  how an agent reaches a model, how to configure it (adding a model, changing a
  limit, rotating the credential, installing a fresh cluster), what is enforced
  and what is not, and the metrics. No deployment context leaks in: every fact
  is true of any installation.

- Budget page (`/budget`), the money picture across the platform: one line per
  project's budget, one column per period — tokens per week, dollars per month
  and per year. A blank cell is the project's own declaration: unlimited, not
  zero. Consumption waits for a gateway to count, and the column says so.
- The budget spec gains `unit`, `weekly`, `monthly`, `yearly` (dollars per
  period): the CRD, the API type, the kube read and write paths, and the
  creation audit entry name the unit the project declared. The full write
  path exists end to end: the declare modal has the money fields, the PATCH
  keeps them, and the budget page lists every project's budget with its
  amounts in their own unit. One test guards the validation.
- Administration page (`/administration`), the platform from above: every
  project that exists and every person in it with the role they hold — read from
  the directory's own records (the Member objects), not a second membership
  store. `/api/administration` lists them with the server's identity; the page
  is gated on the platform group like Templates.
- The login page is AdminLTE's login page: the `login-page` body, the `login-box`
  card, the logo, the primary button — styled with the front end's own bundle
  (the entry CSS carries AdminLTE, Bootstrap and bootstrap-icons), so the splash
  and the app share one stylesheet. The splash links to the built bundle by its
  stable hash; sign-in still goes to the identity provider.
- The splash's stylesheet bug is fixed: the file server answer for dotted paths
  now comes before the session check, so a signed-out visitor gets the css and
  fonts the splash references, not the splash HTML again.
- Templates page (`/templates`), the platform's menu shown instead of hidden
  behind the agent-creation modal: the catalogue's templates (name, model, their
  rule layers in precedence order) and harnesses (name, session, runtime). The
  catalogue entries now carry the model explicitly (`CatalogEntry.model`), which
  the kube adapter fills from the template spec.

### Removed

- No footer anywhere. The app shell's footer ("chainee"), the audit page's
  "Recorded as it happens…", the agents page's "Every agent this person can see…",
  the teams page's "A team groups projects…" and the projects page's "Removing a
  project deletes the object…" are all gone: the pages speak through their tables,
  and a page does not explain what it is. Empty states ("No user yet.") and the
  exception list stay — those are states, not context.

### Added

- Dashboard chat: the attention table is gone; the agent selector in the chat card
  header is `.text-bg-primary`; messages carry avatars — a bot icon for the agent,
  initials for the person — in AdminLTE's `direct-chat-img` slot. The contacts
  button is gone: the selector is the control.
- Spend card is a condensed full-width table (Period | Cost) with the fleet's
  costs: Week / Month / Year, amounts like 2 341.57$ / 9 873.24$ / 118 478.92$.
- Audit page (`/audit`), replacing Messages in the sidebar: the trail across
  every project the person can read, newest first — one row per recorded event
  (when, who, action, object, project, details). `/api/audit` gathers the
  per-project trails through one read per namespace; a project that cannot be
  read is marked, not dropped.
- Teams page (`/teams`): the platform's own tenant list (`/api/teams`, backed by
  the Team CRD) plus a **Create team** button, a full **Users** list on the main
  page (every person in every project this person can see), and per-team users:
  clicking a team opens its **Users** — directory handle, role, project, whether
  they have signed in. Agents page (`/agents`): the whole fleet cross-project, every agent
  linking to its own page; sidebar entries built.
- Dashboard chat card is half width like its neighbour; "Spend" is renamed
  "Global Spend" and each row carries a calendar icon in the AdminLTE palette,
  the cost centred and bold. Above it, a KPI info-box ("KPI: Average $ per
  commit") in the AdminLTE `info-box` markup, `text-bg-danger`. Each cost line
  carries a +23% / +11% / +7% indicator with a raising arrow.
- Projects page follows the AdminLTE projects demo: summary cards (Projects /
  Ready / Pending / Agents), a toolbar card with search, status filter and
  "New project", and a table with per-project progress bars, status badges and
  action buttons.
- The dashboard draws a synthetic demo fleet by default: the real provider is
  unplugged behind one flag (`SYNTHETIC`), the fleet is shaped like the API's
  answer so the page logic is unchanged. Re-plugging is one line. Charts take the
  full width of their card (AdminLTE demo grid `col-12 col-lg-6`, card-tools with
  the collapse icons, responsive Chart.js), and the palette is the demo's.
- A dashboard that answers "is anything wrong, and what do my projects add up to":
  AdminLTE small boxes with real totals, a Budget donut per team (declared amounts),
  a Number of agents line over the last twelve months, and an AdminLTE Direct Chat
  card with an agent selector — the room's own invitations say who answers — and a
  discussion with the selected agent. The overview API gained `chats` (rooms the
  person is invited to, paired with the invited Ready chat agents) and `budget`
  (declared amounts). Room ids ride on the room row so any Matrix client resolves
  the link.
- Chart.js and bootstrap-icons as front-end dependencies; AdminLTE's JS is
  initialised per component mount so its widgets (card collapse, chat pane) find
  elements the SPA renders after document load.

- An agent may carry its own spec layers, after the template's: the order is the
  precedence, so an agent specialises the behaviour it was built from. Editing them
  re-resolves the specs and rolls the workload.
- A project audit trail: append-only, per namespace, written as the person who made
  the change. Console writes are recorded; agent-driven writes will join from
  API-server audit logging when it lands. The trail is the contract, the storage is
  temporary.
- The agent page: what the agent is built from, its rule layers — template's marked
  inherited, own editable — and the trail of changes to it.
- Agents can be spec writers, not just subjects: a capability granting update on
  agents is all the machinery it takes. The discuss agent is the intended first; a
  spec-refiner agent is a template plus that capability.

- Adds are modals: a create form is a focused task, so it gets the screen, not a strip
  inside a card. One `AppModal` built on the native `dialog`, for new projects, people,
  repositories, agents and budgets.
- The sidebar is the whole platform, in the order it was asked for: Dashboard, Budget,
  Projects, Teams, Agents, Messages, Templates, Administration. What is not built is a
  grey word, not a link and not a "soon" badge; Projects and Teams wait for a member,
  Templates and Administration for `chainee-platform`.
- The projects list is its own page, `/projects`; the dashboard keeps only what needs
  attention.
- Dashboard as the landing page: the person's projects in one table, and above it only
  what is not working — with the reason, taken from the object that failed. One call,
  `GET /api/overview`, because a page that needs a request per project is slow exactly
  when something is broken.
- `Budget` kind: tokens per week, `alert` or `block`, owner derived from the
  namespace. The controller validates and reports; it does not enforce, and every
  Ready budget says so.
- Console: add, change and remove a project's members, repositories, agents and
  budgets, each write made as the signed-in person.
- `GET /api/catalog`: the templates and harnesses a new agent may be built from.
- `chainee-project-maintainer` ClusterRole. `Member.spec.role` now decides it: a
  maintainer may change the project's objects, a developer may look.

### Changed

- The console follows `docs/ui.md`: colour marks an exception rather than normality,
  no badges for perpetual states, no slogans, no nav item for a screen that does not
  exist.
- A session that ends mid-use sends the browser back to the splash, which says the
  session ended. It used to leave an error over stale data.
- The console's discovery record is now `core.Membership`, so `core.Member` can mean
  what a Member is: a person in a project.
- A repository that recovers no longer keeps the message from the attempt that failed,
  and a repository that fails now says Error. It was the one kind that could read
  `Ready` beside a 404.
- the console: a browser front door that signs a person in through the directory,
  asks the cluster what they may do, and shows the answer it got back
- `AgentCapability`: one skill and the RBAC grant it needs, in one object
- OIDC on the API server, so a person's cluster identity is the same identity as
  their forge and chat identity; authorisation is RBAC bound to a directory group
- `Repository.spec.credentialsRef` accepts a token alone, and each workspace keeps
  its own upstream credentials rather than one per host
- `scripts/deploy-operator.sh`, because three images were shipped where the manifest
  named one version and the cluster ran another

### Changed

- one Go module at the root, so `go build ./...`, `go vet ./...` and `go test ./...`
  work from the top and CI is one job
- the API server configuration is a template in `provision/k3s`, not a hand-edited
  file on one host

### Removed

- the host-side model gateway. The gateway is agentgateway, in-cluster; the
  capability is declared and no `Provider` claims it until it is installed
- `Provider.spec.mode`, which was read by nothing and therefore could not change
  behaviour

### Notes

- no Go tests before this release. The console's discovery rule is the first, and
  it guards the boundary that matters: the server reads with its own credentials, so
  an empty menu must come from the filter, never from a missing query
