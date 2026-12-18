"""Recount the four frozen public cohorts offline. No datasets or answer bodies are exported.

python3 -B scripts/measurement/history.py [--m18 OBSERVATIONS.jsonl] [--check | --write]
Without --m18, only the published M18 aggregate can be checked.
"""
import argparse
import csv
import hashlib
import io
import json
import math
import random
import re
import statistics
from collections import Counter, defaultdict
from itertools import combinations
from pathlib import Path

CHANGES = Path(__file__).resolve().parents[2] / "docs/changes"
HISTORY = CHANGES / "CA-LOOP-01/history.json"
FILES = {
    "PRO": ("rc3", "public.json"),
    "RAA": ("sol-01", "runs.csv scores.json"),
    "SDK": ("rc1", "public.csv public.json initial.csv initial.json workflow.csv workflow.json"),
    "INTEL": ("rc1", "pairs.csv sample.csv summary.json freeze.json"),
}
# SHA-256 of the sorted logical-name -> content SHA-256 manifest. This also
# catches coordinated edits to a CSV and its summary or unscored columns.
PUBLIC_SEAL = "8ae66aae7481e332636b7176941305c012af06813eeb79134c7d39046fea6d56"
# Only the ordered counts per question are sealed here. Verifying this digest
# detects output edits even on a machine without the private observations.
M18_INDEX_SEAL = "61b4b40f5232a8d70a994c1fae007bab9a01d9e701dcc1f0dc6c590130bce99b"
QUESTIONS = tuple(f"P{i:02}" for i in range(1, 41))
TASKS = tuple(q + side for q in QUESTIONS for side in "ab")
ENGINES = ("codex", "sdk", "native")
MODES = ("m21", "structure", "text")
TOKENS = ("input", "cached", "write", "output", "reasoning")
MARKS = "ESPXU"
SAMPLE = set("P02a P02b P08b P09b P14b P15b P27a P36b".split())


def require(condition, key):
    if not condition:
        raise ValueError("invalid history: " + key)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def unique(pairs):
    obj = {}
    for key, value in pairs:
        require(key not in obj, "duplicate JSON field")
        obj[key] = value
    return obj


def decode(raw):
    return json.loads(raw, object_pairs_hook=unique,
                      parse_constant=lambda _: require(False, "non-finite value"))


def same(actual, expected, label):
    # Python equality alone treats True as 1. Compare the serialized types too.
    require(json.dumps(actual, sort_keys=True, allow_nan=False) ==
            json.dumps(expected, sort_keys=True, allow_nan=False), label)


def public_inputs(root):
    data, seals = {}, {}
    for name, (run, files) in FILES.items():
        folder = root / f"CA-{name}-01/r1/runs/{run}/raw"
        for filename in files.split():
            key = name + "/" + filename
            raw = (folder / filename).read_bytes()
            seals[key] = digest(raw)
            if filename.endswith(".json"):
                data[key] = decode(raw)
            else:
                reader = csv.DictReader(io.StringIO(raw.decode("utf-8")), strict=True)
                require(reader.fieldnames and len(set(reader.fieldnames)) == len(reader.fieldnames),
                        key + " headers")
                rows = list(reader)
                require(all(None not in row and None not in row.values() for row in rows), key)
                data[key] = rows
    require(digest(json.dumps(seals, sort_keys=True).encode()) == PUBLIC_SEAL, "public input seal")
    return data


def keyed(rows, fields, expected, hash_field):
    out, fingerprints = {}, set()
    for row in rows:
        key = tuple(row[k] for k in fields)
        require(key not in out, "duplicate row")
        fingerprint = row[hash_field]
        require(re.fullmatch("[a-f0-9]{64}", fingerprint) and fingerprint not in fingerprints,
                "invalid or reused digest")
        fingerprints.add(fingerprint)
        out[key] = row
    require(set(out) == set(expected), "task or variant set")
    return out


def integer(row, key):
    v = int(row[key])
    require(v >= 0 and str(v) == row[key], "count: " + key)
    return v


def decimal(row, key):
    v = float(row[key])
    require(math.isfinite(v) and v >= 0, "number: " + key)
    return v


def usd(row):
    plain = row["input"] - row["cached"] - row["write"]
    require(plain >= 0 and row["output"] >= row["reasoning"] >= 0, "meter")
    return round((2 * plain + .1 * row["cached"] + 2.5 * row["write"] + 10 * row["output"]) / 1e6, 7)


