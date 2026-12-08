# VPS Hosting Decision

Date: 2026-12-01 (updated 2026-12-02)
Status: **Deployed on VPSMurah.** Hosted staging is live.
Scope: hosted staging for the free closed beta.

## 0. Actual deployment (2026-12-02)

> **2026-12-08:** VPSMurah suspended this VPS for running llama.cpp (the Ollama
> embedding container). Local inference is forbidden on this plan, so
> embeddings moved to OpenRouter. Everything below that mentions Ollama is
> historical. See `43-embeddings-to-openrouter.md`.

- Provider: VPSMurah.co.id, `vps-ridwanafazn` (order `#18631`).
- Spec: 2 vCPU / 4 GB RAM / 20 GB NVMe, Xeon shared, Indonesia (Jakarta).
- OS: Ubuntu 26.04.1 LTS, x86_64.
- Public IPv4: `191.222.34.92`; all ports open, no NAT.
- Price: **Rp 55,500/month**, 1 month, active 2026-12-02 to 2027-01-02. This
  exceeds the earlier Rp 50,000 ceiling; the purchase was approved.
- Temporary HTTPS host: `api.191.222.34.92.sslip.io` (Let's Encrypt). Replace
  with a custom domain before public beta.
- Stack: Docker Compose `sela-vps` with API, worker, scheduler, Caddy, and Ollama
  `nomic-embed-text`; Postgres remains on Neon; text generation on OpenRouter.
- SMTP: Brevo. The VPS public IP must be authorized in Brevo; `SMTP_FROM` may
  include a display name because the mailer extracts the bare envelope address.
- Operations: UFW 22/80/443, 2 GB swap, `sela-vps.service` enabled, off-box
  `pg_dump` backup copied to the operator laptop.
- Health: `/api/v1/health/live` and `/ready` return `ok`; migrations `25`.

## 1. Requirements

- Indonesia or Singapore region for Indonesian latency.
- 2 vCPU minimum; 4 GB RAM recommended.
- 20 GB disk minimum if images are pulled prebuilt; 40 GB preferred for logs and
  the Ollama model.
- Docker Engine + Compose.
- Postgres stays on Neon; no database server is needed on the VPS.
- Text generation stays on OpenRouter.
- Embeddings stay on `nomic-embed-text` at 768 dimensions, either on the same
  VPS through Ollama or on a separate embedding host.
- Public HTTPS endpoint for the mobile APK.

## 2. Price shortlist (checked 2026-12-01)

Prices exclude VAT and change frequently. Confirm the final checkout price and
stock before paying.

| Provider / plan | Spec | Listed price | Notes |
|---|---|---:|---|
| Oracle Cloud Always Free (Ampere A1) | 2 OCPU, 12 GB RAM, ARM | $0 | Free forever in the chosen home region; capacity is often unavailable and idle instances may be reclaimed |
| OVHcloud VPS-1 2027 | 2 vCPU, 4 GB RAM, 40 GB NVMe | €4.49/mo (~Rp 80–90k) | In stock in Singapore on 2026-11-30; 500 GB traffic; daily backup included; no setup fee |
| Contabo Cloud VPS 4 | 4 vCPU, 8 GB RAM, 100 GB SSD | ~€8.00/mo plus ~€2 setup (~Rp 145k) | More RAM; slower CPU/disk in many tests; Singapore location fee applies |
| Hetzner CX23 | 2 vCPU, 4 GB RAM, 40 GB NVMe | €5.49/mo + IPv4 | Good value, but Singapore stock is limited |
| UpCloud Starter | 1 vCPU, 1 GB RAM, 10 GB | €3.00/mo | Too small for API + worker + scheduler + Ollama |
| IDCloudHost Cloud VPS | 2 vCPU, 2 GB RAM, 20 GB NVMe | Rp 87.000/mo | Local QRIS/e-wallet payment; 2 GB is tight with Ollama |
| Rumahweb VPS L | 2 vCPU, 4 GB RAM, 80 GB | Rp 245.000/mo (promo may apply) | Local payment and support; higher monthly cost |
| VPSMurah.co.id custom | 2 vCPU, 4 GB, 20 GB SSD | ~Rp 36.500/mo | QRIS; Indonesia region; new reseller, confirm public IPv4 and stability |
| VPSMurah.co.id custom | 2 vCPU, 2 GB, 20 GB SSD | ~Rp 26.500/mo | Fits the 30k target, but 2 GB is too tight for Ollama |
| VPSMurah.co.id custom | 2 vCPU, 4 GB, 30 GB SSD | ~Rp 48.500/mo | The screenshot configuration; still under 50k |

## 3. Recommendation

### Try first: Oracle Cloud Always Free

- Region: Singapore (`ap-singapore-1`).
- 2 OCPU / 12 GB ARM, free.
- Risk: A1 capacity is heavily contended and idle instances can be reclaimed.
- Give it a short time-box (1–2 days). If capacity is unavailable, move on.

### Best paid fallback: OVHcloud VPS-1 2027

- 2 vCPU / 4 GB / 40 GB NVMe in Singapore.
- €4.49/month before VAT, about Rp 80–90 thousand.
- 500 GB monthly traffic; enough for the closed beta API.
- Daily backup included; no setup fee.
- Good balance of price, latency, and enough RAM for API/worker/scheduler plus
  the small Ollama embedding model.

### If 4 GB is not enough: Contabo Cloud VPS 4

- 4 vCPU / 8 GB / 100 GB for about €8/month plus setup.
- More RAM headroom, but slower CPU/disk and a location fee.
- Use this if the VPS also needs to host Prometheus/Grafana or a larger model.

### Local payment fallback

If an international card or PayPal is not available, use IDCloudHost or
Rumahweb. Expect either less RAM (2 GB) or a higher monthly price (4 GB). The
local payment methods (QRIS, GoPay, OVO, bank transfer) may be worth the cost.

### Budget local option: VPSMurah.co.id

VPSMurah uses component pricing:

- vCPU: Rp 2,500/core/month
- RAM: Rp 5,000/GB/month
- SSD: Rp 1,200/GB/month
- base discount: -Rp 12,500

Useful combinations:

| Config | Calculation | Monthly |
|---|---|---:|
| 2 vCPU / 2 GB / 20 GB | 5,000 + 10,000 + 24,000 - 12,500 | **Rp 26,500** |
| 2 vCPU / 4 GB / 20 GB | 5,000 + 20,000 + 24,000 - 12,500 | **Rp 36,500** |
| 2 vCPU / 4 GB / 30 GB | 5,000 + 20,000 + 36,000 - 12,500 | **Rp 48,500** |

Recommendation: **2 vCPU / 4 GB / 20 GB SSD at about Rp 36,500/month** is the
best budget fit. It is close to the 30k target and has enough RAM for API,
worker, scheduler, and the small Ollama model. 20 GB disk is enough if the image
is built in CI or another machine and pulled, not built repeatedly on the VPS.

Provider clarification on 2026-12-01:

- The base plan advertises a public IPv4, but the configurator now separates
  **NAT** from **IP Dedicated**. Direct Caddy TLS needs IP Dedicated; do not
  assume NAT is sufficient.
- The dedicated IP add-on was quoted at **+Rp 20,000/month**. Confirm the final
  checkout total before paying.
- Provider quote for 2 vCPU / 4 GB / 20 GB **NVMe** is **Rp 42,500/month**
  (2,500 + 20,000 + 30,000 - 12,500). The SSD variant is about Rp 36,500.
- A 1-month term is available; the checkout price is final.

Decision:

- **Target: 2 vCPU / 4 GB / 20 GB SSD, Indonesia, Ubuntu 24.04, 1 month, IP
  Dedicated.** Base price is about **Rp 36,500/month**; the dedicated-IP add-on
  may bring the total to about **Rp 56,500** before tax/fees (the provider quote
  showed about **Rp 60,500**), so confirm the final checkout.
- **Only pay if the final quote is at or below Rp 50,000/month**, or if a new
  budget decision explicitly approves the overage. Otherwise keep waiting or use
  a fallback.
- **Do not buy NAT** for the direct Caddy setup. A NAT + Cloudflare Tunnel
  deployment is a fallback, not the preferred path.
- Use the domain panel to point `api.<domain>` at the VPS, then let Caddy obtain
  the Let's Encrypt certificate and reverse proxy to `api:8080` (the compose
  file binds the API to `127.0.0.1:18080`).
