package ingestion

import (
	"sync/atomic"
	"time"

	"streamview/internal/events"
	"streamview/internal/topk"
	"streamview/internal/window"
)

// Ingester is the central coordinator. It owns the event channel and fans out
// to the TopK tracker and sliding window on a single goroutine to avoid lock
// contention on the hot path.
type Ingester struct {
	ch       chan events.ClickEvent
	tracker  *topk.TopK
	win      *window.SlidingWindow
	done     chan struct{}
	dropped  atomic.Int64
	ingested atomic.Int64
}

func New(k int, windowSize, bucketSize time.Duration, bufSize int) *Ingester {
	return &Ingester{
		ch:      make(chan events.ClickEvent, bufSize),
		tracker: topk.New(k),
		win:     window.New(windowSize, bucketSize),
		done:    make(chan struct{}),
	}
}

func (ing *Ingester) Start() {
	go func() {
		for {
			select {
			case ev := <-ing.ch:
				t := time.Unix(0, ev.Timestamp)
				ing.tracker.Add(ev.URL)
				ing.win.Add(ev.URL, t)
				ing.ingested.Add(1)
			case <-ing.done:
				return
			}
		}
	}()
}

func (ing *Ingester) Stop() {
	close(ing.done)
}

// Submit enqueues an event. Returns false if the buffer is full (back-pressure).
func (ing *Ingester) Submit(ev events.ClickEvent) bool {
	select {
	case ing.ch <- ev:
		return true
	default:
		ing.dropped.Add(1)
		return false
	}
}

func (ing *Ingester) QueryTopK() []topk.URLCount {
	return ing.tracker.Query()
}

func (ing *Ingester) QueryWindow(now time.Time) map[string]int {
	return ing.win.Counts(now)
}

func (ing *Ingester) AllCounts() map[string]int {
	return ing.tracker.AllCounts()
}

// RestoreCounts seeds the tracker from a recovered snapshot.
func (ing *Ingester) RestoreCounts(counts map[string]int) {
	ing.tracker.Restore(counts)
}

func (ing *Ingester) Stats() (ingested, dropped int64) {
	return ing.ingested.Load(), ing.dropped.Load()
}
