"""Synthetic corruptions of an isolated copy, never of historical evidence."""
import json
from pathlib import Path
import shutil
import tempfile
import unittest

import report


class ReportIntegrity(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        for name in ("freeze.json", "pairs.csv", "sample.csv"):
            shutil.copyfile(report.PUBLIC/name, self.folder/name)
        self.pairs = report.read(self.folder/"pairs.csv")
        self.sample = report.read(self.folder/"sample.csv")
        self.freeze = report.load(self.folder/"freeze.json")

    def save(self):
        # Recompute table hashes to exercise validation beyond the outer seal.
        for name, rows in (("pairs.csv", self.pairs), ("sample.csv", self.sample)):
            path = self.folder/name
            path.unlink()
            report.write(path, rows)
        self.freeze["tables"] = {name: report.digest(self.folder/name)
                                 for name in ("pairs.csv", "sample.csv")}
        (self.folder/"freeze.json").write_text(json.dumps(self.freeze))

    def test_bound_copy_matches_baseline(self):
        self.save()
        self.assertEqual(report.audit(self.folder), report.load(report.PUBLIC/"summary.json"))

    def test_seal(self):
        self.save()
        p = self.folder/"pairs.csv"
        p.write_text(p.read_text()+"\n")
        with self.assertRaises(ValueError):
            report.audit(self.folder)

    def test_repeated_single_system_without_receipts(self):
        for row in self.pairs:
            row.update(system="one", jobs="1", peerScheduled="1", peerCompleted="1",
                       status="candidate", candidate="1", gaps="1", receiptCount="0",
                       hit=row["needed"], digest="")
        for row in self.sample:
            row.update(claims="0", refs="0", calls="0", bytes="0", digest="")
        for side in ("before", "rc1"):
            self.freeze[side].update(driver="", tasks="")
        self.save()
        with self.assertRaises(ValueError):
            report.audit(self.folder)

    def test_pair_fields_independently(self):
        row = next(r for r in self.pairs if r["candidate"] == r["peerCompleted"] == "1")
        for key, value in (("jobs", "1"), ("receiptCount", "0"), ("digest", ""),
                           ("seconds", "nan"), ("additional", "-1"), ("gaps", "-1"),
                           ("peerCompleted", "0"), ("digest", self.pairs[-1]["digest"])):
            with self.subTest(key=key, value=value):
                prior = row[key]
                row[key] = value
                self.save()
                with self.assertRaises(ValueError):
                    report.audit(self.folder)
                row[key] = prior

    def test_cross_side_relabelling(self):
        for row in self.pairs:
            row["system"] = self.pairs[0]["system"]
        self.save()
        with self.assertRaises(ValueError):
            report.audit(self.folder)

    def test_sample_fields_independently(self):
        row = self.sample[0]
        for key, value in (("claims", "0"), ("refs", "1"), ("digest", ""),
                           ("calls", "0"), ("bytes", "0"), ("extra", "-1"),
                           ("simulated", "?"*len(row["simulated"]))):
            with self.subTest(key=key):
                prior = row[key]
                row[key] = value
                self.save()
                with self.assertRaises(ValueError):
                    report.audit(self.folder)
                row[key] = prior

    def test_unbound_freeze(self):
        for key in ("tasks", "driver", "build"):
            with self.subTest(key=key):
                old = {side: self.freeze[side][key] for side in ("before", "rc1")}
                for side in old:
                    self.freeze[side][key] = ""
                self.save()
                with self.assertRaises(ValueError):
                    report.audit(self.folder)
                for side in old:
                    self.freeze[side][key] = old[side]


class InvestigationIntegrity(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        (self.folder/"judge").mkdir()
        self.inputs = {k: {"request": {"commit": "fixed", "maxTools": 32, "maxBytes": 80000}}
                       for k in report.SAMPLE}
        self.old = {k: {"grades": "E"} for k in report.SAMPLE}
        self.grades = {k: {"grades": "E", "basis": ["verified"], "extra": []} for k in report.SAMPLE}
        self.answers = []
        for k in sorted(report.SAMPLE):
            body = "1 return 1\n"
            op = dict(task=k, commit="fixed", observation=1, op="s", args=["src.py", "1", "1"],
                      body=body, bytes=len(body), sha256=report.hashlib.sha256(body.encode()).hexdigest())
            (self.folder/"judge"/(k[1:]+".jsonl")).write_text(json.dumps(op)+"\n")
            self.answers.append(dict(task=k, calls=1, bytes=len(body),
                                     claims=[dict(text="返回 1", refs=[dict(file="src.py", start=1, end=1)])]))

    def run_simulation(self):
        (self.folder/"cross.json").write_text(json.dumps(self.grades))
        (self.folder/"judge/answers.json").write_text(json.dumps(self.answers))
        return list(report.simulation(self.folder, self.inputs, self.old))

    def test_read_claim_and_grade(self):
        self.assertEqual(len(self.run_simulation()), len(report.SAMPLE))

    def test_no_observations_or_claims(self):
        for a in self.answers:
            a.update(calls=0, bytes=0, claims=[])
            (self.folder/"judge"/(a["task"][1:]+".jsonl")).write_text("")
        with self.assertRaises(ValueError):
            self.run_simulation()

    def test_each_claim_needs_its_own_reference(self):
        self.answers[0]["claims"].append(dict(text="unsupported", refs=[]))
        with self.assertRaises(ValueError):
            self.run_simulation()

    def test_each_grade_needs_a_reason(self):
        self.grades[self.answers[0]["task"]]["basis"] = [""]
        with self.assertRaises(ValueError):
            self.run_simulation()
