# AgentOps Gateway — To-Do List

## Fix first (correctness / security)

### 1. Add parameter validation before tool execution
In `handlers.go`, before calling `executeTool`, validate that required parameters are present and well-formed for each tool. Examples: `kubectl-apply` needs a non-empty manifest string; `kubectl-get` needs a non-empty resource; `kubectl-logs` needs a pod name; `kubectl-rollback` needs a deployment name. Return 400 with a clear message on bad input. A `validateCall(call)` helper inside `handlers.go` is enough — no new package needed.

### 2. Add caller authentication (replace trust-the-body)
`CallerID` and `CallerGroup` are taken directly from the JSON request body — anyone who can reach the port can impersonate any user. Add real authentication. Simplest path: a static API-key-to-identity map in the policy config, checked via an `Authorization` header in middleware added to `main.go`. Longer path: mTLS (verify client cert CN → CallerID). Either way, strip `CallerID`/`CallerGroup` from the request body once the header is trusted.

### 13. Add TTL expiry background sweep to approval store
Expired approvals are only marked expired when someone tries to approve them — the map grows unbounded. Add a background goroutine in `NewStore` that sweeps the map every minute and transitions pending-but-expired requests to `StatusExpired`. Start it with `go s.sweep()` in `NewStore`; stop it via a done channel closed on server shutdown.

---

## Tests (there are currently zero test files)

### 8. Write tests for the policy engine
Test `internal/policy` — it's pure logic with no I/O. Cases to cover: default deny (no rules match), exact user match, group match, wildcard subject, last-match-wins ordering (a later deny overrides an earlier allow), `require_approval` propagation, approvers list forwarded correctly. Use `policy.NewEngine([]Rule{...})` — it's already there for this purpose.

### 9. Write tests for the approval state machine
Test `internal/approval/workflow.go`: happy-path approve → executed, reject, double-approve returns `ErrAlreadyDone`, expired TTL returns `ErrExpired`, unauthorized approver returns `ErrUnauthorized`, `List` filtering by status. Use a short TTL (1ms) to test expiry without sleeping. No mocks needed — `Store` is in-memory.

### 10. Write integration tests for the HTTP handlers
Use `httptest.NewRecorder` to test the full pipeline without a real cluster. Extract a `Deployer` interface from `deploy.Controller` and provide a fake that returns canned `Result`s. Scenarios: denied call → 403, immediate allow → 200, approval-required → 202, approve endpoint executes → result, reject → rejected status, unknown tool → 500.

---

## Missing features (designed in docs, not implemented)

### 5. Implement kubectl-exec tool (registered but not wired)
`kubectl-exec` is in the `KnownTools` registry (`mcp/types.go`) but has no case in the `executeTool` switch (`handlers.go`) and no method on the deploy `Controller`. Add `Controller.Exec(ctx, namespace, pod, container string, command []string)` in `deploy/controller.go`, then add the case in `handlers.go`. This tool should always require approval in `policy.yaml` — it's shell access into a running container.

### 11. Implement query_metrics tool (Prometheus backend)
Add a `metrics.Client` that runs a PromQL query against a Prometheus endpoint (`PROMETHEUS_URL` env var) using `prometheus/client_golang/api`. Add `QueryMetrics(ctx, query string) Result`. Wire into `executeTool` and add to `policy.yaml` as a read-only tool (no approval needed). Parameters: `query` (PromQL string), `time` (optional RFC3339).

### 12. Implement create_incident tool (PagerDuty / generic webhook)
Add an `incident.Client` that POSTs to a configurable endpoint (PagerDuty Events API v2 or a generic webhook). Parameters: `title`, `severity`, `description`, `service_id`. Wire into `executeTool` and add to `policy.yaml` requiring approval. Config via `INCIDENT_API_URL` and `INCIDENT_API_KEY` env vars.

---

## Quality of life

### 3. Add per-caller rate limiting middleware
Add a token-bucket rate limiter keyed by `CallerID`. Add it as middleware in `main.go` or as the first check in `invokeTool` after parsing the body. `golang.org/x/time/rate` provides a ready-made token bucket. Return 429 with a `Retry-After` header when the bucket is empty. Make the rate configurable via env var.

### 6. Persist approval store (replace in-memory map)
The current `approval.Store` is a plain map — a restart drops all pending approvals. Back it with a persistent store. Simplest option: SQLite via `mattn/go-sqlite3`. Production option: Redis. The `Store` interface (`Create`, `Get`, `Approve`, `Reject`, `MarkExecuted`, `List`) is cleanly defined — add a second implementation and swap it in `main.go` via env var.

### 7. Add approval notifications (Slack webhook)
Approvers currently have to poll `GET /v1/approvals?status=pending`. When an approval is created, fire a Slack webhook (or generic HTTP webhook) with the tool name, caller, parameters summary, and approve/reject URLs. Add a `Notifier` interface with a Slack implementation. Wire it into `Handler` so `invokeTool` calls `notifier.Notify(req)` after `approval.Create`. Webhook URL from `APPROVAL_WEBHOOK_URL` env var.

---

## Housekeeping (breaking change — do last)

### 4. Rename tool IDs from kubectl-* to verb API
The docs define the target surface: `deploy_service`, `rollback_release`, `get_pod_logs`, `check_health`, `query_metrics`, `create_incident`. The code still uses `kubectl-apply`, `kubectl-get`, `kubectl-logs`, etc. Must change atomically in all three places or policy checks silently mismatch:
1. `KnownTools` map in `internal/mcp/types.go`
2. `executeTool` switch in `internal/api/handlers.go`
3. Tool names in `configs/policy.yaml`

Also update the README curl examples.