def quantile(values, fraction=.95):
    ordered = sorted(values)
    return ordered[math.ceil(len(ordered) * fraction) - 1]


def readings(values):
    return dict(n=len(values), p50=quantile(values, .5), p95=quantile(values)) if values else None


def anchors(rows):
    by_question = defaultdict(list)
    for row in rows:
        by_question[row["case_id"]].append(row)
    ok = [r for r in rows if r["success"]]
    return dict(
        launched=len(rows), completed=len(ok), no_blockers=sum(r.get("issues") == 0 for r in rows),
        multi_repo=sum(r.get("multi_repo", False) for r in rows),
        with_unknowns=sum(bool(r.get("unknowns")) for r in rows),
        anchors=sum(sum(r.get("locations", [])) for r in rows),
        required=sum(r["expected"] for r in rows),
        first_ms=readings([r["ms"] for r in rows if r["repeat"] == 1]),
        repeat_ms=readings([r["ms"] for r in rows if r["repeat"] > 1]),
        tools=readings([r["usage"]["tool_calls"] for r in ok]),
        measured_tokens=readings([r["usage"]["tokens"] for r in ok if r["usage"]["tokens"] is not None]),
        cost_measured=sum(r["usage"]["cost"] is not None for r in ok),
        identical=sum(all(r["success"] for r in group) and len({r["output_sha"] for r in group}) == 1
                      for group in by_question.values()),
        repeated=len(by_question), semantic_status="independent review required",
    )


def check_m18_index(index):
    counts = {q: item["M18"] for q, item in index.items()}
    require(digest(json.dumps(counts, sort_keys=True).encode()) == M18_INDEX_SEAL,
            "M18 anonymous count digest")


def check_m18(published, raw, index, systems):
    scores = published["scores"]
    require(published["manifest"]["repeat"] == 3 and set(scores) == set(systems.values()) | {"total"},
            "M18 cohort")
    totals = scores["total"]
    for key in ("launched", "completed", "no_blockers", "multi_repo", "with_unknowns", "anchors",
                "required", "cost_measured", "identical", "repeated"):
        require(sum(s[key] for name, s in scores.items() if name != "total") == totals[key],
                "M18 aggregate: " + key)
    for name, score in scores.items():
        qs = [q for q in QUESTIONS if name in ("total", systems[q])]
        require(score["launched"] == 3 * len(qs) and score["repeated"] == len(qs) and
                score["required"] == 3 * sum(index[q]["needed"] for q in qs) and
                0 <= score["anchors"] <= score["required"], "M18 denominator")
    summary = dict(run="rc3/public", status="aggregate_only", semantic="unmeasured", usd=None,
                   observations_sha256=published["observations_sha256"],
                   totals={k: v for k, v in totals.items() if k != "semantic_status"})
    if raw is None:
        return summary
    require(digest(raw) == published["observations_sha256"], "M18 observations digest")
    rows = [decode(line) for line in raw.splitlines()]
    by_id = {}
    for r in rows:
        q, repeat = r["case_id"], r["repeat"]
        require(q in index and type(repeat) is int and repeat in (1, 2, 3) and (q, repeat) not in by_id,
                "M18 duplicate or unexpected observation")
        require(r["system"] == systems[q] and r["expected"] == index[q]["needed"] and
                type(r["success"]) is bool, "M18 denominator")
        if r["success"]:
            require(len(r["locations"]) == r["expected"] and all(type(x) is bool for x in r["locations"]),
                    "M18 location counts")
        by_id[q, repeat] = r
    require(len(rows) == 120, "M18 repeats")
    for q in QUESTIONS:
        group = [by_id[q, rep] for rep in (1, 2, 3)]
        require(len({r["input_sha"] for r in group}) == 1, "M18 repeat mismatch")
        index[q]["M18"] = [sum(r["locations"]) if r["success"] else None for r in group]
    for name, score in scores.items():
        same(anchors([r for r in rows if name in ("total", r["system"])]), score, "M18 summary")
    check_m18_index(index)
    summary["status"] = "recounted"
    return summary


