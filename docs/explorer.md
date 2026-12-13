# TaxoGo explorer

Start with `taxogo serve` or `taxogo serve 207598` and open the printed URL. The process reads the current index once. A concurrent update or `db use` leaves the running session on its original snapshot. Ctrl+C stops the listener. If no database is installed, initialize one explicitly using the [setup guide](../README.md#get-started).

## Living tree

The first page shows the focused taxon and up to 50 direct children in numeric TaxID order. Click a name to select it in place. Follow its illuminated path to see the ancestry in the current branch. A dot means zero children in the index. A number beside a closed node counts immediate children. A species may have children.

- **Expand** with + and collapse with −. Select a parent to page through its children. Next replaces that group and clears its expanded descendants. The explorer retains at most 20 open pages. Collapse a branch or focus deeper to free space.
- **Navigate** by dragging empty space or scrolling. Pinch or use Ctrl/Command with the wheel to zoom. Focus the canvas for + and − keys. The corner controls zoom and reset the camera. Zoom in to reveal rank and TaxID.
- **Focus** moves the root to the selected record. The lineage above the tree preserves intermediate and repeated ranks. Expand the ancestor count to see the full chain. Browser history restores branch offsets and selection when available. A copied URL restores focus and snapshot within the running process.
- **Inspect** shows the actual parent, absolute depth, child count and paged NCBI names. Copy the lookup, lineage or names query. On the tree, Copy query reproduces the indicated child page.

## Find a taxon

Press / or click Find a taxon. Choose Name for exact and prefix matches or TaxID for a positive decimal ID. Submit with Enter. Search supports exact-only mode, raw rank and name class filters. Results show the scientific name and the winning spelling, class and match type. Review the candidates before choosing. For example, “mouse” can refer to multiple taxa.

A merged input retains the requested ID in the focus URL and shows the replacement. Deleted and absent IDs have separate errors. If the server stops, use the snapshot ID to relaunch the same dataset.

## Radial atlas

The atlas requests a separate bounded tree at the current root, up to 120 nodes and four edges deep. Each concentric ring adds one generation. Select a sector to see its identity, direct children and omitted children. Use Center here to examine the next four generations, or Parent to step out. Reset selects the center again.

Angular width is proportional to the number of **visible tips** in the displayed subtree. When the result is truncated, those tips can include cutoffs. Gold outlines mark omissions and the detail panel reports their exact direct counts. Width does not measure biological abundance. Neither view encodes evolutionary time or genetic distance.

## Compare

Select a record, switch to Compare and use the search box for the second taxon. The branch point is the lowest common ancestor. The distance is the number of edges from the first record up to this ancestor and back down to the second. Swap endpoints to change direction. Choose a node on the path to focus it in the tree. For example, compare TaxIDs 9606 and 9598 in the reference snapshot to see four edges through Homininae.

## Selection

To open a prepared selection directly, run one of these commands and follow the printed link. Add `--snapshot` with the full digest to pin a specific installed archive.

```sh
taxogo serve 9606 9598 10090 7955 7227
taxogo serve 9606 9598 --full
taxogo serve --stdin < taxids.txt
```

Use **Select** in Living tree or Radial atlas to keep a taxon while exploring other branches. In Compare, **Add pair to selection** keeps both endpoints. If the distinct new endpoints would exceed 1,000 selected taxa, the list stays unchanged. Open **Selection** to see how they connect. Search by name or TaxID here to add a taxon without changing the branch you were browsing.

**Paste IDs** accepts spaces, commas and new lines. **Edit IDs** opens the current list for replacement. The list is checked against the pinned snapshot before replacing the previous selection. A failed lookup identifies the input position, starting at one. Merged IDs show the requested ID and its replacement. The first occurrence of each current TaxID wins. To preserve duplicate operands and every redirect position, use [subtree --stdin](cli.md#minimal-connecting-trees) directly.

Try `9606 9598 10090 7955 7227` with the reference snapshot. The lowest common ancestor is Bilateria. The tree spans 85 classification edges in both views.

- **Compact** keeps the nine selected and branching nodes in this example. Green dots mark selected taxa, including selected ancestors. Gold counts show how many intermediate taxa each incoming edge hides. Click a count to open the full path at its first hidden taxon.
- **Full** displays all 86 nodes. Click a name to trace its path to the root. Select a connector to keep it visible in Compact. Click a list entry to locate it on the canvas. Drag the background, zoom, or use the fit control to return to an overview. **Focus** opens a taxon in Living tree.
- **Copy query** reproduces the visible topology with `taxogo subtree`, the retained input order, the snapshot digest and the current simplification setting. **Export ZIP** downloads the [four-file bundle](cli.md#tree-exports) for the selection. The full connection must fit within 1,000 nodes, even in Compact. If it exceeds that limit, remove taxa or edit the list.

### Reopen a selection

While Selection is open, the URL fragment tracks the last successfully loaded IDs and Compact or Full mode. If an edit exceeds the tree budget, reload to restore the previous valid view. For an older link that already exceeds the budget, choose **Edit IDs** in the error message to shorten the list. **Copy link** gives a local URL rooted at their common ancestor. The link includes the IDs in plain text and works on this computer while the server is running. **Copy launch** copies a `taxogo serve` command pinned to the current snapshot. Use it after shutdown with the same database. Both preserve the first requested ID per current taxon. Keep the original CLI readiness line if you need every duplicate input.

Switching views keeps the list in memory. A branch URL without a selection fragment starts with an empty list when loaded in a fresh page. Camera position and the highlighted path are temporary. No selection is written to the index.

## Export and reproduce

In Living tree and Radial atlas, **Export** issues a fresh `tree` query at the selected taxon. Pages, expanded branches and search filters do not determine the download. The preview defaults to depth 2 and a budget of 50 total nodes including the root. Depth ranges from 0 to 64 and the node limit from 1 to 1,000. The [tree contract](cli.md#bounded-trees) explains allocation order and cutoff semantics.

The preview shows every omitted direct count. Keep the JSON alongside annotated Newick because downstream tools may discard comments. The local file names include the canonical TaxID, short digest, depth and limit. Use the full snapshot ID from JSON or the footer when reproducing a result. The launch command assumes the same archive is installed in the selected database. Import time describes the local import.

## Operation

The listener binds to 127.0.0.1 on an ephemeral port by default. It accepts read-only requests, checks Host, Origin and browser fetch metadata, and requires the pinned snapshot header for data. There is no remote asset service, implicit download, database switch or arbitrary command endpoint. Other processes on the same host may be able to access the listener. Stop the process when finished.

For agents, use the [readiness contract](cli.md#local-explorer). For frontend development see [web](../web/README.md).
