# Operations

> There is no release yet. The commands below work from the first one on.

## Install the plane

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install.sh | bash
```

This downloads `tidefly-installer` for Linux (amd64 or arm64). Then run it:

```sh
tidefly-installer
```

It asks for what it needs: the domain of the server, an email address for Let's Encrypt, the
protection to set up and the first administrator. Point `dashboard.<domain>` at the server before;
the dashboard is only served with HTTPS through Traefik. Fail2ban needs root.

For a rootless Docker or Podman run the installer as the user of that runtime. Root has to allow
two things once, and the installer names the command when one is missing:

```sh
echo net.ipv4.ip_unprivileged_port_start=80 | sudo tee /etc/sysctl.d/50-tidefly.conf
sudo sysctl --system
sudo loginctl enable-linger "$USER"
```

Without a terminal, give everything as flags (`tidefly-installer --help`). The installer changes
nothing while one is missing:

```sh
TIDEFLY_ADMIN_PASSWORD=... tidefly-installer --runtime docker \
  --domain example.com --acme-email ops@example.com \
  --admin-email ada@example.com --admin-first-name Ada --admin-last-name Byron
```

Running it again keeps the secrets, the data and the settings. `tidefly-installer uninstall`
removes everything, the database included. All settings are in
[`plane.env.example`](../deploy/plane.env.example).

## Add a server

Create a registration token under **Servers** in the dashboard, then on the new server:

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install-agent.sh |
  sudo PLANE_TOKEN=tfy_reg_xxx PLANE_ENDPOINT=plane.example.com:7443 sh
```

The agent runs on Linux (amd64, arm64, armv7) and needs outbound TCP to the plane on 7443 (gRPC)
and 443 (registration, HTTPS). Its configuration is `/etc/tidefly-agent/.env`, see
[`agent.env.example`](../deploy/agent.env.example). The install script runs as root and sets up
rootful Docker or Podman.

For a rootless runtime add `AGENT_USER=name` to the command, the user whose Docker or Podman runs
the containers. Install and start the runtime for that user first; rootless Docker needs version
29.5 or newer. Root only sets up the firewall and lets the services of the user start at boot, the
agent runs as the user and keeps its configuration in `~/.config/tidefly-agent`. Running the script
again needs no `AGENT_USER`.

```sh
docker logs -f tidefly-agent
```

### Removing the agent

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install-agent.sh |
  sudo sh -s -- uninstall
