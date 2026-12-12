# CLI performance

## Reproduce the measurements

On Linux or macOS, point `TAXOGO_DB` at a full TaxoGo installation with the intended active snapshot. For a comparison, use the same local directory and leave the active selection unchanged between runs. Check that the printed snapshot IDs match.

```sh
export TAXOGO_DB="$HOME/.taxogo"
go build -trimpath -o ./taxogo ./cmd/taxogo
go run ./scripts/bench -bin ./taxogo
go run ./scripts/bench -bin ./taxogo -only batch -records 100000
```

The runner uses the real CLI and never initializes or updates a database. The default comparison launches over 11,000 processes and can take several minutes. For a quick check use `-runs 3 -records 0`. Use `-only subtree` or `-only count` to isolate a query. To measure offline import separately, start in an empty directory on the same filesystem.

```sh
db=$(mktemp -d)
# macOS. On Linux use /usr/bin/time -v instead.
/usr/bin/time -l ./taxogo init --db "$db" --from /path/to/taxdump.tar.gz --json
```

### How to read the results

- The runner reads the active digest once and pins every query. Each scenario discards one warm-up. Timings include process startup, SQLite access, output encoding, reading stdout through a pipe and process exit. The startup control runs `version --json` without opening SQLite.
- p50 and p95 use nearest ranks on 100 sequential fresh processes per query. Memory is the highest child peak RSS in MiB, from the OS process accounting. The runner's input buffer is outside that measurement.
- The streaming comparison repeats projected `get 9606` to isolate process overhead. Throughput divides records by summed process durations. First-record latency ends at the first newline of the first measured process. Each batch size uses one timed stream, so its elapsed time is a single observation.
- These are warm-cache observations. The run did not evict the machine's filesystem cache. Cold reads, random-ID throughput and cross-machine comparisons need separate experiments. CI should exercise correctness without enforcing these hardware-dependent timings.

## Reference run

December 12, 2026 on an Apple M1 with 16 GiB RAM, macOS 27.0.1 arm64, local storage and Go 1.27.4. The archive digest was `sha256:41a77d7654d0dbda3305fee4452f3b610d9d49572dd44323e63ae5f825ebc4ef`. The snapshot contains 3,470,441 current taxa, 105,813 merged IDs and 343,327 deleted IDs.

The 89,356,008-byte archive imported offline in 95.24 s with a peak RSS of 443.25 MiB. The import overlapped part of an exploratory query run. All comparisons below used the same completed 1,584,934,912-byte SQLite index. Both CLI builds used `go build -trimpath`.

### Query latency

The optimized executable at `49f25bc` was 16,878,514 bytes. All four queries with [provisional targets](design.md#performance-targets) met them. Startup accounts for much of the latency of a simple lookup.

| Scenario | Arguments before pin and JSON flags | p50 ms | p95 ms | Peak MiB |
| --- | --- | ---: | ---: | ---: |
| startup | `version` | 10.75 | 11.66 | 16.59 |
| get | `get 9606 --fields taxid,name` | 10.67 | 11.13 | 17.97 |
| resolve | `resolve "Homo sapiens"` | 11.14 | 14.09 | 18.25 |
| lineage | `lineage 9606` | 11.74 | 12.14 | 18.75 |
| children | `children 9605` | 10.95 | 12.65 | 18.05 |
| fanout | `children 500585` | 11.35 | 14.06 | 18.28 |
| subtree | `descendants 40674 --count` | 43.19 | 50.59 | 22.53 |
| exact | `search Homo --exact --count` | 10.68 | 11.73 | 17.95 |
| prefix | `search a --limit 5` | 11.93 | 13.10 | 21.12 |
| offset | `search a --limit 5 --offset 10000` | 59.16 | 71.80 | 25.69 |
| count | `search a --count` | 376.50 | 510.20 | 26.83 |

### What changed

The baseline executable at `b7d2a77` was 16,862,002 bytes. Both changes apply to existing indexes without a rebuild.

| Query | Baseline p50 ms | Baseline p95 ms | Baseline peak MiB | Reduction in median latency |
| --- | ---: | ---: | ---: | ---: |
| Count 331,666 distinct TaxIDs matching prefix `a` | 746.54 | 879.92 | 27.14 | 49.6% |
| Count 18,176 descendants of 40674 | 54.41 | 57.96 | 22.94 | 20.6% |

Without a rank filter, name counts can skip the join to taxa. The normalized name index already contains the TaxIDs needed for deduplication. Unfiltered subtree counts sum stored child counts because each descendant has one parent. This keeps leaves out of the recursive queue. Depth limits constrain which parents contribute. Rank-filtered and exclusion queries still count matching rows.

For agents, first request a small page and follow the continuation when needed. An exact total for a broad prefix still requires deduplicating the entire match set. The high-fanout example returned the first 50 of 47,784 children.

### Streaming

| Mode | Rows | Elapsed | Rows/s | First record ms | Peak MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Individual JSON processes | 10,000 | ~103.3 s | 96.8 | 9.49 | 18.20 |
| One JSONL batch | 10,000 | 318.00 ms | 31,446.8 | 10.41 | 23.31 |
| One JSONL batch | 100,000 | 2,692.66 ms | 37,137.9 | 11.12 | 25.06 |

For this repeated TaxID, a single batch delivered about 325 times the throughput of individual invocations with similar time to first record. Increasing the stream tenfold added 1.75 MiB to observed peak RSS. Use `get --stdin --fields taxid,name --jsonl` for multiple lookups and inspect each line for errors.

## Explorer interaction timings

On the same reference snapshot, the embedded explorer in headless Chrome 159.0.8154.58 with reduced motion took 32.9 ms median and 33.6 ms p95 to expand Homo under Homininae. A submitted name prefix search for `a` took 33.3 ms median and 33.5 ms p95 for the first 20 matches.

From `web/`, run `node tests/bench.mjs 'URL'` with Chrome and the locked npm dependencies installed. Supply the entire readiness URL from `taxogo serve`. The runner sets the local focus to 207598, discards one warmup per scenario and measures 100 sequential interactions per scenario. Each sample starts at the click and ends one animation frame after the target is observed. These observations include rendering cadence and warm local reads. They do not measure startup, cold storage or physical display latency.

The session made 205 data requests including initial metadata, lineage, children and both warmups, with 400,148 bytes of encoded response bodies. The entry page did not request a subtree count or whole snapshot. Timings are descriptive, outside CI gates.
