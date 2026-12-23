"""Offline dense-only comparison for a selected workspace. The input is JSON Lines from compare.sh."""
import json
import sys
import time
import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer

active, queries = json.loads(next(sys.stdin))
entries = [json.loads(row) for row in sys.stdin]
labels = [row[0] for row in entries]
tok = Tokenizer.from_file("tokenizer.json")
tok.enable_truncation(max_length=1024)
tok.enable_padding(pad_id=1, pad_token="<pad>")
opts = ort.SessionOptions()
opts.intra_op_num_threads = 4
session = ort.InferenceSession("model_int8.onnx", opts, providers=["CPUExecutionProvider"])


def encode(texts):
    output = np.empty((len(texts), 1024), dtype=np.float32)
    order = sorted(range(len(texts)), key=lambda i: len(texts[i]))
    for off in range(0, len(order), 8):
        batch = order[off:off+8]
        tokens = tok.encode_batch([texts[i] for i in batch])
        ids = np.asarray([t.ids for t in tokens], dtype=np.int64)
        args = dict(input_ids=ids, attention_mask=np.asarray([t.attention_mask for t in tokens], dtype=np.int64),
                    token_type_ids=np.zeros_like(ids))
        states = session.run(None, {k.name: args[k.name] for k in session.get_inputs()})[0]
        output[batch] = states[:, 0] if states.ndim == 3 else states
    return output / np.linalg.norm(output, axis=1, keepdims=True)


start = time.monotonic()
bge = encode([row[1] for row in entries])
print(len(entries), "entries, BGE-M3 encoding seconds", round(time.monotonic()-start, 2))
target = encode([q[0] for q in queries])
stored = np.array([row[2] for row in entries])
for i, (q, expected, vec) in enumerate(queries):
    print(q, "→", expected, end=" ")
    for model, scores in [(active, stored @ vec), ("BGE-M3", bge @ target[i])]:
        ranking = [labels[j] for j in np.argsort(-scores)]
        print(model, ranking.index(expected)+1, end=" ")
    print()
