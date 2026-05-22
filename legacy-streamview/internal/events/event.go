package events

// ClickEvent is a single clickstream record from the ingestion pipeline.
type ClickEvent struct {
	URL       string `json:"url"`
	UserID    string `json:"user_id"`
	Timestamp int64  `json:"timestamp"` // unix nanoseconds
	SessionID string `json:"session_id,omitempty"`
}
