package mcp

import "time"

// ToolCall represents an MCP-style tool invocation request from an AI agent.
type ToolCall struct {
	ID          string                 `json:"id"`
	Tool        string                 `json:"tool"`
	Parameters  map[string]interface{} `json:"parameters"`
	CallerID    string                 `json:"caller_id"`
	CallerGroup string                 `json:"caller_group,omitempty"`
	Timestamp   time.Time              `json:"timestamp"`
	TraceID     string                 `json:"trace_id,omitempty"`
}

// ToolResult is the response sent back after a tool executes.
type ToolResult struct {
	CallID     string      `json:"call_id"`
	Tool       string      `json:"tool"`
	Output     interface{} `json:"output,omitempty"`
	Error      string      `json:"error,omitempty"`
	DurationMs int64       `json:"duration_ms"`
	ApprovalID string      `json:"approval_id,omitempty"`
}

// Decision outcomes used by the policy engine and audit log.
const (
	DecisionAllow         = "allow"
	DecisionDeny          = "deny"
	DecisionPendingReview = "pending_review"
)

// KnownTools is the registry of tool names the gateway recognises.
var KnownTools = map[string]string{
	"kubectl-get":         "Read Kubernetes resources",
	"kubectl-describe":    "Describe a Kubernetes resource",
	"kubectl-apply":       "Apply a manifest to the cluster",
	"kubectl-rollout":     "Manage a deployment rollout",
	"kubectl-rollback":    "Roll back a deployment to the previous revision",
	"kubectl-delete":      "Delete a Kubernetes resource",
	"kubectl-logs":        "Stream pod logs",
	"kubectl-exec":        "Execute a command in a container",
	"deploy-promote":      "Promote an image tag to an environment",
	"deploy-rollback":     "Trigger a full environment rollback",
}