- If the provider's domain path blocks HTTP-01 validation, use the panel SSL or
  Caddy DNS-01; do not expose the API without TLS.
- Domain registration is separate from the VPS price. A `.my.id` domain is
  usually cheap; budget it separately from the VPS.
- The provider is new/reseller; keep Postgres on Neon, take off-box backups,
  and be ready to move the compose stack to OVH if stability disappoints.

### NAT vs dedicated IP and stock status (2026-12-01)

The VPSMurah configurator has two IP types:

- **NAT**: shared IPv4 with allocated ports; cheaper, but inbound 80/443 are not
  guaranteed. Caddy cannot complete a normal HTTP-01 challenge on standard
  ports. It would require a Cloudflare Tunnel or provider-managed proxy.
- **IP Dedicated**: full public IPv4 with all ports; required for the direct
  Caddy + custom-domain setup. The provider quoted this as a +Rp 20,000/month
  add-on, which pushes 2c/4GB/20GB SSD to roughly **Rp 56,500–60,500/month**
  before/with tax and fees, at or above the 50k ceiling.

At the time of the screenshot, VPSMurah showed **"Server Penuh - Masuk Daftar
Tunggu"** and "Pemesanan VPS baru ditutup sementara". No order can be placed
right now; the waiting list is estimated at **3–7 days**.

