# Synapse

Rendered over the homeserver's own configuration. `bootstrap.sh` writes
`override.yaml` and restarts the service; nothing here is applied by hand.

| What | Why it is here |
|---|---|
| two listeners | http for the operator's admin calls, https for browsers |
| `skip_verification` | the identity provider is on the private network, over http |
| rate limits | the platform creates accounts and rooms; the defaults assume a human |
| `oidc_providers` | single sign-on; the issuer path is the *application slug*, not the provider name |

Prerequisites that live outside this file: `authlib` in the Synapse virtualenv,
and a certificate in `SYNAPSE_TLS_DIR` (self-signed is enough to test, not to
use).
