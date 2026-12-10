# Crash course

From an empty cluster to a project where an agent has a workspace, a chat room
and a repository. Follow it top to bottom.

## 0. What you need

- a host with k3s (or any Kubernetes) and `kubectl`
- the services the platform drives, already installed: a forge, an identity
  provider, a messaging server
- `docker` to build the images, `envsubst` to fill the manifests

Two addresses are used throughout. Learn them once:

```bash
export NODE_IP=$(kubectl get nodes \
  -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' | awk '{print $1}')
export REGISTRY_IP=$(kubectl -n factory-system get svc registry \
  -o jsonpath='{.spec.clusterIP}')
echo "NODE_IP=$NODE_IP REGISTRY_IP=$REGISTRY_IP"
```

`NODE_IP` is for anything a browser or a pod touches. `localhost` is only for
calls made from the host itself — mixing them breaks single sign-on.

## 1. Build and publish the images

The registry lives inside the cluster and is not reachable from outside it. Push
through a port-forward.

```bash
kubectl -n factory-system port-forward svc/registry 5000:5000 &

docker build -t chainee/operator:v0.5.4 .
docker build -f images/dev/Dockerfile -t chainee/dev:<version> .

for img in chainee/operator:v0.5.4 chainee/dev:v0.3.7; do
  docker tag "$img" "localhost:5000/$img"
  docker push "localhost:5000/$img"
done
```

## 2. Configure the services

The forge, the identity provider and the messaging server are configured from
versioned templates, not by hand.

```bash
cd operator/bricks
cp addresses.env.example addresses.env    # set PUBLIC_HOST to $NODE_IP
cp secrets.env.example secrets.env        # passwords and tokens
./bootstrap.sh
```

Check the four services respond:

```bash
curl -s -o /dev/null -w '%{http_code}\n' http://$NODE_IP:3000/                        # forge
curl -s -o /dev/null -w '%{http_code}\n' http://$NODE_IP:9000/-/health/ready/         # identity
curl -sk -o /dev/null -w '%{http_code}\n' https://$NODE_IP:8448/_matrix/client/versions # messaging
```

## 3. Install the platform

```bash
kubectl apply -f operator/config/crd/

kubectl -n factory-system create secret generic factory-pi-auth \
  --from-file=auth.json=$HOME/.pi/agent/auth.json \
  --dry-run=client -o yaml | kubectl apply -f -

# PUBLIC_SCHEME, FORGE_HOST, IDENTITY_HOST, CHAT_HOST, IDENTITY_TOKEN,
# FORGE_ADMIN_USER and FORGE_ADMIN_PASSWORD come from the bricks: see
# operator/docs/END-TO-END.md, "Addresses"
envsubst < operator/config/deploy/operator.yaml  | kubectl apply -f -
envsubst < operator/examples/platform.yaml       | kubectl apply -f -

kubectl -n factory-system get providers \
  -o custom-columns=NAME:.metadata.name,CAPABILITY:.spec.capability,PHASE:.status.phase
```

Every provider must read `Ready`. The model credential in `factory-pi-auth` is
the key agents use; replace it with your own.

## 4. Create a project

```bash
cd cli && make build && export PATH=$PWD/bin:$PATH

chainee project add gamma --owner samuel@factory.local
chainee user  add alban@factory.local gamma
chainee repo  add https://github.com/owner/project gamma
chainee agent add gamma-lead gamma --template code-worker --harness standard
```

Inspect it at any point:

```bash
chainee status
chainee doctor
```

## 5. Give the people access

Humans authenticate through the identity provider, never with a password we
issued.

1. Create the person in the identity provider, if they are not there yet.
2. They sign in at the forge: `http://$NODE_IP:3000` → *Sign in with authentik*.
3. They sign in at the chat: `https://$NODE_IP:8448` (the certificate is
   self-signed for now, so the browser will warn once).

The first sign-in creates their account. `chainee status` shows a member as
`Pending` with the reason until that has happened.

## 6. Work in the session

```bash
kubectl -n gamma get pods
kubectl -n gamma exec -it gamma-lead-0 -c dev -- bash -lc 'cd /workspace && exec bash -l'
```

Inside the session:

```bash
ls /workspace/repos        # one directory per repository
ls /specs                  # the rules the agent was given
pi "add a health endpoint that follows the spec"
```

`$HOME` is `/workspace`, so everything the agent does survives a restart. Its chat
account is `@gamma-lead-bot:<server>` and is already invited to the project room.

## 7. Remove a project

```bash
chainee project rm gamma
```

This deletes the objects and the namespace. It does not delete the forge
repository, the chat room or the accounts: those are recorded as a known gap.

## When something is wrong

```bash
chainee doctor                      # is every piece reachable
chainee status                      # what is not ready, and what a human must do
kubectl -n factory-system logs deploy/operator --tail=50
kubectl -n gamma describe agent gamma-lead
```

| Symptom | Cause |
|---|---|
| a provider is `Error` | its endpoint or credentials are wrong: `kubectl -n factory-system describe provider <name>` |
| a member stays `Pending` | the person has not signed in yet, or does not exist in the directory |
| a room stays `Pending` | a member or the agent's account cannot be invited: the message names which |
| the agent cannot clone | the repository is missing from the forge, or the bot key was not accepted |
| an image cannot be pulled | it was never pushed to the registry, or the tag in the manifests is stale |