Decision:

- Do **not** order NAT for the direct Caddy setup.
- Join the waiting list for **IP Dedicated**, not NAT.
- Confirm the final quote before paying; stop if the total exceeds
  **Rp 50,000/month** without a new budget decision.
- Do not add Auto Backup (+Rp 10,000/month); use Neon point-in-time recovery
  plus off-box `pg_dump` backups.
- In parallel, try Oracle Always Free (Singapore, 2 OCPU / 12 GB ARM). It is
  free and has enough RAM, but A1 capacity is often unavailable.
- If an immediate paid server is required, OVHcloud VPS-1 at €4.49/month
  includes a public IPv4 but is roughly Rp 80–90k, above the 50k target.
- A NAT + Cloudflare Tunnel deployment can stay near Rp 40,500, but it adds a
  Cloudflare dependency and is a fallback, not the preferred path.

### Final checkout settings (when IP Dedicated is in stock)

| Setting | Value |
|---|---|
| Location | Indonesia (Jakarta) |
| OS | Ubuntu 24.04 LTS |
| vCPU | 2 |
| RAM | 4 GB |
| Disk | 20 GB SSD (NVMe optional) |
| Term | 1 month |
| IP type | **IP Dedicated** (not NAT) |
| Domain feature | Yes; add `api.<domain>` after purchase |
| Auto Backup add-on | No |

Caveats:

- The domain is new and the forum reports it as a Dewabiz reseller. It is a
  reasonable closed-beta/staging choice with mandatory off-box backups, not a
  proven long-term production provider.
- The site says both "1 public IPv4 per VPS" and "dedicated IP optional
  Rp 20,000/month". Confirm with support that the chosen plan includes IP
  Dedicated with inbound ports 80/443 before paying. If only NAT is included,
  either pay the dedicated add-on (only if the total stays within budget) or use
  a Cloudflare Tunnel and keep the lower price.
- Keep Postgres on Neon and take logical dumps. A VPS loss should not lose user
  data.
- 2 GB RAM at Rp 26,500 fits the 30k target but is not recommended with Ollama;
  it would require an external 768-dimensional embedding endpoint.

## 4. Monthly cost expectation

Actual: VPSMurah 2 vCPU / 4 GB / 20 GB NVMe at **Rp 55,500/month** (1 month,
purchased 2026-12-02).

| Item | Estimated cost |
|---|---:|
| VPSMurah 2c/4GB/20GB NVMe (actual) | Rp 55,500 |
| VPSMurah 2c/4GB/20GB SSD (earlier target) | ~Rp 36,500 |
| VPSMurah IP Dedicated add-on (not needed on this order) | +Rp 20,000 |
| OVHcloud VPS-1 Singapore (fallback) | ~Rp 80–90k |
| Domain (optional, annualized) | ~Rp 10–20k |
| Neon Postgres | Existing plan |
| OpenRouter usage | Pay per token; beta budget should be capped |
| Off-site backup / monitoring | Free tiers or existing Neon backups |

## 5. Purchase checklist (historical; completed 2026-12-02)

The steps below were used for the actual order recorded in section 0.

1. Join the IP Dedicated waiting list (estimated 3–7 days).
2. Confirm the final quote is at or below Rp 50,000/month.
3. Verify payment and choose Indonesia (Jakarta) as the region.
4. Select Ubuntu 24.04 LTS or Debian 12.
5. Add the SSH public key during provisioning.
6. Add a DNS `A` record for the API hostname.
7. Do not add Auto Backup; keep off-box `pg_dump` backups instead.
8. Do not open the API port publicly; bind it to `127.0.0.1` and put Caddy in
   front for TLS.
9. Keep Neon and OpenRouter credentials only in the server env file.

## 6. References

- OVHcloud VPS: <https://www.ovhcloud.com/en-sg/vps/>
- Contabo Singapore: <https://contabo.com/en-us/vps-singapore/>
- Hetzner Cloud Singapore: <https://www.hetzner.com/cloud-singapore/>
- Oracle Always Free comparison: <https://servernewshub.com/free-vps-asia-2026/>
- Cheap Singapore VPS comparison:
  <https://hostingpickers.com/blog/cheapest-vps-singapore>
- IDCloudHost pricing: <https://idcloudhost.com/pricing/>
- Rumahweb VPS: <https://www.rumahweb.com/vps-murah/>

Deployment guide: `deploy/vps/README.md`.
