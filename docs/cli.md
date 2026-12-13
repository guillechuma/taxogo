# CLI contract

Proposed contract v1. This document specifies observable behavior for implementers and callers. Examples use abbreviated snapshot digests.

Use `commands --json` to discover the implemented commands and formats. Run `schema db verify --json` to inspect a nested command without opening a database.

## Database lifecycle

Only `init` and `update` may download data. The optional explorer accepts loopback connections. Both accept `--from PATH` for offline imports. A new download uses HTTPS and checks NCBI’s published MD5 before import. Size limits are 2 GiB compressed, 16 GiB expanded, 4 GiB per member and a 1 MiB scanner buffer per record.

- `init` without a source reuses the active snapshot or downloads the standard archive on first use. With a different explicit archive it fails with `SNAPSHOT_CONFLICT` (exit 4).
- `update` installs and activates the supplied or downloaded snapshot, including on an empty database. Reusing an existing digest preserves its original import time. Earlier indexes stay available.
- `db list` returns an array in ascending digest order. Each record includes `snapshot`, `active` and the snapshot info fields. The top-level snapshot is the active ID or null. An empty installation returns an empty array.
- `db use SNAPSHOT` requires the full SHA-256 ID. It checks the stored index digest before switching. For legacy files it runs full verification instead. No archive is downloaded.
- `db verify [--snapshot ID]` checks the SQLite file digest when present, SQLite integrity, foreign keys, metadata counts, root count, depth, child counts and scientific names. Success returns `{"valid":true,"index_digest":"sha256:…"}` in `data`. Legacy indexes without a stored checksum return null for `index_digest`. Corruption produces `INDEX_CORRUPT` (exit 4). Verification does not repair or change the selection.

The top-level snapshot ID hashes the original compressed bytes. The index checksum covers the generated file. `init`, `update`, `db use` and `db info` return `source` (archive basename or NCBI URL), `imported_at` (UTC RFC 3339), `index_format` (string) and integer `current_count`, `merged_count` and `deleted_count`. Concurrent writers return `DB_BUSY` (exit 5). A download or transfer checksum failure returns `DOWNLOAD_FAILED` (exit 5). Errors before activation preserve the previous selection.

## Calling convention

`taxogo <command> [arguments] [options]`. A name containing spaces is one quoted argument. Options may follow the command in any order. Use `--` before an operand that starts with a dash. No interactive prompts, implicit network access, shell evaluation or automatic reads from a pipe.

- No arguments prints help. `--help`, `version`, `commands` and `schema` work without a database. `version` reports the binary version and supported contract versions. `db info` describes the selected dataset.
- Human text is the default even when redirected. Machine modes are explicit and mutually exclusive. No colors, progress bars, logs or banners in machine output. Diagnostics go to stderr.
- A query opens one immutable snapshot for its entire lifetime. `--snapshot sha256:<64 lowercase hex digits>` pins an installed snapshot. An unknown pin fails without falling back. Omission selects the active snapshot. `--db DIR` overrides `TAXOGO_DB`, then the platform user cache directory under `taxogo`. The directory holds rebuildable indexes. Keep original archives separately for long-term reproduction.
- The grammar rejects unknown options, repeated scalar options, unsupported combinations and extra operands. Examples assume a POSIX shell. Exit codes and JSON carry the same meaning on every platform.

## First release

