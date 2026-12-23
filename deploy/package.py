"""Build self-contained, per-user Genesis releases using only Go and Python."""
from concurrent.futures import ThreadPoolExecutor
from hashlib import sha256
from pathlib import Path
import os
import re
import shutil
import subprocess
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
VERSION = os.environ.get("GENESIS_VERSION", "dev")
if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.+-]{0,79}", VERSION):
    raise ValueError("Invalid GENESIS_VERSION")


def checksum(path):
    return f"{sha256(path.read_bytes()).hexdigest()}  {path.name}\n"


def build(target):
    system, arch = target
    name = f"genesis-{system}-{arch}"
    out = DIST / name
    out.mkdir(exist_ok=True, parents=True)
    windows = system == "windows"
    binary = out / ("genesis.exe" if windows else "genesis")
    script = out / ("install.ps1" if windows else "install.sh")
    env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0")
    version_flag = "-X github.com/nestai-tools/genesis/internal/adapters/cli.Version=" + VERSION
    subprocess.run(["go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w " + version_flag,
                    "-o", binary, "./cmd/genesis"], cwd=ROOT, env=env, check=True)
    shutil.copyfile(ROOT / script.name, script)
    if not windows:
        script.chmod(0o755)
    docs = out / "INSTALL.md"
    shutil.copyfile(ROOT / "docs" / "installation.md", docs)
    license_file = out / "LICENSE"
    shutil.copyfile(ROOT / "LICENSE", license_file)
    files = [binary, script, docs, license_file]
    manifest = out / "SHA256SUMS"
    manifest.write_bytes("".join(map(checksum, files)).encode())
    files.append(manifest)
    if windows:
        archive = DIST / (name + ".zip")
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as z:
            for file in files:
                z.write(file, file.name)
    else:
        archive = DIST / (name + ".tar.gz")
        with tarfile.open(archive, "w:gz") as t:
            for file in files:
                t.add(file, arcname=file.name)
    print(archive, flush=True)
    return checksum(archive)


if __name__ == "__main__":
    targets = [(s, a) for s in ("linux", "windows", "darwin") for a in ("amd64", "arm64")]
    with ThreadPoolExecutor(max_workers=2) as pool:
        sums = "".join(pool.map(build, targets))
    (DIST / "SHA256SUMS").write_bytes(sums.encode())
