#!/usr/bin/env bash
# Render the k3s server configuration and restart it.
#
#   ./apply.sh
#
# Needs CLUSTER_OIDC_ISSUER and CLUSTER_OIDC_CLIENT_ID, which
# operator/bricks/authentik/cluster-oidc.sh prints.
set -euo pipefail
cd "$(dirname "$0")"

: "${CLUSTER_OIDC_ISSUER:?set CLUSTER_OIDC_ISSUER, printed by bricks/authentik/cluster-oidc.sh}"
: "${CLUSTER_OIDC_CLIENT_ID:?set CLUSTER_OIDC_CLIENT_ID, printed by the same script}"

envsubst < config.yaml.tmpl > /tmp/k3s-config.yaml
install -o root -g root -m 0644 /tmp/k3s-config.yaml /etc/rancher/k3s/config.yaml
rm -f /tmp/k3s-config.yaml
echo "wrote /etc/rancher/k3s/config.yaml"

systemctl restart k3s
echo "k3s restarted; waiting for the API"
for _ in $(seq 1 30); do
  kubectl get --raw /readyz >/dev/null 2>&1 && { echo "API ready"; exit 0; }
  sleep 2
done
echo "the API did not come back within 60s" >&2
exit 1
