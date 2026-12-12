#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
if [[ $# != 1 || ! $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "Usage: scripts/package.sh vMAJOR.MINOR.PATCH" >&2
    exit 2
fi
version=$1
out="dist/$version"
if [[ -e "$out" ]]; then
    echo "Refusing to replace existing packages in $out" >&2
    exit 1
fi
mkdir -p dist
stage=$(mktemp -d dist/.package.XXXXXXXX)
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/assets"
cp LICENSE "$stage/"
mkdir -p "$stage/skills/taxogo/agents" "$stage/scripts"
cp skills/taxogo/SKILL.md "$stage/skills/taxogo/"
cp skills/taxogo/agents/openai.yaml "$stage/skills/taxogo/agents/"
cp scripts/install-skill.sh "$stage/scripts/"
export CGO_ENABLED=0 COPYFILE_DISABLE=1
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    echo "Building $target"
    GOOS=${target%/*} GOARCH=${target#*/} go build -trimpath -buildvcs=false \
        -ldflags "-s -w -X github.com/guillechuma/taxogo/internal/cli.releaseVersion=$version" \
        -o "$stage/taxogo" ./cmd/taxogo
    archive="taxogo_${version}_${target%/*}_${target#*/}.tar.gz"
    tar -czf "$stage/assets/$archive" -C "$stage" taxogo LICENSE skills scripts
done
(
    cd "$stage/assets"
    shasum -a 256 ./*.tar.gz > SHA256SUMS
    shasum -a 256 -c SHA256SUMS
)
mkdir "$out"
mv "$stage/assets/"* "$out/"
echo "Packages ready in $out"
