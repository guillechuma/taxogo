# TaxoGo explorer

Design proposal for `taxogo serve`. The [CLI](cli.md) remains the contract. This command is reserved and has no implementation yet.

## A classification you can inspect and repeat

A researcher finds *Homo sapiens*, moves up to *Homo*, checks which children are classified as species, and hands an agent the exact query behind a figure. The interface should answer three questions at a glance. Where am I in this classification? What is hidden? How can I get these same records tomorrow?

| Principle | Observable behavior |
| --- | --- |
| Agent-first | Discover the launch contract without a database. Every result offers its pinned CLI operation. No query requires a running server. |
| Local-first | One binary, one read-only index, one loopback origin. No network dependencies, telemetry, automatic initialization or browser launch. |
| Fast | Load one child page per disclosure. Use stored child counts. Never count matches or scan a subtree on entry. |
| Composable | Copy a command or take the original JSON. Download annotated Newick through the same renderer as the CLI. |
| Reproducible | Show the snapshot throughout. Preserve requested IDs, order, filters, bounds and versions. Refuse mismatched pins. |

## The work surface

Use the structure of a printed taxonomic key. A thin branching rule runs down the left margin, bends into each child and darkens along the selected path. Names take the space they need. The right edge is a straight column of direct child counts. Align IDs in tabular monospace so two similar names remain easy to distinguish. A radial overview would make thousands of sibling labels compete for space and give arbitrary sector area undue meaning.

