"""Offline regression and fault injection for the frozen history, using no private files."""
import copy
import json
import unittest
from unittest.mock import patch

if __package__:
    from . import history as h
else:
    import history as h


class HistoryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.data = h.public_inputs(h.CHANGES)
        cls.result = h.recount(cls.data)
        cls.saved = h.decode(h.HISTORY.read_bytes())

    def test_public_only(self):
        h.verify_output(self.result, self.saved)
        m18 = self.result["M18"]
        self.assertEqual(m18["status"], "aggregate_only")
        self.assertEqual(m18["totals"]["anchors"], 282)
        self.assertEqual(m18["totals"]["required"], 393)
        self.assertIsNone(m18["totals"]["measured_tokens"])
        self.assertIsNone(m18["usd"])
        self.assertEqual(m18["semantic"], "unmeasured")
        self.assertEqual(self.result["N0"], "unmeasured")
        self.assertEqual(len(self.result["questions"]), 40)
        self.assertTrue(all("M18" not in q for q in self.result["questions"].values()))
        self.assertEqual(sum(sum(q["M18"]) for q in self.saved["questions"].values()), 282)
        for cohort, variant, expected in (("M21", "sdk", (121, 72, 32)), ("M27", "m21", (120, 71, 31)),
                                           ("M27", "structure", (124, 74, 34)), ("M27", "text", (121, 71, 31))):
            stats = self.result[cohort]["totals"][variant]
            self.assertEqual((stats["E"], stats["full"], stats["paired"]), expected)
            self.assertEqual((stats["facts"], stats["tasks"]), (131, 80))
        replay = self.result["M36"]
        self.assertEqual((replay["rc1"]["candidate"], replay["rc1"]["full"]), (37, 35))
        self.assertEqual(replay["replayGate"]["metrics"]["N0"], "unmeasured")
        self.assertFalse(replay["replayGate"]["eligible"])
        self.assertEqual(sum(len(q["M36"].get("simulation", {})) for q in self.saved["questions"].values()), 8)

    def test_anonymous_output(self):
        blob = json.dumps(self.saved)
        for term in ("/private/", "/Users/", "recordHash", "locations", "output_sha", "input_sha",
                     "scenario", "run_id", "reviewHash"):
            self.assertNotIn(term, blob)
        for name in {r["system"] for r in self.data["RAA/runs.csv"]}:
            self.assertNotIn('"' + name + '"', blob)

    def test_untrusted_source(self):
        original = h.Path.read_bytes

        def change(path):
            raw = original(path)
            return raw + b"\n" if path.name == "runs.csv" else raw

        with patch.object(h.Path, "read_bytes", change), self.assertRaisesRegex(ValueError, "public input seal"):
            h.public_inputs(h.CHANGES)
        with self.assertRaisesRegex(ValueError, "observations digest"):
            h.recount(self.data, b"")
        with self.assertRaisesRegex(ValueError, "duplicate JSON field"):
            h.decode(b'{"N0":"pass","N0":"unmeasured"}')
        with self.assertRaisesRegex(ValueError, "non-finite"):
            h.decode(b'{"n":NaN}')

    def test_saved_output_drift(self):
        for path, replacement in ((("questions", "P01", "M18", 1), 10), (("M18", "status"), "aggregate_only"),
                                  (("M21", "totals", "sdk", "E"), 122), (("N0",), "pass")):
            with self.subTest(path=path), self.assertRaises(ValueError):
                changed = copy.deepcopy(self.saved)
                target = changed
                for step in path[:-1]:
                    target = target[step]
                target[path[-1]] = replacement
                h.verify_output(self.result, changed)

    def test_reject_duplicates_reuse_and_omissions(self):
        for source, digest in (("RAA/runs.csv", "recordHash"), ("SDK/workflow.csv", "recordHash"),
                               ("INTEL/pairs.csv", "digest"), ("INTEL/sample.csv", "digest")):
            rows = self.data[source]
            for bad, reason in (([rows[0], *rows[:-1]], "duplicate row"), (rows[1:], "task or variant set"),
                                ([dict(rows[0], **{digest: rows[1][digest]}), *rows[1:]], "reused digest")):
                with self.subTest(source=source, reason=reason), self.assertRaisesRegex(ValueError, reason):
                    h.recount(dict(self.data, **{source: bad}))

    def test_independent_denominators(self):
        # Preserve the total while changing the number required in two questions.
        rows = copy.deepcopy(self.data["SDK/workflow.csv"])
        for row, delta in zip(rows, (1, -1)):
            row["needed"] = str(int(row["needed"]) + delta)
        with self.assertRaisesRegex(ValueError, "per-task denominator"):
            h.workflow(rows, self.result["questions"])
        rows = copy.deepcopy(self.data["SDK/public.csv"])
        rows[0]["grades"] += "E"
        with self.assertRaisesRegex(ValueError, "grade denominator"):
            h.recount(dict(self.data, **{"SDK/public.csv": rows}))

    def test_bad_record_lineage_or_cost(self):
        for source, field, value, reason in (
            ("SDK/initial.csv", "recordHash", "0" * 64, "adjudication"),
            ("SDK/public.csv", "recordHash", "f" * 64, "rescore origin"),
            ("RAA/runs.csv", "usd", "0.0001", "cost mismatch"),
            ("RAA/runs.csv", "status", "aborted", "credit for failed run"),
            ("INTEL/sample.csv", "previous", "UUU", "sample origin"),
        ):
            bad = copy.deepcopy(self.data[source])
            bad[0][field] = value
            with self.subTest(source=source, field=field), self.assertRaisesRegex(ValueError, reason):
                h.recount(dict(self.data, **{source: bad}))

    def test_summary_fields_and_gates(self):
        for source, path in (
            ("PRO/public.json", ("public", "scores", "total", "required")),
            ("RAA/scores.json", ("engines", "sdk", "facts")),
            ("RAA/scores.json", ("initial", "native", "p95")),
            ("SDK/public.json", ("paired", "structure-text", "cluster95pp", 1)),
            ("SDK/initial.json", ("sides", "a", "structure", "E")),
            ("SDK/workflow.json", ("fullHits",)),
            ("INTEL/summary.json", ("replayGate", "metrics", "N0")),
            ("INTEL/summary.json", ("rc1", "candidate")),
            ("INTEL/summary.json", ("sample", "simulated", "full")),
        ):
            with self.subTest(source=source, path=path), self.assertRaises(ValueError):
                summary = copy.deepcopy(self.data[source])
                target = summary
                for step in path[:-1]:
                    target = target[step]
                target[path[-1]] = "pass" if path[-1] == "N0" else target[path[-1]] + 1
                h.recount(dict(self.data, **{source: summary}))


