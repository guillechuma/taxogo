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