def ratings(rows, sdk, widths):
    modes = MODES if sdk else ENGINES
    column = "mode" if sdk else "engine"
    seen = keyed(rows, (column, "task"), ((m, t) for m in modes for t in TASKS), "recordHash")
    require(len({r["reviewHash"] for r in rows}) == len(TASKS) and
            all(re.fullmatch("[a-f0-9]{64}", r["reviewHash"]) for r in rows), "review digest")
    groups = {mode: [] for mode in modes}
    for task in TASKS:
        batch = [seen[mode, task] for mode in modes]
        require(len({r["reviewHash"] for r in batch}) == len({r["system"] for r in batch}) == 1,
                "review cohort")
        for mode, row in zip(modes, batch):
            marks = row["grades"]
            require(re.fullmatch("[ESPXU]+", marks) and
                    len(marks) == widths.setdefault(task, len(marks)), "grade denominator")
            require(row["status"] == "ok" or set(marks) == {"U"}, "credit for failed run")
            if not sdk:
                require(len(row["initial"]) == len(marks) and set(row["initial"]) <= set(MARKS),
                        "initial grades")
            r = dict(row)
            for key in ("extra", "readHits", "citedHits", "calls", "reads", *TOKENS):
                r[key] = integer(row, key)
            require(r["reads"] <= r["calls"] and max(r["readHits"], r["citedHits"]) <= len(marks),
                    "invalid receipts")
            if sdk:
                r["navigation"] = integer(row, "navigation")
            r["seconds"] = decimal(row, "seconds")
            r["usd"] = decimal(row, "usd")
            require(r["usd"] == usd(r), "cost mismatch")
            groups[mode].append(r)
    require(sum(widths.values()) == 131 and sum(widths[q+"a"] for q in QUESTIONS) == 75,
            "131 facts across 80 tasks")
    return groups


def aggregate(rows, sdk):
    n = len(rows)
    grades = Counter("".join(r["grades"] for r in rows))
    facts = sum(grades.values())
    full = {r["task"] for r in rows if set(r["grades"]) == {"E"}}
    times = [r["seconds"] for r in rows]
    cost = sum(r["usd"] for r in rows)
    result = dict(tasks=n, facts=facts, full=len(full),
                  paired=sum({q+"a", q+"b"} <= full for q in QUESTIONS),
                  supported=round(100 * grades["E"] / facts, 2),
                  correct=round(100 * (grades["E"] + grades["S"]) / facts, 2),
                  status=dict(Counter(r["status"] for r in rows)),
                  receipts=sum(r["reads"] for r in rows), mean=round(statistics.mean(times), 3),
                  median=round(statistics.median(times), 3), p95=quantile(times),
                  missing=0, knownUsd=round(cost, 7), meanUsd=round(cost / n, 7),
                  usdPerE=round(cost / grades["E"], 7) if grades["E"] else None)
    result.update({k: grades[k] for k in MARKS})
    result.update({k: sum(r[k] for r in rows) for k in ("extra", "readHits", "citedHits", *TOKENS)})
    if sdk:
        result.update(limit=sum(r["calls"] >= (16 if r["mode"] == "m21" else 32) for r in rows),
                      navigationTasks=sum(r["navigation"] > 0 for r in rows),
                      navigationCalls=sum(r["navigation"] for r in rows), calls=sum(r["calls"] for r in rows))
    else:
        result["toolLimit"] = sum(r["calls"] == 16 for r in rows)
    return result


def contrast(left, right):
    changes, clusters = Counter(), defaultdict(lambda: [0, 0])
    for a, b in zip(left, right):
        delta = a["grades"].count("E") - b["grades"].count("E")
        changes[a["task"][:-1]] += delta
        group = clusters[a["system"]]
        group[0] += delta
        group[1] += len(a["grades"])
    rng, values = random.Random(19), list(clusters.values())
    require(len(changes) == 40 and len(values) == 8, "bootstrap units")
    distribution = []
    for _ in range(10000):
        delta, widths = zip(*rng.choices(values, k=len(values)))
        distribution.append(100 * sum(delta) / sum(widths))
    distribution.sort()
    return dict(wins=sum(x > 0 for x in changes.values()), draws=sum(x == 0 for x in changes.values()),
                losses=sum(x < 0 for x in changes.values()), delta=sum(changes.values()),
                cluster95pp=[round(distribution[i], 2) for i in (249, 9749)])


