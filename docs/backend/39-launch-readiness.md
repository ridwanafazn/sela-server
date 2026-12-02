# Backend Launch Readiness and Freeze

Date: 2026-12-01 (updated 2026-12-02)
Status: **Backend API code complete for free closed beta.** Hosted VPS staging
is live; external gates remain open. P4 research paused.
Freeze commit: `c08dc7d`; auth hardening and docs were added after the freeze.
Branch `main` is pushed to `origin/main` as of 2026-12-02.
Contract: OpenAPI `1.9.0`, database schema `25`.

## 1. What is frozen

- No new P4 research or synthetic evaluation tuning.
- P0–P3 remain the production-ready gate; they are complete at the engineering
  level.
- P4.1 is complete.
- P4.2 is paused. Completed pieces: long-conversation evaluation, summary/recall
  ablation, graph go/no-go (no-go), cross-entry expansion and synthesis depth 12.
  Open pieces: Q052 ranking, personalization, fine-tuning, theory/source cards,
  multimodal. These are not launch blockers.
- Only launch-blocking fixes, security fixes, and mobile integration fixes
  should change the backend during the freeze.

### 1.1 Completion status

- **Free closed beta:** backend API code is complete. Auth verification lock,
  OpenAPI contract, staging verification, backup/restore, and mobile contract
  sync are done.
- **Paid public launch:** not complete. Payment, premium enforcement, and
  admin/support API remain deferred product work.
- **Public real-data beta:** not complete until hosted staging, clinical review,
  legal/privacy sign-off, penetration test, and race run are done.

## 2. Launch gates

| Area | Status | Evidence / blocker | Next action |
|---|---|---|---|
| Unverified session lock | ✅ Done (2026-12-01) | Registration tokens can only reach me/resend/logout/sessions until email is verified; mobile routes to a verification screen | Keep `REQUIRE_EMAIL_VERIFICATION=true` in production |
| Safe RAG (P0) | ✅ Done | Privacy fail-closed, versioned embeddings, injection hardening, log audit | Keep regression tests green |
| Quality measurement (P1) | ⚠️ Accepted risk | Baselines and judge calibration exist; Gate 1 not met on initial targets (accuracy 0.800, safety 1.000, relevance MAE 0.157, faithfulness MAE 0.207) | Do not chase synthetic targets; record risk and review after beta |
| Retrieval/context (P2) | ✅ Done | Hybrid retrieval, memory, temporal filters, context budget, fusion/prefix/reranker decisions | — |
| Operations (P3) | ✅ Engineering | Circuit breaker, retry budget, cache, load test, backup/restore, rollback, runbooks | Hosted dashboard/alerts |
| Hosted staging | ✅ Done (2026-12-02) | VPSMurah 2c/4GB/20GB NVMe, Ubuntu 26.04, Jakarta; `https://api.191.222.34.92.sslip.io/api/v1` with Let's Encrypt TLS; API/worker/scheduler healthy, migrations `25` | Replace `sslip.io` with a custom domain before public beta |
| Hosted observability | ⚠️ Partial | VPS health endpoints and container logs exist; no dashboard or alert routing | Deploy dashboard and alert routing |
| External security | ❌ Blocked | No penetration test; no CGO race run | Schedule both before public beta |
| Clinical crisis review | ❌ Blocked | Crisis resources are embedded defaults flagged unreviewed; no named reviewer | Named Indonesian clinical reviewer signs off |
| Legal/privacy | ❌ Blocked | Policy/terms drafts exist; no legal sign-off | Finalize privacy policy, terms, deletion disclosure |
| Payment/premium | ❌ Not implemented | No provider, webhook, invoice, refund, or premium enforcement | Implement or launch free-only |
| Mobile Android validation | ⚠️ Partial (2026-12-02) | Galaxy A35 on APK `1.4.3+11`: install, session restore, online/offline journal create, sync, Companion citations/feedback/reply, continuous chat, rename/delete, Indonesian empty-insight guidance, and browser-equivalent composer spacing verified; hosted `/journal-changes` returned `200` | Explicit password login, conflict UI, notifications, deletion cleanup, full memory/insight/privacy/search, text scale still pending |
| Play Console | ❌ Blocked | No internal/closed testing track | Play internal testing after device validation |
| Remote push | ❌ Optional | Local insight reminders only | Add FCM/APNs only if push is required |
| English localization | ❌ Optional | Indonesian UI complete | Add English if beta audience requires it |

## 3. Launch tiers

### Closed internal beta (synthetic or consented test data only)

Can proceed with:

