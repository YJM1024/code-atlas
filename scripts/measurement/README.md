# 离线评测与复验

项目规则见 [V2 协议](../../docs/metrics/V2.md)，历史系列的计算器与来源保留在项目层。全部命令从仓库根目录执行，使用 Python 标准库。Go 回放器只接受已授权本地镜像。不得给回放器配置模型或传入评分标签。

## 仅使用公开交付物

```sh
python3 -B scripts/measurement/history.py --check
python3 -B scripts/measurement/summary.py docs/changes/CA-LOOP-01/r1/runs/rc1/raw --check
python3 -B -m unittest discover -s scripts/measurement
python3 -B docs/sdd/verify.py --measurement-run rc1
```

history.py 复算 4 期，M18 缺独立观察文件时退回公开聚合复核。summary.py 只重新计算 40 题的脱敏分组和决策视图。源文件、运行或证据被替换后 verify.py 拒绝复用旧裁决。门禁只承认已认证的独立授权，命令本身没有批准能力。增加 --require-release 检查本轮未满足的生产门禁。

## 持有冻结私有输入时

受控目录需要 questions.json、repos.json、freeze.json、按组保存的作答与两份复核、逐题 logs 和本轮的本地构建。题目清单中的仓池已预先固定。离线回放器按窗口复查引文摘要，仅读它收到了哪部分原文。没有给它外部答案、评分人意见或指定对端。下列命令对这次本机实验复验。导出另用新目录，保留正式包只读。

```sh
d=.atlas/evaluations/loop-01
python3 -B scripts/measurement/offline.py "$d" "$ATLAS_MIRRORS" before index3 sched4 r4 --check
python3 -B scripts/measurement/export.py "$d" r4 sched4 "$d/recount" --index index3
python3 -B scripts/measurement/independent.py
python3 -B scripts/measurement/probes.py
```

新回合使用新构建名。用 go build -trimpath -buildvcs=false 编译 scripts/intel/replay，传给 offline.py 时去掉 --check 可创建不可覆盖的分窗运行。timing.py 仅用于已完成的精确引文配对，按题成对并行，重复运行不增加分母。原始回放保留本地。交付时将本次独立与既有探针的通过输出合并到 probes.log，运行 `controls.py 日志 输出文件 回放构建` 后再重算。

## 证据与权限

benchmark.py 按业务家族隔离，按清单补回未观察项，严格核对题目、尝试、构建、引文和两票。分歧保存为未决或追加第三方仲裁。已曝光题只能作后续回归。ledger.py 将事件追加到本地 SQLite。trace 逐级回查，授权回调必须为真，恢复时校验链和外部冻结的 head。账本本身不负责账户鉴权或审批签发。

run 的 price 固定价版。job 的 requests 列出成功和失败请求，charge 按执行和请求去重，逐笔核对归属、状态、微额与价版。有缺失返回未知。离线回放没有线上计费，不能计算单个可信解答的价格。gates.py 的 assess 按阶段顺序重建当前有效证据，任一失败使其后继失效。全部工程门通过仍须检查独立生产观测和两份不同授权。
