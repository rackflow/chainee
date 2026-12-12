#!/usr/bin/env bash
# Build, install and restart the console. Safe to re-run.
#
#   ./install.sh
#
# Reads the identity and address configuration from operator/bricks, so there is
# one place those live.
set -euo pipefail
cd "$(dirname "$0")"

# the console's token and CA come from the cluster
: "${KUBECONFIG:=/etc/rancher/k3s/k3s.yaml}"
export KUBECONFIG

BRICKS=../operator/bricks
for f in addresses.env secrets.env; do
  [[ -f "$BRICKS/$f" ]] || { echo "missing $BRICKS/$f" >&2; exit 1; }
done
set -a; . "$BRICKS/addresses.env"; . "$BRICKS/secrets.env"; set +a
export CLUSTER_SLUG="${CLUSTER_SLUG:-kubernetes}"

: "${CLUSTER_OIDC_CLIENT_ID:?run bricks/authentik/cluster-oidc.sh and put its output in secrets.env}"

# the front end: built here, served from disk by the Go server
if [[ -d ui ]]; then
  ( cd ui && npm install --silent && npx nuxt generate >/dev/null )
  install -d -o root -g root -m 0755 /usr/share/chainee
  rm -rf /usr/share/chainee/ui
  cp -r ui/.output/public /usr/share/chainee/ui
  echo "front end: $(du -sh /usr/share/chainee/ui | cut -f1)"
fi

go build -o /tmp/chainee-console .
install -o root -g root -m 0755 /tmp/chainee-console /usr/local/bin/chainee-console
rm -f /tmp/chainee-console

id -u chainee-console >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin chainee-console

# the API server's CA lives in a root-only directory, so the console gets a copy at
# a path it can read. Copying is deliberate: depending on k3s's internal layout and
# permissions would break silently on an upgrade.
install -d -o root -g root -m 0755 /etc/chainee
install -o root -g root -m 0644 /var/lib/rancher/k3s/server/tls/server-ca.crt /etc/chainee/api-ca.crt

# the console's own read-only identity. It cannot use a projected token because it is
# not a pod, so it reads a long-lived one from a file only its account may read.
kubectl -n factory-system get secret chainee-console-token -o jsonpath='{.data.token}' \
  | base64 -d > /tmp/sa-token
install -o chainee-console -g chainee-console -m 0400 /tmp/sa-token /etc/chainee/sa-token
rm -f /tmp/sa-token

envsubst < chainee-console.service.tmpl > /tmp/chainee-console.service
install -o root -g root -m 0644 /tmp/chainee-console.service /etc/systemd/system/chainee-console.service
rm -f /tmp/chainee-console.service

systemctl daemon-reload
systemctl enable --now chainee-console >/dev/null
systemctl restart chainee-console
sleep 1
systemctl is-active chainee-console
echo "console: ${PUBLIC_SCHEME}://${WEBAPP_HOST}/"
