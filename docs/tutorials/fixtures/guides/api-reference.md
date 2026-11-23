---
title: API Reference
owner: backend-team
status: active
tags: [api, http, reference]
---

# API Reference

HTTP endpoints exposed by the edge gateway. See [Architecture Overview](../overview.md) for topology context and [Deployment Runbook](deployment.md) for rollout verification.

## Authentication

Pass a scoped bearer token on every request:

```sh
curl -fsS -H "Authorization: Bearer $API_TOKEN" \
  https://api.example.internal/v1/status
```

## Endpoints

- `GET /v1/status` — returns cluster health, active version, and region
- `POST /v1/jobs` — enqueues an idempotent background job with a caller key
- `GET /v1/jobs/{id}` — polls execution status and structured output

## Rate Limits

Default quotas enforce 600 requests per minute per token with burst allowance up to 120 requests.

- [ ] Publish updated 429 retry-after examples for SDK clients
