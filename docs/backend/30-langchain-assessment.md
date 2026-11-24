# LangChain Assessment

Date: 2026-11-24
Status: Not adopted for the production RAG path.
Decision: Keep the Go RAG core. LangChain is optional only for isolated,
time-boxed research experiments.

## 1. What LangChain is

LangChain is an open-source framework for building applications around large
language models. It provides:

- model/provider abstractions;
- prompt and output-parser helpers;
- chains and runnable pipelines;
- tools and agent loops;
- retrieval and document-loader integrations;
- memory abstractions;
- tracing/evaluation integrations through LangSmith.

It is an **orchestration layer**, not a model, vector database, or evaluation
standard. LangGraph is the related stateful graph runtime for agent workflows;
LangSmith is the related tracing/evaluation product.

## 2. Current SELA architecture

SELA already has a working RAG path:

- Go modular monolith;
- PostgreSQL + pgvector;
- custom retrieval and fusion logic;
- deterministic prompt assembly;
- privacy and consent enforcement at the application layer;
- circuit breaker, retry budget, caching, and metrics;
- custom generation and retrieval evaluation harness;
- versioned prompts and evaluation reports.

The core requirements are privacy, consent, deterministic guardrails, low
latency, and reproducibility. Those are currently enforced in Go and tested
end-to-end.

## 3. Fit assessment

| Use case | LangChain fit | Recommendation |
|---|---|---|
| Production Companion retrieval/generation | Low | Keep current Go path |
| Rapid prompt/agent prototyping | Medium | Optional isolated experiment |
| Complex multi-tool agent workflow | Medium–high | Consider LangGraph only if the need is real |
| Tracing/evaluation dashboards | Medium | LangSmith can be evaluated, but current metrics/evals already exist |
| Book/document ingestion experiments | Medium | Useful for parsing/chunking experiments, but licensing and clinical review remain the hard parts |
| Replacing privacy/consent logic | Poor | Do not route personal data through a new orchestration layer |
| Replacing the evaluation harness | Poor | Keep SELA's versioned dataset and metrics |

## 4. Why it is not recommended for production now

1. **New runtime and deployment surface.** A Python sidecar adds a second
   service, dependency set, build image, healthcheck, and failure mode.
2. **Duplicate retrieval logic.** SELA's retrieval is tuned and measured in Go.
   Reimplementing it in LangChain would create two sources of truth.
3. **Privacy and consent risk.** A framework can hide where personal context is
   assembled and sent to providers. SELA needs explicit, auditable boundaries.
4. **Determinism and testability.** The current pipeline is small enough to
   reason about. Framework abstractions can make failure attribution harder.
5. **No measured problem to solve.** The existing RAG meets the current
   evaluation needs; adding a framework without a measured gap violates the
   "measure before optimizing" rule.
6. **Evaluation maturity.** SELA already has a golden dataset, retrieval
   baselines, generation baselines, and a human-calibration packet. LangChain
   does not replace those.
7. **Clinical content is not a framework problem.** CBT, philosophy, or book
   excerpts require licensing, curation, clinical review, and a new evaluation
   rubric. LangChain does not provide any of that.

## 5. Where a limited experiment is acceptable

If there is a concrete question LangChain can answer faster, allow a
time-boxed spike under `experiments/langchain/` with these rules:

- use synthetic or explicitly consented data only;
- do not use production credentials or production databases;
- do not bypass privacy, consent, or safety checks;
- reuse the SELA evaluation dataset and metrics;
- do not add the dependency to the production module;
- record the hypothesis, success criteria, and result before starting;
- delete or archive the experiment if it does not beat the current path.

Good candidate experiments:

- comparing document loaders/chunkers on a small curated corpus;
- prototyping a stateful multi-step agent with LangGraph;
- tracing a complex chain with LangSmith to find latency/cost hotspots.

Bad candidate experiments:

- moving the Companion production endpoint to LangChain;
- letting an agent decide when to read private journals;
- using LangChain memory as the source of truth for user memory;
- ingesting copyrighted books without a license.

## 6. Decision

**No production adoption.** Keep the Go RAG core and the existing evaluation
harness. Revisit LangChain or LangGraph only if a measured workflow need
appears, such as a genuinely stateful multi-tool agent that is hard to express
and test in the current architecture.

## 7. Alternatives

- Direct provider SDK + custom Go pipeline (current).
- LangGraph for stateful agent graphs, only if needed.
- LlamaIndex for document-heavy RAG experiments, only if needed.
- Provider-native tracing/evaluation tools for narrow comparisons.

## 8. Non-goals

This assessment does not approve:

- a new Python production service;
- a new vector database;
- automatic book ingestion;
- clinical advice generation;
- replacement of the SELA evaluation dataset.

## 9. References

- `docs/backend/21-rag-architecture-and-assessment.md`
- `docs/backend/22-rag-production-readiness-roadmap.md`
- `docs/backend/29-expert-validation.md`
- `test/eval/README.md`