| Invocation | Result | Meaning |
| --- | --- | --- |
| `init [--from PATH]` | Snapshot info | Initialize the database or reuse the active snapshot. |
| `update [--from PATH]` | Snapshot info | Install and activate a snapshot, retaining previous ones. |
| `db list` | Snapshot array | List installed snapshots and the active selection. |
| `db use SNAPSHOT` | Snapshot info | Check and activate a previously installed snapshot. |
| `db verify` | Verification result | Check the selected index offline. |
| `db info` | Snapshot info | Report snapshot, source, import time in UTC, index format and counts of current, merged and deleted IDs. |
| `serve [TAXID...]` | Readiness URL | Open a branch or multi-taxon selection on a pinned loopback server. |
| `version` | Version info | Report binary and contract versions. |
| `commands` | Command descriptors | List implemented command paths, short descriptions and supported formats in path order. |
| `schema <command path>` | Descriptor | Describe one command, including nested paths such as `schema db info`. |
| `get TAXID` | One taxon | Look up one current or merged identifier. |
| `search NAME` | Page of matches | Find exact or prefix matches across indexed names. |
| `resolve NAME` | One match | Require exactly one distinct current TaxID with an exact name match. |
| `parent TAXID` | One taxon or null | Direct parent. The root returns a successful null result. |
| `lineage TAXID` | Page of taxa | Walk from root through the requested node, inclusive. |
| `children TAXID` | Page of taxa | Return immediate children only. A leaf returns an empty page. |
| `siblings TAXID` | Page of taxa | Other children of the same parent. Exclude the canonical input. The root has no siblings. |
| `descendants TAXID` | Page of taxa | All nodes below the input, excluding the input itself. |
| `subtree TAXID [TAXID...]` | Minimal connecting tree | Connect selected taxa at their lowest common ancestor. |
| `tree TAXID` | Bounded tree | Include the canonical input and render or export the selected branches. |
| `lca A B [C ...]` | One taxon | Deepest node shared by every input lineage. |
| `path A B` | Page of taxa | Inclusive path from A through the shared ancestor to B. |
| `distance A B` | Integer in `data.distance` | Parent–child edge count. |
| `contains A B` | Boolean in `data.contains` | Whether A is B or an ancestor of B. |
| `compare A B` | One comparison | Canonical endpoints, relationship, shared ancestor and distances. |
| `names TAXID` | Page of names | Original name records for one canonical taxon. |
| `validate TAXID` | ID state | Inspect the requested ID without losing its historical state. |
| `stats TAXID` | Subtree summary | Counts and height including the starting node. |
| `ranks TAXID` | Page of rank counts | Frequency of each raw rank in the inclusive subtree. |
| `random` | One taxon | Sample a current TaxID uniformly, optionally filtering by rank. |

Administrative and discovery commands support text and JSON. All query commands also support JSONL and TSV. Only `get` and `resolve` accept batch input. Only queries, `serve`, `db info` and `db verify` accept a snapshot pin. Storage options have no effect on discovery.

### Identity before traversal

TaxIDs are positive decimal integers in the range 1 through 9007199254740991, safe for exact JSON interchange. Reject signs, leading zeroes, fractions and whitespace. Names are never implicitly interpreted as IDs. Navigation accepts IDs only.

| ID state | Query behavior |
| --- | --- |
| Current | Use the record as stored. |
| Merged | Follow redirects to the current ID. For single-input commands include `redirect: {"from": OLD, "to": CURRENT}` in response metadata, even for projected records or empty pages. |
| Deleted | Fail with `DELETED_TAXID`. Never guess a replacement. |
| Absent | Fail with `UNKNOWN_TAXID` for the selected snapshot. |

The root has `parent: null`. Its source self-link is excluded from children. Preserve all intermediate nodes and rank labels including `no rank`. Depth counts edges from the root, whose depth is zero.

### Record vocabulary

| Field | Type | Meaning |
| --- | --- | --- |
| `taxid` | integer | Current canonical identifier |
| `name` | string | Scientific name, in source spelling |
| `rank` | string | Raw NCBI rank label, open vocabulary |
| `parent` | integer or null | Direct parent |
| `depth` | integer | Distance to root |
| `child_count` | integer | Direct children |
| `is_leaf` | boolean | Equivalent to zero children |
| `matched_name` | string | Source spelling of the winning name, match records only |
| `name_class` | string | Source name class of that spelling, match records only |
| `match_type` | string | `exact` or `prefix`, match records only |

Default taxon fields are `taxid,name,rank,parent`. Match defaults add the three match fields. `--fields` takes a nonempty comma-separated list of distinct field names valid for the result type. It only projects records. It never removes metadata, changes matching or changes ordering. Reject errors before opening the index. Missing optional values are explicit nulls. JSON object order has no meaning.

### Name matching

