package benchmark

import (
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"streamview/internal/events"
	"streamview/internal/ingestion"
)

// Result holds the outcome of a single benchmark run.
type Result struct {
	TotalEvents  int
	Producers    int
	Duration     time.Duration
	Throughput   float64 // events/sec
	P50Latency   time.Duration
	P95Latency   time.Duration
	P99Latency   time.Duration
	MaxLatency   time.Duration
	DroppedCount int64
}

func (r Result) Print() {
	fmt.Printf("\n--- Benchmark Results ---\n")
	fmt.Printf("Events ingested : %d across %d producers\n", r.TotalEvents, r.Producers)
	fmt.Printf("Wall time       : %v\n", r.Duration.Round(time.Millisecond))
	fmt.Printf("Throughput      : %.0f events/sec\n", r.Throughput)
	fmt.Printf("Query p50       : %v\n", r.P50Latency)
	fmt.Printf("Query p95       : %v\n", r.P95Latency)
	fmt.Printf("Query p99       : %v\n", r.P99Latency)
	fmt.Printf("Query max       : %v\n", r.MaxLatency)
	fmt.Printf("Dropped events  : %d\n", r.DroppedCount)
	fmt.Println("-------------------------")
}

var urlPool []string

func init() {
	paths := []string{
		"/home", "/about", "/products", "/contact", "/blog",
		"/login", "/signup", "/dashboard", "/settings", "/profile",
		"/docs", "/api", "/pricing", "/faq", "/terms",
	}
	for i := 0; i < 1000; i++ {
		urlPool = append(urlPool, fmt.Sprintf("/page/%d", i))
	}
	urlPool = append(urlPool, paths...)
}

// Run generates numEvents events across numProducers goroutines, then measures
// query latency over queryRuns samples.
func Run(ing *ingestion.Ingester, numEvents, numProducers, queryRuns int) Result {
	start := time.Now()
	var wg sync.WaitGroup
	eventsPerProducer := numEvents / numProducers

	for i := 0; i < numProducers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < eventsPerProducer; j++ {
				ing.Submit(events.ClickEvent{
					URL:       urlPool[rand.Intn(len(urlPool))],
					UserID:    fmt.Sprintf("u%d", rand.Intn(50000)),
					Timestamp: time.Now().UnixNano(),
				})
			}
		}()
	}
	wg.Wait()

	// drain the channel before measuring query latency
	time.Sleep(100 * time.Millisecond)

	elapsed := time.Since(start)
	ingested, dropped := ing.Stats()

	latencies := make([]time.Duration, queryRuns)
	for i := range latencies {
		t0 := time.Now()
		_ = ing.QueryTopK()
		latencies[i] = time.Since(t0)
	}

	throughput := float64(ingested) / elapsed.Seconds()

	return Result{
		TotalEvents:  numEvents,
		Producers:    numProducers,
		Duration:     elapsed,
		Throughput:   throughput,
		P50Latency:   percentile(latencies, 0.50),
		P95Latency:   percentile(latencies, 0.95),
		P99Latency:   percentile(latencies, 0.99),
		MaxLatency:   percentile(latencies, 1.00),
		DroppedCount: dropped,
	}
}

func percentile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	sorted := make([]time.Duration, len(d))
	copy(sorted, d)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}
