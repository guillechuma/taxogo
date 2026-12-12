# TaxoGo browser

Svelte 5, TypeScript, Vite, UI SDK and D3 hierarchy power the [explorer](../docs/explorer.md). All runtime assets are embedded in Go. Users can compile from the checkout without npm.

## Build and test

From this directory with Node 24, npm, Go and Google Chrome installed:

```sh
npm ci
npm run check
npm run build
npm test
```

Vite replaces `../internal/explorer/dist`. Commit that directory with the source. Rebuild the Go executable after changing assets. Keep the license notices in `public/assets/licenses.txt` current when updating dependencies.

Playwright compiles the CLI, generates a synthetic database and starts the embedded server from a temporary directory. A separate Vite test page loads the UI SDK agent before mounting the app. No agent bridge runs in production. To include wide paging and reference tree parity, run `TAXOGO_BROWSER_DB=/absolute/path/to/benchmark-db npm test` with the [reference snapshot](../docs/performance.md) active.

The golden result in `tests/hominidae.json` comes from `taxogo tree 9604 --depth 12 --limit 1000 --snapshot sha256:41a77d7654d0dbda3305fee4452f3b610d9d49572dd44323e63ae5f825ebc4ef --json`. It is only a test resource.

## Live development

Start `taxogo serve` with a local database. Pass its numeric origin, without the path, to Vite. For example, if the printed port is 49152:

```sh
TAXOGO_DEV_ORIGIN=http://127.0.0.1:49152 npm run dev
```

Open the printed explorer URL with the port replaced by Vite's port. Retain the full snapshot and TaxID query. The proxy is for local development only.
