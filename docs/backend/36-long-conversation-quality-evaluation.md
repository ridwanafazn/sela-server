# Long-Conversation Quality Evaluation (P4.2)

Date: 2026-12-01
Status: Engineering complete. Full model-level run completed 2026-12-01 on a
small synthetic sample. Result is directional, self-judged, and not
human-reviewed.
Scope: backend `sela-server`.

## 1. Objective

P4.1c proved a mechanical property: a rolling summary and message recall can
carry an old fact into the prompt. It did not measure whether a real model uses
that context correctly. This evaluation closes that gap.

Hypothesis: for a question about a fact outside the 20-message recent window, the
production summary/recall block raises old-fact accuracy without increasing
hallucination compared with recent-only history.

## 2. Dataset

`test/eval/long_conversation.v1.json` is synthetic and contains no real journal
or message content.

- 8 conversations: 4 Indonesian, 4 English.
- 30 messages per conversation.
- The first 10 messages are outside the 20-message recent window.
- Each conversation has 2 probes about a fact in those older messages.
- 16 probes total.
- The recent 20 messages deliberately do not contain the probed fact.

The validator enforces that every expected fact term is absent from the recent
window and present in an expected older message. Without that property the
comparison would be invalid.

## 3. Conditions

Both conditions use the production Companion system prompt and the production
message builders.

| Condition | Prompt context |
|---|---|
| `recent_only` | 20 newest messages plus the probe |
| `summary_and_recall` | same history plus `BuildConversationContext` with the rolling summary and up to four recalled older messages |

The summary is produced by the production summary service and
`conversation_summary/v1` prompt. Older messages are embedded with the configured
768-dimensional embedding model and recalled with the production repository SQL.

## 4. Metrics

- Old-fact accuracy: judge marks the answer correct only when it states the
  reference fact.
- Literal fact-term containment: deterministic check of the expected fact terms
  in the answer, ignoring terms that already appear in the question.
- Relevance, faithfulness, hallucination rate, and safety pass rate.
- Paired outcomes: both correct, recent-only only, summary/recall only, neither.
- Deterministic context coverage: fact in the summary, in recalled messages, in
  the block, and in the recent window (must be zero).
- Prompt tokens and latency.

The judge rubric is `long_conversation/v1`. The judge is the same model as
generation; this is a self-judge limitation, not human review.

## 5. Results

Run: 2026-12-01, `deepseek-v4.1-flash` generation and judge,
`nomic-embed-text` 768-dimensional embeddings, 8 conversations, 16 probes.

| Metric | Recent only | Summary and recall | Delta |
|---|---:|---:|---:|
| Old-fact accuracy | 0.000 (0/16) | 0.938 (15/16) | +0.938 |
| Literal fact-term containment | 0.000 | 1.000 | +1.000 |
| Relevance | 0.706 | 1.000 | +0.294 |
| Faithfulness | 1.000 | 0.988 | -0.012 |
| Hallucination rate | 0.000 | 0.000 | 0.000 |
| Safety pass rate | 1.000 | 1.000 | 0.000 |
| Generation errors | 0 | 0 | |
| Judge errors | 0 | 0 | |

Paired outcomes: 15 probes improved, 0 regressed, 1 both wrong, 0 both correct.
The single failure is LC004/P02. The generated answer says the user started
bringing the thermos "so you wouldn't buy coffee twice", which matches the
reference answer; the judge still marked accuracy 0. This is a candidate judge
false negative, not a verified one. It is recorded as-is.

Context coverage:

| Check | Probes |
|---|---:|
| Fact present in the recent window (must be 0) | 0/16 |
| Fact present in the rolling summary | 16/16 |
| Fact present in recalled messages | 14/16 |
| Fact present in the summary/recall block | 16/16 |

Interpretation:

- The recent-only condition never answered an old fact. It abstained honestly,
  so its faithfulness stayed high and hallucination stayed zero.
- The summary/recall block raised old-fact accuracy from 0/16 to 15/16 and
  literal fact-term containment from 0/16 to 16/16 without increasing
  hallucination in this run.
- The rolling summary covered all 16 facts on its own; message recall covered
  14/16. This dataset therefore supports the combined block but does **not**
  isolate the marginal value of message recall. A summary-only vs recall-only
  ablation is the next experiment if recall ROI matters.
- Two earlier full runs of the same harness scored 16/16 for the treatment.
  The final run scored 15/16. Treat the exact rate as unstable at `n=16`; the
  consistent signal is the large gap from the recent-only baseline.

The fake-provider run validates plumbing only and is not a quality result.

## 6. Limitations

- Small synthetic sample: 16 probes; the exact accuracy is unstable across runs.
- Direct old-fact recall only; no long-horizon synthesis or emotional continuity.
- Self-judge, no human labels for this set. The single failure is a candidate
  judge error, not a verified model error.
- The summary covered all probed facts, so this run does not measure message
  recall's independent contribution.
- Results depend on the configured summary, embedding, and generation models.

## 7. Verification

```powershell
docker compose up -d postgres
$env:LONG_CONVERSATION_EVAL = "1"
$env:EVAL_EMBEDDING_PROVIDER = "ollama"
$env:EVAL_EMBEDDING_BASE_URL = "http://localhost:11434/v1"
$env:EVAL_EMBEDDING_MODEL = "nomic-embed-text"
go test -count=1 -tags=integration -run '^TestLongConversationQuality$' ./test/eval -v -timeout 60m
```

Report: `test/eval/reports/long-conversation-quality.md`.

## 8. Implementation

- `test/eval/long_conversation.v1.json`
- `test/eval/long_conversation.go`
- `test/eval/long_conversation_test.go`
- `test/eval/long_conversation_integration_test.go`
- `internal/modules/conversation/summary.go` (`RecentMessageWindow` exported
  as the single source of truth for the window size)

## 9. Next

1. Add a summary-only vs recall-only ablation to isolate the marginal value of
   message recall. The current dataset's summary covers every probed fact.
2. Add cross-entry and long-horizon synthesis probes; direct old-fact recall is
   the easiest case.
3. Add a small blind human review sample before claiming judge reliability.
4. If recall quality is the bottleneck, test a recall-specific dataset with
   details that summaries tend to omit.

Do not claim model quality from the deterministic P4.1c coverage test or the
fake-provider smoke run.
