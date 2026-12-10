# Provisioning

Machine state for one host: the firewall, and the services that must not run.
Service configuration belongs to `../operator/bricks/`.

## Use

```bash
ansible-galaxy collection install community.general   # once
ansible-playbook site.yml --check                     # what would change
ansible-playbook site.yml                             # converge
```

## What it does

- installs and enables `ufw`: deny incoming, allow outgoing
- opens only the ports in `factory_public_tcp`
- allows the traffic containers and pods need on the ports in
  `factory_internal_rules` — a default-deny firewall breaks every service that
  talks to the host otherwise
- removes rules that are no longer declared (`factory_retired_rules`): ufw only
  adds, so a deleted entry keeps permitting traffic until it is deleted here
- stops and disables services the image ships and nothing uses
- audits every listening socket and reports any public port not on the list

## What it does not do

It does not install the platform services, and it does not touch their
configuration. Both are in `../operator/bricks/`.

## Editing

All lists live in `roles/factory/defaults/main.yml`. Adding a public port is one
line; removing one means adding it to `factory_retired_rules` as well, otherwise
the host keeps the old permission.
