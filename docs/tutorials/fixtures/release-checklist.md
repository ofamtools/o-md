---
title: Release Checklist
owner: release-eng
status: draft
tags: [release, qa, checklist]
---

# Release Checklist

Coordinate final verification steps for the `v1.4.0` release. Refer to the [Deployment Runbook](guides/deployment.md) for rollout commands and the [Architecture Overview](overview.md) for service ownership.

## Verification

- [ ] Verify canary latency stays under 40ms p99 for 15 minutes
  > **sam** 2026-11-19: compare against last week's baseline dashboard
- [ ] Confirm schema migration dry-run succeeds on staging snapshot
  > **alex** 2026-11-19: double-check rollback script leaves indexes intact
- [ ] Smoke-test webhook retries after worker restart
- [x] Freeze release branch and cut release candidate tag

## Launch Sign-off

Tag and announce once all checks above are green:

```sh
git tag -s v1.4.0 -m "Release v1.4.0"
./scripts/announce-release.sh v1.4.0
```
