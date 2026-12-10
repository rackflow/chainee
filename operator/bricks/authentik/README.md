# Identity provider

`oidc.sh` configures the OAuth2 clients and applications. `bootstrap.sh` runs it
after the container is up.

## Administering it on this demo instance

The container carries `ak`, which is Django's `manage.py` under a shorter name.
It runs inside the container, as the server, and can change anything.

```bash
docker exec -it authentik-authentik-server-1 ak shell -c "
from authentik.core.models import User
print([u.username for u in User.objects.all()])"

# create a human; the forge account appears on their first single sign-on login
docker exec -it authentik-authentik-server-1 ak shell -c "
from authentik.core.models import User
User.objects.create(username='sam', email='sam@example.org', name='Sam')"

# set a password, so the account can be used before any mail flow exists
printf 'the-password\nthe-password\n' | \
  docker exec -i authentik-authentik-server-1 ak changepassword sam
```

`ak` here is **not** the `ak` in the authentik documentation. That one is
`authentik-cli`, part of Endpoint Devices: it runs on a laptop, authenticates as
a user, and gets credentials for `aws`, `kubectl`, `claude`. It cannot create
users. Same name, different program.

## This is demo practice, not a platform feature

Root on this box can do this, so it is written down rather than passed around.
It is deliberately **not** in the operator: the platform reads the directory to
answer "does this human exist", and creating humans is the directory's job.

The moment the identity provider is an external asset — a real IdP with its own
administrators — this whole section disappears. `Member` then parks at `Pending`
with "unknown principal in the directory", which is the correct answer, and
somebody with IdP access creates the person there.
