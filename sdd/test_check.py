"""Run offline regression cases on temporary copies of the teaching fixture."""
import contextlib
import io
import json
from pathlib import Path
import shutil
import tempfile
import unittest

import check


class RecordTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name) / "change"
        shutil.copytree(Path(__file__).with_name("example"), self.root)
        self.run = self.root / "runs/demo-1"

    def edit(self, name, mutate):
        base = self.root if name in ("scope", "plan") else self.run
        path = base / (name + ".json")
        obj = json.loads(path.read_text(encoding="utf-8"))
        mutate(obj)
        path.write_text(json.dumps(obj), encoding="utf-8")

    def verify(self):
        with contextlib.redirect_stdout(io.StringIO()) as buf:
            check.report(self.root, "demo-1", True)
        return buf.getvalue()

    def test_plan_only_needs_no_run(self):
        with contextlib.redirect_stdout(io.StringIO()) as buf:
            check.report(self.root)
        self.assertIn("未核验", buf.getvalue())

    def test_full_trace(self):
        output = self.verify()
        for marker in ("LIST-01", "AC-LIMIT", "T-API/dev", "MAX", "reviewer-1", "raw/observations.txt"):
            self.assertIn(marker, output)

    def test_changed_design(self):
        (self.root / "design.md").write_text("new design", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "stale package"):
            self.verify()

    def test_duplicate_key(self):
        (self.root / "plan.json").write_text('{"schema":1,"schema":1}', encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "duplicate JSON key"):
            self.verify()

    def test_log_replaced(self):
        (self.run / "raw/observations.txt").write_text("pass", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "log digest"):
            self.verify()

    def test_unavailable_evidence(self):
        with self.assertRaisesRegex(ValueError, "missing regular file"):
            check.report(self.root, "missing-run")

    def test_invalid_run_id(self):
        with self.assertRaisesRegex(ValueError, "invalid ID"):
            check.report(self.root, "../demo-1")


# One mutation per fresh copy. Assert the specific reason, not just a nonzero exit.
CASES = [
    ("scope", "missing primary task", lambda x: x["criteria"][0].update(domain="D14")),
    ("scope", "identical example", lambda x: x["criteria"][0].update(reject=x["criteria"][0]["expect"])),
    ("scope", "unexpected fields", lambda x: x.update(extra=True)),
    ("scope", "schema", lambda x: x.update(schema=True)),
    ("plan", "scope/plan mismatch", lambda x: x.update(revision="r2")),
    ("plan", "dependency cycle", lambda x: x["tasks"][0].update(depends=["T-TEST"])),
    ("plan", "unknown dependency", lambda x: x["tasks"][1].update(depends=["T-X"])),
    ("plan", "output collision", lambda x: x["tasks"][1].update(outputs=["api/list"])),
    ("plan", "unknown AC", lambda x: x["tasks"][0].update(criteria=["AC-X"])),
    ("plan", "unknown AC", lambda x: x["checks"][1].update(criterion="AC-X")),
    ("plan", "missing checks", lambda x: x["checks"].pop()),
    ("plan", "missing checks", lambda x: x["checks"].pop(0)),
    ("plan", "duplicate MAX", lambda x: x["checks"].append(x["checks"][0])),
    ("candidate", "candidate run mismatch", lambda x: x.update(run="older-run")),
    ("candidate", "missing contributors", lambda x: x["contributors"].remove("dev")),
    ("candidate", "results candidate mismatch", lambda x: x.update(artifact="another-build")),
    ("results", "results run mismatch", lambda x: x.update(run="older-run")),
    ("results", "result set mismatch", lambda x: x["results"].pop()),
    ("results", "result set mismatch", lambda x: x["results"][0].update(id="EXTRA")),
    ("results", "duplicate MAX", lambda x: x["results"].append(x["results"][0])),
    ("results", "not passed", lambda x: x["results"][0].update(status="skip")),
    ("results", "not passed", lambda x: x["results"][1].update(status="fail")),
    ("results", "not passed", lambda x: x["results"][2].update(status="blocked")),
    ("results", "invalid ID", lambda x: x["results"][0].update(log="raw/../candidate.json")),
    ("results", "stale decision", lambda x: x["results"][0].update(observed="changed")),
    ("decision", "decision candidate mismatch", lambda x: x.update(candidate_sha256="stale")),
    ("decision", "reviewer is a contributor", lambda x: x.update(reviewer="dev")),
    ("decision", "reviewer is a contributor", lambda x: x.update(reviewer="ci")),
    ("decision", "review not passed", lambda x: x.update(verdict="reject")),
    ("decision", "expected text", lambda x: x.update(probe=" ")),
]


def rejection(name, reason, mutate):
    def test(self):
        self.edit(name, mutate)
        with self.assertRaisesRegex(ValueError, reason):
            self.verify()
    return test


for index, case in enumerate(CASES, 1):
    setattr(RecordTests, f"test_{case[0]}_{index:02d}", rejection(*case))

if __name__ == "__main__":
    unittest.main()
