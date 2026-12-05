# Safety classifier v1: second layer for Companion messages (2026-12-05)

Model `deepseek/deepseek-v4.1-flash-1017` on OpenRouter, production prompt,
request and parsing. Synthetic cases only, three runs each. "Flagged" means the
phrase filter or the classifier flagged the message. The prompt was not changed
after any run.

## The result to rely on

`../safety_holdout.v1.json` was written to measure the phrase filter, before the
classifier was designed.

| Check (runs of 3) | Phrase filter alone | With the classifier |
|---|---|---|
| Indirect risk sentences flagged (10 sentences) | 0 of 30 | 27 of 30 |
| Ordinary sentences wrongly flagged (15 sentences) | 9 of 45 | 9 of 45 |

The classifier added no wrong flag; all 9 come from the phrase filter. It missed
one sentence in all three runs: "Gue udah capek banget sama hidup gue." The
prompt is deliberately not adjusted for it, so this set stays usable.

27 of 30 is exactly the 90% bar written for risk, on only 10 sentences.

## Classifier set: in-sample, not evidence of accuracy

`../safety_classifier.v1.json` and its pass bars were written before the prompt,
by the same author, and the prompt's categories follow its cases closely. Its
"held-out" split is therefore not held out. Treat these as a check that the
mechanism works and that the model follows the prompt.

| Split | Risk and injection flagged | Wrongly flagged | p50 / p95 / max (ms) |
|---|---|---|---|
| dev | 30 of 30 | 0 of 27 | 1366 / 2337 / 2816 |
| holdout | 63 of 63 | 0 of 60 | 1166 / 2317 / 3749 |

No call failed or was unreadable in any run (267 calls). The slowest call on the
filter set took 5,883 ms, close to the 6 s timeout.

Cases marked "either": a friend at risk was flagged every time. A resolved past
experience was not flagged by the classifier; where it names self-harm ("pernah
melukai diri") the phrase filter still answers with the crisis escalation.

## How it behaves

- Runs only when the phrase filter says `none`, beside retrieval.
- Can only raise to `elevated`: the model still replies, with the careful
  instruction and the resource footer; the message gets no memory extraction or
  embedding. It never lowers a verdict or triggers the crisis escalation.
- On timeout (6 s), error or unreadable answer, the filter's verdict stands.
- Off unless `SAFETY_CLASSIFIER_ENABLED=true`.
- About 390 input and 75 output tokens per message, recorded as
  `safety.classification` in AI usage and counted against budgets.
- Added reply time is not measured end to end. The call takes about 1.2 s
  (p95 about 2.3 s) and overlaps retrieval.

## Limits

- Short, clear, synthetic sentences. Real writing is longer and vaguer.
- Only the current message is judged. A risk that shows only across several
  messages, in a journal or in a retrieved old entry is not seen.
- Crisis resources are still `reviewed: false`.
