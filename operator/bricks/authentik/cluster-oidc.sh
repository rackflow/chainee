#!/usr/bin/env bash
# Configure the identity provider as the cluster's OIDC issuer, idempotently.
#
# The cluster trusts one issuer and reads a groups claim from it. Authorisation is
# then ordinary Kubernetes RBAC, bound to a group the directory owns: there is no
# second permission system and no user list in the cluster.
#
# Requires: AUTHENTIK_TOKEN, IDENTITY_URL, IDENTITY_HOST, PUBLIC_SCHEME,
# CLUSTER_SLUG (the issuer's slug, e.g. "kubernetes"), WEBAPP_HOST (where the
# browser returns to).
set -euo pipefail

: "${AUTHENTIK_TOKEN:?}" "${IDENTITY_URL:?}" "${IDENTITY_HOST:?}" \
  "${PUBLIC_SCHEME:?}" "${CLUSTER_SLUG:?}" "${WEBAPP_HOST:?}"

API="${IDENTITY_URL%/}/api/v3"
auth=(-H "Authorization: Bearer ${AUTHENTIK_TOKEN}" -H "Content-Type: application/json")
issuer="${PUBLIC_SCHEME}://${IDENTITY_HOST}/application/o/${CLUSTER_SLUG}/"

provider=$(curl -sf "${auth[@]}" "${API}/providers/oauth2/?name=${CLUSTER_SLUG}" | jq -r '.results[0].pk // empty')

# the standard scopes plus a groups claim: Kubernetes authorises by group, so the
# claim is the whole point of this provider
map() { curl -sf "${auth[@]}" "${API}/propertymappings/provider/scope/" \
        | jq -r --arg s "$1" '.results[] | select(.scope_name==$s) | .pk' | head -1; }
groups=$(map groups)
if [[ -z "${groups}" ]]; then
  groups=$(curl -sf "${auth[@]}" -X POST "${API}/propertymappings/provider/scope/" -d '{
      "name":"groups claim","scope_name":"groups",
      "expression":"return {\"groups\": [g.name for g in request.user.ak_groups.all()]}"
    }' | jq -r '.pk')
fi
# Kubernetes refuses a bearer token whose email claim is not verified, and
# Authentik's default email mapping hardcodes email_verified: false. Rather than
# change a mapping every provider shares, this provider gets its own: the directory
# owns the address, so asserting it is verified is a claim the directory makes.
verified=$(curl -sf "${auth[@]}" "${API}/propertymappings/provider/scope/" \
  | jq -r '.results[] | select(.name=="email verified claim") | .pk' | head -1)
if [[ -z "${verified}" ]]; then
  verified=$(curl -sf "${auth[@]}" -X POST "${API}/propertymappings/provider/scope/" -d '{
      "name":"email verified claim","scope_name":"email",
      "expression":"return {\"email\": request.user.email, \"email_verified\": True}"
    }' | jq -r '.pk')
fi
mappings=$(printf '%s\n' "$(map openid)" "${verified}" "$(map profile)" "${groups}" | jq -R . | jq -s 'map(select(. != ""))')

if [[ -z "${provider}" ]]; then
  flow=$(curl -sf "${auth[@]}" "${API}/flows/instances/" | jq -r '.results[] | select(.designation=="authorization") | .pk' | head -1)
  invalidation=$(curl -sf "${auth[@]}" "${API}/flows/instances/" | jq -r '.results[] | select(.designation=="invalidation") | .pk' | head -1)
  key=$(curl -sf "${auth[@]}" -X POST "${API}/crypto/certificatekeypairs/generate/" \
        -d "{\"common_name\":\"${CLUSTER_SLUG}-sso\",\"validity_days\":3650}" | jq -r '.pk')
  # a public client: the browser and kubectl hold the token, never a secret in a
  # binary or a config file. PKCE is what protects the code exchange.
  provider=$(curl -sf "${auth[@]}" -X POST "${API}/providers/oauth2/" -d "{
      \"name\":\"${CLUSTER_SLUG}\",\"authorization_flow\":\"${flow}\",\"invalidation_flow\":\"${invalidation}\",
      \"signing_key\":\"${key}\",\"client_type\":\"public\",
      \"redirect_uris\":[{\"matching_mode\":\"strict\",\"url\":\"${PUBLIC_SCHEME}://${WEBAPP_HOST}/auth/callback\"}],
      \"include_claims_in_id_token\":true,
      \"property_mappings\":${mappings}
    }" | jq -r '.pk')
  echo "created oauth2 provider ${provider}"
else
  curl -sf "${auth[@]}" -X PATCH "${API}/providers/oauth2/${provider}/" \
    -d "{\"property_mappings\":${mappings}}" >/dev/null
  echo "provider ${provider} exists"
fi

client_id=$(curl -sf "${auth[@]}" "${API}/providers/oauth2/${provider}/" | jq -r '.client_id')

if ! curl -sf "${auth[@]}" "${API}/core/applications/${CLUSTER_SLUG}/" >/dev/null 2>&1; then
  curl -sf "${auth[@]}" -X POST "${API}/core/applications/" -d "{
      \"name\":\"Kubernetes\",\"slug\":\"${CLUSTER_SLUG}\",\"provider\":${provider}
    }" >/dev/null
  echo "created application ${CLUSTER_SLUG}"
fi

cat <<INFO
issuer:    ${issuer}
client_id: ${client_id}
INFO
