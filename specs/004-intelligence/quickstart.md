# M36 · 离线生成与复验

以下命令均在仓库根目录执行。复验不用模型服务、网络和服务令牌。Go 工具链、Web 依赖与历史 SDK 测试环境需已在本机就绪。不要启用在线试验开关。

## 独立生成

```sh
unset OPENAI_API_KEY ATLAS_LIVE_SDK_TRIAL ATLAS_NETWORK_TEST
export GOPROXY=off GIT_ALLOW_PROTOCOL=file
mkdir -p bin
go build -trimpath -o bin/atlas-intel ./cmd/atlas
ATLAS_MIRRORS="$MIRRORS" bin/atlas-intel index < manifest.jsonl
```

`MIRRORS` 指向已准备的本地镜像根目录，目录结构为主机名、组织和仓库。每行一个授权清单。以下例子需替换为实际获准仓的标识、地址及 40 位提交哈希。

```json
{"repo":{"id":"group/service","url":"https://github.com/group/service","commit":"0123456789012345678901234567890123456789"},"allow":["src"],"deny":["src/private"],"hints":["Load"]}
```

由可信操作者提供授权目录，清单不能授予服务端权限。拒绝空授权、浮动提交、镜像来源不符和未知字段。每条重新打开提交、校验授权，处理后释放临时目录。一次进程内可连续输入相同仓的多个快照，复用未改动路径的语法单元。按行返回 [insight](contracts/README.md)。hints 只筛选展示关系，移除后仍能生成索引。进程退出即释放缓存。

工作流执行分析时自动准备这些派生数据。服务和独立命令各自使用进程内缓存。监控先完成变更检查，按既有流程启动分析。在工作台展开「分析依据与待核」，依次查看降级、核对事项和原文。静态导航不签发读取回执，也不能批准结论。

## 常规核验

```sh
R=docs/changes/CA-INTEL-01/r1
python3 -B .specify/scripts/python/check_prerequisites.py --json --require-tasks --include-tasks
python3 -B docs/sdd/verify.py --metrics-plan "$R"
python3 -B -m unittest discover -s docs/metrics
python3 -B -m unittest discover -s sdd
python3 -B -m unittest discover -s scripts/intel
python3 -B scripts/intel/report.py
python3 -B scripts/check_general.py
go test -race -count=1 ./...
go vet ./...
npm --prefix web test
npm --prefix web run build -- --outDir node_modules/.atlas-m36-check
python3 -B sdd/check.py "$R" --run rc1
```

开发机可令 `ATLAS_SDK_TEST_PYTHON` 指向已装依赖的隔离解释器，再用它执行 `-B -m unittest discover -s scripts/sdk`。Web 复核在 web 目录执行 `ATLAS_WEB_DIST=node_modules/.atlas-m36-check ATLAS_ARTIFACTS="$OUT" node tests/insight-browser.mjs`，OUT 取新的绝对目录。本地 Chrome 和 Playwright 只模拟操作，脚本不请求实际站点。

## 从本机受控材料重放

公开脱敏表可按上节复算。逐行回验还需要未纳入 Git 的 SDK 公开题冻结输入及回执、原固定镜像、子智能体观察、改造前源码快照。缺一项即报告未测。已归档的 .atlas/evaluations/intel-rc1 保留上述本轮材料及两版回放器。逻辑上分为两步，运行器不读取判分标注，评分器事后才读取。不要用带真实密钥的进程运行。

```sh
set -e
unset OPENAI_API_KEY ATLAS_LIVE_SDK_TRIAL
export GOPROXY=off GIT_ALLOW_PROTOCOL=file
umask 077
D="$PWD/.atlas/evaluations/sdk-rc1"
A="$PWD/.atlas/evaluations/intel-rc1"
T=$(mktemp -d)
(cd "$A/before" && go build -trimpath -buildvcs=false -o "$T/before-replay" ./scripts/intel/replay)
go build -trimpath -o "$T/rc1-replay" ./scripts/intel/replay
for k in before rc1
do
  python3 -B scripts/intel/replay.py --binary "$T/$k-replay" --data "$D" --mirrors "$MIRRORS" --out "$T/$k-output"
  python3 -B scripts/sdk/workflow_report.py --root "$T/$k-output" --tasks "$D/public-inputs/tasks.json" --oracle "$D/public-inputs/oracle.json" --mirrors "$MIRRORS" --out "$T/$k-scores"
done
cp -R "$A/judge" "$T/judge"
cp "$A/cross.json" "$T/cross.json"
python3 -B scripts/intel/report.py --export "$T" --out "$T/share"
```

两轮历史任务的时间和摘要可不同。对比任务、状态、命中、分母、对端、补查与阻断。中间评分表测算费用只复用旧账以模拟调度上限，禁止把它当成本轮支出。`sample.csv` 复核已冻结的子智能体观察与交叉判分，不重新生成答案。复跑不得覆盖已有 runs/rc1。

## 恢复

停用当前构建并恢复上一版后端及配套静态资源。进程退出清空派生缓存，未引入持久化索引迁移。对新产生的待核记录保留快照及审核限制，旧程序若无法识别阻断信息，限只读，不从旧程序审批新记录。
