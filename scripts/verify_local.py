"""Exercise the shipped CLI against a disposable local workspace and synthetic, isolated Git commits."""
import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]


def require(ok, note):
    if not ok:
        raise AssertionError(note)


class Workspace:
    def __init__(self, binary, root):
        self.binary = str(Path(binary).resolve())
        self.data = root / "data"

    @contextlib.contextmanager
    def serve(self, extra=()):
        server = subprocess.Popen([self.binary, "serve", "-addr", "127.0.0.1:0",
                                   "-data", self.data, *extra], cwd=ROOT, stderr=subprocess.PIPE, text=True)
        try:
            line = server.stderr.readline()
            require(line.startswith("代码图谱 http://127.0.0.1:"), line)
            self.url = line.split()[1]
            yield self
        finally:
            server.terminate()
            server.wait(timeout=20)

    def cli(self, op, fields=None, *, owner=False, fail=False, flags=()):
        args = [self.binary, op, "-url", self.url, *flags]
        if owner:
            args += ["-token-file", self.data / "owner.key"]
        if fields is not None:
            args += ["-json", "-"]
        out = subprocess.run(args, input=json.dumps(fields), text=True, capture_output=True, timeout=250)
        if fail:
            require(out.returncode != 0, f"{op} 应拒绝请求")
            return out.stderr
        require(out.returncode == 0, f"{op} {out.stderr}")
        return json.loads(out.stdout)

    def read(self):
        headers = {"X-Atlas-Client": "web"}
        if os.getenv("ATLAS_TOKEN"):
            headers["Authorization"] = "Bearer " + os.environ["ATLAS_TOKEN"]
        req = urllib.request.Request(self.url + "/api/state", headers=headers)
        with urllib.request.urlopen(req, timeout=15) as response:
            return json.load(response)

    def scenario(self):
        return next(s for s in self.read()["scenarios"] if s["id"] == self.sid)

    def payload(self, **fields):
        return dict(scenario=self.sid, revision=self.scenario()["revision"],
                    requestId=uuid.uuid4().hex, **fields)

    def do(self, op, **fields):
        return self.cli(op, self.payload(**fields))

    def produce(self):
        while self.scenario()["stage"] < 4:
            self.do("advance")
        request = self.payload()
        job = self.cli("run", request)
        second = self.cli("run", request)
        require(second["id"] == job["id"] and second["replay"], "生产发生重复副作用")
        try:
            self.cli("wait", flags=["-scenario", self.sid])
        except AssertionError as err:
            raise AssertionError(self.scenario()["run"]["message"]) from err
        scene = self.scenario()
        require(scene["stage"] == 6, scene.get("run"))
        return scene["facts"][-1]


def fixture(root):
    env = dict(id="lab", name="临时集成", repos=[])
    for name in ("edge", "core"):
        repo = root / "github.com" / "local" / name
        repo.mkdir(parents=True)
        url = "https://github.com/local/" + name
        def git(*args):
            return subprocess.check_output(["git", "-C", repo, "-c", "user.name=Test", "-c",
                "user.email=test@example.invalid", "-c", "commit.gpgSign=false",
                "-c", "core.hooksPath=/dev/null", *args], text=True).strip()
        git("init", "-q", "-b", "main")
        git("remote", "add", "origin", url)
        (repo / "routes.py").write_bytes((ROOT / "internal/analysis/testdata/routes.py").read_bytes())
        git("add", "routes.py")
        git("commit", "-qm", "isolated fixture")
        env["repos"].append(dict(id="local/"+name, url=url, ref=git("rev-parse", "HEAD")))
    return env


