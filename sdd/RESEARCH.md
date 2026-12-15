# 选型依据与适用边界 · 1.0

要解决的工程问题是长期规格失真、改动漏掉消费者、测试清单漏项、不同版本的证据混用，以及维护成本失控。选型先问每种机制能拦住哪类错误，再问维护它需要几份原件。公开标准仅参考公开范围，未对任何标准作符合性认证。

## 四个候选

| 候选与版本 | 在同一项“修改接口边界并保留旧客户端”变更中能提供什么 | 采用与取舍 |
| --- | --- | --- |
| 公开实践综合方案 | 用契约、示例、消费者验证和溯源建立独立评价依据 | 采用可反证示例、接口兼容与证据身份。单独拼装全部流程成本较高 |
| 帝国法典 SDD 1.1 | 从长期承诺到差异、派工和独立验收，能追问为何没验证旧客户端 | 采用三种记录、七道门禁、反例与失效重验。剥离特定产品的组织编制、环境与数值门槛 |
| 墨线 V3 3.0.0，修订 e108557 | 通过稳定功能点在多个专业视图回写接口及关联变更 | 保留跨专业回写，一条语义只维护一处，避免不同视图各存副本 |
| 墨线 Next 0.1.3，修订 78d19e2 | 按需读取角色与原契约，选择登记的消费者检查，核实指定用例执行 | 采用小范围读取和原生工具。补上独立范围清单、版本绑定和裁决，防止清单本身漏项 |

这是机制比较。后三者有历史继承关系，不能当作三份独立实验证据。已有旧版本与 Next 的个别对照也不能推导出 V3 的效果。本版没有承诺固定节省比例。框架可离线使用，无需安装或访问以上任何实现。

## 公开资料到决策的对应关系

| 问题 | 参考与决定 | 检查或重审信号 |
| --- | --- | --- |
| 规格维护多久 | [SDD 方法比较](https://martinfowler.com/articles/exploring-gen-ai/sdd-3-tools.html)、[OpenSpec](https://github.com/Fission-AI/OpenSpec/blob/main/docs/concepts.md)、[Kiro](https://kiro.dev/docs/specs/) 支撑长期条款和变更增量分离 | 发布后 B 仍描述旧行为，检查 G6 与导出视图 |
| 如何查漏 | [需求工程](https://www.iso.org/standard/72089.html)、[NASA 双向追踪](https://swehb.nasa.gov/spaces/7150/pages/16449898/SWE-072%2B-%2BBidirectional%2BTraceability%2BBetween%2BSoftware%2BTest%2BProcedures%2Band%2BSoftware%2BRequirements)、[Spec Kit 分析](https://github.com/github/spec-kit/blob/main/templates/commands/analyze.md) 启发独立建范围，再双向查任务和测试 | 删除消费者任务应出现缺口。整条需求从源头消失仍需人的独立检查 |
| 如何保持模型一致 | [DDD 限界上下文](https://martinfowler.com/bliki/BoundedContext.html)、[C4](https://c4model.com/)、[ADR](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions) 用于边界、视图、选择与重审条件 | 同名字段语义不同，补上下文和转换契约 |
| 行为如何验证 | [BDD](https://cucumber.io/docs/bdd/)、[TDD](https://martinfowler.com/bliki/TestDrivenDevelopment.html)、[状态序列测试](https://hypothesis.readthedocs.io/en/latest/stateful.html) 用于先写观察点、复现失败、验证恢复 | 错误实现也能通过时，补区分反例 |
| 变更如何兼容 | [OpenAPI](https://spec.openapis.org/oas/latest.html)、[Pact](https://docs.pact.io/getting_started/how_pact_works)、[并行变更](https://martinfowler.com/bliki/ParallelChange.html) 支持契约、消费者验证、先扩展再迁移和清理 | 新版自测全绿但旧调用失败，补兼容窗口与退出条件 |
| 用户能否操作 | [WCAG 焦点顺序](https://www.w3.org/WAI/WCAG22/Understanding/focus-order.html)、[Playwright](https://playwright.dev/docs/best-practices) 支持从用户可见行为验证 | 接口成功但控件无法到达，按实际入口拒绝 |
| 质量何时达标 | [生命周期](https://www.iso.org/standard/90219.html)、[质量模型](https://www.iso.org/standard/78176.html)、[测试过程](https://www.iso.org/standard/79428.html) 作为阶段与质量维度的参考 | 只测主流程，漏恢复、安全或运行目标，回 G1 |
| 证据是否可信 | [W3C PROV](https://www.w3.org/TR/prov-dm/)、[SLSA 来源证明](https://slsa.dev/spec/v1.2/build-provenance)、[GitHub 条件任务](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-jobs-with-conditions) 启发输入、候选、主体和实际执行绑定 | 调换输入、仅有绿色总状态、用例跳过均需阻断 |
| 权限与风险 | [NIST SSDF](https://csrc.nist.gov/pubs/sp/800/218/final)、[OWASP ASVS](https://owasp.org/www-project-application-security-verification-standard/) 用于识别信任边界与负向验证 | 换主体仍能访问，或证据泄漏敏感内容 |
| 非确定性如何评测 | [NIST AI RMF](https://www.nist.gov/itl/ai-risk-management-framework/nist-ai-rmf-playbook)、[Agent 评测](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents)、[ALCE](https://aclanthology.org/2023.emnlp-main.398/) 支持区分答案质量、引用支持度与重复稳定性 | 看似正确但依据无关，增加独立标注和对照 |
| 上线后如何衡量 | [SRE 服务目标](https://sre.google/workbook/implementing-slos/)、[DORA](https://dora.dev/guides/dora-metrics-four-keys/) 启发观察实际服务、变化与恢复 | 只有交付速度、没有可靠性或用户结果，重新定义指标 |

一项[开源 PR 观察研究](https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.ESEM.2026.84)主要观察工单等规格材料，不能直接估计具体 SDD 工具的因果效应。[规格驱动测试生成预印本](https://arxiv.org/abs/2608.17177)在特定任务上观察到明确契约的收益。两者适用范围不同。因此把验证能力、漏项、维护时长和实际费用作为试用指标，避免用文档数量评价成效。
