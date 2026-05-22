package window

import (
	"sync"
	"time"
)

// SlidingWindow maintains per-URL click counts over a rolling time range.
// Time is divided into fixed-size buckets; expired buckets are dropped on read.
type SlidingWindow struct {
	windowSize time.Duration
	bucketSize time.Duration
	buckets    map[int64]map[string]int // bucket epoch -> url -> count
	mu         sync.Mutex
}

func New(windowSize, bucketSize time.Duration) *SlidingWindow {
	return &SlidingWindow{
		windowSize: windowSize,
		bucketSize: bucketSize,
		buckets:    make(map[int64]map[string]int),
	}
}

func (w *SlidingWindow) bucketKey(t time.Time) int64 {
	return t.UnixNano() / int64(w.bucketSize)
}

func (w *SlidingWindow) Add(url string, t time.Time) {
	w.mu.Lock()
	key := w.bucketKey(t)
	if w.buckets[key] == nil {
		w.buckets[key] = make(map[string]int)
	}
	w.buckets[key][url]++
	w.mu.Unlock()
}

func (w *SlidingWindow) evict(now time.Time) {
	cutoff := now.Add(-w.windowSize).UnixNano() / int64(w.bucketSize)
	for key := range w.buckets {
		if key < cutoff {
			delete(w.buckets, key)
		}
	}
}

// Counts evicts stale buckets and returns aggregated URL counts within the window.
func (w *SlidingWindow) Counts(now time.Time) map[string]int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.evict(now)
	result := make(map[string]int)
	for _, bucket := range w.buckets {
		for url, count := range bucket {
			result[url] += count
		}
	}
	return result
}

// BucketCount returns the number of active (non-expired) buckets.
func (w *SlidingWindow) BucketCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.buckets)
}
