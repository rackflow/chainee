# Brick configuration

The services the platform drives but does not install: forge, identity provider,
messaging server. Their configuration is here, so a change is a commit rather
than a hand edit on a server.

The gateway is **not** here. It is agentgateway, it runs in-cluster, and it is
not installed yet: the `gateway` capability exists and no `Provider` claims it,
which is the honest state. Do not add a host-side model gateway to this
directory — that was the pre-Kubernetes shape and it has been removed.

## Use

```bash
cp addresses.env.example addresses.env   # hosts, ports, versions
cp secrets.env.example secrets.env       # passwords and tokens
./bootstrap.sh
```

`bootstrap.sh` renders every template, installs it and restarts the service. It is
safe to run again: the same input produces the same files.

Both `.env` files are git-ignored. Only the `.example` files are committed.

## What is where

```
addresses.env.example              hosts, ports, versions
secrets.env.example                passwords and tokens
proxy/Caddyfile.tmpl               public names, TLS, .well-known for federation
forgejo/app.ini.tmpl               forge server and single sign-on client
synapse/override.yaml.tmpl         messaging listeners, limits, single sign-on
authentik/docker-compose.yml.tmpl  published ports of the identity provider
authentik/oidc.sh                  OAuth2 clients and applications, idempotent
forgejo/sso.sh                     the forge's login source, which is not in app.ini
bootstrap.sh                       renders, installs, restarts
```

Each directory has a short README explaining what its file decides.

## Two rules

**One public base.** `PUBLIC_HOST` decides the forge's `DOMAIN` and `ROOT_URL`,
the OAuth2 redirect URIs and the application launch URLs. If two of them
disagree, single sign-on sends the browser to an address that only works on the
server.

**Publish only what must be reached.** The identity provider publishes http and
nothing else. The messaging server publishes http for the operator and https for
browsers. The forge is public because people use it.

## Moving to a domain

```
PUBLIC_HOST=chainee.example
PUBLIC_SCHEME=https
```

Re-run `bootstrap.sh`. Nothing else in the platform hardcodes a host.

## Not covered here

- installing the services: see `provision/`
- certificates: a self-signed certificate is generated separately; a real one is
  required before people outside the team sign in
