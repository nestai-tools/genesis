#!/bin/bash
# Compare the two dense models in isolation. No workspace data in the image.
set -euo pipefail
if [[ $# != 2 ]]; then
  echo "Usage: $0 WORKSPACE_DIRECTORY QUERIES.json" >&2
  exit 2
fi
queries=$(realpath -- "$2")
generation=$(python3 -c 'import json,sys,uuid;print(uuid.UUID(json.load(open(sys.argv[1]))["generation"]))' "$1/.genesis/indexes.json")
cd "$(dirname "$0")/../.."
file="${GENESIS_INDEX_ENV:-${XDG_CONFIG_HOME:-$HOME/.config}/genesis/indexes.env}"
compose=(docker compose --env-file "$file")
{
  "${compose[@]}" exec -T embeddings python -c '
import os, json, sys, urllib.request
queries = json.load(sys.stdin)
if not isinstance(queries, list) or not queries or not all(
    isinstance(pair, list) and len(pair) == 2 and
    all(isinstance(s, str) and s.strip() for s in pair)
    for pair in queries
):
    sys.exit("Expected a JSON array of [query, label] pairs.")
def vector(q):
    req=urllib.request.Request("http://127.0.0.1:8091/embed",data=json.dumps({"texts":[q],"query":True}).encode(),headers={"Authorization":"Bearer "+os.environ["GENESIS_EMBED_TOKEN"]})
    return json.load(urllib.request.urlopen(req,timeout=60))["vectors"][0]
model=json.load(urllib.request.urlopen("http://127.0.0.1:8091/health",timeout=10))["model"]
print(json.dumps([model,[[q,label,vector(q)] for q,label in queries]]))' < "$queries"
  "${compose[@]}" exec -T pgvector psql -U genesis -d genesis -At -v ON_ERROR_STOP=1 -c "SELECT json_build_array(label,body,embedding::real[]) FROM genesis_nodes JOIN genesis_vectors USING(space,hash) WHERE generation='$generation' AND kind IN ('artifact','section') AND NOT draft ORDER BY id"
} | docker run --rm --network none -i --read-only -v "$PWD/deploy/embeddings:/bench:ro" genesis-bge-compare:local