class ObservationTests(unittest.TestCase):
    """An independent small reference distribution with 40 questions and 3 repeats."""

    def setUp(self):
        self.index = {q: {"needed": 2} for q in h.QUESTIONS}
        self.systems = {q: "site" for q in h.QUESTIONS}
        self.rows = [
            dict(case_id=q, repeat=rep, system="site", expected=2, success=True, locations=[False, True],
                 issues=0, multi_repo=True, unknowns=[], ms=rep, input_sha=h.digest(q.encode()),
                 output_sha=h.digest((q+"out").encode()), usage=dict(tool_calls=5, tokens=None, cost=None))
            for q in h.QUESTIONS for rep in (1, 2, 3)
        ]
        expected = dict(launched=120, completed=120, no_blockers=120, multi_repo=120, with_unknowns=0,
                        anchors=120, required=240, first_ms=dict(n=40, p50=1, p95=1),
                        repeat_ms=dict(n=80, p50=2, p95=3), tools=dict(n=120, p50=5, p95=5),
                        measured_tokens=None, cost_measured=0, identical=40, repeated=40,
                        semantic_status="independent review required")
        self.published = dict(manifest=dict(repeat=3), scores=dict(total=expected, site=dict(expected)))

    def recount(self):
        raw = b"".join(json.dumps(r).encode() + b"\n" for r in self.rows)
        self.published["observations_sha256"] = h.digest(raw)
        counts = {q: [1, 1, 1] for q in h.QUESTIONS}
        with patch.object(h, "M18_INDEX_SEAL", h.digest(json.dumps(counts, sort_keys=True).encode())):
            return h.check_m18(self.published, raw, self.index, self.systems)

    def test_repeat_order_is_keyed(self):
        self.rows.reverse()
        self.assertEqual(self.recount()["status"], "recounted")
        self.assertEqual(self.index["P04"]["M18"], [1, 1, 1])

    def test_repeated_key(self):
        self.rows[-1] = self.rows[0]
        with self.assertRaisesRegex(ValueError, "duplicate"):
            self.recount()

    def test_presence_and_consistency(self):
        self.rows[0]["input_sha"] = "1" * 64
        with self.assertRaisesRegex(ValueError, "repeat mismatch"):
            self.recount()
        self.rows.pop()
        with self.assertRaisesRegex(ValueError, "repeats"):
            self.recount()

    def test_wrong_percentile(self):
        self.published["scores"]["site"]["first_ms"] = dict(n=40, p50=1, p95=2)
        with self.assertRaisesRegex(ValueError, "M18 summary"):
            self.recount()


if __name__ == "__main__":
    unittest.main()
