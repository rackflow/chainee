#!/usr/bin/env bash
# Point the forge's login source at the identity provider, idempotently.
#
# The source is the forge's own record of where to discover the provider. It is
# not in app.ini, so it survives a config render and goes stale silently: the
# symptom is a 500 on the oauth2 callback, long after the addresses changed.
# Forgejo has no API for it, only the CLI, run as the forge's own user.
#
# The client credentials are read from the identity provider rather than kept
# here: one copy, the one that actually authenticates.
#
# Requires: AUTHENTIK_TOKEN, IDENTITY_URL, FORGE_HOST, IDENTITY_HOST,
# PUBLIC_SCHEME. Run after authentik/oidc.sh.
set -euo pipefail

: "${AUTHENTIK_TOKEN:?}" "${IDENTITY_URL:?}" "${FORGE_HOST:?}" \
  "${IDENTITY_HOST:?}" "${PUBLIC_SCHEME:?}"

forgejo() { su - git -s /bin/bash -c "/usr/local/bin/forgejo --config /etc/forgejo/app.ini $*"; }

discovery="${PUBLIC_SCHEME}://${IDENTITY_HOST}/application/o/forgejo/.well-known/openid-configuration"

read -r client_id client_secret < <(curl -sf \
  -H "Authorization: Bearer ${AUTHENTIK_TOKEN}" \
  "${IDENTITY_URL%/}/api/v3/providers/oauth2/?name=forgejo" \
  | jq -r '.results[0] | "\(.client_id) \(.client_secret)"')

if [[ -z "${client_id}" || "${client_id}" == "null" ]]; then
  echo "no forgejo provider in the identity provider; run authentik/oidc.sh first" >&2
  exit 1
fi

args=(--name authentik --provider openidConnect --key "${client_id}" \
      --secret "${client_secret}" --auto-discover-url "${discovery}" \
      --scopes "openid" --scopes "email" --scopes "profile" --scopes "groups")

id=$(forgejo "admin auth list" | awk '$2=="authentik"{print $1}')

if [[ -z "${id}" ]]; then
  forgejo "admin auth add-oauth ${args[*]}" >/dev/null
  echo "created login source authentik -> ${discovery}"
else
  forgejo "admin auth update-oauth --id ${id} ${args[*]}" >/dev/null
  echo "login source ${id} -> ${discovery}"
fi