def check_ratings(groups, summary, sdk):
    def grouped(keep):
        return {k: aggregate([r for r in rows if keep(r)], sdk) for k, rows in groups.items()}

    totals = grouped(lambda _: True)
    paired = {a+"-"+b: contrast(groups[a], groups[b]) for a, b in combinations(groups, 2)}
    systems = {r["system"] for rows in groups.values() for r in rows}
    review = "review" if sdk else "reviewer"
    # Review invocation rows aren't public. Check the published meter arithmetic
    # but do not claim to have reproduced review usage from individual calls.
    require(usd(summary[review]) == summary[review]["usd"], "review meter")
    result = {"totals" if sdk else "engines": totals, review: summary[review], "paired": paired,
              "sides": {s: grouped(lambda r: r["task"].endswith(s)) for s in "ab"},
              "systems": {s: grouped(lambda r: r["system"] == s) for s in systems}}
    if not sdk:
        result["initial"] = {k: aggregate([dict(r, grades=r["initial"]) for r in rows], False)
                             for k, rows in groups.items()}
    same(result, summary, "M27 summary" if sdk else "M21 summary")
    report = dict(totals=totals, paired=paired, review_usage="aggregate_only", review_totals=summary[review])
    if not sdk:
        report["initial"] = result["initial"]
    return report


def workflow(rows, index, replay=False):
    counts = "jobs candidate peerScheduled peerCompleted additional weak protocol gaps receiptCount hit needed"
    if replay:
        counts += " missing indexes blocked"
    else:
        counts += " unknownCost"
    out = {}
    for row in rows:
        q = row["task"]
        r = {k: integer(row, k) for k in counts.split()}
        r.update(seconds=decimal(row, "seconds"), status=row["status"])
        require(r["needed"] == index[q]["needed"] and r["hit"] <= r["needed"],
                "per-task denominator")
        require(r["candidate"] == int(r["status"] == "candidate") and
                r["peerCompleted"] <= r["peerScheduled"] <= 1 and
                1 + r["peerScheduled"] + r["additional"] <= r["jobs"] <= 3 and
                (r["candidate"] or not (r["hit"] or r["receiptCount"])), "workflow state")
        if replay:
            require(r["blocked"] <= r["gaps"] and row["system"] == index[q]["group"] and
                    (r["peerCompleted"] or r["hit"] <= index[q]["widths"][0]) and
                    (not r["candidate"] or not r["missing"]), "replay evidence")
        out[q] = r
    totals = {k: sum(r[k] for r in out.values()) for k in counts.split()}
    times = [r["seconds"] for r in out.values()]
    totals.update(mean=round(statistics.mean(times), 3), p95=quantile(times),
                  status=dict(Counter(r["status"] for r in out.values())))
    full = sum(r["hit"] == r["needed"] for r in out.values())
    if replay:
        totals.update(full=full, flagged=sum(r["blocked"] > 0 for r in out.values()))
    else:
        totals.pop("gaps")
        totals.update(fullHits=full, pending=sum(r["candidate"] and r["gaps"] > 0 for r in out.values()),
                      knownUSD=round(sum(decimal(r, "measuredUSD") for r in rows), 7))
    return out, totals


def check_replay(data, index):
    rows, sample = data["INTEL/pairs.csv"], data["INTEL/sample.csv"]
    freeze = data["INTEL/freeze.json"]
    sides = ("before", "rc1")
    keyed(rows, ("side", "task"), ((s, q) for s in sides for q in QUESTIONS), "digest")
    result, by_side = {}, {}
    require(freeze["before"]["tasks"] == freeze["rc1"]["tasks"], "replay tasks")
    for side in sides:
        by_side[side], result[side] = workflow([r for r in rows if r["side"] == side], index, True)
        require(sum(freeze[side]["blockers"].values()) == result[side]["blocked"], "replay blockers")
        for q, r in by_side[side].items():
            index[q].setdefault("M36", {})[side] = {
                k: r[k] for k in ("hit", "candidate", "peerScheduled", "peerCompleted", "blocked", "missing")
            }
    for name, pred in (("candidate", lambda r: r["candidate"]), ("peer", lambda r: r["peerScheduled"]),
                       ("full", lambda r: r["hit"] == r["needed"])):
        delta = {q: int(pred(by_side["rc1"][q])) - int(pred(by_side["before"][q])) for q in QUESTIONS}
        result[name] = dict(gain=[q for q in QUESTIONS if delta[q] > 0],
                            loss=[q for q in QUESTIONS if delta[q] < 0])
    keyed(sample, ("task",), ((t,) for t in SAMPLE), "digest")
    for row in sample:
        task = row["task"]
        q, side = task[:-1], task[-1]
        require(row["previous"] == index[q]["M27"]["structure"][side] and
                len(row["previous"]) == len(row["simulated"]) and set(row["simulated"]) <= set(MARKS),
                "M36 sample origin")
        index[q]["M36"].setdefault("simulation", {})[side] = row["simulated"]
    result["sample"] = {k: sum(integer(r, k) for r in sample) for k in ("calls", "bytes", "refs", "claims", "extra")}
    for key in ("previous", "simulated"):
        result["sample"][key] = dict(grades=dict(Counter("".join(r[key] for r in sample))),
                                    full=sum(set(r[key]) == {"E"} for r in sample))
    # Historical P0 gate. A location hit or a simulated answer is not N0.
    cards = "N0 M01.1 M05.2 M05.3 M05.4 M05.5 M06.1 M06.3 M07.1 M07.2 M07.3 M08.1 M09.1 M12.1 M12.3"
    metrics = dict.fromkeys(cards.split(), "unmeasured")
    metrics["M06.1"] = "pass" if result["rc1"]["peerScheduled"] / len(QUESTIONS) >= .97 else "fail"
    result["replayGate"] = dict(eligible=all(v == "pass" for v in metrics.values()), metrics=metrics)
    same(result, data["INTEL/summary.json"], "M36 summary")
    return result


