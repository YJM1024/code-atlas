# 快照、工具与审核契约

- 输入取自适配层校验过的仓库与固定提交。服务从活动授权计算文件范围，独立命令的输入见[示例](../quickstart.md)。仓内源码不进入对外索引接口。
- `insight.indexes[]` 按仓返回 repo、commit、files、parsed、reused、removed、partial、symbols、edges。parsed 统计新处理单元，含降级，不能充当完整解析数。partial 可与 reused 重叠。removed 相对相同范围的上一份成功快照。
- `relations[]` 返回 repo、file、line、from、to、kind、status 和可选 targetFile、targetLine，行号从 1 起算。结果为有限投影，不得从空列表推断不存在调用。
- `checks[]` 包含 repo、state、code、detail 和可选 evidence。review 需复核，blocked 禁止准出。上层以当前结论下的版本化引用追到来源。旧记录缺字段按未知展示。
- SDK 宿主在同一受控任务中注入图，进程间仅传工具结果。查询双端检查路径与当前授权，按原工具预算计费。只有单独 read 的原文和匹配的提交、行段、回执摘要能支持引证。范围变化、取消、摘要不符和预算超限不返回可发布结果。
- 跨仓契约按方向、方法、路径或版本筛选补查线索。跨仓证据要求两端实际读回。工具不自动确认部署、运行后果或事实。
