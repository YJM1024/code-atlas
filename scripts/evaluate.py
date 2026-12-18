"""Evaluate a pinned binary in fresh workspaces. Never pass expected answers to the process."""
import argparse
import collections
import concurrent.futures
import hashlib
import json
import math
import os
from pathlib import Path
import re
import tempfile
import time
import uuid

from verify_local import Workspace, require


def sha(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


def produce(binary, task, repos, flags):
    # Per-question separation avoids monitoring, cached answers or other questions
    # affecting this run. All actual source access goes through the product.
    with tempfile.TemporaryDirectory(prefix="atlas-eval-") as root:
        w = Workspace(binary, Path(root))
        with w.serve(flags):
            w.cli("environment",dict(env=dict(id="eval",name="独立题目",repos=repos)))
            w.sid = w.cli("create",dict(envId="eval",name="正式分析",design=task))["id"]
            f = w.produce()
            saved = w.cli("export",flags=["-scenario",w.sid,"-fact",f["id"]])
            require(saved == f,"结果与导出不符")
            return w.sid, f


def locations(f, expected):
    # Intersection is only a navigation diagnostic. It cannot prove entailment.
    intervals = collections.defaultdict(list)
    for src in f["result"]["sources"] or []:
        for st in src["steps"]:
            intervals[src["repo"], st["file"]].append((st["line"],st["end"]))
    return [any(start<=a["end"] and a["line"]<=end
                for start,end in intervals[a["repo"],a["file"]]) for a in expected]


def attempt(case, iteration, args):
    refs = args.index[case["system"]]
    task = {k:case[k] for k in ("entry","question","hints")}
    task["maxTasks"] = args.budget
    repos = [dict(id=r["id"],url=r["url"],ref=r["commit"]) for r in refs]
    key = case["id"]+"-"+str(iteration)
    data = dict(case_id=case["id"],system=case["system"],repeat=iteration,
                input_sha=sha([task,repos]),expected=len(case.get("expected",[])),success=False)
    start = time.monotonic()
    try:
        sid,f = produce(args.binary,task,repos,args.flags)
        require({r["id"]:r["commit"] for r in f["env"]["repos"]}==
                {r["id"]:r["ref"] for r in repos},"固定输入不符")
        r = f["result"]
        native = {k:v for k,v in r.items() if k!="metrics"}
        data.update(success=True,scenario=sid,run_id=f["run"]["id"],attempt=f["run"]["attempt"],
                    output_sha=sha(native),digest=f["digest"],engine=r["engine"],usage=r["metrics"],
                    unknowns=len(r.get("unknowns") or []),issues=len(f["issues"] or []),
                    sources=len(r.get("sources") or []),locations=locations(f,case.get("expected",[])),
                    multi_repo=len({s["repo"] for s in r.get("sources") or []})>1)
        (args.out/(key+".json")).write_text(json.dumps(f,ensure_ascii=False))
    except Exception as ex:
        data.update(error=type(ex).__name__,reason=str(ex)[:240])
    data["ms"]=round(1000*(time.monotonic()-start))
    print(key, data["ms"], data.get("issues"), data.get("error",""),flush=True)
    return data


def report(rows):
    def quant(values):
        v=sorted(values)
        return dict(n=len(v),p50=v[math.ceil(.5*len(v))-1],p95=v[math.ceil(.95*len(v))-1]) if v else None
    groups=collections.defaultdict(list)
    for item in rows:
        groups[item["case_id"]].append(item)
    reps=[g for g in groups.values() if len(g)>=3]
    return dict(launched=len(rows),completed=sum(r["success"] for r in rows),
                no_blockers=sum(r.get("issues")==0 for r in rows),
                multi_repo=sum(r.get("multi_repo",False) for r in rows),
                with_unknowns=sum(bool(r.get("unknowns")) for r in rows),
                anchors=sum(sum(r.get("locations",[])) for r in rows),
                required=sum(r["expected"] for r in rows),
                first_ms=quant(r["ms"] for r in rows if r["repeat"]==1),
                repeat_ms=quant(r["ms"] for r in rows if r["repeat"]>1),
                tools=quant(r["usage"]["tool_calls"] for r in rows if r["success"]),
                measured_tokens=quant(r["usage"]["tokens"] for r in rows if r["success"] and r["usage"]["tokens"] is not None),
                cost_measured=sum(r["success"] and r["usage"]["cost"] is not None for r in rows),
                identical=sum(all(r["success"] for r in g) and len({r["output_sha"] for r in g})==1 for g in reps),
                repeated=len(reps),semantic_status="independent review required")


def main():
    cli=argparse.ArgumentParser(description=__doc__)
    for k in ("binary","mirrors","cases","out"):
        cli.add_argument(k,type=Path)
    cli.add_argument("--workers",type=int,default=1,choices=range(1,5))
    cli.add_argument("--repeat",type=int,default=3)
    cli.add_argument("--budget",type=int,default=32)
    cli.add_argument("--model-url")
    cli.add_argument("--model")
    args=cli.parse_args()
    os.umask(0o077)
    os.environ.update(ATLAS_MIRRORS=str(args.mirrors.resolve()),ATLAS_INPUTS="",ATLAS_TOKEN=uuid.uuid4().hex)
    args.index=json.loads((args.mirrors/"index.json").read_text())
    cases=json.loads(args.cases.read_text())
    require(len({c["id"] for c in cases})==len(cases)>0 and args.repeat>0, "题号或轮次无效")
    require(all(re.fullmatch(r"[A-Za-z0-9_-]+",c["id"]) for c in cases),"题号不合法")
    args.flags=["-model-url",args.model_url,"-model",args.model] if args.model_url else []
    args.out.mkdir(mode=0o700,parents=True,exist_ok=False)
    manifest=dict(binary=hashlib.sha256(args.binary.read_bytes()).hexdigest(),
                  dataset=hashlib.sha256(args.cases.read_bytes()).hexdigest(),index=sha(args.index),
                  model=args.model,budget=args.budget,repeat=args.repeat,workers=args.workers)
    (args.out/"manifest.json").write_text(json.dumps(manifest,indent=2))
    rows=[]
    with (args.out/"observations.jsonl").open("x") as log, concurrent.futures.ThreadPoolExecutor(args.workers) as pool:
        for n in range(1,args.repeat+1):
            for record in pool.map(lambda c:attempt(c,n,args),cases):
                rows.append(record)
                log.write(json.dumps(record,ensure_ascii=False)+"\n")
                log.flush()
    require(manifest["binary"]==hashlib.sha256(args.binary.read_bytes()).hexdigest(),"执行期间构建变化")
    metrics={"total":report(rows)}
    for system in sorted({r["system"] for r in rows}):
        metrics[system]=report([r for r in rows if r["system"]==system])
    (args.out/"score.json").write_text(json.dumps(metrics,indent=2))
    print(metrics["total"])
    return int(any(not r["success"] for r in rows))

if __name__=="__main__":
    raise SystemExit(main())
