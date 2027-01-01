import json
import tempfile
import unittest
from pathlib import Path

import region


class RegionTests(unittest.TestCase):
    def export(self, directory, name, records):
        path = Path(directory) / name
        path.write_text("".join(json.dumps(r) + "\n" for r in records), encoding="utf-8")
        return path

    def section(self, name="minecraft:stone", x=-1):
        return {"kind": "world.block_section", "section": {"source_id": "source",
                "address": {"x": x, "z": 0, "dimension": 0, "section_y": 0},
                "layers": [{"palette": [{"status": "recorded", "name": name, "version": 1}]}]}}

    def report(self):
        return {"kind": "world.block_report", "report": {
            "read": {"status": "complete", "source_id": "source"}, "issues": []}}

    def test_capture_diff_and_saturation(self):
        with tempfile.TemporaryDirectory() as d:
            a = self.export(d, "a", [self.section(), self.report()])
            b = self.export(d, "b", [self.section("minecraft:dirt"), self.report()])
            before = region.capture(a, 0, [-1, 0, 0], [2, 2, 1])
            after = region.capture(b, 0, [-1, 0, 0], [2, 2, 1])
            self.assertEqual(before["unknown_cells"], 2)
            change = region.diff(before, after, clusters=True, limit_per_chunk=1)
            self.assertEqual(change["matching_changes"], 2)
            self.assertEqual(change["omitted_changes"], 1)
            self.assertEqual(change["clusters"][0]["count"], 2)
            with self.assertRaises(ValueError):
                region.saturation([change])
            before = region.capture(a, 0, [-1, 0, 0], [1, 2, 1])
            after = region.capture(b, 0, [-1, 0, 0], [1, 2, 1])
            change = region.diff(before, after)
            self.assertEqual([r["unique"] for r in region.saturation([change, change])["curve"]], [1, 1])
            self.assertEqual(region.diff(before, after, ["minecraft:gold"])["changes"], [])

    def test_incomplete_and_mixed_sources_fail(self):
        with tempfile.TemporaryDirectory() as d:
            p = self.export(d, "bad", [self.section()])
            with self.assertRaises(ValueError):
                region.capture(p, 0, [0, 0, 0], [1, 1, 1])
            report = self.report()
            report["report"]["read"]["source_id"] = "other"
            p = self.export(d, "mixed", [self.section(), report])
            with self.assertRaises(ValueError):
                region.capture(p, 0, [0, 0, 0], [1, 1, 1])

    def test_palette_indices_and_unknown(self):
        with tempfile.TemporaryDirectory() as d:
            section = self.section(x=0)
            section["section"]["layers"][0]["indices"] = [0] * 4096
            section["section"]["layers"][0]["palette"][0]["status"] = "unresolved_registry"
            p = self.export(d, "unknown", [section, self.report()])
            result = region.capture(p, 0, [0, 0, 0], [1, 1, 1])
            self.assertEqual(result["unknown_cells"], 1)
            self.assertEqual(result["cells"], [])


if __name__ == "__main__":
    unittest.main()
