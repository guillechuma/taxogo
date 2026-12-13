# TaxoGo design

**Status — proposed.** The [CLI contract](cli.md) is the external specification. This document records implementation choices, tradeoffs and the evidence needed to revisit them.

## Success criteria

An agent starting with only the executable can discover the available commands, decide whether data is installed, resolve a name, walk to a parent and enumerate its children without parsing prose. The same sequence with a pinned snapshot and contract produces the same records in the same order. No query needs a network connection or a resident process.

The first release targets one local machine and one NCBI classification per query. Live remote enrichment, sequence data, cross-database reconciliation, arbitrary query languages, a public Go SDK and hosted services are outside the initial scope. Avoid adding an abstraction until a second concrete use or a test requires it.

## Dependency boundaries

```text
cmd/taxogo              process setup, context, exit status
    └── internal/cli    command descriptors, parsing, execution
          ├── output    text, JSON, JSONL, TSV
          ├── taxonomy  identity, matching, traversal, projections
          ├── storage   read-only SQLite access and snapshot selection
          └── importer  archive validation, parsing, index construction
```

All four packages under the CLI are siblings under `internal/`. The diagram shows composition. Dependency direction is inward toward taxonomy types. Only the composition layer chooses concrete implementations.

- Keep `main` thin. Pass arguments, context and streams into a testable runner. Only `main` calls `os.Exit`. Close resources before exit.
- Use Cobra for command parsing and help. Generate flags and discovery from typed descriptors. Silence framework error printing and render failures once. Use explicit command constructors, no mutable package-level command state.
- Keep taxonomy values free of SQL, Cobra, HTTP and output tags. Define narrow read interfaces at the consumer, such as ID lookup, ordered child lookup and name matching. Pass context to each potentially blocking operation. Use concrete structs for simple records.
- Storage implements those reads. Push indexed filtering, ordering and limits into SQL where appropriate. Bind all values. Translate field selections through a closed registry of known expressions. Never interpolate caller-supplied SQL identifiers.
- Output maps domain results to versioned wire records. Keep projection explicit so zero, false, null and omitted fields remain distinct. Centralize domain error mapping. Wrap underlying errors for diagnosis and test with Go error matching.
- The importer owns all index writes. Queries use a read-only handle bound to a single snapshot. The explorer calls the same taxonomy and storage primitives with a long-lived index.

## Core operations

Start with a small vocabulary. Every operation takes a context and a snapshot-bound reader. Distinguish the requested ID from the resolved ID throughout.

| Operation | Invariant |
| --- | --- |
| Lookup ID state | Exactly one of current, merged, deleted or unknown. A storage error is a separate failure. |
| Load node | Return one current node with its direct parent. A nil parent denotes the unique root. |
| Match names | Use one normalization and filtering policy for search and resolution. A distinct ID can appear once per result. |
| Walk ancestors | Follow parents iteratively, detect cycles and missing links, then reverse for root-first presentation. |
| List children | Read ordered immediate edges, including zero edges. |
| Project records | Compute only requested derived properties. Retain the identity and page metadata separately. |

Resolve redirects once at the query boundary. For example, `children OLD` traverses the canonical parent and attaches the original redirect to the page. A stored broken parent is index corruption, never an unknown user ID. Return `INDEX_CORRUPT` (exit 4) and recommend rebuilding.

For LCA, compare root-first chains until they diverge. For a path, reverse the first suffix, include the shared ancestor once, then append the second suffix. Distance equals the sum of endpoint depths minus twice the ancestor depth. Compute ranked lineage as a view over the raw chain. Preserve repeated ranks and missing levels without manufacturing ancestors.

### Multi-taxon selections

`taxonomy.Select` resolves a nonempty sequence of parsed IDs through one snapshot-bound reader. It keeps two views. The input sequence records every requested ID and its index in the distinct taxa slice. The taxa slice contains each current ID once, in first-occurrence order. Selection retains explicitly requested ancestors. Neither rank nor spelling contributes to identity.

For the synthetic IDs `101 9605 9606 100 101`, the distinct taxa are `9606 9605`. The input indexes are `0 1 0 0 0`. Redirects refer to one-based positions 1, 4 and 5. Pairwise queries use input positions to preserve direction and identical endpoints. Common ancestry validates one lineage per distinct taxon, even if several operands resolve to one ID. The CLI still requires two or more operands for `lca`.

The selection caches lookups for the duration of one call. Storage reads are bounded by the number of distinct requested IDs, and memory is linear in input size. A failed lookup returns its position and cause with no partial selection. Cancellation stops the operation. Callers must use the same snapshot reader for subsequent ancestry operations.

## Source and indexing