```

It asks before it removes the agent, every service Tidefly deployed on that server, their networks,
the firewall rules and the settings; `uninstall --yes` does not ask. Volumes and their data stay.
Then delete the server under **Servers** in the dashboard.

### Updating the agent

After the plane was updated, the page **Servers** offers to update the agent of each server that is
online and older than the plane. The agent pulls the image of that version, and a second container
(`tidefly-agent_updater`) puts the new agent in place of the old one. If the new agent does not reach
the plane, the old one is started again and the page says so. Connections to the services of the
server are interrupted while the agent restarts.

An agent that cannot update itself says so; run the install script on its server once more.

### Traffic to a worker

Everything between the plane and a worker is encrypted; there is no plain way to switch on. Traefik
connects to the agent on port 7444 with TLS in both directions: the agent lets in only the
certificate of Traefik, and Traefik accepts only the certificate of that worker. The containers of a
worker listen on 127.0.0.1 only. Open port 7444 of a worker for the plane.

The gateway of a MySQL or MariaDB database on a worker runs on the plane and takes the same way,
with a certificate of its own that reaches that database and nothing else.

This needs `TRAEFIK_PROVIDER_TOKEN`, since the routes carry the key of Traefik; without it no service
on a worker is routed. Restarting an agent interrupts the connections to its services. A worker
registered before this needs a new certificate: create a new token and run the install command again.

The plane reaches a worker at the address its agent connects from. A plane on a rootless runtime
does not see that address and takes the one the agent uses to get to the plane. Where neither is
right, as behind NAT, give an address or name of the worker as `AGENT_ADDRESS` to the install
script: `sudo PLANE_ENDPOINT=… AGENT_ADDRESS=203.0.113.20 sh`, on a new server with `PLANE_TOKEN` too.
Run it again to change it, since a restart keeps the old value.

As a second layer the install script lets only the plane connect to port 7444 and the container ports
20000-29999, with the nftables table
`tidefly_agent` in `/etc/tidefly-agent/firewall.nft`, loaded at boot by
`tidefly-agent-firewall.service`. It takes the addresses of the host in `PLANE_ENDPOINT`. If the plane
connects from other addresses, run the install command again with `PLANE_ADDRESSES=203.0.113.10`
(comma separated, ranges like `10.0.0.0/24` work). With a rootless runtime the script keeps them in
`/etc/tidefly-agent/firewall.env`, not in the configuration of the user.

The agent talks to the plane over HTTPS only, apart from a plane on the same host.

### Certificates

The plane signs with ML-DSA-65, and plane and agent agree keys with X25519MLKEM768 only. Agent
certificates are valid for 90 days; the agent renews its own 30 days before they expire.

Upgrading from a release with an RSA CA replaces the CA at the first start and revokes every
certificate. Upgrade the agents too, create a new token for each server and run the install command
again on it. The server keeps its ID and its services.

## Exposing services

Traefik reaches every exposed service on port 443, with a certificate per name;
MySQL and MariaDB have ports of their own.
Create one wildcard DNS record, `*.apps.example.com`, to your server and enter
`apps.example.com` under Settings: services then get their names without further
records. "Check DNS" says whether the record works.

- **Web services** are served over HTTPS.
- **Everything else** (PostgreSQL, Redis, MongoDB, own protocols) is reached over
  TLS on port 443, told apart by the name the client asks for. The client has to
  send that name (SNI), for example `redis-cli --tls --sni <name> -h <name> -p 443`
  or `psql "host=<name> port=443 sslmode=verify-full sslrootcert=system"`
  (libpq 16 or newer), which also checks the certificate.
- **MySQL and MariaDB** start TLS in a way Traefik does not route. Each opened
  database gets a small gateway with one port of its own, from 13300 to 13399,
  and connections only over TLS with a certificate for its name, for example
  `mysql -h <name> -P <port> --ssl-mode=VERIFY_IDENTITY --ssl-ca=/etc/ssl/certs/ca-certificates.crt`
  or `mariadb -h <name> -P <port> --ssl-verify-server-cert`. The page of the database
  shows the address. Closing it removes the gateway, and nothing listens on the
  port any more; opening it again takes the same port, unless something else has
  it by then. The gateway accepts only the certificate the database shows inside
  its own container, so another container cannot pose as the database; its image
  needs `openssl`, as the official ones have. After a restart of MariaDB, which
  makes a new certificate, new logins fail for a few seconds, and until the plane
  is back if it is down. Allow the port in a firewall in front of the server; ports published
  by a rootful runtime pass the firewall of the host itself. The server needs
  TLS, which MariaDB has from 11.4. On a worker, opening a database replaces its container once, and
  the agent has to be as new as the plane.

A running service is opened and closed under **Access** on the page of one of its
containers. Closing takes the route away and frees the name; on a worker it
replaces the containers.

**Allowed addresses** on the same tab limit a service to single addresses or networks, such as
`203.0.113.7` or `2001:db8::/32`; without any, everyone may connect. The list stays when the
service is closed and opened again. Traefik compares the address the connection comes from, so
behind another proxy or a CDN that is the address of the proxy. This does not work with a rootless
runtime, which hides that address: Tidefly refuses the list there. CrowdSec and the rate limit see
the same hidden address in that case, so they cannot tell clients apart.

Anyone who knows a name can connect, and names with certificates are public.
Expose only what asks for a password. The CrowdSec bouncer and the rate limit
apply to web services, not to the others.

## Cleanup

The cleanup job is off by default. `JOBS_CLEANUP_STOPPED_CONTAINERS` and
`JOBS_CLEANUP_UNUSED_VOLUMES` only touch what Tidefly deployed.
`JOBS_CLEANUP_DANGLING_IMAGES` removes the images that lost their tag when Tidefly pulled or built a
newer one, once they have been replaced for `JOBS_CLEANUP_OLDER_THAN` and no container uses them.
Other untagged images on the host stay.

`JOBS_CLEANUP_UNUSED_IMAGES` removes the tagged ones that Tidefly pulled or built itself, such as
earlier versions and those of deleted services, once no service and no container on that server has
used them for `JOBS_CLEANUP_OLDER_THAN`. The cleanup counts from the run that first finds an image
unused. It leaves images that were on the server before, those from before this version, and the base
images a build pulls through `FROM`.

## Before exposing it

- Terminate TLS in front of the dashboard and the API.
- Keep the container socket away from everything but the plane and the agent.
- Back up PostgreSQL, `APP_SECRET_KEY` and `TIDEFLY_ENCRYPTION_KEY` together: without the keys,
  stored credentials and secrets are lost.

## CrowdSec

The installer offers CrowdSec. It runs as a service of the compose file, reads the access log of
Traefik and bans addresses that probe or attack; the plane puts the bouncer in front of every route.

- It is on when `.env` holds `COMPOSE_PROFILES=crowdsec`, `CROWDSEC_BOUNCER=true` and
  `CROWDSEC_API_KEY`.
- If CrowdSec is down, requests pass. Sites stay reachable, without protection.
- A rejected key lets requests pass too, without an error. `docker exec tidefly_crowdsec cscli
  bouncers list` must show a recent "Last API pull".
- It reads the access log of Traefik only. SSH is covered by Fail2ban, not by CrowdSec.
- Installations from before 2026-12 have a CrowdSec on the host that guards nothing. Run the
  installer again, then remove the host package. Read "Running
  the installer again" below first.
- List bans: `docker exec tidefly_crowdsec cscli decisions list`
- Lift a ban: `docker exec tidefly_crowdsec cscli decisions delete --ip <address>`
- Behind a CDN or another proxy, Traefik sees the address of that proxy. Configure trusted
  forwarded headers before turning CrowdSec on, or a ban can hit every visitor.

## Traefik provider token

Traefik reads its routes from the plane and sends `TRAEFIK_PROVIDER_TOKEN` along. Without the token
the plane answers any caller from a private network, and says so in its log; it then routes no
service on a worker.

To add it to an installation from before 2026-12:

1. Add `TRAEFIK_PROVIDER_TOKEN=<output of openssl rand -hex 32>` to `.env`.
2. Add this line to the `command` of the `traefik` service in `docker-compose.yaml`:
   `- "--providers.http.headers.X-Tidefly-Token=${TRAEFIK_PROVIDER_TOKEN}"`
3. Run `docker compose up -d`.

Do both steps together: with the variable but without the line, Traefik loses all routes.

## Database upgrades

The plane applies new schema migrations when it starts and does not start if one fails. There is no
way back to an older version other than a backup, so take one before you upgrade, from the
directory with the `.env` file:

```sh
docker exec tidefly_postgres sh -c 'pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"' > tidefly.dump
```

Use `podman` instead of `docker` on Podman.

The update from the dashboard fetches all images first, then replaces the plane: a helper container
(`tidefly_backend_updater`) stops the old one and starts the new one under its name, so the plane is
shortly away. If the new one does not get healthy, the old one starts again. The log of the helper
says why; it stays until the next update. A migration that already ran is not undone, so a release
must not remove what the one before it needs.

If the host or the helper dies in the middle of an update, bring the old plane back by hand: remove
`tidefly_backend` if it exists, then run `docker rename tidefly_backend_old tidefly_backend` and
`docker start tidefly_backend`.

Podman installations from before this change mount the wrong socket: run the installer again.

## Running the installer again

Back up the database first. Installer builds from before 2026-12-28 delete the volumes, database
included, when any step fails.

## Secrets

A project keeps secrets that the manifests of its services refer to instead of a value:

```yaml
env:
  - name: DATABASE_PASSWORD
    secret: db-password
