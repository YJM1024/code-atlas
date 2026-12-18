"""Check documentation links between records and run small, synthetic rule examples."""
import argparse
from pathlib import Path
import re
import subprocess
import sys

HERE = Path(__file__).resolve().parent
DOCS = HERE.parent
CORE = DOCS.parent / "sdd"
sys.path.insert(0, str(CORE))
from check import load_plan, require
sys.path.insert(0, str(DOCS / "metrics"))
import atlas_metrics


def table(path):
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if line.startswith("|") and line.endswith("|"):
            yield number, [cell.strip() for cell in line[1:-1].split("|")]


def register(index, key, file, line, cells):
    require(key not in index, f"重复编号 {key}")
    index[key] = (file, line, cells)


def check_constitution(index, body):
    """Keep this repository's rules aligned without coupling the reusable SDD to them."""
    expected = {key for key in index if key.startswith("CA-")}
    declared = re.findall(r"^- \*\*(CA-[A-Z0-9-]+)\*\*.*$", body, re.MULTILINE)
    require(len(declared) == len(set(declared)), "项目宪法重复声明领域规则")
    require(set(declared) == expected,
            f"宪法与领域规则差异 {sorted(set(declared) ^ expected)}")
    require(not re.search(r"\[[A-Z][A-Z0-9_]*\](?!\()", body), "项目宪法存在未填写模板字段")
    for target in ("RULES.md", "QUALITY.md"):
        require(f"](../../docs/sdd/{target})" in body, f"宪法缺少 {target} 入口")
    return len(declared)


def build_index():
    index = {}
    rules = HERE / "RULES.md"
    handbook = DOCS / "订单限额验证手册.md"
    adapters = DOCS / "代码环境与适配层设计.md"
    domains = {row[0][:3] for _, row in table(CORE / "DOMAINS.md")
               if re.match(r"D\d\d ", row[0])}
    require(domains == {f"D{n:02}" for n in range(1, 17)}, "专业领域缺口")
    for line, row in table(rules):
        if row[0].startswith("CA-"):
            require(len(row) == 5 and all(row) and row[1] in domains, f"规则行 {line} 格式错误")
            register(index, row[0], rules, line, row)
    expected = {
        "OVERVIEW", "HISTORY", "VERSION", "PILOT", "BROWSE", "TREE", "ENTRY", "APPROVAL",
        "CHILDREN", "REFERENCE", "CITATION", "EVIDENCE", "SOURCE", "IMPACT", "ENV",
        "SCOPE", "REPOSITORY", "LOOKUP", "ANALYZE", "DISPATCH", "MONITOR", "RECOVERY", "EVAL"
    }
    require({"CA-" + name for name in expected} <= index.keys(), "缺少已登记领域规则")

    commits, sources, evidence = {}, {}, {}
    for line, row in table(handbook):
        if re.fullmatch("S-[OPS]", row[0]):
            commits[row[0][-1]] = (row[1], row[2].strip(chr(96)))
        elif re.fullmatch(r"[OPS]\d+", row[0]):
            register(index, row[0], handbook, line, row)
            sources[row[0]] = row[1]
        elif len(row) > 1 and re.fullmatch(r"E\d+", row[1]):
            register(index, row[1], handbook, line, row)
            evidence[row[1]] = set(row[-1].split("、"))
    require(set("O1 O2 O3 O4 O5 P1 P2 S1".split()) <= sources.keys(), "缺少手册来源")
    require(set("E1 E2 E3 E4 E5".split()) <= evidence.keys(), "缺少手册证据")
    for name, link in sources.items():
        repo, commit = commits[name[0]]
        require(re.fullmatch(r"[0-9a-f]{40}", commit) and f"/{repo}/blob/{commit}/" in link,
                f"{name} 未定位到清单提交")
    for name, refs in evidence.items():
        require(refs <= sources.keys(), f"{name} 存在未解析来源")
    require(set("P1 P2 O4 O2 O5 S1".split()) <= evidence["E2"], "E2 缺少配送依据")

    # Both adapters have test_connection and get_capabilities. Keep their namespaces.
    sections = {2: "RepositoryAdapter", 3: "ServiceCatalogAdapter"}
    section = None
    for line, value in enumerate(adapters.read_text(encoding="utf-8").splitlines(), 1):
        if value.startswith("## "):
            section = sections.get(int(value.split()[1])) if value.split()[1].isdigit() else None
        match = re.match(r"^\| \x60([a-z_]+)\(", value)
        if section and match:
            register(index, section + "." + match[1], adapters, line,
                     [cell.strip() for cell in value.strip("|").split("|")])
    for key, count in zip(sections.values(), (12, 9)):
        require(sum(k.startswith(key + ".") for k in index) >= count, f"{key} 接口清单缺失")
    return index