Use the standard [NCBI taxdump archive](https://ftp.ncbi.nlm.nih.gov/pub/taxonomy/taxdump.tar.gz). Treat the archive's accompanying format documentation as the parser reference. The first release requires these members.

| Member | Stored information |
| --- | --- |
| `nodes.dmp` | ID, parent, rank and source fields needed for later division and genetic code support |
| `names.dmp` | ID, name text, unique name and name class, including the scientific name |
| `merged.dmp` | Previous ID and replacement ID |
| `delnodes.dmp` | Deleted IDs |

Parse the dump delimiters explicitly, including the record terminator. A bare pipe is insufficient. Preserve source spellings and empty columns. Accept LF and CRLF. Report malformed input by member and line. Do not silently drop malformed rows or truncate long names.

### Proposed SQLite layout

| Table | Keys and access paths |
| --- | --- |
| `taxa` | Integer primary key `taxid`, nullable `parent`, `name`, `rank`, `depth`, `child_count`. Index `(parent, taxid)`. |
| `names` | `taxid`, `spelling`, `unique_name`, `class`, `normalized`. Index `(normalized, taxid)` with binary collation and a second index on `taxid`. |
| `merged` | Primary key `old_id`, direct replacement and flattened current ID. |
| `deleted` | Primary key `taxid`. |
| `metadata` | Archive digest, source, UTC import time, format version, normalization version, counts and importer version. |

Prefer SQLite initially for indexed reads, transactions and portable distribution. Start with a pure-Go driver to simplify cross-compilation. Validate binary size, startup and import cost before locking in the driver. Benchmark compact read-only indexes if the measured cost warrants a second design. Avoid a daemon, an in-memory copy of the full tree or a transitive closure table.

Use a binary prefix range over normalized text. Treat user punctuation literally. Test percent, underscore and non-ASCII inputs. Storage must implement the [specified tie-breaks](cli.md#name-matching) before limiting results. Order exact candidates before scanning prefixes. A small output limit alone does not bound the cost of sorting common prefixes. Inspect query plans on a real dump. Defer FTS and fuzzy indexes until their semantics and cost are justified.

Compute depths and direct child counts during import. Leave descendant and rank aggregates on demand until profiling supports materialization. Later metadata fields should distinguish raw division and genetic code values from effective inherited values. Record inheritance flags and source ancestors. Provide names as a separate collection so a normal lookup stays small.

### Minimal connecting trees

`Selection.ConnectingTree` groups distinct selected taxa by absolute depth and walks the deepest active paths upward one generation at a time. Paths merge when they reach the same parent, including a parent already selected. The last active node is the lowest common ancestor. Validate its ancestry once without adding those ancestors to the result. This requires only parent lookups and never scans unrelated descendants.

Keep immediate edges and selection flags, compute levels relative to the result root and sort siblings by numeric TaxID. Input order and duplicates affect provenance only. The node budget applies to the union of paths. Exceeding it fails the whole request because truncation could drop a selection.

### Deterministic simplification

After building the complete connection, `Tree.Simplify` copies visible nodes in their existing branch order and collects unselected single-child runs on the incoming edge of the next retained node. The root, selected ancestors and splits remain visible. Repeating the operation leaves the view unchanged. Work and memory are linear in the bounded connection size, with no additional database reads.

Keep the original taxon parent and absolute depth intact. Use `ViewParent` and relative level for the displayed topology. Inserting the stored path before each visible node in preorder recovers the full traversal, including every immediate classification edge.

### Bounded trees

The domain builder reads indexed direct children breadth first and caps each request at the remaining node budget. The storage adapter reuses the direct-child page query with one lookahead row. No SQL recursion or full sibling scan is needed. The builder checks parent IDs, depth, sibling order, duplicate IDs and requested row counts. It retains at most 1,000 nodes, with at most 64 edges on a path. Stored child counts distinguish a genuine leaf from a cutoff without another query. Terminal and Newick renderers use the same child lists as the preorder iterator for machine output.

### Tree export consistency

All bundle entries come from a single materialized tree and snapshot. JSON and TSV share one full projection. The Newick forms use the same traversal, and the portable label formatter also supplies the table join key. ZIP entries have fixed names, order and timestamps and use stored bytes so compressor changes cannot alter the output. Stream the archive to stdout without temporary files or a second database read.

### Sampling and subtree summaries

For `pcg-taxid-v1`, initialize Go’s `math/rand/v2` PCG with the input seed and zero. Draw one zero-based ordinal with `Int64N` over the eligible population ordered by numeric TaxID. This gives each current record equal weight even when identifiers are sparse.

New indexes store one checkpoint per 1,024 records for the whole population and each raw rank. Each checkpoint stores the starting ordinal and TaxID, block size, leaf count and maximum depth. A draw seeks to the nearest preceding checkpoint and skips at most 1,023 records. Root statistics aggregate the per-rank blocks. Other subtrees use a recursive query. The checkpoint table and rank index are optional format-1 accelerators. Older snapshots compute the same values directly.

## Import and snapshot lifecycle

1. **Select input.** Only explicit initialization or an update may download. Check NCBI’s MD5 for transfer errors before import. Use HTTPS with cancellation, finite timeouts and size limits. A local archive works offline. Hash the exact compressed bytes with SHA-256. A digest identifies the input and does not authenticate its publisher.
2. **Stage privately.** Use a single writer lock per database directory. Build in a unique sibling staging directory on the same filesystem. Enforce compressed, expanded, member and record size limits. Read only allowlisted regular files. Reject duplicate required members, links and unsafe paths. Never extract using arbitrary archive paths.
3. **Load.** Stream rows using prepared statements and transactions into staging tables. Do not depend on member order. Create secondary indexes after bulk loading. Resolve the scientific spelling and normalize the root self-parent to null.
4. **Validate.** Require one root, one scientific name per current ID, valid name references, disjoint ID states and a connected acyclic tree. Validate redirect chains and flatten them. Fail explicitly on cycles or missing targets. Test these assumptions against a real archive before release. If a valid source violates one, document the case and update the contract.
5. **Finalize.** Compute derived fields, compare counts, check foreign keys and run SQLite integrity checks. Close the database with no pending journal dependencies. Store the archive digest and format in SQLite metadata. Write the closed index’s SHA-256 digest to `index.sqlite.sha256`. New files set SQLite user_version to 1 so a missing digest is an error. Flush completed files before publication.
6. **Publish.** Use a content-addressed snapshot directory and a small active manifest. Atomically replace the active manifest only after installing the complete index. Sync directory changes where supported. Reuse an already validated compatible index. Failures before the pointer rename leave the prior selection intact. A directory sync error after the rename may leave the new snapshot active. Inspect `db info` before retrying.
7. **Read.** Resolve the active pointer once or select the requested digest directly. Verify metadata compatibility before querying. Never silently migrate, switch datasets mid-stream or delete a pinned snapshot. Future cleanup must be explicit and account for active readers.

Store indexes under `snapshots/<hex digest>/<index version>/`. The digest refers to the source archive, independent of the index encoding. Different compression can produce different IDs for equivalent rows. Reproduction requires the same archive, matching contract behavior and compatible normalization. Record the binary version alongside machine results when exact replay matters.

## Validation strategy

Use synthetic dumps built from a small readable fixture. Include a self-parenting root, an unranked intermediate node, two branches, a leaf, repeated ranks, common names shared by two IDs, multiple synonyms on one ID, a redirect chain and a deleted ID. Shuffle file and row order to prove deterministic results. Keep full NCBI archives out of Git and ordinary test runs.

| Layer | Tests required |
| --- | --- |
| Domain | Parent and child inverses, root behavior, depth increments, redirects, absent and deleted IDs, exact vs prefix matches, Unicode normalization and distinct-ID ambiguity. |
| Parser | Fuzz delimiters, invalid IDs, malformed UTF-8, corrupt archives and oversized rows. Assert bounded reads and useful member/line errors. |
| Storage | Compare indexed results with a simple in-memory reference over generated trees. Concatenating all pages equals the ordered full result. Check filtered counts independently. |
| CLI | Run the compiled binary against a temporary database. Assert exit status, stdout and stderr independently. Validate machine output against advertised schemas and golden examples. |
| Streaming | Exercise empty input, duplicates, mixed failures, long lines, partial final lines, cancellation, broken pipes and output before stdin closes. |
| Lifecycle | Inject failures before publication, race competing writers and query an old pin during activation. Confirm offline queries cannot download. |
| Agent workflow | Discover commands without data, import a fixture, resolve a synonym, inspect a projected lineage, page through children and recover from ambiguity without reading human text. |

### Performance targets

Compare these provisional budgets with the [full-snapshot reference measurements](performance.md). Use a full snapshot on a documented reference machine with local SSD storage. Record OS, CPU, RAM, Go version, binary size, archive digest, index size and import duration.

- Measure at least 100 fresh processes per scenario with a warm filesystem cache. Target p95 below 50 ms for projected `get`, below 100 ms for exact resolution, lineage and the first child page. Include startup and output encoding. Measure genuinely cold filesystem reads separately.
- Benchmark broad prefixes, deep offsets, exact counts and high-fanout nodes separately. Report latency and peak memory even when results are small.
- Compare 10,000 individual lookups with a single JSONL batch. Track throughput, time to first record and peak RSS. Batch memory should stay bounded as the number of input lines grows.
- Run unit, integration, race and schema tests in CI. Keep timing gates on controlled hardware. Investigate regressions against the same snapshot before changing storage.

## Delivery sequence

1. **Walking skeleton.** Implement discovery and a fixture-backed `get` through the real CLI, encoder and SQLite reader. Test null parent, projection, errors and process status.
2. **Local data.** Implement archive import, validation, snapshot selection, `init` and `db info`. Verify repeatable offline setup before adding downloads.
3. **First usable release.** Add matching, resolution, lineage, children, paging, batch input and remaining output modes. Run the complete agent workflow and record the full-dump benchmark baseline.
4. **Relationships.** Add the [relationship primitives](cli.md#relationships) incrementally, each with a descriptor, examples and regression tests.
5. **Operations and integration.** Maintain explicit updates and snapshot listing. Exercise the [agent skill](../skills/taxogo/SKILL.md) against discovery and test [release packages](releases.md) before distribution. Consider MCP only when a client needs it.
6. **Visualization.** Reuse the bounded tree primitive for terminal output and Newick export. Embed the [Svelte explorer](explorer.md) in the same binary. Bind only to loopback, serve read-only queries and load children on demand. Keep layout and rendering out of the domain package. No frontend build or browser process in the ordinary query path.
