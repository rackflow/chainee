#!/usr/bin/env bash
# Configure the bricks from one address definition. Safe to re-run.
#
#   cp addresses.env.example addresses.env
#   cp secrets.env.example secrets.env
#   edit both, then: ./bootstrap.sh
set -euo pipefail
cd "$(dirname "$0")"

for f in addresses.env secrets.env; do
  [[ -f "$f" ]] || { echo "missing $f (copy ${f}.example)"; exit 1; }
done
set -a; . ./addresses.env; . ./secrets.env; set +a
# derive the per-service names once, so no template has to guess
export BASE_DOMAIN PUBLIC_HOST PUBLIC_SCHEME
export FORGE_HOST="${FORGE_HOST:-forge.${BASE_DOMAIN}}"
export IDENTITY_HOST="${IDENTITY_HOST:-auth.${BASE_DOMAIN}}"
export CHAT_HOST="${CHAT_HOST:-chat.${BASE_DOMAIN}}"
export FEDERATION_HOST="${FEDERATION_HOST:-matrix.${BASE_DOMAIN}}"

render() { envsubst < "$1" > "$2"; }
install_file() { install -o "$2" -g "$3" -m "$4" "$1" "$5"; rm -f "$1"; }

echo "== front door"
render proxy/Caddyfile.tmpl /tmp/Caddyfile
install_file /tmp/Caddyfile root root 0644 /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null
systemctl reload caddy 2>/dev/null || systemctl restart caddy

echo "== forge"
render forgejo/app.ini.tmpl /tmp/forgejo-app.ini
install_file /tmp/forgejo-app.ini git git 0640 /etc/forgejo/app.ini
systemctl restart forgejo

echo "== messaging server"
render synapse/override.yaml.tmpl /tmp/synapse-override.yaml
install_file /tmp/synapse-override.yaml synapse synapse 0640 /etc/matrix-synapse/override.yaml
systemctl restart synapse

echo "== identity provider"
render authentik/docker-compose.yml.tmpl /tmp/docker-compose.yml
install_file /tmp/docker-compose.yml root root 0644 /opt/authentik/docker-compose.yml
(cd /opt/authentik && docker compose up -d >/dev/null)
./authentik/oidc.sh
./forgejo/sso.sh

echo
echo "forge      ${PUBLIC_SCHEME}://${FORGE_HOST}"
echo "identity   ${PUBLIC_SCHEME}://${IDENTITY_HOST}"
echo "messaging  ${PUBLIC_SCHEME}://${CHAT_HOST}           (clients)"
echo "           ${PUBLIC_SCHEME}://${FEDERATION_HOST}         (federation)"
# the gateway is agentgateway, in-cluster, and is not configured here yet: the
# capability exists and no Provider claims it, which is honest
echo
echo "next: sign in once at the forge to confirm single sign-on"
