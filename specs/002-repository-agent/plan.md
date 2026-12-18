# 单仓 Agent 选型计划
## 总览
复用[单仓分析设计](../../docs/单仓代码分析Agent设计.md)与[SDD检查矩阵](../../docs/changes/CA-RAA-01/r1/plan.json)，同一任务一份计划。
## 技术上下文
Go 提供宿主与原生引擎，Codex CLI 进程及 Python Agents SDK 使用同一工具语义。公开版本按 Git SHA 固定，隔离运行。
## 宪法检查
US1 对应 CA-EVAL、CA-ENV，US2 对应 CA-ANALYZE、CA-DISPATCH、CA-SCOPE、CA-SOURCE，US3 对应 CA-PILOT、CA-EVIDENCE、CA-APPROVAL。禁用仓库指令、执行、隐藏答案、私自切仓和发布。M18 证据不变。
## 项目结构
cmd/raa 与 internal/raa 保存隔离分析实现，scripts/raa 管理外部引擎、评测和冻结记录，docs/changes/CA-RAA-01 保存验收摘要。
## 复杂度
三种实现只共享边界和工具。保留额外的 Python Worker 以验证 SDK，选型后再决定生产依赖。
