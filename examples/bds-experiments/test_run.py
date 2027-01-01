import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("experiment", Path(__file__).with_name("run.py"))
experiment = importlib.util.module_from_spec(spec)
spec.loader.exec_module(experiment)


class ExperimentTests(unittest.TestCase):
    def test_owned_lifecycle_and_new_marker(self):
        calls, log = [], ["old RESULT\n"]

        def tool(name, args):
            calls.append(name)
            if name == "bds_log_tail":
                return {"tail": log[0]}
            if name == "bds_gametest":
                log[0] += "new RESULT\n"
            return {}

        case = {"instance": "test", "steps": [{"command": "gametest run sample", "expect": "RESULT"}]}
        experiment.run_case(tool, case, 1)
        self.assertEqual(calls, ["bds_start_instance", "bds_log_tail", "bds_gametest",
                                 "bds_log_tail", "bds_stop_instance"])

    def test_failure_stops_server(self):
        calls = []

        def tool(name, args):
            calls.append(name)
            if name == "bds_log_tail":
                return {"tail": "rotated" if "bds_gametest" in calls else "original"}
            return {}

        with self.assertRaisesRegex(RuntimeError, "log window"):
            experiment.run_case(tool, {"instance": "test", "steps": [
                {"command": "gametest run sample", "expect": "RESULT"}]}, 1)
        self.assertEqual(calls[-1], "bds_stop_instance")

    def test_manifest_rejects_commands_and_duplicate_instances(self):
        case = {"instance": "test", "steps": [{"command": "stop", "expect": "ok"}]}
        with self.assertRaises(ValueError):
            experiment.validate({"schema": experiment.SCHEMA, "cases": [case]})
        case["steps"][0]["command"] = "gametest run sample\nstop"
        with self.assertRaises(ValueError):
            experiment.validate({"schema": experiment.SCHEMA, "cases": [case]})
        case["steps"][0]["command"] = "gametest run sample"
        with self.assertRaises(ValueError):
            experiment.validate({"schema": experiment.SCHEMA, "cases": [case, case]})

    def test_structured_result_assertion(self):
        tool = lambda name, args: {"tail": 'before\nRESULT {"grown":true,"count":0}\n'}
        self.assertIn("RESULT", experiment.wait_marker(tool, "test", "before\n", "RESULT", 1,
                                                       {"/grown": True, "/count": 0}))
        with self.assertRaisesRegex(RuntimeError, "assertion failed"):
            experiment.wait_marker(tool, "test", "before\n", "RESULT", 1, {"/grown": 1})

    def test_checkpoint_resume_and_identity(self):
        calls, log = [], [""]

        class FakeMCP:
            def __init__(self, *_):
                pass

            def close(self):
                pass

            def tool(self, name, args):
                calls.append(name)
                if name == "bds_list_instances":
                    return {"instances": [{"state": "stopped", "instance": {"name": "test",
                            "archive_sha256": "abc", "build": {"version": "test"}}}]}
                if name == "bds_log_tail":
                    return {"tail": log[0]}
                if name == "bds_gametest":
                    log[0] += 'RESULT {"grown":true}\n'
                return {}

        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest, suite, report = root / "manifest", root / "suite", root / "report"
            suite.write_bytes(b"synthetic")
            manifest.write_text(json.dumps({"schema": experiment.SCHEMA, "cases": [{"instance": "test",
                "steps": [{"command": "gametest run test", "expect": "RESULT", "equals": {"/grown": True}}]}]}))
            args = ["run.py", "--suite", str(suite), "--root", str(root), "--manifest", str(manifest), "--report", str(report)]
            with patch.object(experiment, "MCP", FakeMCP), patch.object(sys, "argv", args):
                experiment.main()
            self.assertEqual(json.loads(report.read_text())["cases"][0]["status"], "pass")
            calls.clear()
            with patch.object(experiment, "MCP", FakeMCP), patch.object(sys, "argv", args + ["--resume"]):
                experiment.main()
            self.assertNotIn("bds_start_instance", calls)
            suite.write_bytes(b"changed")
            with patch.object(experiment, "MCP", FakeMCP), patch.object(sys, "argv", args + ["--resume"]):
                with self.assertRaises(SystemExit):
                    experiment.main()


if __name__ == "__main__":
    unittest.main()
