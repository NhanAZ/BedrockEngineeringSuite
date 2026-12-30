"""Opt-in negative tests using the same prepared server and runner as CI."""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent


@unittest.skipUnless(os.environ.get("BES_GC_SERVER"), "requires a prepared local server")
class LiveFailureTests(unittest.TestCase):
    def check_failure(self, extra, expected):
        with tempfile.TemporaryDirectory(dir=os.environ.get("BES_GC_WORK")) as temporary:
            root = Path(temporary)
            output = root / "result"
            command = [sys.executable, str(HERE / "run.py"),
                       "--server", os.environ["BES_GC_SERVER"],
                       "--plugins", os.environ["BES_GC_PLUGINS"],
                       "--suite", os.environ["BES_GC_SUITE"],
                       "--php", os.environ.get("BES_GC_PHP", "php"),
                       "--target", os.environ.get("BES_GC_TARGET", "pmmp"),
                       "--work-root", str(root), "--output", str(output), *extra]
            process = subprocess.run(command, capture_output=True, timeout=180, check=False)
            self.assertEqual(process.returncode, 1)
            report = json.loads((output / "report.json").read_text(encoding="utf-8"))
            self.assertEqual(report["status"], "fail")
            self.assertEqual(report["cases"][0]["status"], expected)
            self.assertFalse(list(root.glob("golem-ci-*")), "runner left its work directory")

    def test_assertion_failure(self):
        self.check_failure(["--manifest", str(HERE / "failure-suite.json")], "assertion_failed")

    def test_startup_timeout(self):
        self.check_failure(["--startup-timeout", "0.01"], "startup_timeout")

    def test_scenario_timeout(self):
        self.check_failure(["--scenario-timeout", "0.01"], "scenario_timeout")

    def test_missing_companion(self):
        with tempfile.TemporaryDirectory(dir=os.environ.get("BES_GC_WORK")) as temporary:
            root = Path(temporary)
            plugins = root / "plugins"
            plugins.mkdir()
            shutil.copyfile(Path(os.environ["BES_GC_PLUGINS"]) / "Golem.phar", plugins / "Golem.phar")
            (plugins / "GolemAgent.phar").write_bytes(b"invalid fixture")
            command = [sys.executable, str(HERE / "run.py"),
                       "--server", os.environ["BES_GC_SERVER"], "--plugins", str(plugins),
                       "--suite", os.environ["BES_GC_SUITE"], "--php", os.environ.get("BES_GC_PHP", "php"),
                       "--target", os.environ.get("BES_GC_TARGET", "pmmp"),
                       "--startup-timeout", "8", "--work-root", str(root), "--output", str(root / "result")]
            process = subprocess.run(command, capture_output=True, timeout=90, check=False)
            self.assertEqual(process.returncode, 1)
            report = json.loads((root / "result/report.json").read_text(encoding="utf-8"))
            self.assertIn(report["cases"][0]["status"], ("startup_timeout", "server_exit"))
            self.assertFalse(list(root.glob("golem-ci-*")))


if __name__ == "__main__":
    unittest.main()
