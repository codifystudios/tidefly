# Operations

> There is no release yet. The commands below work from the first one on.

## Install the plane

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install.sh | bash
```

The wizard detects Docker or Podman, generates the secrets, configures Traefik and SMTP, starts
the services and creates the first admin. All settings are in
[`plane.env.example`](../deploy/plane.env.example).

## Add a server

Create a registration token under **Servers** in the dashboard, then on the new server:

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install-agent.sh |
  PLANE_TOKEN=tfy_reg_xxx PLANE_ENDPOINT=plane.example.com:7443 sh
```

The agent runs on Linux (amd64, arm64, armv7) and needs outbound TCP to the plane on 7443 (gRPC)
and 8181 (registration). Its configuration is `/etc/tidefly-agent/.env`, see
[`agent.env.example`](../deploy/agent.env.example). The agent uses the Docker API; Podman works
only through its compatible socket.

```sh
docker logs -f tidefly-agent
```

## Cleanup

The cleanup job is off by default. `JOBS_CLEANUP_STOPPED_CONTAINERS` and
`JOBS_CLEANUP_UNUSED_VOLUMES` only touch what Tidefly deployed;
`JOBS_CLEANUP_DANGLING_IMAGES` applies to the whole host.

## Before exposing it

- Terminate TLS in front of the dashboard and the API.
- Keep the container socket away from everything but the plane and the agent.
- Back up PostgreSQL and `APP_SECRET_KEY` together: without the key, stored credentials are lost.
