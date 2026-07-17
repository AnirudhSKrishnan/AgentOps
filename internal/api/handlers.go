package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"k8s-ai-gateway/internal/approval"
	"k8s-ai-gateway/internal/audit"
	"k8s-ai-gateway/internal/deploy"
	"k8s-ai-gateway/internal/mcp"
	"k8s-ai-gateway/internal/policy"
	"k8s-ai-gateway/internal/tracing"
)

var tracer = tracing.Tracer("api")

// Handler wires the HTTP routes to the core services.
type Handler struct {
	policy    *policy.Engine
	approvals *approval.Store
	audit     *audit.Logger
	deploy    *deploy.Controller
}

func New(p *policy.Engine, a *approval.Store, al *audit.Logger, d *deploy.Controller) *Handler {
	return &Handler{policy: p, approvals: a, audit: al, deploy: d}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/v1/health", h.health)
	mux.HandleFunc("/v1/tools/invoke", h.invokeToolRouter)
	mux.HandleFunc("/v1/approvals", h.listApprovals)
	mux.HandleFunc("/v1/approvals/", h.approvalActionRouter)
}

// --- health ---

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "time": time.Now().UTC().Format(time.RFC3339)})
}

// --- tool invocation ---

func (h *Handler) invokeToolRouter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	h.invokeTool(w, r)
}

func (h *Handler) invokeTool(w http.ResponseWriter, r *http.Request) {
	ctx, span := tracer.Start(r.Context(), "invoke_tool")
	defer span.End()

	var call mcp.ToolCall
	if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if call.ID == "" {
		call.ID = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	call.Timestamp = time.Now()

	span.SetAttributes(
		attribute.String("tool", call.Tool),
		attribute.String("caller", call.CallerID),
		attribute.String("call_id", call.ID),
	)

	h.audit.ToolRequest(ctx, call.CallerID, call.ID, call.Tool)

	// policy check
	decision := h.policy.Evaluate(call.CallerID, call.CallerGroup, call.Tool)
	h.audit.PolicyDecision(ctx, call.CallerID, call.ID, call.Tool, decisionLabel(decision))

	if !decision.Allow {
		span.SetStatus(codes.Error, "denied")
		h.audit.Failed(ctx, call.CallerID, call.ID, call.Tool, "policy denied", 0)
		writeError(w, http.StatusForbidden,
			fmt.Sprintf("denied by policy rule %q", decision.MatchedRule))
		return
	}

	// approval gate
	if decision.RequireApproval {
		req := h.approvals.Create(call, decision.Approvers)
		h.audit.ApprovalSent(ctx, call.CallerID, call.ID, req.ID, call.Tool)
		span.SetAttributes(attribute.String("approval_id", req.ID))

		writeJSON(w, http.StatusAccepted, map[string]interface{}{
			"status":      "pending_approval",
			"approval_id": req.ID,
			"expires_at":  req.ExpiresAt,
			"message":     "tool call queued — awaiting approval from " + strings.Join(decision.Approvers, ", "),
		})
		return
	}

	// execute immediately
	result, execErr := h.executeTool(ctx, call)
	if execErr != nil {
		span.SetStatus(codes.Error, execErr.Error())
		h.audit.Failed(ctx, call.CallerID, call.ID, call.Tool, execErr.Error(), result.DurationMs)
		writeError(w, http.StatusInternalServerError, execErr.Error())
		return
	}

	h.audit.Executed(ctx, call.CallerID, call.ID, call.Tool, result.DurationMs)
	writeJSON(w, http.StatusOK, mcp.ToolResult{
		CallID:     call.ID,
		Tool:       call.Tool,
		Output:     result.Output,
		DurationMs: result.DurationMs,
	})
}

// --- approvals ---

func (h *Handler) listApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	status := approval.Status(r.URL.Query().Get("status"))
	writeJSON(w, http.StatusOK, h.approvals.List(status))
}

