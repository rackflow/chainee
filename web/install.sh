#!/usr/bin/env bash
# Build, install and restart the console. Safe to re-run.
#
#   ./install.sh
#
# Reads the identity and address configuration from operator/bricks, so there is
# one place those live.
set -euo pipefail
cd "$(dirname "$0")"

BRICKS=../operator/bricks
for f in addresses.env secrets.env; do
  [[ -f "$BRICKS/$f" ]] || { echo "missing $BRICKS/$f" >&2; exit 1; }
done
set -a; . "$BRICKS/addresses.env"; . "$BRICKS/secrets.env"; set +a
export CLUSTER_SLUG="${CLUSTER_SLUG:-kubernetes}"

: "${CLUSTER_OIDC_CLIENT_ID:?run bricks/authentik/cluster-oidc.sh and put its output in secrets.env}"

go build -o /tmp/chainee-console .
install -o root -g root -m 0755 /tmp/chainee-console /usr/local/bin/chainee-console
rm -f /tmp/chainee-console

id -u chainee-console >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin chainee-console

# the API server's CA lives in a root-only directory, so the console gets a copy at
# a path it can read. Copying is deliberate: depending on k3s's internal layout and
# permissions would break silently on an upgrade.
install -d -o root -g root -m 0755 /etc/chainee
install -o root -g root -m 0644 /var/lib/rancher/k3s/server/tls/server-ca.crt /etc/chainee/api-ca.crt

envsubst < chainee-console.service.tmpl > /tmp/chainee-console.service
install -o root -g root -m 0644 /tmp/chainee-console.service /etc/systemd/system/chainee-console.service
rm -f /tmp/chainee-console.service

systemctl daemon-reload
systemctl enable --now chainee-console >/dev/null
systemctl restart chainee-console
sleep 1
systemctl is-active chainee-console
echo "console: ${PUBLIC_SCHEME}://${WEBAPP_HOST}/"
