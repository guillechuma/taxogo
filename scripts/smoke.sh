#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
version=${1:?expected a packaged version}
dir="dist/$version"
testdir=$(mktemp -d)
trap 'rm -rf "$testdir"' EXIT
(cd "$dir" && shasum -a 256 -c SHA256SUMS)
archive="$dir/taxogo_${version}_$(go env GOHOSTOS)_$(go env GOHOSTARCH).tar.gz"
tar -xzf "$archive" -C "$testdir"
export CODEX_HOME="$testdir/codex home"
"$testdir/scripts/install-skill.sh"
if "$testdir/scripts/install-skill.sh" 2>/dev/null; then
    echo "Skill installer accepted an existing destination" >&2
    exit 1
fi
diff -r skills/taxogo "$CODEX_HOME/skills/taxogo"
bin="$testdir/taxogo"
"$bin" version --json | jq -e --arg v "$version" '.data.version == $v'
export TAXOGO_DB="$testdir/db"
pin=$(go run ./testdata "$TAXOGO_DB")
"$bin" resolve human --snapshot "$pin" --json |
    jq -e --arg pin "$pin" '.snapshot == $pin and .data.taxid == 9606'
# Exercise the benchmark driver without a full dump or a timing threshold.
go run ./scripts/bench -bin "$bin" -only batch -records 3
# A copied binary serves its embedded UI without a checkout or Node runtime.
"$bin" serve 101 --snapshot "$pin" --json > "$testdir/ready" &
server=$!
trap 'kill -INT "$server" 2>/dev/null || true; rm -rf "$testdir"' EXIT
for _ in {1..100}; do
    if [[ -s "$testdir/ready" ]]; then break; fi
    sleep 0.1
done
url=$(jq -er --arg pin "$pin" 'select(.snapshot == $pin and .data.root == 9606) | .data.url' "$testdir/ready")
[[ "$url" == http://127.0.0.1:* ]]
curl --noproxy '*' -fsS --max-time 5 "$url" | grep -q 'TaxoGo'
curl --noproxy '*' -fsS --max-time 5 -H "X-Taxogo-Snapshot: $pin" "${url%%\?*}api/children?id=9605" |
    jq -e '.data[0].taxid == 9606'
kill -INT "$server"
wait "$server" || [[ $? == 130 ]]
trap 'rm -rf "$testdir"' EXIT
