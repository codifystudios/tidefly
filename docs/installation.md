# Installation

Tidefly is in alpha: interfaces and the database schema still change, and an update cannot be taken
back without a backup.

One server runs the **plane**: the dashboard, the API, PostgreSQL and Traefik. Further servers run an
**agent** and are managed from the plane.

## Before you start

| | |
| --- | --- |
| Server | Linux on amd64 or arm64. The arm64 builds are not tested yet. Agents also run on armv7. |
| Runtime | Docker or Podman, with compose. The installer can set either one up. |
| Domain | Required. Installing without a domain is not possible. |
| DNS | `dashboard.<domain>` points at the server. |
| Ports | 80 and 443 (TCP, and UDP on 443), free on the server and reachable from the internet. 7443 (TCP) for agents. |

Let's Encrypt has to reach port 443 of the server from the internet. At home this means forwarding
the ports in the router.

For the services you deploy, add a wildcard record such as `*.apps.<domain>` as well. It is entered
in the dashboard under **Settings**, see [Exposing services](operations.md#exposing-services).

## Install the plane

These commands install with a rootful runtime, which is the simplest way.

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install.sh | sudo bash
sudo tidefly-installer
```

The first command downloads `tidefly-installer` to `/usr/local/bin`. The second one asks for:

- the runtime, if it cannot tell; if none answers, it offers to set one up
- the domain, without `dashboard.` in front
- an email address for Let's Encrypt
- whether to use CrowdSec, which blocks attackers, and Fail2ban, which protects SSH
- the email address, name and password (at least 8 characters) of the first administrator

Then open `https://dashboard.<domain>` and sign in. The first certificate can take a minute.

To try out the plane without using up the limits of Let's Encrypt, add `--acme-staging`. Browsers warn
about those certificates, and servers cannot be added with them. The setting stays on later runs until
`sudo tidefly-installer --acme-staging=false` turns it off.

### Rootless Docker or Podman

Install and start the runtime for your user first. Root has to allow two things once:

```sh
echo net.ipv4.ip_unprivileged_port_start=80 | sudo tee /etc/sysctl.d/50-tidefly.conf
sudo sysctl --system
sudo loginctl enable-linger "$USER"
```

Then download the installer without `sudo`, as that user. It goes to `~/.local/bin`, and Fail2ban is
left out. Podman is found by itself:

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install.sh | bash
tidefly-installer --runtime podman
```

For Docker the socket of your user has to be named, or the installer takes the rootful one:

```sh
tidefly-installer --runtime docker --socket "/run/user/$(id -u)/docker.sock"
```

### Without questions

Give everything as flags, see `tidefly-installer --help`. The installer changes nothing while one is
missing. Without a terminal it also stops if the runtime does not answer, unless `--install-runtime`
allows it to set one up.

```sh
sudo TIDEFLY_ADMIN_PASSWORD=... tidefly-installer --runtime docker \
  --domain example.com --acme-email ops@example.com \
  --admin-email ada@example.com --admin-first-name Ada --admin-last-name Byron
```

## Add a server

Create a registration token under **Servers** in the dashboard and run the command it shows on the
new server. [Add a server](operations.md#add-a-server) has the details.

## Back up

The settings are in `.local/share/tidefly-plane/.env` in the home directory the installer ran with,
with `sudo` that of root or yours, depending on the distribution. Keep a copy of that file: without
`APP_SECRET_KEY` and `TIDEFLY_ENCRYPTION_KEY`, stored credentials and secrets are lost. Back up the
database together with it:

```sh
sudo sh -c 'cat "$HOME/.local/share/tidefly-plane/.env"' > tidefly.env
sudo docker exec tidefly_postgres sh -c 'pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"' > tidefly.dump
```

Use `podman` instead of `docker` on Podman, and leave `sudo` out for a rootless runtime.

## Update

Take a backup, then update from the dashboard. Agents are updated there as well. See
[Database upgrades](operations.md#database-upgrades).

## If something does not work

```sh
sudo docker ps -a
sudo docker logs tidefly_backend
sudo docker logs tidefly_traefik
```

The log of Traefik says why a certificate was not issued, mostly a DNS record or port 443.

Running the installer again keeps the secrets, the data and the settings.

## Uninstall

```sh
sudo tidefly-installer uninstall
```

It removes Tidefly, the services it deployed, the database with its volumes and the settings, after
asking. Run it the same way as the installation, with or without `sudo`. For agents see
[Removing the agent](operations.md#removing-the-agent).
