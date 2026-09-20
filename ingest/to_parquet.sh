#!/usr/bin/env bash
# Zeek JSON log -> Parquet.
#   ingest/to_parquet.sh logs/ssl.log data/ssl.parquet
#
# read_json_auto derives the schema from the log itself, so adding a JA4+ field
# in the Zeek config needs no change here.
set -euo pipefail

src="${1:?usage: to_parquet.sh <zeek-json-log> <out.parquet>}"
dst="${2:?usage: to_parquet.sh <zeek-json-log> <out.parquet>}"

mkdir -p "$(dirname "$dst")"
duckdb -c "COPY (SELECT * FROM read_json_auto('$src')) TO '$dst' (FORMAT parquet)"
