# Embeddings move to OpenRouter

Date: 2026-12-08
Status: deployed 2026-12-08 (commit `592c7a6`, model `openai/text-embedding-3-small`).
Backfilled: 34 journals, 105 memories, 24 messages, all 768 dimensions. Old
`nomic-embed-text` rows for memories and messages remain and are ignored by
retrieval; delete them once the new model is trusted.

## Why

On 2026-12-08 VPSMurah suspended `vps-ridwanafazn` (`191.222.34.92`) for
running llama.cpp (evidence: `llama-server`). The only model on the box was
Ollama `nomic-embed-text`, which runs on llama.cpp, so it is the most likely
cause. Confirm with the sweep in step 1: the email also counts *installing*, and
it raises the possibility of a compromised VPS. Nothing was deleted.

Rule from now on: no model of any kind runs on the VPS. Text generation and
embeddings both call OpenRouter.

## What changed

| Area | Change |
|---|---|
| `internal/modules/ai/openai.go` | `Embed` can send `dimensions` and `provider.data_collection=deny` |
| `internal/config/config.go` | `EMBEDDING_SEND_DIMENSIONS`, `EMBEDDING_DENY_DATA_COLLECTION` (both default `false`, so local Ollama still works) |
| `cmd/worker/main.go` | `-backfill-journals` enqueues journal embeddings only |
| `deploy/vps/compose.vps.yml` | `ollama` service and `ollama-data` volume removed |
| `deploy/vps/systemd/sela-vps.service` | no longer starts `--profile ollama` (it would bring Ollama back on every boot) |
| `deploy/vps/.env.vps.example` | OpenRouter embedding block |

`compose.staging.yml` (local laptop) still has an optional Ollama profile; that
is fine because it never runs on the VPS.

## Model choice

The schema is `vector(768)`. All five models below accept `dimensions: 768`
through OpenRouter, return 768 values, and passed a four-query Indonesian
sanity check (4/4) with `data_collection: deny`. Four queries only prove the
call works, not which model retrieves best.

| Model | USD per 1M tokens | Note |
|---|---:|---|
| `openai/text-embedding-3-small` | 0.02 | Default in the example. Cheap, stable, well documented |
| `openai/text-embedding-3-large` | 0.13 | Better quality, 6x the price |
| `qwen/qwen3-embedding-8b` | 0.01 | Strong multilingual; less predictable upstream providers |
| `qwen/qwen3-embedding-4b` | 0.02 | Middle option |
| `google/gemini-embedding-001` | 0.15 | Reached through a BYOK route on this account; do not rely on it |

Do not use the `:free` models: free tiers commonly log prompts, and this is
journal text.

Changing the model changes the vector space. Vectors are filtered by
`embedding_model`, so after the switch retrieval returns nothing for a user
until that user's vectors exist. Journal vectors are replaced in place (one set
per journal), memory and message vectors are keyed by model.

## Privacy change

Journal text used to be embedded on the VPS. Now it goes to OpenRouter and the
upstream provider. `EMBEDDING_DENY_DATA_COLLECTION=true` restricts routing to
providers that do not store or train on inputs. Update the privacy notice
before public beta: embeddings are a third-party processing step.

## Runbook (reactivate, then clean up inside 30 minutes)

Reactivation is a click by the owner in the VPSMurah panel (3 left, max 1 per
day). The detector rescans within 30 minutes, and each failed try spends one of
the 3.

1. Remove the cause and sweep for anything else llama.cpp-shaped. Do this
   before anything else:

   ```bash
   cd /opt/sela-server/deploy/vps
   docker compose -f compose.vps.yml --profile ollama down
   docker ps -a --filter ancestor=ollama/ollama -q | xargs -r docker rm -f
   docker rmi ollama/ollama:latest
   docker volume rm sela-vps_ollama-data
   systemctl disable --now ollama 2>/dev/null
   # the unit must stop starting Ollama at boot (do not rely on git here)
   sed -i 's/ --profile ollama//' /etc/systemd/system/sela-vps.service
   systemctl daemon-reload
   # sweep: all of these must print nothing
   ps aux | grep -Ei 'llama|ollama|gguf' | grep -v grep
   which ollama llama-server llama-cli
   docker ps -a; docker images
   find / -xdev \( -iname '*llama*server*' -o -iname 'libllama*' -o -iname '*.gguf' \) 2>/dev/null
   systemctl list-units --type=service | grep -Ei 'llama|ollama'
   crontab -l; ls /etc/cron.d
   ```

   Keep the other containers' data; only Ollama goes. If the sweep finds
   anything unexpected (a process or file you did not put there), treat the VPS
   as compromised: rotate the root password and every secret in `.env.vps`.

2. Get the new code onto the VPS: commit and push `sela-server`, then
   `git pull --ff-only` in `/opt/sela-server`. Build the image on the laptop
   and load it (do not build on the 20 GB disk).

3. Order matters: **new image first, then the new `.env.vps`**. The old binary
   ignores `EMBEDDING_SEND_DIMENSIONS`, so OpenRouter would return 1536
   dimensions and every embedding job would fail the dimension check. Use the
   embedding block from `.env.vps.example`. `EMBEDDING_API_KEY` may be the same
   OpenRouter key as `AI_API_KEY` (set a spend limit on it).

4. Start and check:

   ```bash
   docker compose -f compose.vps.yml up -d
   curl -fsS https://api.191.222.34.92.sslip.io/api/v1/health/ready
   ```

5. Backfill (the journal flag does not call the language model):

   ```bash
   W="docker compose -f compose.vps.yml run --rm --entrypoint /usr/local/bin/sela-worker worker"
   $W -backfill-journals && $W -backfill-memory && $W -backfill-messages
   docker compose -f compose.vps.yml logs --tail=50 worker
   ```

   Do not use `-backfill` here: it also enqueues memory extraction. That is
   keyed by content hash and prompt version, so it should not duplicate, but it
   is paid model work that is not needed for this change.

6. Check one journal row: `embedding_model` must equal `EMBEDDING_MODEL`
   exactly (for example `openai/text-embedding-3-small`).

Decide the model before step 5. Changing it later means embedding everything
again.

## Model name stored with a vector

OpenRouter answers `text-embedding-3-small` for `openai/text-embedding-3-small`.
Journal embeddings used to store the name the provider returned, while retrieval
filters on the configured name, so every new vector would have been invisible
with no error. The journal service now stores the configured name, like the
memory and message services.

## Open items

- Retrieval thresholds (`minScore = 0.25` hybrid, `minVectorScore` unset in
  production) were tuned on nomic scores. Re-run the retrieval baseline and
  threshold sweep (`test/eval`) against the new model once vectors exist.
- Set `AI_EMBEDDING_COST_PER_MILLION` to the model's price so the $20 monthly
  budget counts embeddings.
