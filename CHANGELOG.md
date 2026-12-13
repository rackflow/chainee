# Changelog

Every release, what changed and why. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versioning: [semantic](https://semver.org/spec/v2.0.0.html).

## Unreleased

### Added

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
