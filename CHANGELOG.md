# Changelog

Every release, what changed and why. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versioning: [semantic](https://semver.org/spec/v2.0.0.html).

## Unreleased

### Added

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
