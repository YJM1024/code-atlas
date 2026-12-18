"""Check record integrity, including rejected runs. Never grants release approval."""
from collections import Counter
from hashlib import sha256
import json
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parent / "r1"


def require(ok, error):
    if not ok:
        raise ValueError(error)


def digest(path):
    return sha256(path.read_bytes()).hexdigest()


def stable(value):
    return sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def verify(run):
    package = "".join(digest(ROOT / n) for n in ("change.md", "scope.json", "design.md", "plan.json"))
    package = sha256(package.encode("ascii")).hexdigest()
    plan = read(ROOT / "plan.json")
    original = ROOT / "runs" / run
    entries = read(original / "build.json")
    rows = read(original / "results.json")["results"]
    checks = Counter(item["id"] for item in plan["checks"])
    require(Counter(item["id"] for item in rows) == checks, "检查与结果未一一对应")
    folders = [original]
    if run in ("rc1", "rc2"):
        folders.append(original.with_name(run + "-audit"))
    for folder in folders:
        c = read(folder / "candidate.json")
        r = read(folder / "results.json")
        d = read(folder / "decision.json")
        require(c["run"] == r["run"] == folder.name and c["package_sha256"] == package, "变更包或目录错误")
        require(c["contributors"] and {t["owner"] for t in plan["tasks"]} <=
                {user.replace("_", "-") for user in c["contributors"]}, "主责记录不全")
        for fingerprint in (stable(entries), entries["atlas"], stable(entries["web"]), stable(entries["source"])):
            require(fingerprint in c["artifact"], "制品绑定错误")
        if folder != original:
            require(digest(original / "candidate.json") in c["inputs"], "身份勘误缺少原始清单")
        require(r["candidate_sha256"] == d["candidate_sha256"] == digest(folder / "candidate.json"), "候选已变化")
        require(d["results_sha256"] == digest(folder / "results.json") and r["results"] == rows, "结果已变化")
        require(d["reviewer"].replace("_", "-") not in {u.replace("_", "-") for u in [*c["contributors"],r["runner"]]},
                "复核者与执行者重叠")
        require(d["verdict"] in ("reject","blocked"), "此工具只核对已阻断的历史记录")
        for item in rows:
            path = folder / item["log"]
            require(path.parent == folder / "raw" and not path.is_symlink(), "非本地日志")
            require(digest(path) == item["sha256"] and item["id"] in path.read_text(), "日志绑定失败")
    public = read(original / "raw" / "public.json")
    for data in public.values():
        require(data["manifest"]["binary"] == entries["atlas"], "公开测试二进制不一致")
    require(public["public"]["manifest"]["dataset"] == entries["public"], "公开输入已变化")
    blind = read(original / "raw" / "blind.json")
    require(blind["candidate_sha256"] == digest(original / "candidate.json"), "独验候选错误")
    print(run, "记录已核对，准出被拒绝", dict(Counter(row["status"] for row in rows)))


if __name__ == "__main__":
    try:
        for run in ("rc1", "rc2", "rc3"):
            verify(run)
    except (KeyError, ValueError, OSError) as error:
        sys.exit(str(error))