def validate_example(index):
    _, scope, criteria, _, _, _ = load_plan(HERE / "orders")
    require(scope["mode"] == "high", "订单演练必须标为高风险")
    design = (HERE / "orders/design.md").read_text(encoding="utf-8")
    change = (HERE / "orders/change.md").read_text(encoding="utf-8")
    for ac, spec in criteria.items():
        key = spec["rule"]
        require(key.startswith("CA-") and key in index, f"{ac} 未找到 {key}")
        require(spec["domain"] == index[key][2][1], f"{ac} 主责不同")
        require(ac in design and ac in change, f"{ac} 缺少范围或设计引用")
    return len(criteria)


# These predicates exercise selected invariants on fixtures, not production data.
def children_valid(requirements, conclusions, draft=False):
    return not (requirements and conclusions) and (draft or bool(requirements or conclusions))


def references_valid(history):
    last = {}
    for source, version, target, target_version in sorted(history):
        key = (source, target)
        if key in last and target_version < last[key]:
            return False
        last[key] = target_version
    return True


def monitor_valid(events):
    transitions = {
        "start": {"complete", "incomplete"},
        "incomplete": {"complete"},
        "complete": {"unchanged", "analyze"},
        "analyze": {"failed", "assessed"},
        "failed": {"analyze"},
        "assessed": {"approved"},
        "approved": {"published"},
    }
    state = "start"
    for event in events.split():
        if event not in transitions.get(state, set()):
            return False
        state = event
    return True


def test_examples():
    def ref(version, major, minor=0, target="E"):
        return (("Conclusion", "C"), (version, 0), ("Evidence", target), (major, minor))

    cases = [
        ("子需求", children_valid(2, 0), True),
        ("叶子", children_valid(0, 2), True),
        ("暂空草稿", children_valid(0, 0, True), True),
        ("混挂", children_valid(1, 1, True), False),
        ("空正式路径", children_valid(0, 0), False),
        ("复用及升级", references_valid([ref(3, 2), ref(1, 1), ref(2, 1)]), True),
        ("主次版本按整数", references_valid([ref(1, 1, 9), ref(2, 1, 10)]), True),
        ("不同目标", references_valid([ref(1, 2), ref(2, 1, target="F")]), True),
        ("降版", references_valid([ref(1, 1), ref(2, 1), ref(3, 2), ref(4, 1)]), False),
        ("中断后降版", references_valid([ref(1, 2), ref(3, 1)]), False),
        ("无差异", monitor_valid("complete unchanged"), True),
        ("恢复", monitor_valid("incomplete complete analyze failed analyze assessed approved published"), True),
        ("检查缺口", monitor_valid("incomplete analyze"), False),
        ("未分析先判定", monitor_valid("complete assessed"), False),
        ("未审批发布", monitor_valid("complete analyze assessed published"), False),
        ("失败丢差异", monitor_valid("complete analyze failed unchanged"), False),
    ]
    for label, observed, expected in cases:
        require(observed == expected, f"示例判断错误 {label}")
    return len(cases)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--id", help="CA-REFERENCE, E2, RepositoryAdapter.checkout, ...")
    parser.add_argument("--metrics-plan", type=Path, help="校验 V2.0（兼容 V1 历史） 任务指标绑定目录")
    parser.add_argument("--measurement-run", help="复核 V2 工程候选、源文件摘要与全量观察")
    parser.add_argument("--require-release", action="store_true", help="缺独立生产裁决时以非零退出")
    args = parser.parse_args()
    if args.require_release and not args.measurement_run:
        parser.error("--require-release requires --measurement-run")
    if args.measurement_run and (args.id or not re.fullmatch(r"[A-Za-z0-9_-]+", args.measurement_run)):
        parser.error("invalid measurement run")
    try:
        index = build_index()
        if args.id:
            require(args.id in index, f"未找到 {args.id}")
            file, number, cells = index[args.id]
            print(f"{file.relative_to(DOCS.parent)}:{number}  " + " | ".join(cells))
        else:
            constitution = DOCS.parent / ".specify" / "memory" / "constitution.md"
            count = check_constitution(index, constitution.read_text(encoding="utf-8"))
            criteria = validate_example(index)
            examples = test_examples()
            print(f"指标体系 V2.0（兼容 V1 历史） · {atlas_metrics.check(args.metrics_plan)} 项，历史基线一致")
            print(f"通过。宪法覆盖 {count} 条领域规则，{len(index)} 个条目，{criteria} 条验收条件，{examples} 个离线规则示例。")
    except (OSError, ValueError, KeyError, IndexError) as error:
        print(f"规范校验失败 {error}", file=sys.stderr)
        return 1
    if args.measurement_run:
        cmd = [sys.executable, "-B", str(DOCS.parent/"scripts/measurement/verify.py"),
               "--run", args.measurement_run]
        if args.require_release:
            cmd.append("--require-release")
        return subprocess.run(cmd, cwd=DOCS.parent).returncode
    return 0


if __name__ == "__main__":
    sys.exit(main())