def recount(data, raw=None):
    widths = {}
    original = ratings(data["RAA/runs.csv"], False, widths)
    initial = ratings(data["SDK/initial.csv"], True, widths)
    updated = ratings(data["SDK/public.csv"], True, widths)
    systems, index = {}, {}
    for i, q in enumerate(QUESTIONS):
        system = original["sdk"][2 * i]["system"]
        systems[q] = system
        group = digest(system.encode())[:8]
        lengths = [widths[q + side] for side in "ab"]
        item = index[q] = dict(group=group, widths=lengths, needed=sum(lengths))
        for j in (2*i, 2*i+1):
            require(original["sdk"][j]["system"] == system and updated["m21"][j]["system"] == group,
                    "mismatched repository pair")
            require(original["sdk"][j]["recordHash"] == updated["m21"][j]["recordHash"],
                    "rescore origin")
            for mode in MODES:
                old, new = initial[mode][j], updated[mode][j]
                require(dict(old, grades=new["grades"]) == new, "M27 input changed during adjudication")
        for label, groups in (("M21", original), ("M27", updated)):
            item[label] = {k: {s: rows[2*i+n]["grades"] for n, s in enumerate("ab")}
                           for k, rows in groups.items()}
    m18 = check_m18(data["PRO/public.json"]["public"], raw, index, systems)
    m21 = check_ratings(original, data["RAA/scores.json"], False)
    first_pass = check_ratings(initial, data["SDK/initial.json"], True)
    m27 = check_ratings(updated, data["SDK/public.json"], True)
    flows = data["SDK/workflow.csv"]
    keyed(flows, ("task",), ((q,) for q in QUESTIONS), "recordHash")
    by_question, stats = workflow(flows, index)
    same(stats, data["SDK/workflow.json"], "M27 workflow summary")
    for q, r in by_question.items():
        index[q]["workflow"] = {k: r[k] for k in ("hit", "candidate", "peerScheduled", "peerCompleted")}
    m36 = check_replay(data, index)
    return dict(schema="atlas.history.v1", public_sha256=PUBLIC_SEAL, N0="unmeasured",
                M18=m18, M21=dict(run="sol-01", **m21), M27=dict(run="rc1", **m27,
                initial=first_pass["totals"], workflow=stats), M36=dict(run="rc1/replay", **m36),
                questions=index)


def verify_output(result, saved):
    if result["M18"]["status"] == "aggregate_only":
        # The saved index can be checked for drift, but not re-derived here.
        require(saved["M18"]["status"] == "recounted", "M18 saved status")
        check_m18_index(saved["questions"])
        saved = dict(saved, M18=dict(saved["M18"], status="aggregate_only"),
                     questions={q: {k: v for k, v in row.items() if k != "M18"}
                                for q, row in saved["questions"].items()})
    same(result, saved, "history output")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--m18", "--observations", type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--write", action="store_true", help="write the complete anonymous history.json")
    mode.add_argument("--check", action="store_true", help="compare against history.json")
    args = parser.parse_args()
    if args.write and not args.m18:
        parser.error("--write requires --m18 to preserve the complete question index")
    result = recount(public_inputs(CHANGES), args.m18.read_bytes() if args.m18 else None)
    if args.check:
        verify_output(result, decode(HISTORY.read_bytes()))
    elif args.write:
        HISTORY.write_text(json.dumps(result, indent=2, sort_keys=True, allow_nan=False) + "\n", encoding="utf-8")
    print("M18", result["M18"]["status"], "M21 M27 M36 recounted; N0 unmeasured")


if __name__ == "__main__":
    main()
