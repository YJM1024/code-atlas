# 本地复验
从根目录执行。仅使用本地依赖和受控样本。
```sh
python3 -B .specify/scripts/python/check_prerequisites.py --json --require-tasks --include-tasks
python3 -B sdd/check.py docs/changes/CA-LOOP-01/r1 --hashes
python3 -B docs/sdd/verify.py --metrics-plan docs/changes/CA-LOOP-01/r1
python3 -B -m unittest discover -s docs/metrics
python3 -B -m unittest discover -s scripts/measurement
GOPROXY=off go test ./...
npm --prefix web run build -- --outDir node_modules/.atlas-loop-01
```
受限原件不随公开报告复制。缺失时只复算可验证项。

## 工程门禁与离线度量

```sh
python3 -B scripts/measurement/probes.py
python3 -B scripts/measurement/independent.py
python3 -B scripts/measurement/history.py --check
python3 -B -m unittest discover -s scripts/intel -p 'test_report*.py'
python3 -B docs/sdd/verify.py --measurement-run rc1
node web/build-measurement.mjs docs/changes/CA-LOOP-01/r1/runs/rc1/raw/view.json .atlas/measurement.html
```

原始回答、仓副本及运行事件保存在受限目录。公开资料可复算脱敏汇总及系统分层，无法据此重建未公开的回答。M18 全量重算可另给 `history.py --m18 观察文件 --check`。加 `--require-release` 运行领域校验时应明确拒绝当前候选。
