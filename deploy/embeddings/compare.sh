#!/bin/bash
# Compare the two dense models in isolation. No workspace data in the image.
set -euo pipefail
cd "$(dirname "$0")/../.."
file="${GENESIS_INDEX_ENV:-${XDG_CONFIG_HOME:-$HOME/.config}/genesis/indexes.env}"
compose=(docker compose --env-file "$file")
generation=$(python3 -c 'import json,uuid;print(uuid.UUID(json.load(open("demo1/.genesis/indexes.json"))["generation"]))')
{
  "${compose[@]}" exec -T embeddings python -c '
import os, json, urllib.request
queries=[("zajączek","Marcowy Zając"),("króliczek","Biały Królik"),("zwierzę z zegarkiem","Biały Królik"),("spóźniony królik","Biały Królik"),("March Hare","Marcowy Zając"),("White Rabbit","Biały Królik"),("kot który znika","Kot z Cheshire"),("szalona herbatka","Kapelusznik")]
def vector(q):
    req=urllib.request.Request("http://127.0.0.1:8091/embed",data=json.dumps({"texts":[q],"query":True}).encode(),headers={"Authorization":"Bearer "+os.environ["GENESIS_EMBED_TOKEN"]})
    return json.load(urllib.request.urlopen(req,timeout=60))["vectors"][0]
model=json.load(urllib.request.urlopen("http://127.0.0.1:8091/health",timeout=10))["model"]
print(json.dumps([model,[[q,label,vector(q)] for q,label in queries]]))'
  "${compose[@]}" exec -T pgvector psql -U genesis -d genesis -At -v ON_ERROR_STOP=1 -c "SELECT json_build_array(label,body,embedding::real[]) FROM genesis_nodes JOIN genesis_vectors USING(space,hash) WHERE generation='$generation' AND kind IN ('artifact','section') AND NOT draft ORDER BY id"
} | docker run --rm --network none -i --read-only -v "$PWD/deploy/embeddings:/bench:ro" genesis-bge-compare:local