```

An administrator sets one on the project page, or with `PUT /api/v1/projects/{id}/secrets/db-password`.
Members of the project see the names and use them in their services. Values are stored encrypted with `TIDEFLY_ENCRYPTION_KEY`,
and neither the API nor the dashboard return them.

A service of a Compose file names its secrets in `x-tidefly-secrets`, as variable and secret. Such a
variable replaces one of the same name in `environment`. `docker compose` ignores the field.

```yaml
services:
  db:
    image: postgres:17-alpine
    x-tidefly-secrets:
      POSTGRES_PASSWORD: db-password
```

A new value takes effect with the next deploy, redeploy or update of a service. Until then, heals and
new replicas keep the value the service runs with, and the list of secrets marks the service. A secret
that a service refers to cannot be deleted.

The containers get the value as an environment variable: whoever can open a terminal in one, deploy
into the project or use the container socket can read it.

## Resource limits

Memory and CPU limits need cgroups. Rootless Docker and Podman only get the controllers systemd
delegates to the user, often memory and pids alone. The plane, the agent and the installer warn
about limits that are not enforced. The dashboard shows a notice, and the Plane refuses new limits
on its containers. Deploys still go through.

On a host with cgroup v2 and systemd, delegate the controllers as root:

```sh
mkdir -p /etc/systemd/system/user@.service.d
printf '[Service]\nDelegate=cpu cpuset io memory pids\n' > /etc/systemd/system/user@.service.d/delegate.conf
systemctl daemon-reload
```

Log the user out and in again. This prints the delegated controllers, `cpu` and `memory` among them:

```sh
cat "/sys/fs/cgroup/user.slice/user-$(id -u).slice/user@$(id -u).service/cgroup.controllers"
```

With `Cgroup Driver: none` in `docker info`, rootless Docker runs without systemd and enforces no limit
at all. See the [Docker](https://docs.docker.com/engine/security/rootless/tips/#limiting-resources)
and [Podman](https://github.com/containers/podman/blob/main/troubleshooting.md) documentation.

## Projects and servers

All services of a project run on one server, so that they reach each other and nothing else does.
The first deploy chooses it: a connected worker with room for the requested resources, the plane
if none has. An administrator can name the server when creating a project, and change it while the
project has no services, with `worker_id` (empty for the plane).
A project whose worker was removed stays tied to it: delete its services, then set `worker_id`.

While the worker is away, deploys wait for it and do not move elsewhere. Services outside a project
are placed one by one. The names `proxy`, `internal` and `crowdsec`, and names that start with
`stack_`, are reserved.

The dashboard shows the containers of all servers, with their logs, stats and console. A worker
that is not reachable is named above the list. The agent has to be as new as the plane: an older one
shows no logs as they come, no console and reports no crashes.

## Building images

An image is built on the server that runs it. The plane clones a Git repository itself and sends
the files to a worker, so a worker needs neither access to the repository nor its credential. The
files of a build may be 256 MiB at most. The agent of a worker has to be as new as the plane.

The network of a project is closed to all others. On Podman, a network made by an earlier build is
not: delete it with `podman network rm` once it has no containers, the next deploy makes it again.

`build.args` sets the values of `ARG` lines and `build.target` ends the build at that stage. The
values can be read from the history of the image, so do not pass secrets this way.

## Volumes

A volume belongs to the project that first deployed it, also after its service is gone. Another
project cannot mount it, and a volume that existed before without any owner cannot be taken by name.
An administrator assigns a volume to another project, or a left-over one to its project, without
touching the data: `PUT /api/v1/volumes/{name}/owner` with `{"project_id": "..."}`; an empty ID
forgets the owner. This is refused while a service outside the new owner lists the volume. Deleting the volume releases the name too. A service deployed outside a project may
mount any volume.

## Healthchecks and restarts

A service gets the healthcheck its image brings. Set `spec.health` with `http`, `tcp: true` or `test`
to add one; `http` needs `wget` in the image and `tcp` needs `nc`.

A service with `restart: never`, such as a migration, is not started again. Once its container has
exited, the service shows as stopped, whether it succeeded or not; redeploy it to run it again.

With `scaling.maxRestarts`, a container that fails is restarted that many times. After that nothing
starts or replaces it: the service is marked as failed, also when other replicas still serve. Redeploy
it to try again. `restart: never` is refused with it. A job that should end needs
`restart: on-failure`; otherwise a container that ends with code 0 is started again.

Unlike in Docker, a service with a domain is also started again after it ends with code 0 under
`on-failure`: a web server ends like that when its server reboots, and it has to come back.

`maintenance.restartCron` restarts a running service on a schedule of five fields in UTC, such as
`30 4 * * *` for 04:30 each night. The containers restart one after another, each once the one before
is ready.

`scaling.restartDelay`, `alerts` and `metadata.namespace` never had an effect and are gone. Take them
out of a manifest before you deploy it again; stored services keep running.

## Names

A service name is made of letters, digits, `-` and `_`, up to 63 characters. It is also the
container name and the DNS name, so it is unique across projects, first come, first served, ignoring
case. Deploying never replaces a container of another service or one
Tidefly did not create. Names starting with `tidefly_` are reserved, and for services that are exposed
or outside a project also `backend`, `crowdsec`, `postgres` and `traefik`.
Services created earlier with a dot in their name keep running. Rename them where you can, as such a
name can pass for a host outside.

Installations made before this change connect to the database as `postgres`. Changing that host to
`tidefly_postgres` in `.env` is safer.

## Domains

A domain belongs to one service, first come, first served, until that service is deleted or moves
to another domain. It has to be a plain host name. `dashboard.` and `traefik.` under
`TRAEFIK_BASE_DOMAIN` are reserved for Tidefly.

## Sessions and the Traefik dashboard

The session cookie belongs to the dashboard host alone, so services under `TRAEFIK_BASE_DOMAIN`
never receive it. The Traefik dashboard, if turned on, is at
`https://dashboard.<base>/traefik/dashboard/`.

