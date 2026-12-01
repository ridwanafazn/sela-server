# VPS Hosting Decision

Date: 2026-12-01
Status: Recommendation only. No provider purchased.
Scope: hosted staging for the free closed beta.

## 1. Requirements

- Singapore region for Indonesian latency.
- 2 vCPU minimum; 4 GB RAM recommended.
- 40 GB disk minimum for Docker images, logs, and the Ollama model.
- Docker Engine + Compose.
- Postgres stays on Neon; no database server is needed on the VPS.
- Text generation stays on OpenRouter.
- Embeddings stay on `nomic-embed-text` at 768 dimensions, either on the same
  VPS through Ollama or on a separate embedding host.
- Public HTTPS endpoint for the mobile APK.

## 2. Price shortlist (checked 2026-12-01)

Prices exclude VAT and change frequently. Confirm the final checkout price and
stock before paying.

| Provider / plan | Spec | Singapore price | Notes |
|---|---|---:|---|
| Oracle Cloud Always Free (Ampere A1) | 2 OCPU, 12 GB RAM, ARM | $0 | Free forever in the chosen home region; capacity is often unavailable and idle instances may be reclaimed |
| OVHcloud VPS-1 2027 | 2 vCPU, 4 GB RAM, 40 GB NVMe | €4.49/mo (~Rp 80–90k) | In stock in Singapore on 2026-11-30; 500 GB traffic; daily backup included; no setup fee |
| Contabo Cloud VPS 4 | 4 vCPU, 8 GB RAM, 100 GB SSD | ~€8.00/mo plus ~€2 setup (~Rp 145k) | More RAM; slower CPU/disk in many tests; Singapore location fee applies |
| Hetzner CX23 | 2 vCPU, 4 GB RAM, 40 GB NVMe | €5.49/mo + IPv4 | Good value, but Singapore stock is limited |
| UpCloud Starter | 1 vCPU, 1 GB RAM, 10 GB | €3.00/mo | Too small for API + worker + scheduler + Ollama |
| IDCloudHost Cloud VPS | 2 vCPU, 2 GB RAM, 20 GB NVMe | Rp 87.000/mo | Local QRIS/e-wallet payment; 2 GB is tight with Ollama |
| Rumahweb VPS L | 2 vCPU, 4 GB RAM, 80 GB | Rp 245.000/mo (promo may apply) | Local payment and support; higher monthly cost |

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

## 4. Monthly cost expectation

| Item | Estimated cost |
|---|---:|
| OVHcloud VPS-1 Singapore | ~Rp 80–90k |
| Domain (optional, annualized) | ~Rp 10–20k |
| Neon Postgres | Existing plan |
| OpenRouter usage | Pay per token; beta budget should be capped |
| Off-site backup / monitoring | Free tiers or existing Neon backups |

## 5. Purchase checklist

1. Create the account and verify payment.
2. Choose Singapore as the region.
3. Select Ubuntu 24.04 LTS or Debian 12.
4. Add the SSH public key during provisioning.
5. Add a DNS `A` record for the API hostname.
6. Enable provider backups if included.
7. Do not open the API port publicly; bind it to `127.0.0.1` and put Caddy in
   front for TLS.
8. Keep Neon and OpenRouter credentials only in the server env file.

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
