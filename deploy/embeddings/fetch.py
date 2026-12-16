"""Download pinned ONNX weights during the image build, never at query time."""
import hashlib
import pathlib
import urllib.request
import shutil
import sys

url = "https://huggingface.co/onnx-community/Qwen3-Embedding-0.6B-ONNX/resolve/c25a394dd583836952667c12f008335071b3f43d/"
files = (
    ("onnx/model_uint8.onnx", "87cd124e0ef1fd1f223ebc283efccbaeac386d0b08344701c46975d0657b591f"),
    ("tokenizer.json", "def76fb086971c7867b829c23a26261e38d9d74e02139253b38aeb9df8b4b50a"),
)
if sys.argv[1:] == ["bge-m3"]:
    url = "https://huggingface.co/Xenova/bge-m3/resolve/4de13258303883538bd53b696b452bf8099f0858/"
    files = (
        ("onnx/model_int8.onnx", "a206e10e995aa2a833924bcd725ba5dd6c3425cd34bac3cf2b5677cd2a1c51d6"),
        ("tokenizer.json", "6710678b12670bc442b99edc952c4d996ae309a7020c1fa0096dd245c2faf790"),
    )
for name, checksum in files:
    path = pathlib.Path(pathlib.Path(name).name)
    with urllib.request.urlopen(url + name, timeout=300) as src, path.open("wb") as target:
        shutil.copyfileobj(src, target)
    with path.open("rb") as src:
        if hashlib.file_digest(src, "sha256").hexdigest() != checksum:
            raise RuntimeError("Bad SHA-256 for " + name)
