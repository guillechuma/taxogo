# TaxoGo design lab

Run `npm ci` and `npm run dev -- --host 127.0.0.1` from this directory.
Use `npm run check` and `npm run build` for static checks and compilation.
The frontend is independent of Go builds. Assets, fonts and data are local.

The included data is the complete Hominidae branch of the benchmark snapshot.
To regenerate from this directory with the matching index installed:

```sh
taxogo tree 9604 --depth 12 --limit 1000 --snapshot sha256:41a77d7654d0dbda3305fee4452f3b610d9d49572dd44323e63ae5f825ebc4ef --json > src/lib/branch.json
```

Source: NCBI Taxonomy. The root parent is null within the extract.

## Review the prototypes

- **Living tree** starts at Homininae. Pan on empty space, pinch or zoom to
  reveal ranks and IDs, inspect names, and use + or − at a branch to expand
  or collapse. Focus changes the root. The upper right control resets the camera.
- **Radial atlas** uses the number of leaves below each sector for its angle.
  Inspect a sector and center it to rescale its branch. A leaf need not be a species.
- **Compare** lets you change either endpoint or select an intermediate node.
  The two arms meet at the lowest common ancestor. Distance counts edges.

Press / to search this extract by scientific name substring or TaxID in the first
two views. Open the snapshot in the footer for the exact CLI command.
These views derive their layouts and paths from the local extract. They do
not query the active database or implement the proposed serve command.

Run `npm test` with Google Chrome installed for browser checks. The test
harness creates a UI SDK agent before mounting the app. No agent bridge is
started in the ordinary preview.
