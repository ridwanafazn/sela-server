# SELA Backend on a VPS

This directory contains a provider-agnostic Docker Compose deployment for a
single VPS. Postgres stays on Neon; text generation and embeddings both go to
OpenRouter. Do not run a model on the VPS: VPSMurah suspended it on 2026-12-08
for Ollama (llama.cpp). See `docs/backend/43-embeddings-to-openrouter.md`.

Recommended budget VPS: VPSMurah.co.id 2 vCPU / 4 GB / 20 GB SSD in Indonesia
at about Rp 36,500/month, if it includes a public IPv4. The reliable paid
fallback is OVHcloud VPS-1 2027 in Singapore (2 vCPU, 4 GB RAM, 40 GB NVMe,
about €4.49/month before tax). See `docs/backend/40-vps-hosting-decision.md` for
the price comparison and caveats.

VPSMurah now distinguishes **NAT** and **IP Dedicated**. Direct Caddy TLS needs
**IP Dedicated** with inbound 80/443; NAT requires a Cloudflare Tunnel or
provider-managed proxy. Add `api.<your-domain>` in the Domain panel, point it at
the VPS, and let Caddy obtain the Let's Encrypt certificate. Do not add Auto
Backup (+Rp 10,000/month); use Neon and off-box dumps.

Historical note: at the time of writing, new VPS orders were closed with a
waiting list. The live instance is recorded in section 0.

## 0. Live deployment (2026-12-02)

- URL: `https://api.191.222.34.92.sslip.io/api/v1`.
- Provider: VPSMurah, 2 vCPU / 4 GB / 20 GB NVMe, Ubuntu 26.04, Jakarta,
  Rp 55,500/month. Public IPv4 `191.222.34.92`; all ports open.
- Temporary host is `sslip.io`; replace it with a custom domain before public
  beta.
- SSH: `ssh -i ~/.ssh/sela_vps_ed25519 root@191.222.34.92`.
- Repository: `/opt/sela-server`; Compose project `sela-vps`.
- Services: API, worker, scheduler, Caddy. Embeddings come from OpenRouter
  since 2026-12-08 (Ollama `nomic-embed-text` was removed).
- Companion safety classifier: on since 2026-12-05
  (`SAFETY_CLASSIFIER_ENABLED=true` in `.env.vps`). Set it to `false` and run
  `up -d` to turn it off.
- SMTP: Brevo. Authorize `191.222.34.92` in Brevo. `SMTP_FROM` may include a
  display name; the mailer extracts the bare address for the envelope.
- Boot: `sela-vps.service` is enabled. UFW allows 22/80/443; 2 GB swap is active.
- Build the image locally and load it on the VPS; do not rebuild on the 20 GB
  disk.
- Swagger UI: `https://api.191.222.34.92.sslip.io/docs`. Caddy serves
  `deploy/vps/docs/index.html` and `deploy/vps/docs/openapi.yaml`; keep the
  copied spec in sync with `docs/shared/openapi.yaml` when the contract changes.

## 0.1 Database on the VPS (since 2026-12-23)

Neon's free compute quota ran out on 2026-12-20, so Postgres now runs on the
VPS. This replaces every Neon instruction below (sections 4, 9 and 12).

- `/opt/sela-db` holds the files from `db/`; secrets are in `/opt/sela-db/.env`.
- Project `sela-db`, network `sela-db`, volume `sela-pgdata`, no published port.
  Start it before `sela-vps` (the `sela-vps.service` drop-in does).