def run(w, output=None, extra=()):
    root = w.data.parent / "repos"
    os.environ.update(ATLAS_MIRRORS=str(root), ATLAS_INPUTS="", ATLAS_TOKEN=uuid.uuid4().hex)
    env = fixture(root)
    with w.serve(extra):
        require(w.cli("health")["format"] == 2, "数据版本不符")
        w.cli("environment", {"env": env})
        d = dict(question="inspect_sample 遇到负数和正数时分别怎么处理？", hints=["inspect_sample"],
                 group="检查/分支", entry="local/edge", maxTasks=16)
        if not extra:
            d["questions"] = [dict(id="inc", question="normalize 如何转换输入？", hints=["normalize"],
                                   group="检查/转换", entry="local/core")]
        w.sid = w.cli("create", dict(name="隔离验证", envId="lab", design=d))["id"]
        if extra:
            f = w.produce()
            r = f["result"]
            print(r["summary"],r.get("unknowns"),r["metrics"])
            require(r["metrics"]["tokens"] and r.get("reviewRequired") and f.get("reviewItems"), "未使用模型")
            if output:
                output.mkdir(mode=0o700, parents=True, exist_ok=False)
                (output/"draft.json").write_text(json.dumps(f,ensure_ascii=False))
            return
        require(w.scenario()["stage"] == 1, "网页无法读取 CLI 场景")
        w.do("advance")
        d["question"] += " preview-only"
        p = w.do("preview", design=d)
        require(len(p["previews"])==2 and "preview-only" not in (w.data/"state.json").read_text(), "试点失败")
        f = w.produce()
        require(not f["issues"] and len(f["conclusions"])==2, f["issues"])
        require("422" in str(f["result"]["sources"]), "异常路径缺失")
        def export(fact):
            return ["-scenario", w.sid, "-fact", fact["id"]]
        require(w.cli("export",flags=export(f))==f, "导出不一致")
        approval = w.payload(digest=f["digest"])
        require("负责人" in w.cli("approve", approval, fail=True), "普通身份可代签")
        w.cli("approve", {**approval, "digest": "stale"}, owner=True, fail=True)
        w.cli("approve", approval, owner=True)
        w.do("comment", fact=f["id"], target="conclusion:C1", text="固定首次版本")
        r = w.do("check")
        w.cli("wait", flags=["-check", r["id"]])
        require(w.read()["checks"][-1]["status"] == "unchanged", "同输入不应重新分析")
    with w.serve():
        require(w.cli("approve", approval, owner=True)["replay"], "重启丢失幂等记录")
        require(w.scenario()["published"] == [f["id"]], "重复发布")
        w.do("change", reason="另一个入口")
        d = w.scenario()["design"]
        d["entry"] = "local/core"
        w.do("advance", design=d)
        second = w.produce()
        require(not second["issues"] and w.scenario()["baseline"]==f["id"], "基线提前变更")
        w.do("rollback",stage=2,reason="核实前一版")
        w.cli("approve",w.payload(digest=second["digest"]),owner=True,fail=True)
        d["entry"] = "local/edge"
        w.do("advance",design=d)
        third = w.produce()
        require(not third["issues"],third["issues"])
        w.cli("approve", w.payload(digest=third["digest"]), owner=True)
        sc = w.scenario()
        require(sc["comments"][0]["fact"] == f["id"] and len(sc["published"]) == 2, "历史漂移")
        w.cli("deny", {"target": "local/edge"}, owner=True)
        require(not w.scenario()["facts"][0]["result"]["sources"], "旧结果越权")
        w.cli("export",flags=export(f),fail=True)
        r = w.do("check")
        w.cli("wait", flags=["-check", r["id"]], fail=True)
        require(w.read()["checks"][-1]["status"] == "failed" and not w.read()["checks"][-1].get("run"),
                "检查失权仍创建分析")
        w.cli("allow", {"target": "local/edge"}, owner=True)
        require(w.scenario()["facts"][0]["digest"] == f["digest"], "原始候选改变")
        if output:
            output.mkdir(mode=0o700,parents=True,exist_ok=False)
            (output/"reports.json").write_text(json.dumps([f,second,third],ensure_ascii=False))
        print("通过 · 双问题及导出、临时试点、幂等、退回、人工密钥模拟、重启、失权、监控")


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("binary", help="已构建的 atlas 可执行文件")
    args.add_argument("--evaluation", type=Path, help="独立的新增私有目录，保存正式选区观测")
    args.add_argument("--model-url")
    args.add_argument("--model")
    config = args.parse_args()
    print("artifact", hashlib.sha256(Path(config.binary).read_bytes()).hexdigest())
    with tempfile.TemporaryDirectory(prefix="code-atlas-") as directory:
        run(Workspace(config.binary, Path(directory)), config.evaluation, ["-model",config.model,"-model-url",config.model_url] if config.model_url else [])
