#!/usr/bin/env bash
# Configure the identity provider for forge single sign-on, idempotently.
#
# Requires: AUTHENTIK_TOKEN, IDENTITY_URL, PUBLIC_HOST, PUBLIC_SCHEME,
# FORGEJO_CLIENT_ID, FORGEJO_CLIENT_SECRET (printed on first creation).
set -euo pipefail

: "${AUTHENTIK_TOKEN:?}" "${IDENTITY_URL:?}" "${PUBLIC_HOST:?}" "${PUBLIC_SCHEME:?}" "${CHAT_HOST:?}"
API="${IDENTITY_URL%/}/api/v3"
auth=(-H "Authorization: Bearer ${AUTHENTIK_TOKEN}" -H "Content-Type: application/json")
FORGE="${PUBLIC_SCHEME}://${FORGE_HOST}"

provider=$(curl -sf "${auth[@]}" "${API}/providers/oauth2/?name=forgejo" | jq -r '.results[0].pk // empty')

if [[ -z "${provider}" ]]; then
  flow=$(curl -sf "${auth[@]}" "${API}/flows/instances/" | jq -r '.results[] | select(.designation=="authorization") | .pk' | head -1)
  invalidation=$(curl -sf "${auth[@]}" "${API}/flows/instances/" | jq -r '.results[] | select(.designation=="invalidation") | .pk' | head -1)
  key=$(curl -sf "${auth[@]}" -X POST "${API}/crypto/certificatekeypairs/generate/" \
        -d '{"common_name":"forgejo-sso","validity_days":3650}' | jq -r '.pk')
  provider=$(curl -sf "${auth[@]}" -X POST "${API}/providers/oauth2/" -d "{
      \"name\":\"forgejo\",\"authorization_flow\":\"${flow}\",\"invalidation_flow\":\"${invalidation}\",
      \"signing_key\":\"${key}\",\"client_type\":\"confidential\",
      \"redirect_uris\":[{\"matching_mode\":\"strict\",\"url\":\"${FORGE}/user/oauth2/authentik/callback\"}],
      \"include_claims_in_id_token\":true
    }" | jq -r '.pk')
  echo "created oauth2 provider ${provider}"
fi

# scope mappings: the standard ones plus a groups claim
map() { curl -sf "${auth[@]}" "${API}/propertymappings/provider/scope/" \
        | jq -r --arg s "$1" '.results[] | select(.scope_name==$s) | .pk' | head -1; }
groups=$(map groups)
if [[ -z "${groups}" ]]; then
  groups=$(curl -sf "${auth[@]}" -X POST "${API}/propertymappings/provider/scope/" -d '{
      "name":"groups claim","scope_name":"groups",
      "expression":"return {\"groups\": [g.name for g in request.user.ak_groups.all()]}"
    }' | jq -r '.pk')
fi
mappings=$(printf '%s\n' "$(map openid)" "$(map email)" "$(map profile)" "${groups}" | jq -R . | jq -s 'map(select(. != ""))')

curl -sf "${auth[@]}" -X PATCH "${API}/providers/oauth2/${provider}/" -d "{
    \"redirect_uris\":[{\"matching_mode\":\"strict\",\"url\":\"${FORGE}/user/oauth2/authentik/callback\"}],
    \"property_mappings\":${mappings}
  }" >/dev/null
echo "provider ${provider} points at ${FORGE}"

# application, so people find the forge in the identity provider
if ! curl -sf "${auth[@]}" "${API}/core/applications/forgejo/" >/dev/null 2>&1; then
  curl -sf "${auth[@]}" -X POST "${API}/core/applications/" -d "{
      \"name\":\"Forgejo\",\"slug\":\"forgejo\",\"provider\":${provider},
      \"meta_launch_url\":\"${FORGE}/\"
    }" >/dev/null
  echo "created application forgejo"
else
  curl -sf "${auth[@]}" -X PATCH "${API}/core/applications/forgejo/" -d "{
      \"meta_launch_url\":\"${FORGE}/\"
    }" >/dev/null
  echo "application forgejo points at ${FORGE}"
fi

# the chat application, so people find the messaging client in the same place.
# Its launch URL is the client, not the API: an application tile that opens
# https://host:8008 opens the server, which serves no UI.
chat_launch="${PUBLIC_SCHEME}://${CHAT_HOST}/"
if ! curl -sf "${auth[@]}" "${API}/core/applications/${SYNAPSE_OIDC_SLUG:-chat}/" >/dev/null 2>&1; then
  echo "no application ${SYNAPSE_OIDC_SLUG:-chat}: create it once in the identity provider" >&2
else
  curl -sf "${auth[@]}" -X PATCH "${API}/core/applications/${SYNAPSE_OIDC_SLUG:-chat}/" -d "{
      \"meta_launch_url\":\"${chat_launch}\"
    }" >/dev/null
  echo "application ${SYNAPSE_OIDC_SLUG:-chat} points at ${chat_launch}"
fi

# An application PATCH is stored but not reflected in listings: authentik caches
# the application list, and the user's home page reads that cache. Without this,
# an updated launch URL keeps showing the old one indefinitely.
if command -v docker >/dev/null 2>&1; then
  docker compose -f /opt/authentik/docker-compose.yml exec -T authentik-server \
    ak shell -c "from django.core.cache import cache; cache.clear()" >/dev/null 2>&1 \
    && echo "application cache cleared" \
    || echo "warning: could not clear the application cache; a launch URL change may not show" >&2
fi

# the forge discovers the provider over the same public base
echo "login source discovery URL: ${PUBLIC_SCHEME}://${IDENTITY_HOST}/application/o/forgejo/.well-known/openid-configuration"
