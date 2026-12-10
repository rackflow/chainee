# Front door

Caddy runs on the host, outside the cluster, and terminates TLS for the public
names. The services keep listening on loopback.

| Name | Reaches |
|---|---|
| `forge.<base>` | `127.0.0.1:3000` |
| `auth.<base>` | `127.0.0.1:9000` |
| `chat.<base>` | `127.0.0.1:8008` |
| `matrix.<base>` | `127.0.0.1:8448` |
| `<base>` | the two `.well-known/matrix` files |

## Certificates

One per name, by HTTP-01. A wildcard DNS record does not need a wildcard
certificate, so stock Caddy works; the price is that every name must resolve and
be reachable on port 80 before issuance succeeds.

## Order of operations

1. publish `A` records for every name, including the base
2. `./bootstrap.sh` — it renders `Caddyfile.tmpl` from `addresses.env`, validates
   it and reloads Caddy
3. only then point the services at their new names

The names come from `addresses.env`: `BASE_DOMAIN` plus `FORGE_HOST`,
`IDENTITY_HOST`, `CHAT_HOST`, `FEDERATION_HOST`, and `TLS_EMAIL` for the
certificate contact. Nothing here types a hostname twice.

## If the file disappears

`/etc/caddy/Caddyfile` is a **dpkg conffile**, so an `apt` operation on the caddy
package can replace it with the stock welcome page and keep yours as
`Caddyfile.dpkg-old`. The service keeps running on the config it has in memory,
so nothing looks wrong until a restart — then the whole front door serves the
welcome page.

Observed here: a failed caddy install left the package half-configured, and a
later unrelated `apt install` re-ran its configure step and reinstalled the
conffile.

Restore is one render, not a copy — the template is the source:

```bash
cd operator/bricks && set -a && . ./addresses.env && set +a
export BASE_DOMAIN PUBLIC_HOST PUBLIC_SCHEME FORGE_HOST IDENTITY_HOST \
       CHAT_HOST FEDERATION_HOST TLS_EMAIL
envsubst < proxy/Caddyfile.tmpl > /tmp/Caddyfile
install -o root -g root -m 0644 /tmp/Caddyfile /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl reload caddy
```

`./bootstrap.sh` does the same and validates before reloading.

## Two things that will bite

**Synapse needs `x_forwarded: true`** on its http listener. Behind a proxy it
otherwise sees plain http, redirects to https, and loops on a URL that is already
itself.

**Pods must be able to resolve the public names.** The node's `/etc/resolv.conf`
usually points at `127.0.0.53`, which is unreachable from inside a pod, so
CoreDNS forwards into a void. Point it at real upstreams with a
`coredns-custom` ConfigMap, or no pod can reach `https://chat.<base>`.
