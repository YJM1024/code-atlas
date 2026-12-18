# SDK 分析工作流使用与验证

[设计与验收口径](../../docs/智能分析工作流设计.md) · [实测结果](../../docs/changes/CA-SDK-01/README.md) · [工作台联测](../../web/tests/M26.md)

## 本机隔离运行

本机已经安装好 `bin/atlas-sdk`、`.atlas/m27/venv` 和 `.atlas/m27/web` 时，可以直接使用下一段启动命令。新环境先在仓库根目录准备 Python 3.12、Go、Git 和 Node.js 22.18+，确保工作目录和安装来源可信。

```sh
umask 077
mkdir -p bin .atlas/m27
python3.12 -m venv .atlas/m27/venv
.atlas/m27/venv/bin/python -m pip install -r scripts/sdk/requirements.txt
npm ci --prefix web
npm --prefix web run build -- --outDir ../.atlas/m27/web
go build -trimpath -o bin/atlas-sdk ./cmd/atlas
```

由服务端安全注入 `OPENAI_API_KEY`。请勿把密钥写入仓库、任务 JSON、浏览器、截图或命令参数。启动时显式选择 SDK 路径，使用独立数据目录。此入口会产生 API 费用，工作流允许发送问题、授权代码片段和输入条件。仅对获准传给模型的公开仓库启用，所有服务调用者必须处于同一信任边界内。默认不向局域网开放。

```sh
bin/atlas-sdk serve -addr 127.0.0.1:9087 -data .atlas/m27/data \
  -web .atlas/m27/web -sdk \
  -sdk-python "$PWD/.atlas/m27/venv/bin/python" \
  -sdk-worker "$PWD/scripts/sdk/worker.py" \
  -sdk-tools 32 -sdk-task-usd 0.20 -sdk-run-usd 0.40
```

启动后打开[本机工作台](http://127.0.0.1:9087)。在代码环境声明可访问仓库、分支及可选服务目录，创建场景，在事实生产步骤提交问题、入口仓和可选入口线索。需要演示自发现时，只写入口和业务问题，保留授权的其他仓库。工作台显示各仓任务、当前动作、工具次数、费用、失败和重试历史。回执只能证明读过对应位置。逐项查看候选及来源，未核实的事项保持阻断。禁止把未经审核的任务用于生产结论。监控先完成全部检查，再走同一分析流程。

使用现有镜像时，在服务端指定 `ATLAS_MIRRORS`，要求普通 Git 仓或裸仓的 origin 和声明的公开地址匹配。应用先固定提交，按 Git 对象导出受控只读副本。模型 Worker 不接收本机目录、仓库访问凭据或 shell 工具。SDK 和 Tree-sitter 解析器是本机受信任进程，未建立操作系统级多租户隔离。过滤常见敏感路径和字面量不保证能发现全部秘密。

## 运维边界

- 服务端提供 Python 和 Worker 绝对路径，工具上限可选 16、32、64。动态从 16 起，每档有新增读取且未持续重复时可扩展，受配置上限约束。当前单仓最多 80,000 字节工具正文，默认 150 秒，32 次工具时最多 10 轮。64 次时至多 14 轮。新请求前检查费用余额，收到用量后再结算。推理计入输出，未返回的用量不能作免费处理。服务端阈值用于决定是否继续和是否接纳，单次在途请求可能超出预估，不保证上游硬扣费上限。
- 暂停和撤权阻止继续采纳。恢复和重试保留前次运行记录及已知费用；未知用量按预算保守预留。若已有候选存在缺口，检查授权、仓库映射和指定入口，按新尝试重做，保留原发布基线。
- 结构导航先处理受限的约 2 MiB 代码，再按查询补充命中候选，每批最多 512 个文件。查询路径、符号、调用与返回只提供候选位置。跨仓协议匹配、配置与实际部署依然需要核对。`inspect_diff` 仅在工作流提供同一仓的基线时可用。
- 静态模式保留。关闭当前隔离服务，再省略所有 `-sdk` 系列选项启动。切换前先确保没有未结算或进行中的运行。请勿让两个实例同时写同一数据目录。现有工作台与生产数据无须迁移。

## 离线检查与付费试验

```sh
export ATLAS_SDK_TEST_PYTHON="$PWD/.atlas/m27/venv/bin/python"
go test -race -count=1 ./...
go vet ./...
"$ATLAS_SDK_TEST_PYTHON" -B -m unittest discover -s scripts/sdk -v
npm --prefix web test
python3 -B scripts/sdk/verify_export.py docs/changes/CA-SDK-01/r1/runs/rc1/raw
```

Go 默认跳过付费集成测试。获准后使用 `ATLAS_LIVE_SDK_TRIAL=1 go test -count=1 -v ./internal/app -run '^TestLiveSDKCandidate$'`，它创建两个临时示例仓、通过实际 SDK 生成待审核候选。不会勾选、批准或发布。该测试需要费用额度和可访问的 OpenAI API。

真实基准的入口是 `scripts/sdk/trial.py`，仅接受冻结任务摘要及对应镜像。`scripts/sdk/score.py` 用独立的标注文件在三组任务完成后核对回执及匿名判分；仅带 `--grade` 才会请求付费评审。`scripts/sdk/workflow_report.py` 单独复查真实调度。原始任务、标注和调用结果均不随仓库分发。各次重跑用新目录，程序、Worker 或任务摘要变化时禁止沿用旧成绩。演示如下，`T` 为受控输出路径，`F` 为 M21 冻结数据目录，`M` 为公开镜像根目录。`--flow` 指向本机 SpecFlow 时，按本会话 30% 保留线检查新一批任务。

```sh
go build -trimpath -o "$T/trial" ./scripts/sdk/trial
"$ATLAS_SDK_TEST_PYTHON" -B scripts/sdk/trial.py --binary "$T/trial" \
  --tasks "$F/tasks.json" --mirrors "$M" --out "$T/public" \
  --modes text structure --flow "$HOME/.codex/specflow/flow.py"
python3 -B scripts/sdk/score.py --root "$T/public" --tasks "$F/tasks.json" \
  --oracle "$F/oracle.json" --mirrors "$M" --prior .atlas/evaluations/sol-01 \
  --out "$T/public-scores" --grade --flow "$HOME/.codex/specflow/flow.py"
```

留出集用单独的任务和镜像目录，模式为 `structure repeat2 repeat3`。工作流使用公开题、单独目录和 `workflow` 模式。所有模式只对已授权公开仓执行，原始评分严禁进入被测进程。
