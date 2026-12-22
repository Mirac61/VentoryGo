# Self-Hosting

Run VentoryGo on your own VPS, home server, or NAS with Docker Compose and a TLS reverse proxy.

## Production Topology

Serve the static SPA and `/api/*` under **one HTTPS origin** so `HttpOnly; Secure` session cookies work without cross-origin workarounds.

```mermaid
flowchart LR
  User["Browser (HTTPS)"] --> Proxy["Caddy / Nginx (:443)"]
  Proxy -->|"/* (SPA fallback)"| Dist["/var/www/ventorygo"]
  Proxy -->|"/api/*"| API["Backend (127.0.0.1:8080)"]
  API --> PG[("PostgreSQL 16\nVolume: postgres_data")]
```

> [!WARNING]
> `docker-compose.yml` publishes `5432` and `8080` on `0.0.0.0` for local development. Ordinary host firewalls such as UFW do **not** reliably block Docker-published ports because Docker routes container traffic in `nat`/`DOCKER` chains before `INPUT` rules apply. Use a patched **Docker Engine 28.3.3+** with **Docker Compose v2.24.4+** (earlier 27.x/28.x releases had L2/firewalld loopback-exposure bugs; see [Docker port publishing docs](https://docs.docker.com/engine/network/port-publishing/)), override the port bindings to loopback before starting Compose (Step 2), and verify from outside the host.

## 1. Configure Environment

```bash
git clone https://github.com/Mirac61/VentoryGo.git
cd VentoryGo

cp .env.example .env
cp backend/.env.example backend/.env
```

Set a strong password in `.env` (`POSTGRES_PASSWORD`) and put the percent-encoded equivalent into `DATABASE_URL` in `backend/.env`. Keep `COOKIE_SECURE` unset (defaults to `true`).

| File | Variable | Production Value | Notes |
|---|---|---|---|
| `.env` | `POSTGRES_USER` | `invoice_user` | Container DB owner |
| `.env` | `POSTGRES_PASSWORD` | Strong secret | Quote with `'...'` if it contains `#` or spaces |
| `.env` | `POSTGRES_DB` | `invoice_db` | Primary database |
| `backend/.env` | `DATABASE_URL` | `postgres://...` | Used by the `migrate` job (`@` → `%40`, `'` → `%27`) |
| `backend/.env` | `COOKIE_SECURE` | `true` (default) | Requires HTTPS; browsers drop the cookie over plain HTTP |
| `backend/.env` | `AUTH_HASH_CONCURRENCY` | Optional (e.g. `2`) | Lower on small-RAM VPS hosts (19 MiB per parallel Argon2id hash) |
| `backend/.env` | `TRUSTED_PROXIES` | Address of your reverse proxy | Required behind a proxy, see [Client IPs](#client-ips-and-rate-limiting) |
| `backend/.env` | `RATE_LIMIT_ENABLED` | Unset (enabled) | Login/registration limits; tuning variables are listed in `backend/.env.example` |

## 2. Bind Ports to Loopback, Build & Start

Create `docker-compose.override.yml` (Docker Compose v2.24.4+; otherwise edit `ports:` in `docker-compose.yml` directly) so PostgreSQL has no host port and the API listens only on `127.0.0.1`:

```yaml
services:
  postgres:
    ports: !reset []
  backend:
    ports: !override
      - "127.0.0.1:8080:8080"
```

Build the SPA, install it into `/var/www/ventorygo` for Caddy, and start the containers:

```bash
(cd frontend && npm ci && npm run build)
sudo install -d -m 0755 /var/www/ventorygo
sudo find /var/www/ventorygo -mindepth 1 -delete
sudo cp -R frontend/dist/. /var/www/ventorygo/
sudo chmod -R a+rX /var/www/ventorygo

docker compose --profile docker up -d --build
```

Verify container port mappings and test from **another machine** (including the same L2 network segment where possible, since `ss -tln` alone misses Docker NAT rules when `userland-proxy` is disabled):

```bash
docker compose --profile docker ps    # backend: 127.0.0.1:8080->8080/tcp; postgres: no host port
ss -tln | grep -E ':(5432|8080)\b'    # local check: 127.0.0.1:8080 only

# Run from a separate host — both connections must fail/time out:
nc -zv -w 3 <SERVER_IP> 5432
nc -zv -w 3 <SERVER_IP> 8080
```

## 3. Reverse Proxy (Caddy)

Point your domain at the server and configure Caddy (automatic Let's Encrypt TLS):

```caddyfile
invoices.example.com {
    handle /api/* {
        reverse_proxy 127.0.0.1:8080
    }

    handle {
        root * /var/www/ventorygo
        try_files {path} /index.html
        file_server
    }
}
```

### Client IPs and Rate Limiting

Login and registration are rate limited per client IP ([ADR 0004](adr/0004-login-rate-limiting.md)). By default the backend trusts **no** proxy and ignores `X-Forwarded-For`, so behind Caddy every request appears to come from the proxy and **all users share one limit**.

Set `TRUSTED_PROXIES` (IPs or CIDR ranges, comma separated) to the address the backend sees for your proxy. An invalid value stops the backend at startup.

With the Compose setup above (Caddy on the host, backend in Docker) this is normally the gateway of the Compose network:

```bash
docker network inspect ventorygo_default --format '{{(index .IPAM.Config 0).Gateway}}'
```

Put the printed address into `backend/.env` (`TRUSTED_PROXIES=<gateway>`) and apply it with `docker compose --profile docker up -d`. If the backend runs directly on the host next to the proxy, use `TRUSTED_PROXIES=127.0.0.1,::1`.

Verify with `docker compose --profile docker logs backend`: request log lines must show the real client IP, not the gateway. Check again after recreating the Docker network, because the gateway address can change.

> [!WARNING]
> Trust only your own proxy and keep port `8080` bound to loopback (Step 2). Anyone who can reach the backend from a trusted address can forge `X-Forwarded-For` and bypass the IP limits.

## 4. Backups, Restore & Upgrades

**Backup** (owner-only `0700`/`0600` permissions; writes to a temp file first so a failed `pg_dump` never overwrites an existing archive):

```bash
(
  set -euo pipefail
  umask 077
  install -d -m 0700 backups
  target="backups/ventorygo-$(date +%F).sql.gz"
  tmp="$(mktemp backups/.ventorygo-dump.XXXXXX)"
  trap 'rm -f "$tmp"' EXIT
  docker compose exec -T postgres \
    pg_dump -U invoice_user -d invoice_db --clean --if-exists \
    | gzip > "$tmp"
  mv -f "$tmp" "$target"
)
```

**Restore** (decompresses and validates the archive *before* stopping `backend` or starting `psql`, runs inside a single transaction with `ON_ERROR_STOP=1`, and restarts `backend` only on success):

```bash
(
  set -euo pipefail
  umask 077
  install -d -m 0700 backups
  tmp="$(mktemp backups/.ventorygo-restore.XXXXXX)"
  trap 'rm -f "$tmp"' EXIT
  gunzip -c backups/ventorygo-2026-11-27.sql.gz > "$tmp"
  docker compose --profile docker stop backend
  docker compose exec -T postgres \
    psql -U invoice_user -d invoice_db --single-transaction -v ON_ERROR_STOP=1 < "$tmp"
  docker compose --profile docker start backend
)
```

**Upgrade** (migrations apply automatically before the new backend accepts traffic):

```bash
git pull
(cd frontend && npm ci && npm run build)
sudo find /var/www/ventorygo -mindepth 1 -delete
sudo cp -R frontend/dist/. /var/www/ventorygo/
sudo chmod -R a+rX /var/www/ventorygo
docker compose --profile docker up -d --build
```
