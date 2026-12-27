#!/usr/bin/env python3
"""Offline test double for the JSON interface used by ai.Local.

Installed only on the benchmark subprocess PATH. Unknown tasks fail closed.
Use the original response bytes as tickets and local temporal IDs depend on them.
"""
import json
from pathlib import Path
import sys

if sys.argv[1:] == ["login", "status"]:
    print("Offline test fixture")
    sys.exit(0)
if sys.argv[1:2] != ["exec"] or "--output-last-message" not in sys.argv:
    sys.exit("Unexpected benchmark request")
schema = json.loads(Path("schema.json").read_text())
prompt = sys.stdin.read()
data = json.loads(prompt.split("\nInput JSON\n")[-1])
keys = set(schema.get("properties", {}))
if "blocks" in data and "active" in data:
    name = "schema-discovery"
elif "blocks" in data and "sections" not in data and "stage" not in data:
    name = "structure"
elif "blocks" in data and "stage" not in data:
    name = {1: "knowledge-1", 28: "knowledge-2"}[data["blocks"][0]["id"]]
elif "verdicts" in keys:
    name = "verdicts"
elif "events" in keys:
    name = "temporal"
else:
    sys.exit(f"Unexpected task {list(data)}, schema {keys}")
reply = (Path(__file__).resolve().parent / "replies" / (name + ".json")).read_bytes()
# The grants vocabulary changes knowledge tickets and therefore the
# ordering of local IDs. Rebind the *same* recorded participants by name,
# leaving every date, quote and other recorded value untouched.
if name == "temporal":
    names = {"#14": "Wniosek o mikrogrant", "#15": "Nabór wniosków", "#19": "Warsztaty",
             "#20": "Raport", "#26": "Ostatnia transza", "#28": "Wyjątek transportowy",
             "#29": "Pisemna zgoda fundacji"}
    local = {label: code for block in data["blocks"] for code, label in block["artifacts"].items() if label}
    temporal = json.loads(reply)
    if any(code != local[label] for code, label in names.items()):
        for event in temporal["events"]:
            event["artifact"] = local[names[event["artifact"]]]
        reply = json.dumps(temporal, ensure_ascii=False, separators=(",", ":")).encode()
if "result" in keys:
    reply = b'{"result":' + reply + b'}'
Path("answer.json").write_bytes(reply)
