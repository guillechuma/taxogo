# Installing a package

Each archive includes the CLI, MIT license, agent skill and optional Codex installer. Pick `darwin` for macOS or `linux` for Linux, then `amd64` for x86-64 or `arm64` for Apple Silicon and other 64-bit ARM machines. Packages are unsigned.

For a published version, download the matching archive and `SHA256SUMS` from the same trusted release into an empty directory. From that directory, verify the selected archive before extracting. The checksum detects damaged files. It cannot establish the publisher's identity.

```sh
(
  set -eu
  set -- taxogo_*.tar.gz
  test "$#" -eq 1
  grep -F " ./$1" SHA256SUMS | shasum -a 256 -c -
  tar -xzf "$1"
  ./taxogo version --json
  mkdir -p "$HOME/.local/bin"
  install -m 755 ./taxogo "$HOME/.local/bin/taxogo"
)
```

Add `$HOME/.local/bin` to PATH. For Codex, run `./scripts/install-skill.sh` from the extracted directory. To upgrade an existing skill, review local edits and move the old directory outside the skills directory first. Follow the [initialization guide](../README.md#get-started) to select or create a database.

## Preparing a release

From a clean checkout with Go, Bash, tar, shasum, curl and jq available, rehearse locally using a test version.

```sh
go vet ./...
go test -race ./...
scripts/package.sh v0.0.0
scripts/smoke.sh v0.0.0
```

The packager writes four archives and a SHA-256 manifest to `dist/v0.0.0/`. Move the output aside before repeating a version. The smoke test checks all hashes, installs the native archive's skill in isolation, checks overwrite protection and queries a pinned synthetic snapshot. It also checks the packaged explorer readiness line, embedded home page, pinned child query and shutdown. It needs no NCBI connection.

The [GitHub workflow](../.github/workflows/ci.yml) tests pull requests and pushes to master. Pushing a stable tag matching `vMAJOR.MINOR.PATCH` also prepares a draft GitHub release after the checks pass. Only the draft job has write access. Review the tag, generated notes, four archives and checksum file before publishing manually. The tag is the binary version. The JSON schema and database format have independent versions.
