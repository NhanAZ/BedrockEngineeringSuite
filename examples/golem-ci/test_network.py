import importlib.util
import json
import unittest
from pathlib import Path

SPEC = importlib.util.spec_from_file_location("golem_network_ci", Path(__file__).with_name("run-network.py"))
network = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(network)


class NetworkReportTests(unittest.TestCase):
    def test_incomplete_skipped_and_malformed_results_fail(self):
        name = "TestExample"
        def event(action):
            return json.dumps({"Test": name, "Action": action, "Time": "2026-12-30T01:00:00Z"}).encode()
        for raw, code in ((event("run"), 0), (event("run") + b"\n" + event("skip"), 0),
                          (event("run") + b"\n{", 0), (event("run") + b"\n" + event("pass"), 1)):
            with self.subTest(raw=raw):
                self.assertNotEqual(network.summarize(raw, (name,), code)["status"], "pass")
        self.assertEqual(network.summarize(event("run") + b"\n" + event("pass"), (name,), 0)["status"], "pass")

    def test_capture_profile_is_required_and_filtered(self):
        name = "TestGolemNetworkWritesCanonicalCapture"
        rows = [{"Test": name, "Action": action, "Time": "2026-12-30T01:00:00Z"}
                for action in ("run", "pass")]
        raw = lambda: b"\n".join(json.dumps(row).encode() for row in rows)
        self.assertEqual(network.summarize(raw(), (name,), 0, True)["status"], "fail")
        profile = {"profile_id": "stable-1.26.71", "game_version": "1.26.71", "protocol": 2259,
                   "runtime_id": "bundled", "private": "do not export"}
        rows.insert(1, {"Test": name, "Action": "output", "Output": "BES_CI_CAPTURE_PROFILE " + json.dumps(profile)})
        result = network.summarize(raw(), (name,), 0, True)
        self.assertEqual(result["status"], "pass")
        self.assertNotIn("private", result["client_profile"])
        self.assertEqual(result["started_utc"], "2026-12-30T01:00:00+00:00")


if __name__ == "__main__":
    unittest.main()
