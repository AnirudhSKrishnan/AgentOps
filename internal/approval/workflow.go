package approval

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"k8s-ai-gateway/internal/mcp"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
	StatusExpired  Status = "expired"
	StatusExecuted Status = "executed"
)

var (
	ErrNotFound     = errors.New("approval not found")
	ErrAlreadyDone  = errors.New("approval already resolved")
	ErrExpired      = errors.New("approval expired")
	ErrUnauthorized = errors.New("approver not in allowed list")
)

// Request holds a pending tool call awaiting human sign-off.
type Request struct {
	ID         string
	Call       mcp.ToolCall
	Status     Status
	ApproverID string
	Reason     string
	Approvers  []string // who is allowed to approve
	CreatedAt  time.Time
	ExpiresAt  time.Time
	ResolvedAt time.Time
}

func (r *Request) IsExpired() bool {
	return time.Now().After(r.ExpiresAt)
}

func (r *Request) CanBeApprovedBy(approverID string) bool {
	for _, a := range r.Approvers {
		if a == approverID || a == "*" {
			return true
		}
	}
	return false
}

// Store is an in-memory approval store. A production system would back this
// with a database and notify approvers via Slack/email.
type Store struct {
	mu       sync.RWMutex
	requests map[string]*Request
	ttl      time.Duration
}

func NewStore(ttl time.Duration) *Store {
	if ttl == 0 {
		ttl = 30 * time.Minute
	}
	return &Store{
		requests: make(map[string]*Request),
		ttl:      ttl,
	}
}

// Create stores a new approval request and returns it.
func (s *Store) Create(call mcp.ToolCall, approvers []string) *Request {
	req := &Request{
		ID:        fmt.Sprintf("apr-%s", call.ID),
		Call:      call,
		Status:    StatusPending,
		Approvers: approvers,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(s.ttl),
	}
	s.mu.Lock()
	s.requests[req.ID] = req
	s.mu.Unlock()
	return req
}

func (s *Store) Get(id string) (*Request, error) {
	s.mu.RLock()
	r, ok := s.requests[id]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrNotFound
	}
	return r, nil
}

// Approve transitions a pending request to approved.
func (s *Store) Approve(id, approverID string) (*Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.requests[id]
	if !ok {
		return nil, ErrNotFound
	}
	if r.Status != StatusPending {
		return nil, ErrAlreadyDone
	}
	if r.IsExpired() {
		r.Status = StatusExpired
		return nil, ErrExpired
	}
	if !r.CanBeApprovedBy(approverID) {
		return nil, ErrUnauthorized
	}

	r.Status = StatusApproved
	r.ApproverID = approverID
	r.ResolvedAt = time.Now()
	return r, nil
}

// Reject transitions a pending request to rejected.
func (s *Store) Reject(id, approverID, reason string) (*Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.requests[id]
	if !ok {
		return nil, ErrNotFound
	}
	if r.Status != StatusPending {
		return nil, ErrAlreadyDone
	}
	if !r.CanBeApprovedBy(approverID) {
		return nil, ErrUnauthorized
	}

	r.Status = StatusRejected
	r.ApproverID = approverID
	r.Reason = reason
	r.ResolvedAt = time.Now()
	return r, nil
}

// MarkExecuted records that an approved request was successfully run.
func (s *Store) MarkExecuted(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok {
		return ErrNotFound
	}
	r.Status = StatusExecuted
	return nil
}

// List returns all requests, optionally filtered by status.
func (s *Store) List(filterStatus Status) []*Request {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []*Request
	for _, r := range s.requests {
		if filterStatus == "" || r.Status == filterStatus {
			out = append(out, r)
		}
	}
	return out
}