Upgrading from a version that shared the cookie with the whole base domain:

- Everyone signs in again once.
- Update the dashboard (UI) together with the plane, UI first. An older UI does not know the new
  cookie and keeps returning to the login page.
- Run the installer again, so Traefik starts with `--api.basepath=/traefik`. Until then the Traefik
  dashboard answers 404.
- If others could run exposed services on this installation, check the list of administrators and
  change their passwords.

## Compose stacks with exposed services

The services of a stack find each other by their Compose names, such as `db`. A stack with an exposed
service also sits on the proxy network, so:

- A public service (exposed, or outside a project) and a Compose name in such a stack cannot be the
  same. Tidefly refuses whichever comes second.
- The stack's own network is asked first. This needs Docker 28 or newer and applies once the
  containers are recreated, so restart exposed stacks after upgrading. Podman has no such priority.
- Pairs that already exist are not undone. Look for public services named like a Compose service and
  rename them.

## Blue-green updates

With `scaling.strategy: blue-green`, the new version starts with as many containers as serve now and
takes over once all of them are ready. Until then both run, so the server needs room for twice the
containers. If one does not become ready, the old version stays.

## Failed deploys

A service whose first deploy fails stays, with the error, and keeps its name until you delete it. A
deploy still unfinished after 35 minutes is marked as failed at the next health check.

## Autoscaling

With `scaling.autoscaling.enabled`, a service runs between `min` and `max` containers; `replicas` does
not apply. It scales by the chosen `metric`, `cpu` or `memory`, against `target` percent. `requests`
is not measured yet, so nothing scales by it.

Earlier versions checked this about once a day, so after upgrading, services with autoscaling turned
on start to scale. Check those that use a volume before you upgrade:
several containers then work on the same data, which can damage a database.
