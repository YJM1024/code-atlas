# Implementation Plan · 005 持续评测
## Summary
[设计](../../docs/持续评测与工程闭环设计.md)与[规格](spec.md)冻结八个阶段。P0 保全原件，P1 冻结公式，P2–4 修复宿主，P5–6 接入评测，P7 对同一构建复验。只读采集与反例准备可并行。
## Technical Context
Go 标准库和原有仓库访问层，Python 3 离线评测，React + TypeScript 复核。原始材料限本地 .atlas，公开只留脱敏汇总。固定 8 系统、21 仓、40 题、131 项，两种窗口各一次配对，最多 3 次派工，每仓 32 观察和 80000 字节。无联网或收费。
## Constitution Check
试点无特例，引用可回溯，快照隔离，历史追加，单线打回，授权重检，候选与批准相互独立。初审及设计复核均未要求豁免。独验未完成只准观察。
## Project Structure
### Documentation
本目录记录决策、对象、契约和运行方法。docs/changes/CA-LOOP-01/r1 冻结 SDD。
### Source Code
internal/{intel,semantic,analysis,raa} 负责分析。docs/metrics、scripts/measurement 与 docs/sdd 负责口径、离线运行及工程门禁。web/src 保留产品复核。详细顺序见 tasks.md。
## Complexity Tracking
旧协议只读，新口径单独重算。失败保留原观察，修复后新建运行，不追加费用。
