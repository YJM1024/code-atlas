# 数据与不变量
- Metric.code 唯一，Metric.kind 决定单位、分母和来源。
- Snapshot.scope 由授权、根、版本和解析策略限定，Snapshot.removed 只有可比才有效。
- Evidence.refs 锁定文件版本及区间，独验对照原文。Claim.relation 需要双端和消费。
- Case.id 与修订、家族和分区冻结。Attempt.id 绑定 Case.id、构建和调度配置。无 Attempt 仍计入清单。
- Event.id 追加去重，关联运行、场景版本、仓任务和审批；成本按请求键去重。Review.version 独立于执行及实体版本。
- Gate.stage 依赖全部前序结果，返工产生新轮，旧轮只可查。
