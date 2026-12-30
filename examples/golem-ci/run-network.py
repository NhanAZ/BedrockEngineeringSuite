"""Run the local network tests and export only verified, sanitized results."""

import argparse
import hashlib
import json
import re
import subprocess
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES = (
    ("loopback", "./internal/golemnet", "internal/golemnet/ci_test.go",
     ("TestCINetworkFixture", "TestCINetworkFixture/pack=false", "TestCINetworkFixture/pack=true")),
    ("forms", "./internal/golemnet", "internal/golemnet/client_test.go",
     ("TestClientCapturesFormAndSendsActions",)),
    ("canonical_capture", "./cmd/bedrock-engineering-suite", "cmd/bedrock-engineering-suite/golem_capture_test.go",
     ("TestGolemNetworkWritesCanonicalCapture",)),
    ("packs_only_capture", "./internal/proxy", "internal/proxy/packs_only_test.go",
     ("TestRunPacksOnlyCapturesUpstreamWithoutListener",)),
    ("session_lifecycle", "./api/session/v1", "api/session/v1/session_test.go",
     ("TestPublicSessionCancellationAndTimeout", "TestPublicSessionDisconnectAndLifetime")),
)


def timestamp(value):
    try:
        parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
        return parsed.astimezone(timezone.utc).isoformat() if parsed.tzinfo is not None else None
    except (ValueError, AttributeError):
        return None


def summarize(raw, expected, exit_code, require_profile=False):
    """A skipped, missing or interrupted test never counts as a pass."""
    states, started, finished, profile = {}, None, None, None
    try:
        for line in raw.splitlines():
            event = json.loads(line)
            name, action = event.get("Test"), event.get("Action")
            if name not in expected:
                continue
            when = timestamp(event.get("Time"))
            if action == "run":
                if name in states or when is None:
                    raise ValueError()
                states[name] = "running"
                started = started or when
            elif action in ("pass", "fail", "skip"):
                if states.get(name) != "running" or when is None:
                    raise ValueError()
                states[name] = action
                finished = when or finished
            elif action == "output" and name == "TestGolemNetworkWritesCanonicalCapture":
                match = re.search(r"BES_CI_CAPTURE_PROFILE (\{[^\n]+\})", event.get("Output", ""))
                if match:
                    value = json.loads(match.group(1))
                    if (not re.fullmatch(r"[a-z0-9.-]+", value["profile_id"])
                            or not re.fullmatch(r"[0-9.]+", value["game_version"])
                            or type(value["protocol"]) is not int or value["protocol"] <= 0
                            or value.get("runtime_id") != "bundled"):
                        raise ValueError()
                    profile = {key: value[key] for key in ("profile_id", "game_version", "protocol", "runtime_id")}
    except (ValueError, TypeError, KeyError, AttributeError):
        return {"status": "invalid_output"}
    passed = exit_code == 0 and started and finished and all(states.get(name) == "pass" for name in expected)
    if require_profile and profile is None:
        passed = False
    return {"status": "pass" if passed else "fail", "tests": {name: states.get(name, "missing") for name in expected},
            "started_utc": started, "finished_utc": finished, "client_profile": profile}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--revision", required=True)
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9a-f]{40}", args.revision):
        parser.error("revision must be a full Git SHA")
    revision = subprocess.run(["git", "rev-parse", "HEAD"], cwd=ROOT, capture_output=True,
                              text=True, check=True).stdout.strip()
    if revision != args.revision:
        parser.error("revision does not match the checked-out HEAD")
    dirty = bool(subprocess.run(["git", "status", "--porcelain"], cwd=ROOT, capture_output=True,
                                text=True, check=True).stdout.strip())
    args.output.mkdir(parents=True, exist_ok=False)
    results = []
    for name, package, source, expected in CASES:
        pattern = "^(" + "|".join(test.split("/")[0] for test in expected) + ")$"
        try:
            process = subprocess.run(["go", "test", "-json", "-count=1", "-timeout=3m", "-run", pattern, package],
                                     cwd=ROOT, capture_output=True, timeout=240, check=False)
            result = summarize(process.stdout, expected, process.returncode, name == "canonical_capture")
        except (OSError, subprocess.TimeoutExpired):
            result = {"status": "interrupted"}
        server = "in_process_session_adapter" if name == "session_lifecycle" else "local_loopback_fixture"
        result.update({"name": name, "scenario_sha256": hashlib.sha256((ROOT / source).read_bytes()).hexdigest(),
                       "server_profile": server, "revision": args.revision})
        if name in ("canonical_capture", "packs_only_capture"):
            result["capture_verified"] = result["status"] == "pass"
        results.append(result)
    report = {"schema": "bedrock-engineering-suite.golem-network-ci.v1",
              "generated_utc": datetime.now(timezone.utc).isoformat(), "revision": args.revision,
              "working_tree_modified": dirty,
              "cases": results, "status": "pass" if all(r["status"] == "pass" for r in results) else "fail"}
    (args.output / "network-report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"status": report["status"], "cases": {r["name"]: r["status"] for r in results}}))
    return 0 if report["status"] == "pass" else 1


if __name__ == "__main__":
    raise SystemExit(main())
