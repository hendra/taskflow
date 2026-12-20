# TaskFlow Threat Model (v0.1.0-rc.1)

## Assets
- Job payloads/results (may contain sensitive business data)
- API keys, worker credentials, session tokens
- Project isolation boundaries
- Job/workflow execution state

## Trust boundaries
- Public HTTP API (untrusted clients)
- Dashboard browser session (CSRF/XSS surface)
- Worker credential boundary (worker API)
- PostgreSQL/Redis infrastructure boundary

## Threats and mitigations

### Unauthorized job submission / access
- Mitigation: session auth + API key auth, project-scoped RBAC, project ID checks on every resource query.
- Tests: negative authz tests required (M10).

### Tenant isolation / IDOR
- Mitigation: all store queries scoped by `project_id`; worker credentials bound to project; no cross-project lookups.
- Residual risk: needs comprehensive negative test coverage.

### Worker impersonation / stale worker completion
- Mitigation: worker credentials hashed; lease token + fencing token validated on heartbeat/complete/fail; expired leases recovered.
- Residual risk: local in-process worker mode uses direct DB access (trusted deployment only).

### Job payload attacks
- Mitigation: JSON payloads only, max payload size, no shell/code execution, handlers registered by name.
- Residual risk: handler implementations must validate their own payload schemas.

### Distributed denial of service / resource exhaustion
- Mitigation: request body limit, max payload size, bounded poll intervals, queue pause, worker concurrency limits.
- Residual risk: API rate limiting is basic/minimal in v0.1.0-rc.1 and should be hardened.

### Secret leakage
- Mitigation: secrets not logged, API keys/worker creds shown once, password hashes use Argon2id.
- Residual risk: payloads may contain sensitive data; avoid logging payloads by default.

### Dependency / supply-chain
- Mitigation: Dependabot, CodeQL, govulncheck, pinned Actions SHAs (CI).
- Residual risk: verify action SHAs before production use.

## Not claimed
- Exactly-once execution for arbitrary external side effects.
- Safe execution of untrusted code.
- Multi-region consensus/HA control plane.
