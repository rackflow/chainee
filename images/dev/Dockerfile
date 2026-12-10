# Agent workspace image: the tools an agent uses inside a session.

# The client is built here too, so a person in the workspace - and a chat agent -
# can read the platform with the tool the operators use, scoped by their own
# service account.
FROM golang:1.26 AS client
WORKDIR /src
# one module at the root: the whole tree is the build context
COPY go.mod go.sum ./
COPY api/ api/
COPY operator/ operator/
COPY cli/ cli/
RUN cd cli && CGO_ENABLED=0 go build \
      -ldflags "-s -w -X main.version=dev -X main.commit=none -X main.date=unknown" \
      -o /out/chainee .

FROM node:26-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      git openssh-client openssh-server ca-certificates curl jq vim less procps unzip \
      python3 python3-pip make gcc util-linux tmux \
    && rm -rf /var/lib/apt/lists/*
# docker client only: the daemon is a shared service, never inside the session
COPY --from=docker:27-cli /usr/local/bin/docker /usr/local/bin/docker
# kubectl, so a chat agent can answer questions about its namespace with the
# identity the operator gives it (a namespaced, read-only Role)
COPY --from=registry.k8s.io/kubectl:v1.33.4 /bin/kubectl /usr/local/bin/kubectl
COPY --from=client /out/chainee /usr/local/bin/chainee
RUN npm install -g --ignore-scripts @earendil-works/pi-coding-agent \
    && mkdir -p /opt/pi-home \
    && HOME=/opt/pi-home pi install npm:pi-nanogpt
# the chat extension: a conversation in a room, as pi's input and output.
# installed once here, so a session starts no npm and needs no registry.
COPY images/dev/matrix-notify /opt/matrix-notify
RUN cd /opt/matrix-notify && npm install --omit=dev --silent && rm -rf /root/.npm
# the password field is '*' so the account is not locked: ssh refuses key logins
# for locked accounts, and no password can ever match '*'
# the home directory is the persistent workspace, so a shell over ssh finds the
# same files, the same pi configuration and the same repositories
RUN useradd -u 1001 -d /workspace -s /bin/bash dev && usermod -p '*' dev && mkdir -p /workspace && chown dev:dev /workspace
ENV HOME=/workspace
WORKDIR /workspace
USER dev
CMD ["sleep", "infinity"]
