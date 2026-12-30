import importlib.util
import json
import tempfile
import unittest
from unittest import mock
from pathlib import Path

SPEC = importlib.util.spec_from_file_location("golem_ci_example", Path(__file__).with_name("run.py"))
runner = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(runner)


class RunnerTests(unittest.TestCase):
    def test_server_log_summary_never_exports_messages(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "server.log").write_text(
                "[ERROR] Could not load plugin secret-name\naddress already in use\n", encoding="utf-8")
            summary = runner.server_log_summary(root)
            self.assertTrue(summary["bind_failed"])
            self.assertTrue(summary["plugin_load_failed"])
            self.assertEqual(summary["errors"], 1)
            self.assertNotIn("secret-name", json.dumps(summary))

    def test_unavailable_port_fails_without_starting_a_server(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            plugin = root / "Test.phar"
            plugin.write_bytes(b"fixture")
            for name in ("Golem.phar", "GolemAgent.phar"):
                (root / name).write_bytes(b"fixture")
            scenario = root / "case.jsonl"
            scenario.write_text("{}", encoding="utf-8")
            args = mock.Mock(server=plugin, plugins=root, plugin=[plugin])
            import io
            with mock.patch.object(runner.socket, "socket", side_effect=OSError("port unavailable")):
                result = runner.run_case(args, {}, ("case", scenario, [], []), root, io.StringIO())
            self.assertEqual(result["status"], "setup_failure")
            self.assertEqual(result["evidence"], "unavailable")

    def test_manifest_requires_assertion_and_unique_ids(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest = root / "suite.json"
            manifest.write_text(json.dumps({"schema": "bedrock-engineering-suite.golem-ci-example.v1",
                "cases": [{"name": "case", "scenario": "scenario.jsonl"}]}), encoding="utf-8")
            scenario = root / "scenario.jsonl"
            for rows in ([{"id": "a", "op": "spawn"}],
                         [{"id": "a", "op": "assert"}, {"id": "a", "op": "reset"}]):
                scenario.write_text("\n".join(map(json.dumps, rows)), encoding="utf-8")
                with self.assertRaises(ValueError):
                    runner.load_cases(manifest)

    def test_result_requires_all_responses_and_successful_exit(self):
        requests = [{"id": "check", "op": "assert"}, {"id": "end", "op": "reset"}]
        good = b'{"id":"check","ok":true}\n{"id":"end","ok":true}\n'
        runner.check_responses(good, requests, [], 0)
        for raw, code, status in ((good, 1, "client_failed"),
                (good.splitlines()[0], 0, "incomplete_response"),
                (b"{", 0, "invalid_response"),
                (b'{"id":"check","ok":false}', 1, "assertion_failed"),
                (b'{"id":"wrong","ok":true}', 0, "invalid_response")):
            with self.subTest(status=status), self.assertRaises(runner.RunError) as caught:
                runner.check_responses(raw, requests, [], code)
            self.assertEqual(caught.exception.status, status)

    def test_event_check_requires_matching_observation(self):
        requests = [{"id": "events", "op": "events"}]
        checks = [{"response_id": "events", "class": "FixtureEvent", "cancelled": False}]
        for cancelled in (False, True):
            raw = json.dumps({"id": "events", "ok": True, "result": {"events": [
                {"class": "FixtureEvent", "sequence": 1, "cancelled": cancelled}]}}).encode()
            if cancelled:
                with self.assertRaises(runner.RunError) as caught:
                    runner.check_responses(raw, requests, checks, 0)
                self.assertEqual(caught.exception.status, "event_failed")
            else:
                runner.check_responses(raw, requests, checks, 0)

    def test_event_checks_require_distinct_ordered_sequences(self):
        requests = [{"id": "events", "op": "events"}]
        checks = [{"response_id": "events", "class": "FixtureEvent", "cancelled": state}
                  for state in (False, True)]
        events = [{"class": "FixtureEvent", "sequence": sequence, "cancelled": state}
                  for sequence, state in ((1, False), (2, True))]

        def response(rows):
            return json.dumps({"id": "events", "ok": True, "result": {"events": rows}}).encode()

        runner.check_responses(response(events), requests, checks, 0)
        for rows in (list(reversed(events)), [events[0]],
                     [events[0], dict(events[1], sequence=1)],
                     [dict(events[0], sequence=True), events[1]]):
            with self.subTest(rows=rows), self.assertRaises(runner.RunError):
                runner.check_responses(response(rows), requests, checks, 0)

    def test_journal_export_omits_payload_and_rejects_gaps(self):
        import io
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            folder = root / "plugin_data/GolemAgent"
            folder.mkdir(parents=True)
            path = folder / "journal-boot.jsonl"
            row = {"schema": "bedrockdebugproxy.golem.v1", "adapter_schema": "bedrockdebugproxy.golem.v2",
                   "boot": "test", "elapsed_nano": "1", "sequence": 1, "tick": 5,
                   "kind": "runtime.start", "data": {"secret": "private"}}
            path.write_text(json.dumps(row) + "\n", encoding="utf-8")
            out = io.StringIO()
            runner.journal_summary(root, out, "case")
            self.assertNotIn("private", out.getvalue())
            path.write_text('{"sequence":2,"tick":5,"kind":"event"}\n', encoding="utf-8")
            with self.assertRaises(runner.RunError):
                runner.journal_summary(root, io.StringIO(), "case")


if __name__ == "__main__":
    unittest.main()
