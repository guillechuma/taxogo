# TaxoGo

TaxoGo is a Go CLI in development for querying and navigating the NCBI Taxonomy. An agent should be able to resolve a name, follow a relationship and return just the fields it needs, all against the same local snapshot.

**Status — early prototype.** The CLI supports local imports, name and TaxID queries, hierarchy navigation, taxonomic relationships and command discovery. All query commands support text, JSON, JSON Lines and TSV. The included SQLite fixture has three nodes and a deliberately shortened hierarchy. Its relationships, counts and historical IDs are synthetic.

## Import an NCBI snapshot

Download the standard [taxdump.tar.gz](https://ftp.ncbi.nlm.nih.gov/pub/taxonomy/taxdump.tar.gz) and keep it compressed. From the repository root, run the following with Go 1.24.3 or later.

```sh
go build -o ./taxogo ./cmd/taxogo
export TAXOGO_DB="$HOME/.taxogo"
./taxogo init --from /path/to/taxdump.tar.gz --json
./taxogo db info --json
./taxogo get 9606 --fields taxid,name,rank,parent,depth,child_count --json
```

Allow several GB of temporary disk space. The importer validates the hierarchy and historical IDs before publishing a read-only index. The snapshot ID is the SHA-256 digest of the compressed file. Keep the archive for reproducibility. Repeating the same import returns the installed snapshot. For a different archive, select a fresh directory with `--db DIR`. Running `init` without a source reports an existing snapshot. Automatic download is planned.

To run the optional full-archive integration test, set `TAXOGO_TEST_ARCHIVE` to an absolute archive path and run `go test -count=1 -timeout 15m -v -run TestFullArchive ./internal/importer`.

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

## Scope

| Stage | Capabilities |
| --- | --- |
| Available now | Import and inspect a snapshot, get a taxon, search and resolve names, navigate and compare taxa, count results, discover schemas, process batches and recover from errors |
| Deeper exploration | Name lists, ID validation and subtree statistics |
| Operations and integration | Snapshot updates and selection, richer discovery, an agent skill, performance tuning and distribution |
| Visualization | Terminal trees, Newick export and an optional local browser launched with `taxogo serve` |

The browser belongs in this repository. It will share the Go query engine and load small subtrees on demand. A browser, HTTP server or MCP connection will never be required for CLI queries.

## Design documents

- [CLI contract](docs/cli.md) defines commands, records, ordering, limits, streams, errors and compatibility.
- [Engine and delivery plan](docs/design.md) covers the domain model, storage, import lifecycle, performance and release tests.

The initial source is the [NCBI Taxonomy dump](https://ftp.ncbi.nlm.nih.gov/pub/taxonomy/). Results describe that snapshot's classification. A name match alone does not establish biological identity.

## License

[MIT](LICENSE)
