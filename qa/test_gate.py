"""Verify the checker itself without starting any editor or network service."""

import contextlib
import io
import json
from pathlib import Path
import tempfile
import unittest
import xml.etree.ElementTree as ET

import run


class GateTests(unittest.TestCase):
    def test_inventory(self):
        groups = [area for names in run.GROUPS.values() for area in names]
        self.assertCountEqual(groups, run.CATALOG.keys())
        for group, names in run.CATALOG.items():
            self.assertTrue(names)
            self.assertEqual(len(names), len(set(names)), group)

    def test_missing_duplicate_and_unknown_results(self):
        rows = [[name, "PASS", ""] for name in run.CATALOG["inflight"]]
        run.verify("inflight", rows)
        for invalid in [
            [],
            rows[:-1],
            rows + rows[:1],
            rows + [["unknown", "SKIP", ""]],
        ]:
            with self.assertRaises(ValueError):
                run.verify("inflight", invalid)

    def test_blocking_and_comparison(self):
        with tempfile.TemporaryDirectory() as folder, contextlib.redirect_stdout(
            io.StringIO()
        ):
            out = Path(folder)
            meta = dict(
                version="test", host="sample", sha256="fixture", requested=["example"]
            )
            row = dict(
                name="example",
                area="editor",
                suite="editor",
                status="FAIL",
                detail="expected A",
            )
            self.assertEqual(1, run.write_reports(out, meta, [row], {}, None))
            prior = json.loads((out / "report.json").read_text())
            self.assertEqual(
                0, run.write_reports(out, meta, [dict(row, status="PASS")], {}, prior)
            )
            self.assertIn(
                "FAIL → PASS", (out / "report.md").read_text(encoding="utf-8")
            )
            self.assertEqual(
                2, run.write_reports(out, meta, [row], {"browser": "missing"}, None)
            )
            xml = ET.parse(out / "junit.xml").getroot()
            self.assertEqual(
                ("2", "1", "1"),
                tuple(xml.get(k) for k in ("tests", "failures", "errors")),
            )