Normalize both indexed names and queries with Unicode NFC, locale-independent case folding, whitespace trimming and collapsing internal whitespace runs to one space. Preserve accents and punctuation. Reject empty normalized queries. Pin normalization dependencies to the index format.

1. Search all name classes unless restricted by `--name-class CLASS`. Apply `--rank RANK` to the current taxon before choosing matches. Both filters use exact source labels. Labels absent from the snapshot yield zero matches.
2. For `search`, include normalized exact and prefix matches by default. `--exact` disables prefixes. For `resolve`, only exact matches qualify.
3. Choose one spelling per TaxID. Sort by exact before prefix, scientific name before other classes, then normalized name, name class, original spelling and numeric TaxID. String tie-breaks use UTF-8 byte order. Return distinct taxa in this same order.
4. `resolve` with no matches fails with `NAME_NOT_FOUND`. Two or more IDs fail with `AMBIGUOUS_NAME`, even when one has a scientific-name match. Include up to five candidate IDs and names, plus `has_more`. Never use the first hit as an implicit resolution.

An agent can retry with `search NAME --exact` and inspect lineages or narrow the class and rank. Fuzzy search, if added, will require explicit opt-in and will never feed automatic resolution.

### Relationships

Every operand is a TaxID in the same snapshot. Merged inputs are resolved before comparison. Multi-input commands report each replacement in an optional top-level `redirects` array, in input order. Each entry has `position` (1-based), `from` and `to`. An invalid, deleted or unknown TaxID fails the entire command and identifies the operand in `error.details.position`.

- `lca` accepts two or more inputs, including repeated IDs. The other relationship commands take exactly two. Ancestors include the input itself.
- `path` includes the lowest common ancestor once. `--count` counts nodes before pagination, so it equals `distance + 1`. The path retains every intermediate rank. Both `path` and `lca` accept taxon field projections.
- `distance` counts edges, including edges through unranked nodes. Identical canonical inputs have distance zero. `contains` returns true for identical IDs. Both boolean outcomes exit 0. Text mode prints the bare scalar, TSV adds a column header and JSON wraps it under the command name.
- `compare` accepts `--fields`. Its default fields are `from_taxid,from_name,to_taxid,to_name,relationship,lca_taxid,lca_name,lca_rank,up,down,distance`. From A to B, `up` counts edges from A to the common ancestor and `down` counts edges from that ancestor to B. Their sum is `distance`.

The relationship describes A relative to B. It is `same` for identical canonical IDs, `ancestor` if A is strictly above B, `descendant` if A is strictly below B, `sibling` if distinct taxa share a direct parent, and `divergent` for all other pairs.

### Inspection and sampling

All five commands support field selection. The following lists give their default fields in output order.

- `names` returns `taxid,name,name_class,unique_name`. The ID is canonical. Preserve original spelling and an empty unique-name column as an empty string. Filter by exact `--name-class`. Put scientific names first, then sort by class, normalized name, spelling and unique name. Preserve each source row. `--count` counts matching name records.
- `validate` returns `taxid,status,current_taxid`. The first ID is always the requested one. Status is `current`, `merged`, `deleted` or `unknown`. The last field is the canonical ID for current and merged records and null otherwise. This command reports all four states with exit 0. Malformed IDs still fail with `INVALID_TAXID`.
- `stats` returns `taxid,name,rank,child_count,subtree_size,descendant_count,leaf_count,species_count,rank_count,height`. The subtree includes the starting taxon, so its size is one greater than the descendant count. Count leaves by absence of children and species by the exact rank label. Height is the maximum edge distance below the input, zero for a leaf.
- `ranks` returns `rank,count`, sorted by decreasing frequency then ascending raw rank label. Preserve `no rank`. The sum of counts across pages equals subtree size. `--count` returns the number of distinct rank labels.
- `random` returns the usual taxon fields. An optional exact `--rank` restricts the pool. An empty pool returns `NO_MATCH` with exit 3. Use `--seed` with an unsigned decimal 64-bit integer, including zero. The top-level `sample` object records `algorithm`, `seed` as a decimal string and the optional `rank`. Replay with the same algorithm, snapshot, seed and rank. Text and TSV write the seed and algorithm to stderr.

