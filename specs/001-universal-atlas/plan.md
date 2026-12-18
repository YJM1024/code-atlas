# CA-PRO-01 · 唯一实施计划入口

以 [SDD 设计](../../docs/changes/CA-PRO-01/r1/design.md) 和 [检查清单](../../docs/changes/CA-PRO-01/r1/plan.json) 作为设计与验收细节。Go 负责服务、只读资源、分析调度和持久化；React + TypeScript 负责交互。重用场景历史、权限和审批机制，移除原型领域逻辑。原型局域网站点与开发候选使用独立二进制、前端快照与目录，不迁移或覆盖现有数据。

执行顺序为局域网交付和工具接入，M9 定标准，M10 建试点与盲测，M11–M17 并行开发、集成和逐项复验，M18 同版裁决。独立岗位只接触固定构建与获准的评测材料。试点与引擎有单向依赖，题目不进引擎。用户授权不包含公网、付费推理、代码推送或生产业务批准。

## 宪法检查

采用[项目宪法 v1.1.0](../../.specify/memory/constitution.md)。软件工程与业务事实按[质量规范](../../docs/sdd/QUALITY.md)分开复核。变更前后逐条检查对应验收条件和拒绝路径。未完成的真实评测不得折算为已通过。

| 任务 | 领域规则 | 验收条件 |
| --- | --- | --- |
| T001–T004 | CA-SCOPE、CA-EVAL | LAN、KIT、PROBES |
| T005–T007 | CA-ENV、CA-SCOPE、CA-REPOSITORY、CA-LOOKUP、CA-ANALYZE、CA-DISPATCH | GENERIC、HOSTS、AGENT、LANG、DISPATCH |
| T008 | CA-CHILDREN、CA-REFERENCE、CA-CITATION、CA-EVIDENCE、CA-SOURCE、CA-IMPACT | FACT |
| T009 | CA-OVERVIEW、CA-HISTORY、CA-VERSION、CA-PILOT、CA-BROWSE、CA-TREE、CA-ENTRY、CA-APPROVAL | CLIENT、ENTRY、HISTORY |
| T010–T011 | CA-MONITOR、CA-RECOVERY、CA-SCOPE | MONITOR、OPS |
| T012 | CA-EVAL、CA-APPROVAL | BLIND、LAN 及全部回归 |