- Backups: `sela-db-backup.timer`, daily, `backups/daily-*.dump`, 14 days. Copy
  them off the VPS (the owner's laptop does daily, Windows task `SELA backup`).
  `backup.sh` here no longer works: it has no `sela-db` network.
- The data was restored from the 2026-12-15 dump. `sela-neon-export.timer` takes
  one `neon-export-*.dump` once Neon's quota resets, using `/opt/sela-db/neon.env`.
- Merge after that export (not done yet): Neon data is the base; add what was
  written here after the move. `backups/baseline-vps-*.dump` is the state right
  after the restore, so a diff against it shows exactly what changed here.
- Replay updates and deletes made here too, not only new rows, or deleted data
  (above all a deleted account) comes back from Neon. The same email registered
  on both sides clashes on the unique index.

## 1. Before you buy

- Choose a Singapore region for Indonesian latency.
- Minimum 2 vCPU / 4 GB RAM / 40 GB disk. 8 GB is safer if you also host
  Grafana/Prometheus.
- Ubuntu 24.04 LTS or Debian 12.
- Add your SSH public key at provisioning time.
- Point an `A` record such as `api.example.com` at the VPS IPv4 address.
- Keep Neon and OpenRouter credentials out of Git.

## 2. Install Docker

```bash
sudo apt update
sudo apt install -y ca-certificates curl git ufw
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker "$USER"
# log out and back in, then:
docker compose version
```

## 3. Get the repository

```bash
sudo mkdir -p /opt/sela-server
sudo chown "$USER":"$USER" /opt/sela-server
git clone <your-repo-url> /opt/sela-server
cd /opt/sela-server
```

## 4. Configure secrets

```bash
cd deploy/vps
cp .env.vps.example .env.vps
chmod 600 .env.vps
```

Fill every placeholder. Important values:

- `DATABASE_URL`: Neon pooled URL.
- `DATABASE_URL_UNPOOLED`: Neon direct URL for migrations.
- `JWT_ACCESS_SECRET`, `RATE_LIMIT_SECRET`: independent random 32+ characters.
- `AI_API_KEY`: OpenRouter key with a spend limit.
- `EMBEDDING_*`: OpenRouter model, key and `EMBEDDING_SEND_DIMENSIONS=true`
  (section 6).
- `EMAIL_PROVIDER=smtp` and SMTP values for real verification emails.
  `SMTP_FROM` may include a display name such as `SELA <no-reply@example.com>`;
  the mailer extracts the bare address for the SMTP envelope.
- `REQUIRE_EMAIL_VERIFICATION=true`.
- `SELA_DOMAIN` and `ACME_EMAIL` for Caddy TLS.

Generate secrets with:

```bash
openssl rand -hex 32
```

## 5. Start

```bash
cd /opt/sela-server/deploy/vps
docker compose -f compose.vps.yml up -d --build
```

On a 20 GB disk, build the image on your laptop/CI and pull it from a registry
instead of rebuilding on the VPS. If you must build on the VPS, run
`docker builder prune -f` afterward to avoid filling the disk.

The `migrate` service runs first; API/worker/scheduler start only after it
completes successfully. Caddy obtains a TLS certificate automatically.

Check:

```bash
docker compose -f compose.vps.yml ps
curl -fsS https://api.example.com/health/live
curl -fsS https://api.example.com/health/ready
docker compose -f compose.vps.yml logs --tail=100 api worker scheduler
```

The API is bound to `127.0.0.1:18080`; do not expose that port publicly.

## 6. Embeddings (OpenRouter)

The schema stores `vector(768)`. The OpenRouter embedding models return longer
vectors by default, so set:

```env
EMBEDDING_PROVIDER=openai
EMBEDDING_BASE_URL=https://openrouter.ai/api/v1
EMBEDDING_API_KEY=<OpenRouter key>
EMBEDDING_MODEL=openai/text-embedding-3-small
EMBEDDING_DIMENSION=768
EMBEDDING_SEND_DIMENSIONS=true
EMBEDDING_DENY_DATA_COLLECTION=true
AI_EMBEDDING_COST_PER_MILLION=0.02
```

Vectors are filtered by `embedding_model`, so a new model sees nothing until
its vectors exist. After the first deploy with a new model, enqueue them and
let the worker drain the queue:

```bash
docker compose -f compose.vps.yml run --rm --entrypoint /usr/local/bin/sela-worker worker -backfill-memory
docker compose -f compose.vps.yml run --rm --entrypoint /usr/local/bin/sela-worker worker -backfill-messages
docker compose -f compose.vps.yml run --rm --entrypoint /usr/local/bin/sela-worker worker -backfill-journals
```

Never put an embedding model on this VPS (Ollama, llama.cpp, vLLM): the
provider treats it as a violation and suspends the instance.

## 7. Firewall

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw enable
```

Do not open `18080` or PostgreSQL ports.

## 8. Start on boot

```bash
sudo cp systemd/sela-vps.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now sela-vps.service
```

Docker restart policies also bring containers back after a crash.

## 9. Backups

Neon provides point-in-time recovery on its plan. In addition, take periodic
logical dumps:

```bash
cd /opt/sela-server
./deploy/vps/backup.sh
```

Copy `deploy/vps/backups/` off the VPS (object storage or your laptop). Test a
restore before relying on backups:

```bash
docker run --rm -i postgres:17-alpine \
  pg_restore --clean --if-exists --no-owner \
  -d "$DATABASE_URL_UNPOOLED" < backup.dump
```

Do not restore into production without a reviewed maintenance window.

## 10. Monitoring

Minimum for closed beta:

- external uptime check on `https://api.example.com/health/ready`;
- alert to email/Telegram when it fails;
- `docker compose logs` retention (10 MB x 3 per container);
- Neon dashboard for connections, storage, and slow queries;
- OpenRouter spend limit and the in-app AI budget variables.

The repository already has Prometheus/Grafana artifacts. A 4 GB VPS should not
host them alongside the app; use a free hosted metrics tier or an 8 GB VPS if
you need the full dashboard.

## 11. Updates

```bash
cd /opt/sela-server
git pull --ff-only
cd deploy/vps
docker compose -f compose.vps.yml up -d --build
docker compose -f compose.vps.yml ps
curl -fsS https://api.example.com/health/ready
```

Migrations are expand-and-contract; keep a rollback path and take a backup
before schema changes.

## 12. Rollback

- Keep the previous image tag or a Git commit hash.
- `docker compose -f compose.vps.yml down`
- check out the previous commit and run `up -d --build`.
- restore the database only if the previous release is incompatible with the
  new schema.

## 13. Custom API domain

Use a dedicated subdomain such as `api.ridwanafazn.my.id`; do not point the apex
domain at the VPS because `ridwanafazn.my.id` serves the portfolio site on
Cloudflare.

1. In Cloudflare DNS, add an `A` record:
   - name: `api`
   - content: `191.222.34.92`
   - proxy status: **DNS only** for the first certificate issue.
2. Update `deploy/vps/.env.vps`:
   ```env
   SELA_DOMAIN=api.ridwanafazn.my.id
   ACME_EMAIL=ridwanafzn@gmail.com
   ```
3. Recreate Caddy and watch the certificate:
   ```bash
   cd /opt/sela-server/deploy/vps
   docker compose -f compose.vps.yml up -d --force-recreate caddy
   docker compose -f compose.vps.yml logs -f --tail=100 caddy
   ```
4. Verify:
   ```bash
   curl -fsS https://api.ridwanafazn.my.id/api/v1/health/ready
   curl -fsS https://api.ridwanafazn.my.id/docs/
   ```
5. Rebuild the APK with
   `API_BASE_URL=https://api.ridwanafazn.my.id/api/v1`, then update the portfolio
   links for Swagger and Live API.

If the record must be proxied through Cloudflare, set SSL/TLS to **Full
(strict)** and install a Cloudflare Origin Certificate in Caddy; plain HTTP-01
Let's Encrypt will not work through the orange-cloud proxy. DNS-only is the
simplest path for this single VPS.

## 14. Mobile point

Set the APK build to:

```text
https://api.example.com/api/v1
```

Do not ship the local LAN or emulator URL in a public APK.