### Collections and budgets

`search`, `children`, `siblings`, `descendants`, `path`, `lineage`, `names` and `ranks` accept `--limit` (default 50, range 1–1000), `--offset` (default 0, nonnegative) and `--count`. Apply filters and any command-specific deduplication before pagination.

Children and siblings sort by numeric TaxID. Lineage follows ancestry from root to input. Descendants sort by increasing generation, then numeric TaxID across each whole generation. A positive `--depth N` on descendants visits at most N generations below the input. Omitted or zero means all generations. The projected `depth` field always measures distance from the root.

The `--rank` filter only controls which records are returned. It never prunes a subtree or skips a generation to find a direct child. `descendants ID --depth 1` is equivalent to `children ID`. Keep rank and depth unchanged between pages.

```json
{
  "schema_version": 1,
  "snapshot": "sha256:abc…",
  "data": [{"taxid": 9606, "name": "Homo sapiens"}],
  "page": {"limit": 1, "offset": 0, "returned": 1, "next_offset": 1}
}
```

This illustrative page assumes more matches. Fetch one extra result to detect continuation. A final or empty page has `next_offset: null`. An offset beyond the end succeeds with an empty page. To continue, reuse the snapshot ID, query and filters with the returned offset. Never assume a full page is the last page.

`--count` returns a singleton `{"count": N}` in `data` for the full filtered result, with no page. It excludes `--fields`, `--limit` and `--offset`. Exact counts can cost more than a page. No implicit total or unbounded recursive output.

### Bounded trees

`tree TAXID` returns one connected tree. `--depth` counts edges from the selected root (default 2, range 0–64). Zero selects the root alone. `--limit` caps the total nodes including the root (default 50, range 1–1,000). There is no offset, rank filter or count mode.

Allocate nodes breadth first, visiting parents in queue order and each parent's children in ascending numeric TaxID order. A partially included sibling group keeps its lowest IDs. Render the selected nodes in preorder, keeping each branch contiguous. A node budget exactly equal to the full subtree size produces a complete tree if the depth permits it.

JSON and JSONL carry a single object in `data` with canonical `root` TaxID, requested `depth` and `limit`, boolean `truncated` and a nonempty `nodes` array. The standard snapshot and optional redirect remain at the top level. `truncated` is true exactly when a returned node has omitted children. Use the same snapshot and a new root to explore a cutoff.

| Default node field | Meaning |
| --- | --- |
| `taxid` | Current TaxID |
| `parent` | Parent inside the result, null at the selected root even if it has an ancestor |
| `level` | Relative distance from the selected root, starting at zero |
| `name`, `rank` | Scientific name and raw rank |
| `child_count` | All direct children in the snapshot |
| `omitted_children` | Direct children excluded by either bound |

`--fields` projects these node fields in JSON, JSONL or TSV. TSV emits one row per node and warns on stderr for a truncated tree. Terminal text marks omissions on the affected node with `… (+N)`.

`--newick` is exclusive with the other formats and `--fields`. It emits one semicolon-terminated tree with a trailing newline. Every label, including an internal node, is single-quoted as `'scientific name|TaxID'`. Embedded apostrophes double. Split at the final pipe to recover the ID. Control characters become spaces in text and Newick. No synthetic tips or branch lengths are added. Each cutoff gets an `[omitted_children=N]` comment. The root always has a single comment containing `snapshot`, `truncated` and, if applicable, `omitted_children`. Readers may discard comments.

### Minimal connecting trees

`subtree TAXID [TAXID...]` takes 1–1,000 TaxIDs. Alternatively, `subtree --stdin` takes one TaxID per line (up to 64 KiB each, LF or CRLF, final newline optional). All lines form one selection. Any invalid, deleted or unknown TaxID fails the whole query with a one-based position. JSONL returns one envelope for the entire selection.

