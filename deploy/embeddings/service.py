"""Local Qwen3-Embedding-0.6B. Inputs are never logged or sent upstream."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import hmac
import json
import os
import threading
import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer

model = "qwen3-embedding-0.6b-c25a394-u8-last-v1"
instruction = "Instruct: Given a search query, retrieve relevant passages or entities from a multilingual document collection.\nQuery:"
tokenizer = Tokenizer.from_file("tokenizer.json")
tokenizer.no_truncation()
tokenizer.no_padding()
eos = tokenizer.token_to_id("<|endoftext|>")
settings = ort.SessionOptions()
settings.intra_op_num_threads = int(os.environ.get("GENESIS_EMBED_THREADS", "8"))
session = ort.InferenceSession("model_uint8.onnx", settings, providers=["CPUExecutionProvider"])
cache_keys = [x.name for x in session.get_inputs() if x.name.startswith("past_key_values.")]
# Each request yields after one model batch. Interactive queries have
# priority over the next batch of a long workspace rebuild.
condition = threading.Condition()
waiting_queries = 0
busy = False


def run_batch(batch, query):
    global busy, waiting_queries
    with condition:
        if query:
            waiting_queries += 1
        condition.wait_for(lambda: not busy and (query or waiting_queries == 0))
        if query:
            waiting_queries -= 1
        busy = True
    try:
        return encode_batch(batch)
    finally:
        with condition:
            busy = False
            condition.notify_all()


def encode_batch(batch):
    # Right padding keeps positions and the causal prefix intact. Select
    # the final real token (EOS), even though pad and EOS share their ID.
    n = len(batch)
    lengths = np.array([len(row) for row in batch], dtype=np.int64)
    width = int(lengths.max())
    ids = np.full((n, width), eos, dtype=np.int64)
    for i, row in enumerate(batch):
        ids[i, :len(row)] = row
    positions = np.arange(width, dtype=np.int64)
    empty = np.empty((n, 8, 0, 128), dtype=np.float32)
    inputs = {key: empty for key in cache_keys}
    inputs.update(input_ids=ids, attention_mask=(positions < lengths[:, None]).astype(np.int64),
                  position_ids=np.tile(positions, (n, 1)))
    states, = session.run(["last_hidden_state"], inputs)
    return states[np.arange(n), lengths - 1]


def embed(texts, query):
    # Add instructions only to queries. The pinned tokenizer normally
    # appends EOS itself, so split without specials and append it exactly once.
    prefix = tokenizer.encode(instruction, add_special_tokens=False).ids if query else []
    size = 511 - len(prefix)
    chunks = []
    for i, t in enumerate(tokenizer.encode_batch(texts, add_special_tokens=False)):
        ids = t.ids
        for offset in range(0, max(1, len(ids)), size):
            chunks.append((i, prefix + ids[offset:offset+size] + [eos]))
    chunks.sort(key=lambda c: len(c[1]))
    result = np.zeros((len(texts), 1024), dtype=np.float32)
    start = 0
    while start < len(chunks):
        end = start + 1
        while end < len(chunks) and end - start < 16 and (end-start+1) * len(chunks[end][1]) <= 1024:
            end += 1
        batch = chunks[start:end]
        vectors = run_batch([ids for _, ids in batch], query)
        for (i, _), v in zip(batch, vectors):
            result[i] += v
        start = end
    norms = np.linalg.norm(result, axis=1, keepdims=True)
    if not np.all(np.isfinite(norms) & (norms > 0)):
        raise ValueError("invalid encoder output")
    return (result / norms).tolist()


class API(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, code, body):
        data = json.dumps(body, allow_nan=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        self.send(200 if self.path == "/health" else 404, {"model": model, "dimensions": 1024})

    def do_POST(self):
        if self.path != "/embed" or not hmac.compare_digest(self.headers.get("Authorization", ""), token):
            return self.send(403, {})
        try:
            n = int(self.headers["Content-Length"])
            if not 0 < n <= 4_000_000:
                return self.send(413, {})
            request = json.loads(self.rfile.read(n))
            texts = request["texts"]
            if not isinstance(texts, list) or not 1 <= len(texts) <= 128 or not all(isinstance(t,str) for t in texts):
                return self.send(400, {})
            query = request.get("query", False)
            if not isinstance(query, bool):
                return self.send(400, {})
            vectors = embed(texts, query)
            self.send(200, {"model": model, "vectors": vectors})
        except (ValueError, KeyError, TypeError):
            self.send(400, {})


if __name__ == "__main__":
    token = "Bearer " + os.environ["GENESIS_EMBED_TOKEN"]
    ThreadingHTTPServer(("0.0.0.0", 8091), API).serve_forever()
