#!/usr/bin/env bash
# Deploy the operator and report the image that is actually running.
#
#   ./scripts/deploy-operator.sh 0.8.37
#
# Tags the manifest, applies it, waits for the rollout, prints the running image.
# Fails loudly if any step does not do what it claims.
set -euo pipefail
cd "$(dirname "$0")/.."

V="${1:?usage: deploy-operator.sh <version, e.g. 0.8.37>}"
MANIFEST=operator/config/deploy/operator.yaml

: "${KUBECONFIG:=/etc/rancher/k3s/k3s.yaml}"
: "${NODE_IP:?set NODE_IP: the address the manifests interpolate}"
: "${REGISTRY_IP:?set REGISTRY_IP: the in-cluster registry}"
export KUBECONFIG NODE_IP REGISTRY_IP

before=$(grep -o 'operator:v[0-9.]*' "$MANIFEST" | head -1 || true)
sed -i.bak -E "s|operator:v[0-9]+\.[0-9]+\.[0-9]+|operator:v${V}|g" "$MANIFEST"
rm -f "${MANIFEST}.bak"

if ! grep -q "operator:v${V}" "$MANIFEST"; then
  echo "the manifest does not name operator:v${V}: nothing was changed" >&2
  exit 1
fi

envsubst < "$MANIFEST" | kubectl apply -f - >/dev/null
kubectl -n factory-system rollout status deploy/operator --timeout=180s >/dev/null

running=$(kubectl -n factory-system get deploy operator \
  -o jsonpath='{.spec.template.spec.containers[0].image}')
echo "manifest: ${before:-none} -> operator:v${V}"
echo "running:  ${running}"

case "$running" in
  *":v${V}") ;;
  *) echo "the cluster is not running v${V}" >&2; exit 1 ;;
esac