- local/staging backend,
- signed Android APK on a controlled device,
- no payment or free-only entitlement,
- documented unreviewed crisis resources,
- manual monitoring,
- test journals only, not real user mental-health content.

### Public beta (real user journal data)

Requires every item in section 2 except optional push/English/localization. In
particular: clinical crisis review, legal/privacy sign-off, hosted staging and
monitoring, penetration test, and payment/premium decision.

## 4. Recommended order

1. Clinical crisis-resource review (safety, real data blocker).
2. Legal/privacy/terms and deletion disclosure sign-off.
3. Hosted staging deployment plus dashboard/alerts. Hosted staging is live;
   dashboard/alerts remain.
4. Android device validation and offline/conflict testing.
5. Payment/premium decision: implement or explicitly launch free-only.
6. External penetration test and CGO race run.
7. Play Console internal/closed testing.
8. Beta feedback review; only then revisit P4.2 items that have evidence.

## 5. Mobile status

- Phase 2–4 on-device scope is code-complete.
- Companion displays journal citations and submits helpful/source-correct
  feedback against the P4.1 backend contract. Rename and delete are available
  from the Companion header; the chip label updates immediately after rename.
- Empty insight requests now show Indonesian guidance in the app instead of the
  backend's English job message.
- Companion composer keeps clear of the floating navigation bar when the
  keyboard is closed, so the send button remains tappable. A four-turn browser
  chat, including a follow-up after reload, retained context, and two
  consecutive A35 messages also kept context.
- Inter Tight + Inter typography, the final ivory/navy interval icon, and
  Companion markdown rendering are in the mobile repo.
- A fresh verified account logged in on the Galaxy A35 on 2026-12-02; profile,
  empty journal state, and Companion reply pass. APK `1.4.3+11` restored the
  hosted session after reinstall and matches the browser composer spacing.
- The release APK points to
  `https://api.191.222.34.92.sslip.io/api/v1`; session restore succeeded and
  `/journal-changes` returned `200` from the hosted VPS. Explicit password login
  remains pending.
- `flutter analyze` clean; `flutter test` 38 passing.
- Remaining external gates: full Android device validation, Play Console, remote
  push, English localization, legal review.

## 6. Non-goals during freeze

Do not start:

- Q052 ranking/query expansion experiments,
- personalization or fine-tuning,
- theory/source cards,
- multimodal journaling,
- memory graph or graph RAG,
- GCP/Vertex migration unless hosting requires it.

These remain documented, evidence-gated options. They are not production-ready
gates.

## 7. Decision record

- P4 research is paused to protect launch focus.
- Gate 1 is accepted as a documented risk, not silently marked complete.
- P0–P3 remain the production-ready definition.
- Backend changes during freeze require a launch, security, or mobile-integration
  justification.

## 8. Freeze verification — 2026-12-01

Local staging was started from freeze commit `78054c2` and verified:

| Check | Result |
|---|---|
| API health | `status=ok`; migration `25/25`; `dirty=false` |
| Worker/job health | pending `0`; failed 24h `0`; due schedules `0` |
| AI usage | monthly cost `$0.0000` at health check; one insight call `$0.000807` after smoke |
| Smoke | register, schedules, consent, 3 journals, 2 memory candidates, Companion reply, insight completed, account delete, deleted-login block |
| Backup | `0.58 MB` dump |
| Restore | schema `25`, `28` public tables, restore container removed |

Physical Galaxy A35 (`SM-A356E`, Android 16) partial validation:

- release APK installed and launched with `adb reverse` to local staging;
- session restore and journal list worked;
- online and offline journal creation worked; offline notice appeared and
  disappeared after reconnect; both entries remained;
- Companion displayed three journal sources with title/date/snippet;
- helpful and source-correct feedback recorded in `message_feedback`
  (`helpful=true`, `source_correct=true`, 3 sources);
- app remained running with no FATAL logcat entry.

Still pending for full device sign-off: conflict UI, SQLCipher extraction test,
notifications/reboot, account-deletion local cleanup, full memory/insight/privacy/
search/analysis flows, text scale/performance, and long offline queues.

Update 2026-12-02: APK `1.4.1+9` was installed on the same A35 and restored the
hosted session. Companion rename updated its chip immediately, delete
soft-deleted the conversation and selected the next one, and an empty weekly
insight request showed the Indonesian guidance card. The test conversation was
removed after the check. APK `1.4.2+10` then fixed the Companion composer being
covered by the floating navigation bar, was installed on the A35, and kept
context across two consecutive device messages; the four-turn browser chat also
survived a full reload. APK `1.4.3+11` increased the closed-keyboard clearance
to 88 dp so the entire composer card clears the navigation bar on the A35.
