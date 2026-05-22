package topk

import (
	"container/heap"
	"sort"
	"sync"
)

// URLCount holds a URL and its accumulated click count.
type URLCount struct {
	URL   string
	Count int
}

type minHeap []URLCount

func (h minHeap) Len() int            { return len(h) }
func (h minHeap) Less(i, j int) bool  { return h[i].Count < h[j].Count }
func (h minHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x interface{}) { *h = append(*h, x.(URLCount)) }
func (h *minHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// TopK tracks the K most-clicked URLs.
// Writes are O(1), queries are O(n log K) where n is distinct URL count.
type TopK struct {
	k      int
	counts map[string]int
	mu     sync.RWMutex
}

func New(k int) *TopK {
	return &TopK{k: k, counts: make(map[string]int)}
}

func (t *TopK) Add(url string) {
	t.mu.Lock()
	t.counts[url]++
	t.mu.Unlock()
}

// Restore seeds the count map from a recovered snapshot.
func (t *TopK) Restore(counts map[string]int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for url, c := range counts {
		t.counts[url] += c
	}
}

// Query returns up to K URLs sorted by count descending.
func (t *TopK) Query() []URLCount {
	t.mu.RLock()
	defer t.mu.RUnlock()

	h := &minHeap{}
	heap.Init(h)
	for url, count := range t.counts {
		if h.Len() < t.k {
			heap.Push(h, URLCount{URL: url, Count: count})
		} else if count > (*h)[0].Count {
			heap.Pop(h)
			heap.Push(h, URLCount{URL: url, Count: count})
		}
	}

	result := make([]URLCount, h.Len())
	for i := h.Len() - 1; i >= 0; i-- {
		result[i] = heap.Pop(h).(URLCount)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Count > result[j].Count })
	return result
}

// AllCounts returns a copy of the full count map (used for snapshots).
func (t *TopK) AllCounts() map[string]int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]int, len(t.counts))
	for k, v := range t.counts {
		out[k] = v
	}
	return out
}
