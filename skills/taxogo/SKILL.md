---
name: taxogo
description: Use the TaxoGo CLI for NCBI Taxonomy name resolution, TaxID history, lineage, ancestry comparisons and subtree queries on a local snapshot.
---

# TaxoGo

Use the installed `taxogo` binary or a local build. Discover the installed contract before assuming support for a flag or field.

```sh
taxogo version --json
taxogo commands --json
taxogo schema resolve --json
taxogo db info --json
```

Read `data` on stdout and inspect `error.code` on stderr for failed JSON commands. If `DB_MISSING`, check the requested `TAXOGO_DB` or `--db` directory. First-time `taxogo init` downloads NCBI data and needs several GB of working space. Use `init --from PATH` for a supplied archive. Confirm setup is wanted before downloading. Queries never need an update.

## Keep one classification

Set `snapshot` to the full top-level `snapshot` string from `db info`, or use the requested digest. If unavailable, check `db list --json` and report the missing pin. Avoid changing the active database for a query. Record the digest and binary version with reproducible results.

```sh
taxogo resolve human --rank species --fields taxid,name,rank --snapshot "$snapshot" --json
taxogo search Homo --limit 5 --fields taxid,name,matched_name --snapshot "$snapshot" --json
```

Use `resolve` for a unique exact match. On `AMBIGUOUS_NAME`, inspect `search --exact` with the original name. Narrow by rank or name class only when justified. If several candidates remain, ask which TaxID to use. On `NAME_NOT_FOUND`, prefix search may suggest spellings. Never silently pick the first hit.

Use the returned TaxID for navigation. These examples assume the result is 9606 and its genus is 9605.

```sh
taxogo validate 9606 --snapshot "$snapshot" --json
taxogo lineage 9606 --fields taxid,name,rank --snapshot "$snapshot" --json
taxogo compare 9605 9606 --fields lca_name,distance --snapshot "$snapshot" --json
taxogo descendants 9605 --rank species --count --snapshot "$snapshot" --json
taxogo subtree 9605 9606 --fields taxid,parent,level,selected --snapshot "$snapshot" --json
taxogo tree 9605 --depth 2 --limit 50 --fields taxid,parent,name,omitted_children --snapshot "$snapshot" --json
```

- Inspect `validate`'s `data.status` even on success. Preserve merged IDs alongside their replacements. Deleted and unknown IDs have no current mapping.
- Lineage includes the input. Children are direct. Descendants exclude the input. Distance counts classification edges. A false `contains` result is a successful query.
- Use `subtree` to connect a selection. Check `selected` even on internal nodes. Preserve `data.inputs` and `redirects`. A `TREE_LIMIT` failure yields no partial tree.
- Add `--simplify` to `subtree` for a compact view. Keep `taxid,parent,collapsed_taxids` to recover every edge. The displayed parent can span several classification steps. The node limit still applies to the full connection.
- Use `tree` to browse descendants. Check `data.truncated` and each node’s `omitted_children` before inferring leaves. Re-root at a cutoff to explore it. For Newick export use `--newick` alone with the pin and bounds.
- For an archive, redirect `--bundle` stdout to a ZIP file. Keep `tree.json` for provenance. Join `portable.nwk` labels to `nodes.tsv` by `portable_id`. Use `direct_parent` for source ancestry and `parent` for the displayed topology.
- Keep pages small. Follow `page.next_offset` with `--offset` until null, preserving the pin and filters. Use `--count` alone with filters for totals.
- For batches, use `get` or `resolve` with `--stdin --jsonl` and the pin. Send one plain operand per line. Match responses by 1-based `line`. Exit 6 means some items failed. Retain successes and report individual errors.

## Local visual handoff

For an interactive view requested by the user, discover `schema serve --json`.
For one branch, launch `taxogo serve TAXID --snapshot "$snapshot" --json`.
For a selection, launch `taxogo serve --selection 9606 9598 --snapshot "$snapshot" --json`
with the user's IDs. Add `--full` for every intermediate ancestor. For a list,
use `--stdin` in place of operands and close stdin after the last ID.

Read one readiness line without waiting for process exit. Check the snapshot
and, for Selection, `data.selected`, `data.root`, `data.simplified` and any
`redirects`. Provide the complete `data.url` including its fragment to the user
on the same machine. Keep the process alive while they explore. Save the
ordered `data.inputs`, mode and pinned launch command for replay. Use the
original database directory when relaunching. Continue to use the CLI directly
for machine queries.
