#!/usr/bin/env bash
set -euo pipefail

src="$(dirname "$0")/../skills/taxogo"
dest="${CODEX_HOME:-$HOME/.codex}/skills/taxogo"
mkdir -p "$(dirname "$dest")"
if [[ -e "$dest" || -L "$dest" ]]; then
    echo "Refusing to overwrite $dest. Review the existing skill first." >&2
    exit 1
fi
mkdir "$dest"
cp -R "$src/." "$dest/"
echo "Installed $dest"
