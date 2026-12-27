"""Exercise an installed or extracted native Genesis CLI with real HTTP, no AI."""
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from urllib.error import HTTPError
from urllib.request import build_opener, ProxyHandler, Request


def test(binary):
    http = build_opener(ProxyHandler({}))
    with tempfile.TemporaryDirectory(prefix="Genesis HTTP ") as work:
        calls = Path(work) / "calls"
        calls.mkdir()
        env = dict(os.environ, XDG_DATA_HOME=work, XDG_CONFIG_HOME=work,
                   APPDATA=work, LOCALAPPDATA=work, HOME=work)
        env.pop("GENESIS_SERVE_TOKEN", None)
        proc = subprocess.Popen([binary, "serve", "--port", "0", "--root", str(calls), "--write"],
                                cwd=work, env=env, stdout=subprocess.PIPE,
                                text=True, encoding="utf-8")
        try:
            match = re.search(r"http://127\.0\.0\.1:\d+(?=/v[12]\b)", proc.stdout.readline())
            if not match:
                raise RuntimeError("genesis serve did not report a listening address")
            host = match.group()
            url = host + "/v1"
            secret = Path(proc.stdout.readline().strip().split(" · ", 1)[1])
            token = secret.read_text()
            if os.name == "posix":
                assert secret.stat().st_mode & 0o077 == 0
            try:
                http.open(url + "/health", timeout=10)
                raise AssertionError("unauthenticated request accepted")
            except HTTPError as err:
                assert err.code == 401

            def request(path, body=None, stream=False):
                headers = {"Authorization": f"Bearer {token}"}
                if isinstance(body, dict):
                    headers["Content-Type"] = "application/json"
                    body = json.dumps(body).encode()
                elif body is not None:
                    headers["Content-Type"] = "application/octet-stream"
                req = Request(url + path, data=body, headers=headers)
                with http.open(req, timeout=30) as reply:
                    if stream:
                        assert reply.headers.get_content_type() == "text/event-stream"
                        return reply.read()
                    return json.load(reply)

            health = request("/health")
            assert health["write"] and not health["allow_ai"]
            base = "/workspaces/grants-test"
            request("/workspaces", {"name": "grants-test", "profiles": ["grants"]})
            workspaces = request("/workspaces")
            assert len(workspaces) == 1 and workspaces[0]["name"] == "grants-test"
            assert "sqlite" in workspaces[0] and "nodes" in workspaces[0]
            assert "search_entries" not in workspaces[0]
            req = Request(host + "/v2/workspaces", headers={"Authorization": f"Bearer {token}"})
            with http.open(req, timeout=30) as reply:
                assert reply.headers.get_content_type() == "application/vnd.genesis.flatbuffers"
                frame = reply.read()
                assert int.from_bytes(frame[:4], "little") == len(frame) - 4
                assert frame[8:12] == b"GNS1" and b"grants-test" in frame
                assert b"sqlite" in frame and b"nodes" in frame and b"search_entries" not in frame
            request(base + "/documents?id=sample&filename=source.md", b"# Test\n\nExample.")
            assert request(base + "/documents")[0]["id"] == "sample"
            assert request(base + "/status")["documents"][0]["id"] == "sample"
            job = request(base + "/runs", {"action": "project.build", "input": {"name": "knowledge"}})
            route = "/runs/" + job["id"]
            assert b"event: finished" in request(route + "/events", stream=True)
            assert request(route)["state"] == "complete"
            request(base + "/actions", {"action": "project.read",
                                        "input": {"name": "knowledge", "path": "index.md"}})
        finally:
            proc.terminate()
            proc.wait(timeout=20)
        if os.name == "posix":
            assert proc.returncode == 0 and not secret.exists()
        print(f"Genesis {health['version']} HTTP, auth, import, SDK and SSE passed")


if __name__ == "__main__":
    test(Path(sys.argv[1]).resolve())
