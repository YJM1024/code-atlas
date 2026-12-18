# 运行单仓代码分析 Agent

实验入口属于 [CA-RAA-01](../../docs/changes/CA-RAA-01/README.md)。本机 macOS 或 Linux，Git、Go 1.23+、Python 3.12。下面从仓库根目录执行。仅使用有权发送给模型的公开镜像。命令行宿主负责把已授权仓库映射到本机 Git 目录，且只能让受信任的调用方决定范围、预算、模型、文件路径与二进制。

## 一次分析

```sh
umask 077
mkdir -p .atlas/raa
go build -trimpath -o .atlas/raa/raa ./cmd/raa
python3 -m venv .atlas/raa/venv
.atlas/raa/venv/bin/python -m pip install -r scripts/raa/requirements.txt
```

SDK 需要上述虚拟环境。Go 路径只用 Python 标准库和 Go 二进制。两者均通过宿主环境取得 `OPENAI_API_KEY`。Codex 路径要求安装并登录 Codex CLI，Node 可从 PATH 找到。宿主不会向 Codex 传递 API 密钥。费用和速率限制遵循各自账户。不要把密钥放进请求、命令参数或代码库。

设置 `MIRROR` 为已有公开裸镜像的绝对路径。在 `.atlas/raa/request.json` 放置任务，将示例中的仓库名、完整 Git SHA-1、问题和目录改成实际值。`allow` 为非空的相对路径列表，根目录用点号表示，`deny` 优先。`hints` 只提供入口线索。模型和工具只能看到本任务数据。

```json
{
  "repo": "organization/component",
  "commit": "0123456789abcdef0123456789abcdef01234567",
  "question": "处理请求时，目标不存在会返回什么，是否产生写入？",
  "hints": [],
  "allow": ["."],
  "deny": ["fixtures"],
  "model": "gpt-6.2-sol",
  "effort": "medium",
  "maxTools": 16,
  "maxBytes": 48000,
  "seconds": 150
}
```

```sh
.atlas/raa/venv/bin/python -B scripts/raa/agent.py \
  --engine native --request .atlas/raa/request.json --mirror "$MIRROR" \
  --binary .atlas/raa/raa --out .atlas/raa/result.json --revoked .atlas/raa/stop
```

切换 `--engine sdk` 或 `--engine codex` 时使用新的输出路径。已有文件不会覆盖。运行前停止标记必须不存在。创建该标记可拒绝后续读取及回传结果。正在等待的外部请求仍可能计费。工具从 Git 对象库取固定提交，不检出、执行或修改目标代码。单次最多 7,400 字节正文，原文逐行截断。正文预算不含工具状态头、框架提示及模型自身输出。检索限常用源码和配置后缀，单文件超过 2 MiB、非 UTF-8、二进制或不可用内容跳过。索引单批超过 96 MiB 则停止。路径过滤和掩码不能保证清除所有秘密，私有生产仓尚未获准接入。

结果中的 `report` 包含 `findings`、`external_calls`、`configuration_refs`、`discovered_targets` 和 `unresolved_items`。前三组用 `refs` 引用 `sources` 里的读取回执，每个回执含相对文件、闭区间及内容摘要。以任务原件和 `inputHash` 核定仓库与提交。`events` 是全部工具操作的摘要，`usage` 是各次 API 或 CLI 整轮用量。`status=ok` 仅表示候选结构与引用通过检查，可能只有未决项。失败记录保留 `status` 和可得计量。若无记录则查宿主配置或进程中断，不能视作一次成功运行。

## 同题复现

`FIXTURES` 指向包含冻结的 `public-cases.json` 和 `pilots/index.json` 及 21 个裸镜像的授权目录，仅复用 M10 公开样本。`ROOT` 指向新的私有实验目录，预先将上一步生成的 `raa` 二进制放到该目录。运行之前核对批次权限、API 预算、并发和订阅余量。主批次使用 `--jobs 12`，每套实现同时最多 4 个任务。可以传入 `--flow` 指向当前 SpecFlow 的 `flow.py`，调度器按剩余 30% 保留线停止继续派发。首题可加 `--limit 1` 并在检查后续跑。`--grade` 仅用于同意发送公开标注与匿名结果的单独评分，省略则只做本地检查。以下包含付费操作。

```sh
PY=.atlas/raa/venv/bin/python
"$PY" -B scripts/raa/prepare.py "$FIXTURES" "$ROOT"
"$PY" -B scripts/raa/bench.py --root "$ROOT" --mirrors "$FIXTURES/pilots" --jobs 12
"$PY" -B scripts/raa/review.py --root "$ROOT" --mirrors "$FIXTURES/pilots" --grade
"$PY" -B scripts/raa/report.py --root "$ROOT" --mirrors "$FIXTURES/pilots" --out "$ROOT/export"
```

只在输入、程序、提示、工具和配置相同且目录中没有中断未记账的任务时续跑。调度器按文件跳过已完成及失败任务。不得并行启动指向同一批次的多个调度器。`report.py` 只读核对任务和标注摘要、回执、匿名评审与分母，输出到空目录。`runs.csv` 每一次尝试一行，`scores.json` 给出分仓、分系统和配对结果。需要本地评分原件才能重新核对语义。离线回归执行 `go test -race ./...`、`go vet ./...` 和 `python3 -B -m unittest discover -s scripts/raa -v`，无需模型账户。

离线复核既有批次可直接运行 `python3 -B scripts/raa/verify_export.py docs/changes/CA-RAA-01/r1/runs/sol-01/raw`。用原件重建本批次时给 `report.py` 追加 `--decisions docs/changes/CA-RAA-01/r1/runs/sol-01/raw/adjudications.json`，每项复核必须匹配原始评分摘要和原标签。新实验从初评开始，不能直接套用这些修正。