The root is the lowest common ancestor of the distinct current IDs. One distinct ID returns just that node. Each path includes every immediate parent up to the root, including unranked nodes. Other branches are excluded. Nodes appear in preorder with siblings sorted by ascending numeric TaxID. The node limit (`--limit`, default 1,000, range 1–1,000) includes the root. Exceeding it returns `TREE_LIMIT` (exit 2) with empty stdout. There is no depth cutoff.

JSON and JSONL include `data.root`, `data.inputs` (original IDs in order, including duplicates), `data.limit` and `data.nodes`. Top-level `redirects` record each merged ID by input position. The default node fields are `taxid,parent,level,name,rank,child_count,selected`. The root has null parent and level zero. `child_count` counts all direct children in the snapshot. `selected` is true for every canonical input, including a selected ancestor. Use `--fields` to project nodes in JSON, JSONL or TSV.

Text marks selections with `*`. Newick uses the label rules above and marks selections with `[selected=true]`, folding the marker into the snapshot comment for a selected root. The root reports `truncated=false` for the complete connection. Keep the JSON alongside Newick to preserve input order and redirects.

### Simplifying a connection

`subtree --simplify` keeps the root, selected taxa (including internal nodes) and every split. It hides unselected taxa with exactly one child in the connection, regardless of rank or how many other children exist in the snapshot. The full tree determines the node budget and branch order. Visible sibling IDs can therefore appear out of numeric order. Omit the flag for the original tree.

With simplification, `parent` points to the nearest visible ancestor and `level` counts visible edges. The default fields add `collapsed_taxids` in JSON, JSONL and TSV. This array lists the hidden ancestors on the incoming edge in order from parent toward child, excluding both endpoints. It is empty for the root and direct edges. TSV encodes it as compact JSON. Explicit `--fields` replaces the defaults. Include `taxid,parent,collapsed_taxids` to reconstruct all original edges. JSON and JSONL also set `data.simplified` to true.

For example, if the visible parent is 207598, the node is 9606 and the array is `[9605]`, the original path is 207598 → 9605 → 9606. Each non-root edge spans one more classification step than the length of its array. These counts carry no evolutionary distance information.

Text marks each collapsed edge with `… (N hidden)`. Newick includes `simplified=true` on the root and `collapsed_taxids` on each collapsed edge's child, with multiple IDs separated by `|`. Retain JSON if your Newick reader drops comments.

### Tree exports

Both `tree` and `subtree` accept `--newick --portable` for an unannotated topology. All labels, including internal taxa, use `taxid` followed by the decimal canonical ID, such as `taxid9606`. The prefix distinguishes a label from a numeric support value. There are no branch lengths. A truncated bounded tree warns on stderr. Portable Newick alone carries no cutoff, selection, hidden path or snapshot metadata.

Three additional fields are available with `--fields` in JSON, JSONL and TSV.

| Field | Meaning |
| --- | --- |
| `portable_id` | Exact label used in portable Newick |
| `direct_parent` | Immediate parent in the source snapshot, null at the taxonomy root. It can be outside the exported tree. |
| `edge_count` | Original classification steps from the displayed parent, zero at the displayed root and one for a direct edge. Sum this column to count original edges in the exported connection. |

Use `--bundle` to write a ZIP to stdout. Redirect it to a file or pipe it to a ZIP reader. The flag excludes `--fields` and all other output modes. Supply the same snapshot, ordered inputs and options to reproduce an archive with the same TaxoGo build. Reordering inputs changes the JSON provenance even when topology stays identical.

| File | Contents |
| --- | --- |
| `tree.json` | Standard success envelope with every available node field, snapshot and applicable redirects |
| `nodes.tsv` | The same nodes and fields in traversal order, with the standard TSV escaping rules |
| `tree.nwk` | Annotated Newick, identical to `--newick` |
| `portable.nwk` | Topology with portable IDs, identical to `--newick --portable` |

For example, after extracting the README example into `selection/`, check the labels in R with the optional `ape` package. Read the one-node case directly from the table because `ape` 5.8.1 misreads a bare singleton label. TaxoGo preserves the singleton without adding a synthetic root.

