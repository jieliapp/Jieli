"""Start an isolated localhost fixture for issue #1. Requires go, zstd and a built frontend."""

import base64
import hashlib
import json
import os
from pathlib import Path
import random
import socket
import sqlite3
import subprocess
import tempfile
import time
import urllib.request


def insert(connection, table, values):
    fields = {}
    for _, name, kind, required, default, primary in connection.execute(f"PRAGMA table_info({table})"):
        if name in values:
            fields[name] = values[name]
        elif name.endswith("_at"):
            fields[name] = "2026-01-01 00:00:00+00:00"
        elif not primary and default is None:
            fields[name] = 0 if kind.upper() in {"INTEGER", "NUMERIC", "BOOLEAN", "REAL"} else ""
    columns = ",".join(fields)
    marks = ",".join("?" for _ in fields)
    connection.execute(f"INSERT INTO {table} ({columns}) VALUES ({marks})", tuple(fields.values()))


def populate(database):
    text = base64.b64encode(random.Random(11).randbytes(13000)).decode() + "x" * 22550
    message = {"role": "assistant", "content": text}
    thought = {"role": "assistant", "content": [{"type": "thinking", "thinking": "thinking"}]}
    tool = {"role": "assistant", "content": [{"type": "tool_use", "id": "tool", "name": "sample"}]}
    result = {"role": "tool", "content": [{"type": "tool_result", "tool_use_id": "tool", "content": "cross-page output"}]}
    fixtures = {"large": [message] * 5073, "small": [{"role": "user", "content": "hello"}],
                "compact": [thought] * 99 + [tool, result] + [thought] * 199 + [{"role": "assistant", "content": "giant " + "x" * 1100000}]}
    fixtures["seams"] = [{"role": "user" if index % 100 == 0 else "assistant", "content": f"Message {index}"} for index in range(521)]
    fixtures["seams"][399:401] = [tool, result]
    marker = {"role": "assistant", "content": [{"type": "thinking", "thinking": "Keep this item open"}]}
    for name, call_position in [("work-seam", 199), ("tail-work", 200)]:
        fixtures[name] = [{"role": "user", "content": "First"}] + [thought] * (call_position - 1) + [tool, result, marker] + [thought] * (297 - call_position) + [{"role": "user", "content": "Last"}]
    with sqlite3.connect(database) as db:
        insert(db, "users", {"id": 1, "username": "reader"})
        compressed = {}
        for thread_id, (name, messages) in enumerate(fixtures.items(), 1):
            insert(db, "threads", {"id": thread_id, "user_id": 1, "provider": "codex", "title": name,
                   "provider_thread_id": "T-" + name, "share_slug": name, "visibility": "unlisted",
                   "search_text": "\n".join(text for _ in messages) if name == "large" else name, "message_count": len(messages)})
            for index, raw in enumerate(messages):
                key = id(raw)
                if key not in compressed:
                    payload = json.dumps(raw, separators=(",", ":")).encode()
                    compressed[key] = (subprocess.check_output(["zstd", "-q", "-c", "--stream-size="+str(len(payload))], input=payload), hashlib.sha256(payload).hexdigest())
                blob, digest = compressed[key]
                insert(db, "thread_messages", {"thread_id": thread_id, "position": index, "role": raw["role"], "raw_zstd": blob, "content_hash": digest})
        plan = db.execute("EXPLAIN QUERY PLAN SELECT position, raw_zstd FROM thread_messages WHERE thread_id=1 AND position>0 AND deleted=0 ORDER BY position LIMIT 101").fetchall()
        print("Page query:", plan, flush=True)


def main():
    with tempfile.TemporaryDirectory(prefix="jieli-issue01-") as directory:
        root = Path(directory)
        binary = root / "jieli"
        subprocess.run(["go", "build", "-o", binary, "./cmd/server"], check=True, cwd=Path(__file__).resolve().parents[1])
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            port = listener.getsockname()[1]
        origin = f"http://127.0.0.1:{port}"
        database = root / "fixture.sqlite"
        with (root / "server.log").open("w+") as log:
            server = subprocess.Popen([binary], cwd=root, stdout=log, stderr=log,
                env={"PATH": os.environ["PATH"], "HOME": directory, "SQLITE_PATH": str(database), "HOST": "127.0.0.1",
                     "PORT": str(port), "SESSION_SECRET": "local-fixture-only", "GIN_MODE": "release"})
            try:
                for _ in range(100):
                    if server.poll() is not None:
                        log.seek(0)
                        raise RuntimeError(log.read())
                    try:
                        urllib.request.urlopen(origin + "/web/api/health", timeout=1).close()
                        break
                    except OSError:
                        time.sleep(0.1)
                else:
                    raise RuntimeError("Fixture startup timed out")
                populate(database)
                print(f"Open {origin}/threads/T-large or {origin}/web/share/compact", flush=True)
                input("Press Enter to stop and remove this temporary fixture.\n")
            finally:
                server.terminate()
                server.wait(timeout=10)


if __name__ == "__main__":
    main()
