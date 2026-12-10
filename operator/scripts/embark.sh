#!/usr/bin/env bash
# Bring a whole project up and print how to reach it.
# Usage: scripts/embark.sh <order.yaml> <namespace>
set -euo pipefail
ORDER="${1:?order file}"
NS="${2:?namespace}"
REG=$(kubectl -n factory-system get svc registry -o jsonpath='{.spec.clusterIP}'):5000
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' | awk '{print $1}')

echo "== applying $ORDER"
kubectl apply -f "$ORDER" >/dev/null
kubectl -n "$NS" get project,member,repository,agent \
  -o custom-columns=KIND:.kind,NAME:.metadata.name,PHASE:.status.phase --no-headers

echo
echo "== waiting for the agent workload"
for sts in $(kubectl -n "$NS" get statefulset -o name); do
  kubectl -n "$NS" rollout status "$sts" --timeout=300s
done

echo
echo "== access"
echo "identity:  http://$NODE_IP:9000"
echo "forge:     http://$NODE_IP:3000   ssh -p 2222"
echo "session:   kubectl -n $NS exec -it <agent>-0 -c dev -- bash -lc 'cd /workspace/repo && exec bash -l'"
echo "registry:  $REG (in-cluster only)"
echo
echo "members (Pending until the human signs in through SSO):"
kubectl -n "$NS" get members \
  -o custom-columns=NAME:.metadata.name,PHASE:.status.phase,MSG:.status.message
echo
echo "sign in at the forge with authentik: http://$NODE_IP:3000/user/login"
