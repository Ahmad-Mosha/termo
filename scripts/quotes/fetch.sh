#!/usr/bin/env bash
# Download the source texts that build.py reads. Run once before building.
set -euo pipefail
dir="$(cd "$(dirname "$0")" && pwd)/.data"
mkdir -p "$dir" && cd "$dir"
base=https://raw.githubusercontent.com/fawazahmed0
curl -fsSLo quransimple.json "$base/quran-api/1/editions/ara-quransimple.json"
for b in bukhari muslim tirmidhi abudawud ibnmajah nasai; do
  curl -fsSLo "ara-$b.json" "$base/hadith-api/1/editions/ara-$b.min.json"
done
npm pack --silent quran-json@3 >/dev/null && tar xzf quran-json-*.tgz && rm quran-json-*.tgz
