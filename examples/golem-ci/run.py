"""Run the Golem CI example against fresh, locally supplied server PHARs."""

import argparse
import hashlib
import json
import math
import re
import shutil
import socket
import subprocess
import tempfile
import time
from datetime import datetime, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
LIMIT = 16 * 1024 * 1024
IDENTIFIER = re.compile(r"[A-Za-z0-9_.-]{1,80}")
KINDS = {"runtime.start", "request", "response", "event", "request.rejected",
         "runtime.stop", "script.source"}


class RunError(Exception):
    def __init__(self, status, step=None):
        self.status, self.step = status, step
        super().__init__(status)


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as source:
        for block in iter(lambda: source.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def read_bounded(path):
    if path.stat().st_size > LIMIT:
        raise RunError("resource_limit")
    return path.read_bytes()


def load_cases(manifest):
    document = json.loads(read_bounded(manifest))
    if document["schema"] != "bedrock-engineering-suite.golem-ci-example.v1":
        raise ValueError("unsupported example manifest")
    cases, names = [], set()
    for case in document["cases"]:
        name = case["name"]
        if not IDENTIFIER.fullmatch(name) or name in names:
            raise ValueError("invalid or duplicate case name")
        names.add(name)
        path = (manifest.parent / case["scenario"]).resolve()
        if not path.is_relative_to(manifest.parent.resolve()):
            raise ValueError("scenario must be inside the manifest directory")
        requests = [json.loads(line) for line in read_bounded(path).splitlines() if line.strip()]
        ids = [r["id"] for r in requests]
        if (not requests or len(ids) != len(set(ids))
                or any(not IDENTIFIER.fullmatch(i) for i in ids)
                or not any(r["op"] in ("assert", "waitFor") for r in requests)):
            raise ValueError("scenario requires unique IDs and an assertion")
        checks = case.get("events", [])
        for check in checks:
            if (check["response_id"] not in ids or not isinstance(check["class"], str)
                    or check["cancelled"] not in (None, True, False)):
                raise ValueError("invalid event check")
        cases.append((name, path, requests, checks))
    if not cases:
        raise ValueError("empty suite")
    return cases


def check_responses(raw, requests, checks, exit_code):
    try:
        responses = [json.loads(line) for line in raw.splitlines() if line.strip()]
        for index, response in enumerate(responses):
            if index >= len(requests) or response["id"] != requests[index]["id"]:
                raise RunError("invalid_response")
            if response["ok"] is not True:
                code = (response.get("failure") or {}).get("code")
                op = requests[index]["op"]
                status = {"unsupported_action": "unsupported", "deadline_exceeded": "request_timeout",
                          "cancelled": "cancelled", "resource_limit": "resource_limit"}.get(code)
                if status is None:
                    status = "assertion_failed" if op in ("assert", "waitFor") else "action_failed"
                raise RunError(status, response["id"])
        if exit_code != 0:
            raise RunError("client_failed")
        if len(responses) != len(requests):
            raise RunError("incomplete_response")
        by_id = {r["id"]: r for r in responses}
        previous = {}
        for check in checks:
            events = by_id[check["response_id"]]["result"]["events"]
            cursor, position = previous.get(check["response_id"], (0, -1))
            match = next(((index, e) for index, e in enumerate(events) if index > position and
                          e.get("class") == check["class"] and
                          e.get("cancelled") is check["cancelled"] and
                          type(e.get("sequence")) is int and e["sequence"] > cursor), None)
            if match is None:
                raise RunError("event_failed", check["response_id"])
            previous[check["response_id"]] = (match[1]["sequence"], match[0])
    except (ValueError, KeyError, TypeError, AttributeError) as error:
        raise RunError("invalid_response") from error


def stop_process(process):
    if process is None:
        return
    if process.poll() is None:
        try:
            process.stdin.write(b"stop\n")
            process.stdin.flush()
        except (BrokenPipeError, OSError):
            pass
        try:
            process.wait(timeout=15)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait(timeout=10)
            raise RunError("shutdown_timeout")
    if process.stdin:
        process.stdin.close()
    if process.returncode != 0:
        raise RunError("server_exit")


def server_log_summary(root):
    path = root / "server.log"
    if not path.exists():
        return None
    try:
        log = read_bounded(path).decode("utf-8", errors="replace")
    except RunError:
        return {"truncated": True}
    # Export classifications only. Server messages may contain private values.
    return {"truncated": False,
            "errors": len(re.findall(r"\b(?:ERROR|CRITICAL|FATAL)\b", log)),
            "warnings": len(re.findall(r"\bWARNING\b", log)),
            "bind_failed": "address already in use" in log.lower(),
            "php_fatal": "fatal error" in log.lower(),
            "plugin_load_failed": bool(re.search(r"(?:could not|failed to) load plugin", log, re.I))}


def journal_summary(root, output, case):
    files = list(root.glob("plugin_data/GolemAgent/journal-*.jsonl"))
    if not files:
        files = list(root.glob("plugins/GolemAgent/journal-*.jsonl"))
    if len(files) != 1:
        raise RunError("missing_journal")
    last_sequence, last_elapsed, boot = 0, -1, None
    summary = []
    for line in read_bounded(files[0]).splitlines():
        try:
            row = json.loads(line)
            sequence, tick, kind = row["sequence"], row["tick"], row["kind"]
            elapsed = int(row["elapsed_nano"])
            if boot is None:
                boot = row["boot"]
            if (not isinstance(boot, str) or not boot or row["boot"] != boot or
                    row["schema"] != "bedrockdebugproxy.golem.v1" or
                    row["adapter_schema"] != "bedrockdebugproxy.golem.v2" or
                    sequence != last_sequence + 1 or elapsed < last_elapsed or not isinstance(tick, int) or
                    (sequence == 1 and kind != "runtime.start")):
                raise ValueError()
            last_sequence, last_elapsed = sequence, elapsed
            # Only fixed kinds and numeric metadata are exported. Payloads stay private.
            summary.append(json.dumps({"case": case, "sequence": sequence, "tick": tick,
                                       "kind": kind if kind in KINDS else "other"}) + "\n")
        except (ValueError, TypeError, KeyError) as error:
            raise RunError("invalid_journal") from error
    if not last_sequence:
        raise RunError("invalid_journal")
    output.writelines(summary)


def run_case(args, target, case, work, journal):
    name, scenario, requests, checks = case
    started = time.monotonic()
    result = {"name": name, "scenario_sha256": digest(scenario), "status": "setup_failure"}
    server = client = None
    root = work / name
    try:
        root.mkdir()
        (root / "plugins").mkdir()
        shutil.copyfile(args.server, root / "PocketMine-MP.phar")
        for plugin in ("Golem.phar", "GolemAgent.phar"):
            shutil.copyfile(args.plugins / plugin, root / "plugins" / plugin)
        if args.plugin:
            for plugin in args.plugin:
                shutil.copyfile(plugin, root / "plugins" / plugin.name)
            result["plugin_sha256"] = [digest(p) for p in args.plugin]
        else:
            fixture = root / "plugins" / "GolemCIFixture.phar"
            build = subprocess.run([args.php, "-d", "phar.readonly=0", str(HERE / "fixture/build.php"),
                                    str(fixture)], capture_output=True, timeout=30, check=False)
            if build.returncode:
                raise RunError("fixture_build_failed")
            result["plugin_sha256"] = [digest(fixture)]
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        (root / "server.properties").write_text(
            f"server-ip=127.0.0.1\nserver-port={port}\nenable-ipv6=off\nonline-mode=off\n"
            "enable-query=off\nlevel-name=ci\n", encoding="utf-8")
        (root / "pocketmine.yml").write_text(
            "settings:\n  enable-dev-builds: true\nauto-updater:\n  enabled: false\n"
            "anonymous-statistics:\n  enabled: false\nnetwork:\n  nethernet:\n    enabled: false\n"
            "    builtin-signaling:\n      enabled: false\n", encoding="utf-8")
        with (root / "server.log").open("wb") as log:
            server = subprocess.Popen([args.php, "PocketMine-MP.phar", "--no-wizard", "--disable-ansi"],
                                      cwd=root, stdin=subprocess.PIPE, stdout=log, stderr=subprocess.STDOUT)
            deadline = time.monotonic() + args.startup_timeout
            data = None
            while time.monotonic() < deadline:
                if server.poll() is not None:
                    raise RunError("server_exit")
                if (root / "server.log").stat().st_size > LIMIT:
                    raise RunError("resource_limit")
                for folder in ("plugin_data", "plugins"):
                    candidate = root / folder / "GolemAgent"
                    try:
                        ready = json.loads((candidate / "ready.json").read_bytes())
                        identity = ready["adapter"]["server"]
                        if identity != {"name": target["name"], "version": target["version"]}:
                            raise RunError("server_identity_mismatch")
                        data = candidate
                        break
                    except (FileNotFoundError, json.JSONDecodeError, KeyError):
                        continue
                if data:
                    break
                time.sleep(0.1)
            if data is None:
                raise RunError("startup_timeout")
            with (root / "responses.jsonl").open("wb") as stdout, (root / "client.log").open("wb") as stderr:
                client = subprocess.Popen([str(args.suite), "golem", "--data", str(data),
                                           "--input", str(scenario), "--timeout", "15s"],
                                          stdout=stdout, stderr=stderr)
                deadline = time.monotonic() + args.scenario_timeout
                while client.poll() is None:
                    if server.poll() is not None:
                        raise RunError("server_exit")
                    if time.monotonic() >= deadline:
                        raise RunError("scenario_timeout")
                    if any((root / f).stat().st_size > LIMIT for f in ("server.log", "responses.jsonl", "client.log")):
                        raise RunError("resource_limit")
                    time.sleep(0.05)
                check_responses(read_bounded(root / "responses.jsonl"), requests, checks, client.returncode)
            stop_process(server)
            server = None
        result["status"] = "pass"
    except RunError as error:
        result["status"] = error.status
        if error.step:
            result["failed_step"] = error.step
    except (OSError, ValueError, subprocess.TimeoutExpired):
        result["status"] = "setup_failure"
    finally:
        if client is not None and client.poll() is None:
            client.kill()
            client.wait(timeout=10)
        if server is not None:
            try:
                stop_process(server)
            except (RunError, OSError, subprocess.TimeoutExpired):
                result["cleanup"] = "failed"
                if result["status"] == "pass":
                    result["status"] = "cleanup_failure"
        try:
            journal_summary(root, journal, name)
            result["evidence"] = "verified"
        except (RunError, OSError):
            result["evidence"] = "unavailable"
            if result["status"] == "pass":
                result["status"] = "invalid_journal"
        try:
            result["server_log"] = server_log_summary(root)
        except OSError:
            result["server_log"] = None
        result["duration_ms"] = round((time.monotonic() - started) * 1000)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--server", required=True, type=lambda s: Path(s).resolve())
    parser.add_argument("--plugins", required=True, type=lambda s: Path(s).resolve())
    parser.add_argument("--suite", required=True, type=lambda s: Path(s).resolve())
    parser.add_argument("--output", required=True, type=lambda s: Path(s).resolve())
    parser.add_argument("--manifest", default=HERE / "suite.json", type=lambda s: Path(s).resolve())
    parser.add_argument("--plugin", action="append", type=lambda s: Path(s).resolve(),
                        help="local plugin PHAR; repeat to replace the example fixture")
    parser.add_argument("--target", choices=("pmmp", "axolotl"), default="pmmp")
    parser.add_argument("--php", default="php")
    parser.add_argument("--work-root", type=lambda s: Path(s).resolve())
    parser.add_argument("--keep-work", action="store_true", help="retain private raw logs and server files")
    parser.add_argument("--suite-revision", default=None)
    parser.add_argument("--summary", type=lambda s: Path(s).resolve(),
                        help="append a sanitized Markdown summary, such as GITHUB_STEP_SUMMARY")
    parser.add_argument("--startup-timeout", type=float, default=90)
    parser.add_argument("--scenario-timeout", type=float, default=120)
    args = parser.parse_args()
    if (not math.isfinite(args.startup_timeout) or not math.isfinite(args.scenario_timeout) or
            not 0 < args.startup_timeout <= 600 or not 0 < args.scenario_timeout <= 3600 or
            args.suite_revision is not None and not re.fullmatch(r"[0-9a-f]{40}", args.suite_revision)):
        parser.error("timeouts must be finite and bounded, and revision must be a full Git SHA")
    try:
        cases = load_cases(args.manifest)
        plugin_names = set()
        for plugin in args.plugin or []:
            name = plugin.name.lower()
            if (not re.fullmatch(r"[a-z0-9_.-]+\.phar", name) or name in plugin_names or
                    name in {"golem.phar", "golemagent.phar"}):
                raise ValueError("invalid or duplicate plugin name")
            plugin_names.add(name)
        target = json.loads((HERE / "targets.json").read_text(encoding="utf-8"))[args.target]
        stamp = subprocess.run([args.php, "-r",
            'echo json_encode((new Phar($argv[1]))->getMetadata());', str(args.server)],
            capture_output=True, timeout=20, check=True)
        if json.loads(stamp.stdout) != {"git": target["revision"], "build": 9999}:
            raise ValueError("server stamp mismatch")
        hashes = {"server": digest(args.server), "suite": digest(args.suite)}
        for plugin in ("Golem.phar", "GolemAgent.phar"):
            hashes[plugin] = digest(args.plugins / plugin)
        hashes["consumer_plugins"] = [digest(p) for p in args.plugin or []]
        args.output.mkdir(parents=True, exist_ok=False)
        work = Path(tempfile.mkdtemp(prefix="golem-ci-", dir=args.work_root))
    except (OSError, ValueError, KeyError, TypeError, RunError, subprocess.SubprocessError):
        print("Golem CI preflight failed. Check paths, manifest, PHP and server stamp.")
        return 2
    try:
        with (args.output / "journal-summary.jsonl").open("w", encoding="utf-8") as journal:
            results = [run_case(args, target, case, work, journal) for case in cases]
        report = {"schema": "bedrock-engineering-suite.golem-ci-example-result.v1",
                  "time_utc": datetime.now(timezone.utc).isoformat(), "target": args.target,
                  "evidence_type": "server_side_simulation", "client_profile": None,
                  "server_revision": target["revision"], "server_version": target["version"],
                  "suite_revision": args.suite_revision, "manifest_sha256": digest(args.manifest),
                  "sha256": hashes, "cases": results,
                  "status": "pass" if all(r["status"] == "pass" for r in results) else "fail"}
        (args.output / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
        if args.summary:
            with args.summary.open("a", encoding="utf-8") as summary:
                summary.write(f"## Golem CI ({args.target})\n\n")
                summary.write("| Scenario | Result | Duration (ms) | Failure step |\n|---|---|---:|---|\n")
                for case in results:
                    summary.write(f"| {case['name']} | {case['status']} | {case['duration_ms']} | "
                                  f"{case.get('failed_step', '')} |\n")
        print(json.dumps({"status": report["status"], "cases": results}))
        return 0 if report["status"] == "pass" else 1
    finally:
        if args.keep_work:
            print(f"Private work directory retained: {work}")
        else:
            shutil.rmtree(work)


if __name__ == "__main__":
    raise SystemExit(main())
