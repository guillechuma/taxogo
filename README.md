# TaxoGo

TaxoGo is a Go CLI in development for querying and navigating the NCBI Taxonomy. An agent should be able to resolve a name, follow a relationship and return just the fields it needs, all against the same local snapshot.

**Status — early prototype.** The CLI supports NCBI downloads, offline imports, snapshot management, name and TaxID queries, hierarchy navigation, taxonomic relationships, bounded and minimal connecting trees, Newick export, a local interactive explorer and command discovery. All query commands support text, JSON, JSON Lines and TSV. The included SQLite fixture has three nodes and a deliberately shortened hierarchy. Its relationships, counts and historical IDs are synthetic.

## Get started

From the repository root, build with Go 1.24.3 or later. Allow several GB of temporary space for the first import and enough disk space for each snapshot you keep.

```sh
go build -o ./taxogo ./cmd/taxogo
export TAXOGO_DB="$HOME/.taxogo"
./taxogo init --json
./taxogo db info --json
./taxogo get 9606 --fields taxid,name,rank,parent,depth,child_count --json
```

On first use, `init` downloads the [NCBI taxdump](https://ftp.ncbi.nlm.nih.gov/pub/taxonomy/taxdump.tar.gz), checks the transfer against NCBI’s published checksum and builds a read-only SQLite index. Later calls reuse the active snapshot offline. To start from an existing compressed archive, use `./taxogo init --from /path/to/taxdump.tar.gz`.

## Explore a snapshot in a browser

```sh
./taxogo serve
./taxogo serve 207598
./taxogo serve 9606 9598 10090 7955 7227
```

Run one command and open the printed URL on this computer. The first starts at the NCBI root. The second opens Homininae in the reference snapshot. The third opens **Selection** with five species connected at Bilateria. Keep the process running while exploring and stop it with Ctrl+C. The single binary includes the interface, fonts and icons. No Node installation or internet connection is needed after import.

In **Living tree**, click a name to inspect it, use + to fetch its children, or choose Focus to move into that branch. Zoom in for ranks and TaxIDs. **Radial atlas** gives a bounded overview of the same classification. **Compare** traces a path from the selected taxon to a second search result. Click the snapshot in the footer for provenance and a pinned launch command.

In **Selection**, use **Paste IDs** or **Edit IDs** to change the set. For the five-species example, switch between the compact view and all 86 nodes, reveal hidden ancestors, copy a pinned query or export a ZIP. You can also build a selection as you browse the tree and atlas.

**Copy link** reopens the current selection on the running server. **Copy launch** gives you a command pinned to the same snapshot for use after shutdown. Agents can pass `--json` to read a [readiness response](docs/cli.md#local-explorer) with the URL, requested IDs and common ancestor.

See the [explorer guide](docs/explorer.md) for paging, cutoffs, exports and automation.

## Install for agents

From this checkout, install the executable into a directory on your PATH and add the [TaxoGo skill](skills/taxogo/SKILL.md) to Codex.

```sh
mkdir -p "$HOME/.local/bin"
GOBIN="$HOME/.local/bin" go install ./cmd/taxogo
export PATH="$HOME/.local/bin:$PATH"
taxogo version --json
./scripts/install-skill.sh
```

Keep that directory on the agent’s PATH and set `TAXOGO_DB` to the same directory used during initialization. The installer writes to `$CODEX_HOME/skills/taxogo` (default `~/.codex/skills/taxogo`) and refuses to replace an existing skill. It leaves the database untouched. Start a new session and try “Use $taxogo to resolve human, show its lineage and report the snapshot ID.”

For a packaged binary, follow the [archive installation instructions](docs/releases.md). Other agents can read the skill directly. The CLI exposes the same discovery commands without a skill.

## Manage snapshots

```sh
./taxogo update --json
./taxogo db list
./taxogo db verify --json
```

`update` downloads the current archive, or reads a local one with `--from PATH`. It activates the new snapshot after validation and retains earlier indexes. An unchanged archive reuses its index. Queries already running keep their original snapshot.

To return to an earlier version, copy its full `sha256:…` ID from `db list`. The star marks the active snapshot. For example, with `jq` installed, these commands capture the current ID, update, compare against the original snapshot, then restore it.

```sh
previous=$(./taxogo db info --json | jq -r .snapshot)
./taxogo update
./taxogo get 9606 --snapshot "$previous" --json
./taxogo db use "$previous"
```

`--snapshot` applies to one invocation. `db use` changes the default. `db verify` checks the active or pinned database offline and can take several minutes for a full index. Snapshot IDs identify the compressed archive. The separate `index_digest` covers the built SQLite file and is null for older indexes without a checksum. TaxoGo removes downloaded archives after import. Keep your own archive if you need to rebuild a specific snapshot.

Run `go test ./...` for offline tests. To exercise a live download and full verification in a temporary directory, run `TAXOGO_TEST_DOWNLOAD=1 go test -count=1 -timeout 25m -v -run TestNCBIDownload ./internal/importer`. For an offline import test, set `TAXOGO_TEST_ARCHIVE` to an absolute archive path and use `-run TestFullArchive`.

## Find a taxon by name

Use `search` to explore candidates. Results include the winning spelling and name class for each distinct TaxID. Exact matches come first. Use `--exact` to exclude prefixes.

```sh
./taxogo search "Homo" --rank species --limit 10 --json
./taxogo search "Homo" --rank species --count --json
./taxogo search "mouse" --exact --fields taxid,name,rank --json
./taxogo resolve "mouse" --rank species --json
./taxogo resolve "Homo sapiens" --name-class "scientific name" --json
./taxogo schema search --json
```

For another page, pass the response's `snapshot` to `--snapshot` and `page.next_offset` to `--offset`, keeping the same query and filters. A null next offset ends the search. Counts and deep offsets can take longer than the first page.

Use `resolve` when you need exactly one TaxID. For example, in the tested snapshot, “mouse” matches both the genus *Mus* and the species *Mus musculus*. The unfiltered command exits with status 3 and writes `AMBIGUOUS_NAME` to stderr in JSON mode. Inspect the candidates before narrowing the rank or class. A missing exact match returns `NAME_NOT_FOUND`.

## Navigate the hierarchy

Use a resolved TaxID as the starting point. For example, inspect the lineage of *Homo sapiens*, look up its parent, then compare the direct children of *Homo* with species deeper in its subtree.

```sh
./taxogo lineage 9606 --fields taxid,name,rank --json
./taxogo parent 9606 --json
./taxogo siblings 9606 --fields taxid,name --json
./taxogo children 9605 --json
./taxogo descendants 9605 --rank species --depth 2 --json
./taxogo descendants 9605 --rank species --count --json
```

Lineage includes the root and input. Descendants exclude the input and appear one generation at a time, sorted by TaxID within each generation. Use `--depth 1` for direct children or omit it to visit every generation. Filtering by rank preserves paths through intermediate nodes.

Collections return up to 50 records by default. Use `--limit`, `--offset` and `--snapshot` for paging. Use `--count` alone with any rank or depth filter to get the full matching count.

## Connect a set of taxa

Use `subtree` to see how selected taxa connect. For example, `./taxogo subtree 9606 9598` shows the paths from their lowest common ancestor. An asterisk marks each selection.

```text
Homininae [207598, subfamily]
├── Pan [9596, genus]
│   └── Pan troglodytes [9598, species] *
└── Homo [9605, genus]
    └── Homo sapiens [9606, species] *
```

```sh
./taxogo subtree 9606 9598 10090 7955 7227 --json
printf '9606\n9598\n10090\n' | ./taxogo subtree --stdin --newick > selection.nwk
```

By default, every intermediate taxon stays in the [connecting tree](docs/cli.md#minimal-connecting-trees). The command accepts up to 1,000 inputs and fails if the result exceeds 1,000 nodes. To browse descendants from a single root, use `tree`.

For a compact view, keep the selected taxa and the points where their paths meet. On the tested snapshot, this reduces 86 nodes to nine.

```sh
./taxogo subtree 9606 9598 10090 7955 7227 --simplify
```

Each `… (N hidden)` counts intermediate ancestors on that branch. Add `--json` to recover their TaxIDs in order. The [simplification rules](docs/cli.md#simplifying-a-connection) preserve selected ancestors and apply the node limit to the full connection.

## Export a tree for analysis

```sh
./taxogo subtree 9606 9598 10090 7955 7227 --simplify --bundle > selection.zip
unzip selection.zip -d selection
```

Open `selection/portable.nwk` in a tree reader and join its tip and internal labels to `portable_id` in `selection/nodes.tsv`. Keep `tree.json` for the snapshot, requested IDs and original paths. The archive also includes annotated `tree.nwk`. All four files come from one query. Both `tree` and `subtree` support [bundles and portable Newick](docs/cli.md#tree-exports).

## Show a tree or export Newick

```sh
./taxogo tree 9605 --depth 2 --limit 5
./taxogo tree 9605 --fields taxid,parent,level,omitted_children --json
./taxogo tree 9605 --depth 3 --limit 200 --newick > homo.nwk
```

The first command spends its five-node budget on the root and its four direct children in the tested snapshot.

```text
Homo [9605, genus]
├── Homo sapiens [9606, species] … (+2)
├── Homo heidelbergensis [1425170, species]
├── environmental samples [2665952, no rank] … (+1)
└── unclassified Homo [2813598, no rank] … (+1)
```

Each `… (+N)` counts direct children left out. To explore one branch, run `tree` again with that TaxID and the same snapshot. The defaults are two generations and 50 total nodes. `--depth 0` shows only the root. Use `descendants` when you need paginated results.

Check `data.truncated` before interpreting a JSON tree as complete. Newick includes the snapshot and cutoffs as comments. Some viewers discard comments, so retain the [JSON result](docs/cli.md#bounded-trees) alongside the export. Branches represent the NCBI classification and carry no evolutionary distances.

## Compare taxa

Use `lca` to find the lowest common ancestor of two or more taxa. For a pair, `compare` summarizes the relationship in one record and `path` shows each node along the way.

```sh
./taxogo lca 9606 9598 10090 --fields taxid,name,rank --json
./taxogo compare 9606 9598 --fields lca_name,up,down,distance --json
./taxogo path 9606 9598 --fields name,rank --tsv
./taxogo distance 9606 9598 --json
./taxogo contains 9443 9606 --json
```

In the tested snapshot, the path from *Homo sapiens* to *Pan troglodytes* passes through *Homo*, Homininae and *Pan*. That gives five nodes and four parent–child edges. Distance measures edges in the selected classification. It does not estimate evolutionary time.

`contains A B` is true if A is B or an ancestor of B. A false result still exits successfully. For the full comparison vocabulary and merged-ID handling, see the [relationship contract](docs/cli.md#relationships).

## Inspect names, ID history and subtree composition

```sh
./taxogo names 9606 --fields name,name_class --tsv
./taxogo validate 9606 --json
./taxogo stats 9443 --json
./taxogo ranks 9443 --limit 5 --json
./taxogo random --rank species --seed 42 --json
```

`names` lists individual NCBI name records. Narrow them with an exact label such as `--name-class "scientific name"`. Use `validate` to distinguish current, merged, deleted and unknown TaxIDs. All four states are valid answers. A merged record includes the replacement in `current_taxid`.

`stats` and `ranks` include the starting node. For example, the tested snapshot contains 1,308 taxa in the Primates subtree, including 1,307 descendants and 854 nodes at species rank. Leaf counts describe nodes with no children, regardless of rank.

`random` draws one current TaxID with equal probability among eligible IDs. Omit the seed to generate one. To reproduce a draw, pass the same `--snapshot`, `--seed` and optional `--rank`. JSON records the seed as a decimal string to preserve all 64 bits. Text and TSV report the seed on stderr.

New imports include a rank index and a small table of sampling offsets. Existing snapshots work without migration. To add the acceleration data to an older snapshot, import its original archive into a fresh `--db` directory.

## Try a small offline demo

Run from the repository root with Go 1.24.3 or later. The first build may download Go modules. The demo creates a new temporary directory and leaves your existing database untouched.

```sh
demo=$(mktemp -d)
go build -o "$demo/taxogo" ./cmd/taxogo
go run ./testdata "$demo/db"
"$demo/taxogo" commands --json
"$demo/taxogo" schema get --json
"$demo/taxogo" get 9606 --db "$demo/db" --json
"$demo/taxogo" get 1 --db "$demo/db" --fields parent,depth,is_leaf
```

The fixture generator prints the SHA-256 ID of its synthetic archive. Use it with `--snapshot` to pin the query. Try ID `101` for a redirect to `9606` or `102` for a deleted ID. Set `TAXOGO_DB` to the database directory to omit `--db`. Run `go test ./...` for the process-level checks.

## What makes TaxoGo different?

The unit of work is a small, predictable query. Ask for a name and get candidates. Ask for one identity and get a TaxID or an explicit reason why the name could not be resolved. Use that ID in every navigation command. The CLI should tell a caller what it supports, how much data it returned and how to continue.

1. **Agent-first.** Discover commands and schemas at runtime. Handle ambiguity, stale IDs and failures through stable machine-readable codes.
2. **Local-first.** Import an NCBI snapshot once. Queries work offline and never trigger a download.
3. **Fast.** Aim for millisecond lookups from a fresh process. Measure startup, index access and serialization together.
4. **Composable.** Select fields, stream batches through standard input and use JSON, JSON Lines or TSV.
5. **Reproducible.** Pin a snapshot, use deterministic ordering and record the data and contract versions with results.

## Stream queries and export tables

Use `--stdin --jsonl` with `get` or `resolve`. Send one plain UTF-8 TaxID or name per line. The process opens one snapshot and writes a JSON response as soon as each lookup completes.

```sh
printf '9606\n9598\n10090\n' | ./taxogo get --stdin --fields taxid,name --jsonl
printf 'human\nmouse\n' | ./taxogo resolve --stdin --rank species --jsonl
./taxogo schema resolve --json
```

Each response includes a 1-based `line` and either `data` or `error`. Inputs stay in order, including duplicates. An invalid or ambiguous operand produces an error on its own line and processing continues. **Exit 6** means the batch finished with item errors. Fatal errors go to stderr. The [CLI contract](docs/cli.md#wire-formats) describes input limits and recovery.

For a table, select columns in output order with `--fields`. TSV includes a header and uses `\N` for null. A TSV page with more results prints a continuation warning on stderr. Use JSON or JSON Lines to retain the snapshot ID, redirects and pagination metadata.

```sh
./taxogo lineage 9606 --fields taxid,name,rank --tsv
./taxogo children 9605 --fields name,rank --tsv
./taxogo search "Homo" --limit 10 --jsonl
```

## Measure performance

With `TAXOGO_DB` pointing to a full snapshot and `./taxogo` built, run `go run ./scripts/bench -runs 3 -records 0` for a quick check. The [full benchmark report](docs/performance.md) covers startup, query latency, peak memory, import cost and JSONL throughput.

## Scope

| Stage | Capabilities |
| --- | --- |
| Available now | Download, import, switch and verify snapshots, get a taxon, search and resolve names, navigate and compare taxa, inspect IDs and names, summarize subtrees, render trees, export Newick, sample taxa, discover schemas, process batches, recover from errors and install the agent skill |
| Operations and integration | Monitor performance and publish releases |
| Visualization | Living tree, radial atlas, comparisons and multi-taxon selections via `taxogo serve` |

The browser shares the Go query engine and loads small branches on demand. A browser, HTTP server or MCP connection will never be required for CLI queries.

## Design documents

- [CLI contract](docs/cli.md) defines commands, records, ordering, limits, streams, errors and compatibility.
- [Engine and delivery plan](docs/design.md) covers the domain model, storage, import lifecycle, performance and release tests.
- [Explorer guide](docs/explorer.md) describes the `taxogo serve` experience, lazy navigation and reproducible exports.

The initial source is the [NCBI Taxonomy dump](https://ftp.ncbi.nlm.nih.gov/pub/taxonomy/). Results describe that snapshot's classification. A name match alone does not establish biological identity.

## License

[MIT](LICENSE)
