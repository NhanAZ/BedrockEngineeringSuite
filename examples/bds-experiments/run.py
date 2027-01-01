"""Run bounded GameTest experiments on existing, disposable managed BDS instances."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import queue
import re
import subprocess
import tempfile
import threading
import time

SCHEMA = "bedrock-engineering-suite.bds-experiments.v1"
LIMIT = 2 << 20


def sha(path):
    h = hashlib.sha256()
    with Path(path).open("rb") as stream:
        for data in iter(lambda: stream.read(1 << 20), b""):
            h.update(data)
    return h.hexdigest()


class MCP:
    def __init__(self, executable, root):
        self.process = subprocess.Popen([str(executable), "golem", "mcp", "--bds-root", str(root),
                                         "--timeout", "90s"], stdin=subprocess.PIPE,
                                        stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        self.lines = queue.Queue(maxsize=16)
        self.counter = 0

        def read():
            try:
                while line := self.process.stdout.readline(LIMIT + 1):
                    if len(line) > LIMIT:
                        self.lines.put(None)
                        return
                    self.lines.put(line, timeout=1)
            finally:
                try:
                    self.lines.put(None, timeout=1)
                except queue.Full:
                    pass

        threading.Thread(target=read, daemon=True).start()
        try:
            self.request("initialize", {"protocolVersion": "2025-03-26", "capabilities": {},
                                       "clientInfo": {"name": "bds-experiments", "version": "1"}})
            self.send({"jsonrpc": "2.0", "method": "notifications/initialized"})
        except Exception:
            self.close()
            raise

    def send(self, message):
        self.process.stdin.write((json.dumps(message) + "\n").encode())
        self.process.stdin.flush()

    def request(self, method, params):
        self.counter += 1
        self.send({"jsonrpc": "2.0", "id": self.counter, "method": method, "params": params})
        deadline = time.monotonic() + 120
        while time.monotonic() < deadline:
            try:
                line = self.lines.get(timeout=max(0.01, deadline - time.monotonic()))
            except queue.Empty as error:
                raise TimeoutError("MCP response timeout") from error
            if line is None:
                raise RuntimeError("MCP stream closed or exceeded limit")
            message = json.loads(line)
            if "id" not in message:
                continue
            if message["id"] != self.counter or "error" in message:
                raise RuntimeError("MCP request failed")
            return message["result"]
        raise TimeoutError("MCP response timeout")

    def tool(self, name, arguments):
        result = self.request("tools/call", {"name": name, "arguments": arguments})
        if result.get("isError"):
            raise RuntimeError(f"{name} failed")
        if "structuredContent" in result:
            return result["structuredContent"]
        return json.loads(result["content"][0]["text"])

    def close(self):
        if self.process.stdin:
            self.process.stdin.close()
        try:
            self.process.wait(timeout=25)
        except subprocess.TimeoutExpired:
            self.process.terminate()
            self.process.wait(timeout=10)
            raise RuntimeError("MCP shutdown timed out")
        if self.process.returncode != 0:
            raise RuntimeError("MCP exited unsuccessfully")


def validate(manifest):
    if manifest.get("schema") != SCHEMA or not 1 <= len(manifest.get("cases", [])) <= 256:
        raise ValueError("invalid experiment manifest")
    names = set()
    for case in manifest["cases"]:
        name = case["instance"]
        if not isinstance(name, str) or name.lower() in names or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,63}", name):
            raise ValueError("instances must have distinct valid names")
        names.add(name.lower())
        if not 1 <= len(case["steps"]) <= 256:
            raise ValueError("each case needs 1 to 256 steps")
        for step in case["steps"]:
            command = step["command"]
            marker = step["expect"]
            if (not isinstance(command, str) or not command.startswith("gametest ") or len(command) > 1024
                    or any(ord(c) < 32 for c in command) or not isinstance(marker, str)
                    or not 1 <= len(marker) <= 1024):
                raise ValueError("invalid GameTest step")
            checks = step.get("equals", {})
            if not isinstance(checks, dict) or len(checks) > 128 or any(
                    not isinstance(p, str) or not p.startswith("/") or len(p) > 1024 or re.search(r"~(?![01])", p)
                    or isinstance(v, (dict, list)) for p, v in checks.items()):
                raise ValueError("equals must map JSON pointers to scalar values")


def pointer_value(value, pointer):
    for part in pointer[1:].split("/"):
        part = part.replace("~1", "/").replace("~0", "~")
        if isinstance(value, list):
            if not part.isascii() or not part.isdecimal() or str(int(part)) != part:
                raise KeyError(part)
            value = value[int(part)]
        else:
            value = value[part]
    return value


def wait_marker(tool, name, previous, marker, seconds, checks=None):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        result = tool("bds_log_tail", {"name": name, "max_bytes": 65536})
        tail = result["tail"]
        if not tail.startswith(previous):
            raise RuntimeError("log window changed or overflowed")
        appended = tail[max(0, len(previous) - len(marker) + 1):]
        for line in appended.splitlines(keepends=True):
            if marker not in line or not line.endswith(("\n", "\r")):
                continue
            if checks:
                try:
                    payload, _ = json.JSONDecoder().raw_decode(line.split(marker, 1)[1].lstrip())
                    for pointer, expected in checks.items():
                        actual = pointer_value(payload, pointer)
                        if type(actual) is not type(expected) or actual != expected:
                            raise ValueError("assertion mismatch")
                except (ValueError, KeyError, IndexError, TypeError) as error:
                    raise RuntimeError("GameTest result assertion failed") from error
            return tail
        time.sleep(0.25)
    raise TimeoutError("GameTest result marker not observed")


def run_case(tool, case, seconds):
    name = case["instance"]
    tool("bds_start_instance", {"name": name})
    try:
        previous = tool("bds_log_tail", {"name": name, "max_bytes": 65536})["tail"]
        for step in case["steps"]:
            tool("bds_gametest", {"name": name, "command": step["command"]})
            previous = wait_marker(tool, name, previous, step["expect"], seconds, step.get("equals"))
    finally:
        tool("bds_stop_instance", {"name": name})


def save(path, value):
    with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=path.parent,
                                     prefix=".experiment-", delete=False) as stream:
        temp = Path(stream.name)
        try:
            json.dump(value, stream, indent=2)
            stream.write("\n")
        except Exception:
            stream.close()
            temp.unlink(missing_ok=True)
            raise
    try:
        os.replace(temp, path)
    finally:
        temp.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--suite", type=Path, required=True)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--timeout", type=int, default=60)
    parser.add_argument("--resume", action="store_true")
    parser.add_argument("--retry-failed", action="store_true", help="retry after resetting the failed disposable world")
    args = parser.parse_args()
    if not 1 <= args.timeout <= 600 or args.manifest.stat().st_size > LIMIT:
        parser.error("invalid timeout or manifest size")
    manifest = json.loads(args.manifest.read_bytes())
    validate(manifest)
    identity = {"manifest_sha256": sha(args.manifest), "suite_sha256": sha(args.suite), "timeout": args.timeout,
                "root_sha256": hashlib.sha256(os.path.normcase(str(args.root.resolve())).encode()).hexdigest()}
    if args.resume:
        report = json.loads(args.report.read_bytes())
        if report["schema"] != SCHEMA or report["identity"] != identity:
            parser.error("checkpoint identity does not match")
    else:
        if args.report.exists():
            parser.error("report already exists")
        report = {"schema": SCHEMA, "identity": identity, "cases": []}
    client = MCP(args.suite.resolve(), args.root.resolve())
    try:
        instances = {s["instance"]["name"].lower(): s for s in client.tool("bds_list_instances", {})["instances"]}
        receipts = {}
        for case in manifest["cases"]:
            name = case["instance"]
            instance = instances.get(name.lower())
            if not instance or instance["state"] != "stopped":
                raise RuntimeError("all instances must exist and be stopped")
            receipts[name] = {"archive_sha256": instance["instance"]["archive_sha256"],
                              "version": instance["instance"]["build"]["version"]}
        if args.resume and report.get("archives") != receipts:
            raise RuntimeError("checkpoint BDS builds changed")
        report["archives"] = receipts
        passed = {c["instance"] for c in report["cases"] if c["status"] == "pass"}
        if any(c["status"] != "pass" for c in report["cases"]) and not args.retry_failed:
            raise RuntimeError("reset failed worlds before using --retry-failed")
        report["cases"] = [c for c in report["cases"] if c["status"] == "pass"]
        save(args.report, report)
        for case in manifest["cases"]:
            if case["instance"] in passed:
                continue
            # Mark an interrupted run as requiring a reset before retrying.
            row = {"instance": case["instance"], "status": "incomplete"}
            report["cases"].append(row)
            save(args.report, report)
            run_case(client.tool, case, args.timeout)
            row["status"] = "pass"
            save(args.report, report)
    finally:
        client.close()


if __name__ == "__main__":
    main()
