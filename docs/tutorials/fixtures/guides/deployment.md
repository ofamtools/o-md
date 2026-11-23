---
title: Deployment Runbook
owner: sre-team
status: active
tags: [ops, deployment, runbook]
---

# Deployment Runbook

Standard operating procedure for rolling out services safely. Return to the [Architecture Overview](../overview.md) or cross-check payload contracts in the [API Reference](api-reference.md).

## Pre-flight Checks

Confirm green builds and active on-call coverage before starting a rollout:

- [ ] Confirm zero P1 alerts in staging and production
  > **sre** 2026-11-17: check synthetic probe history over the last 2 hours
- [x] Verify artifact checksums match CI release manifest

## Rolling Release

Deploy to staging first, then shift 10% canary traffic in production:

```sh
./scripts/deploy.sh --env staging --verify
./scripts/deploy.sh --env prod --canary 10 --watch
```

## Rollback Procedure

Revert immediately if error rates exceed 0.5% over any 2-minute window:

```sh
./scripts/deploy.sh --env prod --rollback --previous
```
