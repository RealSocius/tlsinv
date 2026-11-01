#!/usr/bin/env bash
# Turn a run's raw pcaps into derived/ssl.parquet. Safe to repeat.
#   ingest/process.sh runs/<run>
#
# raw/ is never written except to seal it: a site run's pcaps are checksummed
# and made read-only as soon as the sensor has moved on to the next file.
# derived/ can be deleted and rebuilt from raw/ at any time.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
dir="$(cd "${1:?usage: process.sh <run dir>}" && pwd)"
cd "$dir"

# The newest pcap of a running site capture is still being written.
pcaps="$(ls raw/*.pcap raw/pcap/*.pcap 2>/dev/null | sort || true)"
[ -n "$pcaps" ] || { echo "$dir: no pcaps" >&2; exit 1; }
if [ "$(jq -r .profile meta.json)" = site ] \
   && [ "$(docker container inspect -f '{{.State.Running}}' tlsinv-sensor 2>/dev/null)" = true ]; then
  pcaps="$(echo "$pcaps" | sed '$d')"
fi

for p in $pcaps; do
  grep -q " $p\$" SHA256SUMS || { chmod u+w SHA256SUMS; shasum -a 256 "$p" >> SHA256SUMS; chmod a-w "$p" SHA256SUMS; }
done

# Every derived file must come from the same Zeek and plugin build, or a JA4
# difference between two hours could be an artefact of reprocessing.
mkdir -p derived/ssl
provenance="$(docker run --rm tlsinv-sensor sh -c 'zeek --version; zkg list' \
  | jq -R -s --arg image "$(docker image inspect tlsinv-sensor --format '{{.Id}}')" \
      '{ image: $image, versions: (split("\n") | map(select(length > 0))) }')"
if [ -f derived/provenance.json ]; then
  [ "$(jq -S . derived/provenance.json)" = "$(echo "$provenance" | jq -S .)" ] \
    || { echo "$dir/derived was built by another sensor image; delete derived/ to rebuild" >&2; exit 1; }
else
  echo "$provenance" > derived/provenance.json
fi

for p in $pcaps; do
  out="derived/ssl/$(basename "$p" .pcap).json"
  [ -f "$out" ] || { "$here/pcap_to_json.sh" "$p" > "$out.tmp" 2> "${out%.json}.log" && mv "$out.tmp" "$out"; }
done

# filename() keeps the source pcap next to every record: a lab pcap is named
# after its machine, a site pcap after its hour.
duckdb -c "COPY (SELECT * REPLACE (regexp_extract(filename, '([^/]+)\.json$', 1) AS filename)
                FROM read_json_auto('derived/ssl/*.json', filename = true, union_by_name = true))
           TO 'derived/ssl.parquet' (FORMAT parquet)"
echo "$dir/derived/ssl.parquet: $(duckdb -noheader -list -c "SELECT count(*) FROM 'derived/ssl.parquet'") records"