```r
nodes <- read.delim("selection/nodes.tsv", quote = "", comment.char = "",
                    na.strings = "\\N", colClasses = "character")
if (nrow(nodes) > 1) {
  tree <- ape::read.tree("selection/portable.nwk")
  labels <- c(tree$tip.label, tree$node.label)
  stopifnot(length(labels) == nrow(nodes), setequal(labels, nodes$portable_id))
  nodes <- nodes[match(labels, nodes$portable_id), ]
}
```

## Wire formats

**JSON** writes exactly one UTF-8 object and a newline on success. Required keys are `schema_version`, `snapshot` (null for discovery and binary version) and `data`. Singletons are objects, except that a root parent lookup returns `data: null`. Collections are arrays. Paginated collections include `page`. Redirects are optional top-level metadata. A command failure leaves stdout empty and emits a single error object on stderr when JSON mode is selected and recognizable.

**JSON Lines** writes one complete response envelope per input, including a bounded array for a collection. A positional query produces one line. This preserves empty pages and continuation metadata. Batch mode supports `get` and `resolve` in v0.1. Use `--stdin --jsonl` with no positional input. No implicit header, CSV parser or comment syntax.

- Accept one UTF-8 operand per line, LF or CRLF, including a final unterminated line. Strip only the line ending. Empty lines, invalid UTF-8 and operands over 64 KiB are item errors. Oversized lines return `INPUT_TOO_LONG` and are drained with bounded memory. Empty and invalid UTF-8 operands return `INVALID_NAME` or `INVALID_TAXID`.
- Echo the 1-based `line` number on each envelope. Keep input order and duplicates. Flush each result so a caller can consume output while feeding the next operand.
- Item errors go to stdout in place of that item's success, with `error` replacing `data`. Continue processing. Empty input succeeds with zero lines. Fatal command errors go to stderr and end the stream. Previously written lines remain valid. Check the process exit code. The descriptor at `schema get --json` or `schema resolve --json` includes the schema for each batch response under `data.stdin.line_schema`.

```jsonl
{"schema_version":1,"snapshot":"sha256:abc…","line":1,"data":{"taxid":9606}}
{"schema_version":1,"snapshot":"sha256:abc…","line":2,"error":{"code":"INVALID_TAXID","message":"Expected a positive decimal TaxID.","retryable":false}}
```

**TSV** writes a header in requested field order and one row per result. Empty collections and a root parent lookup emit only the header. Counts use a single `count` column. Use LF endings, decimal integers, lowercase booleans and `\N` for null. Escape backslash, tab, LF and CR as `\\`, `\t`, `\n` and `\r`. TSV omits envelope metadata. Warn on stderr for redirects and additional pages. Use JSON for automated pagination and provenance.

## Recovery

```json
{
  "schema_version": 1,
  "snapshot": "sha256:abc…",
  "error": {
    "code": "AMBIGUOUS_NAME",
    "message": "Multiple taxa match this name.",
    "retryable": false,
    "details": {
      "candidates": [{"taxid": 101, "name": "Example alpha"}, {"taxid": 102, "name": "Example beta"}],
      "has_more": false
    }
  }
}
```

Candidates above are synthetic. Branch on codes, never prose. `details` is optional. `retryable` means the same request might succeed after a transient failure. Changes to inputs or installed data require a deliberate caller decision.

| Exit | Meaning | Example codes |
| --- | --- | --- |
| 0 | Complete success, including empty collections | — |
| 2 | Invalid invocation or operand | `USAGE`, `INVALID_FIELD`, `INVALID_TAXID`, `INVALID_NAME`, `TREE_LIMIT`, `INPUT_TOO_LONG` |
| 3 | No unique current identity | `UNKNOWN_TAXID`, `DELETED_TAXID`, `NAME_NOT_FOUND`, `AMBIGUOUS_NAME`, `NO_MATCH` |
| 4 | Dataset unavailable or incompatible | `DB_MISSING`, `SNAPSHOT_NOT_FOUND`, `INDEX_INCOMPATIBLE`, `INVALID_DUMP` |
| 5 | Operational failure | `IO_ERROR`, `DOWNLOAD_FAILED`, `DB_BUSY` |
| 6 | Batch completed with one or more item errors, including all failed | Inspect each line |
| 1 | Unexpected internal failure | `INTERNAL` |