- **Masthead.** A compact fork mark and TaxoGo wordmark, Name / TaxID switch with a single input, and a pinned snapshot button. Its short digest is for recognition only. Open it for the full archive ID, source, UTC import time, index format, binary and wire versions and a copyable launch command. Import time is not the NCBI release date.
- **Lineage.** Show the branch root's ancestors above the outline. Keep the root, direct parent and branch root legible. A button naming the number of hidden ancestors opens the full ordered chain, including repeated and unranked entries. Each ancestor can become the branch root. Read subsequent lineage pages as needed.
- **Outline.** Give the branch about two thirds of the width. Each row has a disclosure control or leaf dot, scientific name, raw rank, TaxID and direct count. Indentation represents one parent edge per step. Avoid length scales, rank colors, inferred levels and evolutionary claims. A species may have children. A zero is meaningful.
- **Inspector.** Set the selected name in a large book serif above its raw rank and copyable ID. Show actual parent, absolute depth and direct children from `get`. Offer **Focus here**, **Names**, **Copy command** and **Export tree**. Keep the name and ID beside export controls even during revisits. Never infer the actual parent from a bounded tree root.
- **Visual language.** Warm paper (#f8f7f1), dark ink (#172e29), deep green (#145945) for selection and dark ochre (#85450c) for explicit omissions. Pair selection with an inset rule and warnings with words. Use local Georgia or serif for names, system sans for controls, system monospace for IDs. Upright source labels by default, including environmental groups. Keep separators fine, rows around 44 px tall, controls flat and whitespace generous. Respect system dark mode and forced colors. No remote fonts, decorative species imagery or moving layout.

On narrow screens keep the outline full width. Selection opens a full-width detail view with a return action restoring scroll and focus. Wrap long names and move rank and ID below. After six indentation steps offer to focus deeper before expanding another level, retaining the entire ancestry via lineage. No information depends on hover. Use native nested lists, named disclosure buttons with expanded state and a separate current-item button. Tab reaches controls, Enter or Space activates, Escape returns from a panel to its opener. Announce loading, page changes, cutoffs and errors politely. Preserve focus on retries and support reduced motion, 200% zoom and touch.

## Walkthrough and state rules

1. **Start.** Print the ready URL. Open at the snapshot root (TaxID 1 for NCBI), already selected with the first child page visible. No hardcoded example organism. A launch with an explicit ID checks it first. A leaf opens with parent navigation and “No direct children in this snapshot.”
2. **Find.** Name mode accepts numeric names. TaxID mode requires the exact CLI decimal grammar. Submit explicitly, preserving the previous branch underneath. Show 20 search candidates per page with scientific name, ID, rank, winning spelling, name class and exact/prefix status. Offer exact only, raw rank and name class filters. Reset offset on edits. Keep the engine order. For “mouse” show both matching taxa when present, even if one looks more familiar. Never auto-select. Zero matches keeps the filters editable.
3. **Resolve.** Choosing a candidate or entering a current ID focuses it. Keep a merged input visible as “101 merged into 9606” in the synthetic demo. Preserve the requested ID for replay. Deleted and unknown IDs get distinct messages with the pin and no guessed replacement. Invalid input stays editable. Keep the last good view on failure.
4. **Inspect in place.** Choosing a row changes the inspector only. A disclosure changes the outline only. **Focus here** promotes the selected node to branch root and opens its first page. Selecting a breadcrumb does the same. Collapsing or paging away a selected descendant selects the containing parent and announces the change. Never leave details silently attached to an invisible row.
5. **Page locally.** Show “1–50 of 47,784 direct children” for the [measured wide branch](performance.md). Next replaces only that sibling group using returned next_offset. Previous uses saved offsets. Drop outgoing descendants. At null continuation remove Next. Show loading, retry or cancellation at that branch, never a false leaf. Keep at most 20 child pages mounted (1,000 child rows). At the cap offer collapse or focus, without silently evicting open branches.
6. **Check a name.** Open Names on demand, retaining original spelling, class, unique name and duplicates in engine order. Page 50 at a time. Mark empty unique names as empty. A match is evidence for a candidate, not confirmation of identity.
7. **Return.** Push history on focus changes. Store compact branch offsets, selection and scroll in per-entry memory for Back/Forward. Rebuild parents before descendants. A refreshed or copied local URL restores only the explicitly labeled focus and full snapshot. It carries no search strings, DB paths or expansion history. A new ephemeral port requires a fresh launch. The pinned command is the durable reference.

Cancel superseded requests. Check snapshot, view generation, parent and expected offset before applying any response. Failed page replacements retain their old rows. On disconnect keep the last view marked offline, disable new queries and offer retry. A different digest on reconnect blocks reuse and presents the original launch command. Never mix results across sessions.

## Export and handoff

**Export tree** freezes the selected operand and opens a separate preview. Label the root, maximum edges below it (default 2, range 0–64) and total node budget including root (default 50, range 1–1,000). Edits invalidate downloads until a fresh preview succeeds. A preview is an independent `tree` query. Open branches, search filters and sibling pages do not affect it.

Use the engine's breadth-first allocation and preorder display. Show actual nodes returned, requested bounds and “Complete” or “Truncated” from the response. Place “N direct children omitted” on every affected node. Never add fake tips, sum these into a descendant estimate or label a cutoff as a leaf. Depth zero on a non-leaf is truncated. For example, the README's five-node *Homo* tree shows all four immediate children yet omits children at three nodes.

Offer **JSON** (unaltered response), **Newick** (same pin, operand and bounds) and a pinned command for each. Warn that readers may discard Newick comments and recommend retaining JSON. Keep redirect provenance with JSON. Use canonical ID, short digest, depth and limit in filenames. Only a deliberate download writes a user file through the browser.

For the [reference snapshot](performance.md), these are the two operations behind that preview.

```sh
taxogo tree 9605 --depth 2 --limit 5 --snapshot sha256:41a77d7654d0dbda3305fee4452f3b610d9d49572dd44323e63ae5f825ebc4ef --json
taxogo tree 9605 --depth 2 --limit 5 --snapshot sha256:41a77d7654d0dbda3305fee4452f3b610d9d49572dd44323e63ae5f825ebc4ef --newick
```

Generate each command from the applied request, including fields, original operand, filters and page. Use POSIX quoting and place name operands after flags and `--`. Never execute generated text. Offer selectable text if clipboard access fails. Explain that the same archive must be installed and the CLI must point at that database. Omit local paths. Show binary and contract versions alongside the command.

## Proposed process and adapter

```text
taxogo serve [TAXID] [--db DIR] [--snapshot ID] [--port N] [--json]
```

- Validate arguments and open the active or pinned index once with storage.Open. Resolve the starting ID before readiness. Reuse this handle until shutdown. An update or db use in another process has no effect. No implicit download, migration or fallback.
- Listen on 127.0.0.1 only. Port 0 (default) lets the OS allocate a port. Accept explicit ports through 65535. No host flag. Print one URL in text mode. In JSON mode flush one v1 envelope with snapshot and data containing url, requested taxid and canonical root, plus any standard redirect. No progress logs on stdout. Stay alive until interrupted. Failures before readiness follow CLI codes and stderr rules. After readiness report fatal diagnostics on stderr only. Cancel requests, drain with a finite deadline, close the index and retain SIGINT exit 130.
- Register discovery, help, readiness schema and errors through the existing CLI machinery. Update the CLI contract's pin and network wording at implementation. Only init and update may download. Serving accepts local connections only.
- Compose a small internal explorer package from the CLI. Embed HTML, CSS, JS and icons with go:embed. Use browser modules and native controls, no runtime asset directory, package manager or external requests. Ordinary commands do no listener setup or asset reads.
- Keep HTTP private to this UI. Allow only static assets and explicit read endpoints for session metadata, get, lineage, children, search, names and tree (JSON or Newick). Use GET with validated parameters, including the full expected snapshot on data requests. Reject unknown, repeated or out-of-range arguments. Never expose a command runner, file paths, SQL, arbitrary projections, snapshot switching or importer operations.
- Extract shared request execution and envelope mapping where currently coupled to Cobra (canonical lookup, page metadata, tree projection and error conversion). Use per-request state, context-aware storage, taxonomy.Subtree and output.Newick. No CLI subprocesses or JavaScript reimplementation of matching, traversal or serialization. Keep taxonomy free of HTTP types.
- Require the listener's exact numeric Host and port. Reject foreign Origin when supplied and cross-site browser requests. Use same-origin requests with a required custom header on data reads, no CORS, restrictive self-only CSP with framing and objects disabled, no referrers, nosniff and no-store for data. Treat names as text. Avoid query logging. Bound headers, timeouts, in-flight work and response sizes. Provide safe errors for overload and cancellation. Loopback does not isolate other processes on the same machine.

## Delivery and review gates

| Commit scope | Evidence before moving on |
| --- | --- |
| Shared query code | Existing CLI golden, discovery and race tests stay green. Compare CLI and adapter records, errors, pages, redirects and Newick bytes on one fixture. |
| Loopback lifecycle | Test ephemeral and occupied ports, missing DB, invalid pin, rejected hosts, methods and origins, shutdown, cancellation and concurrent activation. No writes or outbound requests. Keep the command out of discovery until usable. |
| Embedded explorer | Exercise root, ambiguity, long Unicode and literal markup, merged/deleted IDs, delayed replies after collapse, paging, keyboard navigation and narrow layouts. Run a copied binary from an empty directory offline. |
| Export and release | Verify complete, partial sibling, depth-zero and exact-budget trees against CLI output. Test agent readiness parsing, update discovery, docs and skill examples, and smoke-test packaged binaries. |

Measure browser time from action to painted rows separately from CLI timing. On the reference machine target warm p95 under 100 ms for first child pages and 200 ms for submitted first-page searches over 100 trials. Record request count, transferred bytes, mounted rows, server RSS, binary size and fresh CLI startup before and after. Exercise 500585, prefix a, deep offsets and repeated expand/collapse. The measured prefix count took 510 ms at p95 versus 13 ms for five results. Keep counts off the search path.

Defer pairwise path overlays, subtree summaries, rank charts, saved workspaces and cross-snapshot comparisons. First review whether someone can distinguish selection from focus, explain why a species still expands, and reproduce a truncated download from the terminal alone.
