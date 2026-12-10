# Scripts

Maintenance for this deployment. Not part of the platform: nothing here is
imported by the operator or the CLI.

Each script takes its input from the environment or an argument and prints what it
did. They are safe to re-run.

| Script | Use |
|---|---|
| `deploy-operator.sh <version>` | tag the manifest, apply it, wait for the rollout, print the image actually running |

## Why these exist

`deploy-operator.sh` exists because the obvious sequence —

```bash
sed -i 's/v0.8.32/v0.8.33/' operator/config/deploy/operator.yaml
envsubst < operator/config/deploy/operator.yaml | kubectl apply -f -
```

— fails silently when the two lines race, when the `sed` matches nothing, or when
the apply reads the file before the write lands. The result is a cluster running
one version while the repository says another, and every later diagnosis is
against the wrong code. Three images were shipped that way in one session.

The script does the three steps in order and then **reports the running image**, so
the check is part of the action rather than a separate thing to remember.