A fatal error takes precedence over exit 6. Interrupts cancel work promptly and return 130 for SIGINT. A broken pipe ends processing without a stack trace. No credentials, stack traces or entire input files in diagnostics.

## Discovery and evolution

One command registry drives parsing, help, projections and discovery. Each descriptor exposes `path` as a token array, `summary`, ordered `arguments`, `options` with types, defaults, bounds and exclusions, `formats`, `requires_db`, `supports_stdin`, `fields`, `default_fields`, ordering and possible error codes. Include JSON Schema 2020-12 definitions for machine success and failure envelopes. A schema describes allowed projected fields and nullability. Validate the specific requested field set separately.

The descriptors for `commands`, `schema` and `version` also include `success_schema`, `error_schema` and `error_codes`. Their success envelopes require a null snapshot. Use `taxogo schema schema --json` to validate the descriptor envelope returned for any command, then use that command’s schemas for its responses.

Binary, wire contract, snapshot and index format versions evolve independently. Additive optional metadata and new commands are allowed in v1. Consumers ignore unknown metadata and preserve unknown rank labels. Changing defaults, record types, ordering, identity semantics or exit meanings requires a new contract major. Publish migration examples before switching defaults.

## Local explorer

Run `taxogo serve [TAXID...] [--selection] [--full] [--stdin] [--db DIR] [--snapshot ID] [--port N] [--json]` against one read-only index. Only IPv4 loopback (127.0.0.1) is supported. Port 0, the default, selects an available port. An explicit port must be in 1–65535. Bind failures return `IO_ERROR`.

| Invocation | Starting view |
| --- | --- |
| `taxogo serve` | Living tree at root 1 |
| `taxogo serve 9606` | Living tree at the requested taxon |
| `taxogo serve --selection 9606` | Selection with one input |
| `taxogo serve 9606 9598` | Compact selection at the lowest common ancestor |
| `taxogo serve 9606 9598 --full` | Selection with every intermediate node |
| `taxogo serve --stdin --json < ids.txt` | One selection from the entire file |

`--selection` and `--full` each require at least one ID and imply Selection. `--stdin` takes no positional arguments. Use the same one-ID-per-line rules as [subtree](#minimal-connecting-trees) and close stdin to finish the selection. In `schema serve`, each of `--selection` and `--full` declares `min_arguments_without_stdin`. With `--stdin`, use the `stdin` descriptor for positional and line counts. All selection launches accept 1–1,000 inputs. Before binding, TaxoGo validates the complete connecting tree against the 1,000-node limit even in Compact mode. A failed launch emits no readiness line. Invalid IDs and failed lookups identify the one-based input position. `TREE_LIMIT` and `INPUT_TOO_LONG` exit 2.

### Readiness and replay

Text mode prints the local URL and a newline. JSON mode emits a single readiness envelope with the full snapshot. Read one line while the process runs. Waiting for EOF blocks until shutdown. The process opens no browser and has no JSONL or TSV mode. SIGINT cancels requests and exits with status 130.

- For a branch, `data.url`, `data.taxid` (requested) and `data.root` (canonical) retain their original meaning. A merged ID adds a top-level `redirect`.
- For a selection, `data.view` is `selection`. Both `data.taxid` and `data.root` are the canonical lowest common ancestor. `data.inputs` preserves every operand in order. `data.selected` lists distinct canonical IDs in first-occurrence order. Optional top-level `redirects` record each merged operand by position. `data.simplified` is true in Compact mode.

Pass the entire `data.url`, including its fragment, to the browser on the same machine. The URL works only while that server runs. To replay a selection launch, run `taxogo serve --selection` with the ordered `data.inputs`, the returned `--snapshot` digest and `--full` when `data.simplified` is false. Use the same database or supply `--db` explicitly. The browser's HTTP requests are private to the bundled interface. Use the CLI for programmatic queries.
