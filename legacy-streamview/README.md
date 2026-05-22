# streamview

A streaming materialized-view engine written in Go. Ingests clickstream events, maintains top-K URL rankings over a sliding window, and can snapshot/replay state so a restart doesn't lose everything.

Built this to get a feel for how real-time analytics systems actually work under the hood — the kind of thing that powers "trending pages" or "most visited in the last 5 minutes" features.

---

## What it does

- **High-volume ingestion** — events come in through a buffered channel; a single goroutine drains it and fans out to the trackers. No locks on the hot write path.
- **Top-K tracking** — min-heap over a full count map. Writes are O(1), queries are O(n log K). Works well when writes massively outnumber reads.
- **Sliding window** — time is split into fixed buckets (10s by default). When you query, stale buckets older than the window (5min by default) are evicted. This gives you approximate recency without a full event replay.
- **Snapshot / replay** — before shutdown, state is serialized to `snapshot.json`. On startup, it's loaded back in. Uses atomic rename so a crash mid-write doesn't corrupt the file.
- **Benchmark** — floods the ingester with synthetic events across N producer goroutines, then measures query latency and reports p50/p95/p99.

---

## Quickstart

```bash
# install Go if you haven't already (see scripts/setup.sh)
go run ./cmd/engine
```

On first run it generates 500k events across 16 goroutines, prints the top-10 URLs, and saves a snapshot. Run it again and you'll see "recovered snapshot" at the top.

Sample output:
```
=== Streaming Materialized-View Engine ===
top-K=10  window=5m0s  bucket=10s

running benchmark (500 000 events, 16 producers)…

--- Benchmark Results ---
Events ingested : 500000 across 16 producers
Wall time       : 312ms
Throughput      : 1602564 events/sec
Query p50       : 18µs
Query p95       : 42µs
Query p99       : 71µs
Query max       : 198µs
Dropped events  : 0
-------------------------
```

Numbers will vary depending on your machine. On a laptop with 8 cores, throughput typically sits around 1–2M events/sec.

---

## Project layout

```
cmd/engine/          entry point
internal/
  events/            ClickEvent type
  topk/              min-heap top-K tracker
  window/            sliding window with bucket eviction
  ingestion/         event channel + coordinator
  snapshot/          serialize/deserialize to disk
  benchmark/         load generation + latency stats
configs/             yaml config (not wired in yet, values are hardcoded for now)
docs/                approach guide for people new to Go or streaming systems
scripts/             setup.sh — installs Go
```

---

## Config

Hardcoded constants in `cmd/engine/main.go` for now:

| constant | default | what it controls |
|---|---|---|
| `topK` | 10 | how many URLs to track |
| `windowSize` | 5m | how far back the sliding window looks |
| `bucketSize` | 10s | granularity of time buckets |
| `channelBuf` | 65536 | event buffer before back-pressure kicks in |

---

## Design notes

**Why a single consumer goroutine?**
Sharing a write lock between producers would serialize writes anyway. One goroutine reading from a channel is cleaner and avoids the lock entirely. The channel itself is the synchronization point.

**Why O(n log K) queries instead of incremental heap updates?**
Incremental heap maintenance with position tracking is fiddly and error-prone. The write/read ratio in a clickstream is typically 10000:1, so paying O(n log K) on query (instead of O(log K)) costs almost nothing in practice. If queries were frequent and n were huge, I'd switch.

**Why bucket eviction instead of a sorted event log?**
A ring buffer of raw events would support exact window semantics but costs O(W) memory where W is window size × event rate. Bucket aggregation reduces that to O(window / bucket\_size) at the cost of approximate recency (events in a partial bucket are counted until the whole bucket expires). Good enough for a trending-pages use case.

---

## Running the benchmark at different scales

```bash
# edit these constants in cmd/engine/main.go then re-run:
# benchmark.Run(ing, <events>, <producers>, <query_samples>)
go run ./cmd/engine
```

Try cranking producers up to 32 or events to 2M — dropped count stays 0 until you saturate the channel buffer.

---

## TODO / known rough edges

- config.yaml isn't actually read yet (hardcoded constants are placeholders)
- no HTTP API for live queries — would add a `/topk` and `/window` endpoint
- window rehydration from snapshot isn't implemented (counts restore fine, but the per-bucket structure is lost on restart)
- no metrics export (Prometheus would be the obvious choice)
