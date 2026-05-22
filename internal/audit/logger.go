package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"go.opentelemetry.io/otel/trace"
)

type EventType string

const (
	EventToolRequest  EventType = "tool_request"
	EventPolicyCheck  EventType = "policy_check"
	EventApprovalSent EventType = "approval_sent"
	EventApproved     EventType = "approved"
	EventRejected     EventType = "rejected"
	EventToolExecuted EventType = "tool_executed"
	EventToolFailed   EventType = "tool_failed"
	EventRollback     EventType = "rollback"
)

// Entry is a single audit log record. Always JSON on one line.
type Entry struct {
	Time       time.Time         `json:"time"`
	Event      EventType         `json:"event"`
	CallerID   string            `json:"caller_id"`
	Tool       string            `json:"tool"`
	CallID     string            `json:"call_id"`
	ApprovalID string            `json:"approval_id,omitempty"`
	ApproverID string            `json:"approver_id,omitempty"`
	Decision   string            `json:"decision,omitempty"`
	DurationMs int64             `json:"duration_ms,omitempty"`
	Error      string            `json:"error,omitempty"`
	TraceID    string            `json:"trace_id,omitempty"`
	SpanID     string            `json:"span_id,omitempty"`
	Extra      map[string]string `json:"extra,omitempty"`
}

// Logger writes structured audit entries. Thread-safe.
type Logger struct {
	mu  sync.Mutex
	out io.Writer
}

func New(out io.Writer) *Logger {
	if out == nil {
		out = os.Stdout
	}
	return &Logger{out: out}
}

func (l *Logger) Log(ctx context.Context, e Entry) {
	e.Time = time.Now().UTC()

	span := trace.SpanFromContext(ctx)
	if span.SpanContext().IsValid() {
		e.TraceID = span.SpanContext().TraceID().String()
		e.SpanID = span.SpanContext().SpanID().String()
	}

	data, err := json.Marshal(e)
	if err != nil {
		fmt.Fprintf(os.Stderr, "audit marshal error: %v\n", err)
		return
	}

	l.mu.Lock()
	fmt.Fprintf(l.out, "%s\n", data)
	l.mu.Unlock()
}

// Convenience wrappers

func (l *Logger) ToolRequest(ctx context.Context, callerID, callID, tool string) {
	l.Log(ctx, Entry{Event: EventToolRequest, CallerID: callerID, CallID: callID, Tool: tool})
}

func (l *Logger) PolicyDecision(ctx context.Context, callerID, callID, tool, decision string) {
	l.Log(ctx, Entry{Event: EventPolicyCheck, CallerID: callerID, CallID: callID, Tool: tool, Decision: decision})
}

func (l *Logger) ApprovalSent(ctx context.Context, callerID, callID, approvalID, tool string) {
	l.Log(ctx, Entry{Event: EventApprovalSent, CallerID: callerID, CallID: callID, ApprovalID: approvalID, Tool: tool})
}

func (l *Logger) Approved(ctx context.Context, approverID, callID, approvalID string) {
	l.Log(ctx, Entry{Event: EventApproved, ApproverID: approverID, CallID: callID, ApprovalID: approvalID})
}

func (l *Logger) Rejected(ctx context.Context, approverID, callID, approvalID, reason string) {
	l.Log(ctx, Entry{
		Event:      EventRejected,
		ApproverID: approverID,
		CallID:     callID,
		ApprovalID: approvalID,
		Error:      reason,
	})
}

func (l *Logger) Executed(ctx context.Context, callerID, callID, tool string, durationMs int64) {
	l.Log(ctx, Entry{Event: EventToolExecuted, CallerID: callerID, CallID: callID, Tool: tool, DurationMs: durationMs})
}

func (l *Logger) Failed(ctx context.Context, callerID, callID, tool, errMsg string, durationMs int64) {
	l.Log(ctx, Entry{Event: EventToolFailed, CallerID: callerID, CallID: callID, Tool: tool, Error: errMsg, DurationMs: durationMs})
}
