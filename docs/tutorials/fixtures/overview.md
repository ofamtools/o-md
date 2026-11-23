---
title: Architecture Overview
owner: platform-team
status: active
tags: [architecture, onboarding, platform]
---

# Architecture Overview

Welcome to the platform engineering handbook. Start with the [Deployment Runbook](guides/deployment.md), inspect the [API Reference](guides/api-reference.md), or track launch items in the [Release Checklist](release-checklist.md).

## Service Topology

Every request flows through a single stateless edge proxy before reaching the regional worker pool:

- **Edge Gateway**: TLS termination, rate limiting, and request tracing
- **Worker Pool**: Idempotent job execution backed by append-only event logs
- **Storage Layer**: Replicated SQLite snapshots with daily object-store backups

## Quickstart Commands

Run the local verification suite before opening a pull request:

```sh
o-md docs/tutorials/fixtures
go test -race -count=1 ./...
```

Inspect service health from any development shell:

```go
resp, err := http.Get("http://127.0.0.1:8080/healthz")
if err != nil {
	log.Fatal(err)
}
defer resp.Body.Close()
```

## Open Action Items

- [ ] Document regional failover drill cadence
  > **alex** 2026-11-18: include expected RTO and RPO targets for both regions
- [ ] Add circuit-breaker metrics to the staging dashboard
- [x] Publish architecture diagram for new hires
