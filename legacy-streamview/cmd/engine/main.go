package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"streamview/internal/benchmark"
	"streamview/internal/ingestion"
	"streamview/internal/snapshot"
)

const (
	snapshotPath = "snapshot.json"
	topK         = 10
	windowSize   = 5 * time.Minute
	bucketSize   = 10 * time.Second
	channelBuf   = 1 << 16 // 65536 buffered events
)

func main() {
	ing := ingestion.New(topK, windowSize, bucketSize, channelBuf)

	// replay from snapshot if one exists
	state, err := snapshot.Load(snapshotPath)
	if err == nil {
		ing.RestoreCounts(state.URLCounts)
		fmt.Printf("recovered snapshot: %d URLs, age %v\n",
			len(state.URLCounts), state.Age().Round(time.Second))
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "warning: could not load snapshot: %v\n", err)
	}

	ing.Start()

	// save snapshot and print stats on SIGINT / SIGTERM
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Println("\nsaving snapshot...")
		ingested, dropped := ing.Stats()
		if serr := snapshot.Save(snapshotPath, ing.AllCounts(), ingested); serr != nil {
			fmt.Fprintf(os.Stderr, "snapshot save failed: %v\n", serr)
		} else {
			fmt.Printf("snapshot saved to %s  (ingested=%d dropped=%d)\n",
				snapshotPath, ingested, dropped)
		}
		ing.Stop()
		os.Exit(0)
	}()

	fmt.Println("=== Streaming Materialized-View Engine ===")
	fmt.Printf("top-K=%d  window=%v  bucket=%v\n\n", topK, windowSize, bucketSize)

	// benchmark: 500k events, 16 producers, 2000 query samples
	fmt.Println("running benchmark (500 000 events, 16 producers)…")
	result := benchmark.Run(ing, 500_000, 16, 2000)
	result.Print()

	// show top-10 from the full tracker
	fmt.Println("\nTop-10 URLs (all-time):")
	for i, uc := range ing.QueryTopK() {
		fmt.Printf("  %2d. %-30s %d clicks\n", i+1, uc.URL, uc.Count)
	}

	// show sliding-window snapshot
	fmt.Printf("\nActive window counts (%v):\n", windowSize)
	wc := ing.QueryWindow(time.Now())
	fmt.Printf("  %d distinct URLs tracked\n", len(wc))

	// persist state before clean exit
	ingested, dropped := ing.Stats()
	if err := snapshot.Save(snapshotPath, ing.AllCounts(), ingested); err != nil {
		fmt.Fprintf(os.Stderr, "snapshot save error: %v\n", err)
	} else {
		fmt.Printf("\nsnapshot saved  (ingested=%d  dropped=%d)\n", ingested, dropped)
	}

	ing.Stop()
}