// /v1/approvals/{id}/approve  or  /v1/approvals/{id}/reject
func (h *Handler) approvalActionRouter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	// expected: v1 approvals <id> <action>
	if len(parts) != 4 {
		writeError(w, http.StatusNotFound, "path: /v1/approvals/{id}/approve|reject")
		return
	}
	id, action := parts[2], parts[3]

	switch action {
	case "approve":
		h.approveAction(w, r, id)
	case "reject":
		h.rejectAction(w, r, id)
	default:
		writeError(w, http.StatusNotFound, "unknown action: "+action)
	}
}

func (h *Handler) approveAction(w http.ResponseWriter, r *http.Request, id string) {
	ctx, span := tracer.Start(r.Context(), "approve")
	defer span.End()

	var body struct {
		ApproverID string `json:"approver_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	req, err := h.approvals.Approve(id, body.ApproverID)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	h.audit.Approved(ctx, body.ApproverID, req.Call.ID, id)

	// execute the approved tool call
	result, execErr := h.executeTool(ctx, req.Call)
	if execErr != nil {
		span.SetStatus(codes.Error, execErr.Error())
		h.audit.Failed(ctx, req.Call.CallerID, req.Call.ID, req.Call.Tool, execErr.Error(), result.DurationMs)
		writeError(w, http.StatusInternalServerError, execErr.Error())
		return
	}

	_ = h.approvals.MarkExecuted(id)
	h.audit.Executed(ctx, req.Call.CallerID, req.Call.ID, req.Call.Tool, result.DurationMs)

	writeJSON(w, http.StatusOK, mcp.ToolResult{
		CallID:     req.Call.ID,
		Tool:       req.Call.Tool,
		Output:     result.Output,
		DurationMs: result.DurationMs,
		ApprovalID: id,
	})
}

func (h *Handler) rejectAction(w http.ResponseWriter, r *http.Request, id string) {
	ctx, span := tracer.Start(r.Context(), "reject")
	defer span.End()

	var body struct {
		ApproverID string `json:"approver_id"`
		Reason     string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	req, err := h.approvals.Reject(id, body.ApproverID, body.Reason)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	h.audit.Rejected(ctx, body.ApproverID, req.Call.ID, id, body.Reason)
	writeJSON(w, http.StatusOK, map[string]string{"status": "rejected", "approval_id": id})
}

// --- tool execution dispatcher ---

func (h *Handler) executeTool(ctx context.Context, call mcp.ToolCall) (deploy.Result, error) {
	ctx, span := otel.Tracer("execute").Start(ctx, "execute_tool")
	defer span.End()
	span.SetAttributes(attribute.String("tool", call.Tool))

	ns, _ := call.Parameters["namespace"].(string)
	name, _ := call.Parameters["name"].(string)
	resource, _ := call.Parameters["resource"].(string)
	manifest, _ := call.Parameters["manifest"].(string)
	outputFmt, _ := call.Parameters["output"].(string)
	container, _ := call.Parameters["container"].(string)

	switch call.Tool {
	case "kubectl-get":
		return h.deploy.Get(ctx, ns, resource, name, outputFmt)
	case "kubectl-describe":
		return h.deploy.Describe(ctx, ns, resource, name)
	case "kubectl-apply":
		return h.deploy.ApplyManifest(ctx, ns, manifest)
	case "kubectl-rollout":
		return h.deploy.RolloutStatus(ctx, ns, name)
	case "kubectl-rollback", "deploy-rollback":
		return h.deploy.RollbackDeployment(ctx, ns, name)
	case "kubectl-logs":
		return h.deploy.Logs(ctx, ns, name, container, 100)
	default:
		return deploy.Result{}, fmt.Errorf("unknown tool: %s", call.Tool)
	}
}

// --- helpers ---

func decisionLabel(d policy.Decision) string {
	if !d.Allow {
		return mcp.DecisionDeny
	}
	if d.RequireApproval {
		return mcp.DecisionPendingReview
	}
	return mcp.DecisionAllow
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
