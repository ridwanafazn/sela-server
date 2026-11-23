# Companion Load Test

Generated: 2026-11-23T08:00:53Z

- Workers: 4
- Target QPS: 20
- Achieved QPS: 18.4
- Duration: 5s
- Requests: 92
- Error rate: 0.000
- p50: 20ms
- p95: 34ms
- p99: 41ms
- AI usage events: 92
- Estimated cost per 1,000 requests: $1.3426

The test uses the in-process API with fake LLM and fake embeddings. It measures
HTTP, auth, retrieval, generation orchestration, usage recording, persistence,
and response latency. It does not measure external provider latency.
