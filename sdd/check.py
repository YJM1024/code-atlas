"""Offline SDD 1.0 record checks. Never execute commands supplied in records."""
import argparse
from graphlib import CycleError, TopologicalSorter
import hashlib
import json
from pathlib import Path
import re
import sys

PACKAGE = ("change.md", "scope.json", "design.md", "plan.json")
ID = re.compile(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*")
KINDS = {"positive", "negative", "compatibility", "recovery"}


def require(condition, error):
    if not condition:
        raise ValueError(error)


def fields(obj, names, where):
    require(isinstance(obj, dict), f"{where}: expected object")
    diff = set(obj) ^ set(names.split())
    require(not diff, f"{where}: missing or unexpected fields {sorted(diff)}")


def unique_keys(pairs):
    obj = {}
    for key, value in pairs:
        require(key not in obj, f"duplicate JSON key {key}")
        obj[key] = value
    return obj


def child(root, name):
    path = root / name
    require(not path.is_symlink(), f"symbolic link: {path}")
    return path


def read(path):
    require(path.is_file() and not path.is_symlink(), f"missing regular file: {path}")
    data = path.read_bytes()
    require(data.strip(), f"empty file: {path}")
    return data


def record(data, names, where):
    obj = json.loads(data.decode("utf-8"), object_pairs_hook=unique_keys)
    fields(obj, "schema " + names, where)
    require(type(obj["schema"]) is int and obj["schema"] == 1, f"{where}: schema")
    return obj


def digest(data):
    return hashlib.sha256(data).hexdigest()


def text(value, label):
    require(isinstance(value, str) and value.strip(), f"{label}: expected text")
    return value


def identifier(value, label):
    require(ID.fullmatch(text(value, label)), f"{label}: invalid ID")
    return value


def strings(items, label, *, ids=True, empty=False):
    require(isinstance(items, list) and (empty or items), f"{label}: expected list")
    for item in items:
        (identifier if ids else text)(item, label)
    require(len(items) == len(set(items)), f"{label}: duplicate")
    return set(items)


def index(items, names, label):
    require(isinstance(items, list) and items, f"{label}: expected nonempty array")
    rows = {}
    for item in items:
        fields(item, "id " + names, label)
        key = identifier(item["id"], label)
        require(key not in rows, f"{label}: duplicate {key}")
        rows[key] = item
    return rows


def load_plan(root):
    data = {name: read(root / name) for name in PACKAGE}
    package = digest("".join(digest(data[name]) for name in PACKAGE).encode("ascii"))
    for name in ("change.md", "design.md"):
        value = text(data[name].decode("utf-8"), name)
        require(not value.startswith("\ufeff"), f"{name}: BOM")
    scope = record(data["scope.json"], "change revision author mode baseline criteria", "scope")
    plan = record(data["plan.json"], "change revision tasks checks", "plan")
    for key in ("change", "revision"):
        require(identifier(scope[key], key) == plan[key], f"scope/plan mismatch: {key}")
    identifier(scope["author"], "author")
    text(scope["baseline"], "baseline")
    require(scope["mode"] in ("standard", "high"), "mode: standard or high")
    criteria = index(scope["criteria"], "rule domain expect reject", "criteria")
    for ac, row in criteria.items():
        for field in ("rule", "domain"):
            identifier(row[field], ac)
        expect = text(row["expect"], ac).strip()
        require(expect != text(row["reject"], ac).strip(), f"{ac}: identical example and counterexample")

    tasks = index(plan["tasks"], "owner domain criteria depends outputs", "tasks")
    assigned = {ac: [] for ac in criteria}
    outputs = set()
    graph = TopologicalSorter()
    for task, row in tasks.items():
        identifier(row["owner"], task)
        identifier(row["domain"], task)
        for ac in strings(row["criteria"], task):
            require(ac in criteria, f"{task}: unknown AC {ac}")
            assigned[ac].append(task)
        deps = strings(row["depends"], task, empty=True)
        require(deps <= tasks.keys(), f"{task}: unknown dependency {deps - tasks.keys()}")
        graph.add(task, *deps)
        paths = strings(row["outputs"], task, ids=False)
        require(not paths & outputs, f"{task}: output collision {paths & outputs}")
        outputs.update(paths)
    try:
        graph.prepare()
    except CycleError as error:
        raise ValueError(f"task dependency cycle: {error.args[1]}") from error

    checks = index(plan["checks"], "criterion kind procedure", "checks")
    coverage = {ac: set() for ac in criteria}
    for name, row in checks.items():
        ac = identifier(row["criterion"], name)
        require(ac in criteria, f"{name}: unknown AC {ac}")
        kind = identifier(row["kind"], name)
        require(kind in KINDS, f"{name}: unsupported kind {kind}")
        text(row["procedure"], name)
        coverage[ac].add(kind)
    for ac, row in criteria.items():
        owners = [tasks[t]["domain"] for t in assigned[ac]]
        require(row["domain"] in owners, f"{ac}: missing primary task")
        missing = {"positive", "negative"} - coverage[ac]
        require(not missing, f"{ac}: missing checks {sorted(missing)}")
    return package, scope, criteria, tasks, assigned, checks


def check_run(folder, plan, review):
    package, scope, _, tasks, _, checks = plan
    candidate = read(folder / "candidate.json")
    obj = record(candidate, "run package_sha256 artifact environment inputs contributors", "candidate")
    require(obj["run"] == folder.name, "candidate run mismatch")
    require(obj["package_sha256"] == package, "stale package")
    for key in ("artifact", "environment", "inputs"):
        text(obj[key], key)
    people = strings(obj["contributors"], "contributors")
    authors = {scope["author"]} | {row["owner"] for row in tasks.values()}
    require(authors <= people, f"missing contributors: {authors - people}")

    results = read(folder / "results.json")
    obj = record(results, "run candidate_sha256 runner results", "results")
    require(obj["run"] == folder.name, "results run mismatch")
    require(obj["candidate_sha256"] == digest(candidate), "results candidate mismatch")
    people.add(identifier(obj["runner"], "runner"))
    rows = index(obj["results"], "status observed log sha256", "results")
    require(rows.keys() == checks.keys(), f"result set mismatch: {sorted(rows.keys() ^ checks.keys())}")
    raw = child(folder, "raw")
    logs = {}
    for test, row in rows.items():
        require(row["status"] == "pass", f"{test}: not passed")
        text(row["observed"], test)
        log = text(row["log"], test)
        require(log.startswith("raw/"), f"{test}: invalid log path")
        filename = identifier(log[4:], f"{test}: log")
        if filename not in logs:
            logs[filename] = digest(read(raw / filename))
        require(logs[filename] == row["sha256"], f"{test}: log digest mismatch")

    reviewer = None
    if review:
        decision = record(read(folder / "decision.json"),
                          "candidate_sha256 results_sha256 reviewer probe reason verdict", "decision")
        require(decision["candidate_sha256"] == digest(candidate), "decision candidate mismatch")
        require(decision["results_sha256"] == digest(results), "stale decision")
        reviewer = identifier(decision["reviewer"], "reviewer")
        require(reviewer not in people, "reviewer is a contributor or runner")
        for field in ("probe", "reason"):
            text(decision[field], field)
        require(decision["verdict"] == "pass", "review not passed")
    return rows, reviewer


def hashes(folder, package):
    print("package_sha256", package)
    if folder:
        require(folder.is_dir(), f"missing run: {folder}")
        raw = child(folder, "raw")
        files = [folder / name for name in ("candidate.json", "results.json")]
        if raw.is_dir():
            files.extend(sorted(raw.iterdir()))
        for path in files:
            if path.exists():
                print(path.relative_to(folder), digest(read(path)))


def report(root, run=None, review=False, show_hashes=False):
    plan = load_plan(root)
    package, scope, criteria, tasks, assigned, checks = plan
    folder = child(child(root, "runs"), identifier(run, "run")) if run is not None else None
    if show_hashes:
        return hashes(folder, package)
    require(not review or folder, "review requires run")
    rows, reviewer = check_run(folder, plan, review) if folder else ({}, None)
    stage = "计划覆盖" if not folder else "运行记录" if not reviewer else "裁决记录"
    print(f"## {scope['change']} · {scope['revision']} · {stage}一致性")
    print(f"\n{len(criteria)} 条验收条件，{len(tasks)} 项任务，{len(checks)} 项检查。")
    if folder:
        print(f"运行 {run}，复核者 {reviewer or '未核验'}。")
    print("\n| 条款 | AC | 任务 / 负责人 | 检查 | 类型 | 证据 |")
    print("|---|---|---|---|---|---|")
    for test, row in checks.items():
        ac = row["criterion"]
        links = ", ".join(f"{t}/{tasks[t]['owner']}" for t in assigned[ac])
        evidence = f"pass · runs/{run}/{rows[test]['log']}" if rows else "未核验"
        print(f"| {criteria[ac]['rule']} | {ac} | {links} | {test} | {row['kind']} | {evidence} |")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("change", type=Path)
    parser.add_argument("--run")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--review", action="store_true")
    mode.add_argument("--hashes", action="store_true")
    args = parser.parse_args()
    if args.review and not args.run:
        parser.error("--review requires --run")
    try:
        report(args.change, args.run, args.review, args.hashes)
    except (OSError, ValueError) as error:
        print(f"SDD: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
