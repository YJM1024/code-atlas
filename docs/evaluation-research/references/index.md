# 资料索引与证据分级

查阅截止为 2026-12-18。研究时主会话仍在更新本地工作区。补查至 M36 RC1 的[本地候选评测报告](../../changes/CA-INTEL-01/README.md)，配对重算只用该版 before 与 rc1。引用项目现状时以文件摘要及运行 ID 为界，分支 HEAD 无法代表未提交文件。当前版本不包含受控样本原件、模型通信或外部源码副本。

## 从对象编号回到原文

|资料|分册与编号|计数与核读范围|
|---|---|---|
|标准、框架及实践指南|[TF01–27](../frameworks/theory.md) · [SF01–13](../frameworks/systems.md)|40 个用途条目。TF20 与 SF11 同引 SRE Workbook，TF23 与 SF02 同引 PROV-DM，按上述对象合并为 38 项|
|论文和方法文献|[TL01–24](../papers/theory.md) · [CL01–30](../papers/code.md) · [AL01–39](../papers/agents.md) · [SL01–11](../papers/systems.md)|104 项，包括方法手册章和预印本。逐篇定位方法或图表 16+25+17+7=65 项。其余为摘要、引言或指定片段，不以全文核读计|
|工具与开放实现|[TP01–08](../projects/theory.md) · [CP01–18](../projects/code.md) · [AP01–20](../projects/agents.md) · [SP01–11](../projects/systems.md)|57 条选型记录，其中 3+6+7+5=21 项有版本定位与实现走读。TP07 的接口与 SP03 的 Python SDK 同属 OpenTelemetry，按生态合并为 56 组|
|数据集与基准|[CB01–25](../benchmarks/code.md) · [AB01–29](../benchmarks/agents.md) · [SB01–08](../benchmarks/systems.md)|62 组任务协议，含同一套件不同任务、派生集和重叠语料。不同题集的题数不可直接相加|
|研究指标|[T01–60](../metrics/theory.md) · [C01–54](../metrics/code.md) · [A01–54](../metrics/agents.md) · [S01–32](../metrics/systems.md)|200 张可查的应用卡，按测量对象编排。T45 与 A42 共用 Cohen κ，T11、C54、A25 从不同场景看可信任务。合并时优先复用现有编号|

正文首次提出知识主张时就近引用发布方、论文或实现。分册中的“正文”、A、甲和 SL01–07 表示核对过论文正文中的指定方法或图表，未声称逐字读完整篇。B、乙、摘要和节选只支持对应的概念或数据。走读使用固定发布标签、提交或文件摘要。滚动页面与默认分支可能变化，复核时以所标版本和文中定位为准。

## 如何复核容易引起误解的主张

|问题|从哪里开始|交叉核对|
|---|---|---|
|相交区间为何不能作为语义正确|[M18 决定](../../changes/CA-PRO-01/r1/runs/rc3/decision.json)和[领域质量规则](../../sdd/QUALITY.md)|[ALCE、FEVER](../papers/agents.md)与[订单反例](../domains/17.md)|
|M21 为什么同一答案两种分数|[三种执行框架的评测约定](../../changes/CA-RAA-01/评测约定.md)和[M27 复核说明](../../changes/CA-SDK-01/README.md)|[摘要及复算](../quality/replay.json)，按 recordHash 确认同一执行|
|端到端情况如何|[M27 真实调度](../atlas/history.md)和[M36 固定替身](../atlas/replay.md)|两个证据等级分开，输入环境不同，只在同一实验内部做差|
|新设计是否已纳入项目|[V1.0](../../metrics/README.md)、[绑定](../../changes/CA-INTEL-01/r1/metrics.json)、[引擎设计](../../代码智能分析引擎设计.md)|[适配建议](../atlas/review.md)属于调研意见。七例观察与输入摘要见[版本记录](../quality/observation.json)|
|规则由谁决定|[项目宪法](../../../.specify/memory/constitution.md)、[SDD 主规范](../../../sdd/STANDARD.md)、[当前工作流](../../智能分析工作流设计.md)|[开发交接](../../../HANDOFF.md)及[需求演变](../../需求演变与设计决策.md)明确审批、监控与回退边界|

## 检索范围和保留意见

按“问题—术语—基准—评分实现—反例”追踪，优先查标准发布机构、原论文、维护方仓库与测试。代码分析专题复用[原调研索引](../../research/README.md)的检索线索，重心转到真值、评分器与误差。覆盖中文项目语境及英文一手文献，未做全学科、全语种系统综述，不能据此估计市场份额或论文发表趋势。

产品效果、作者实验、静态实现和本地历史计数分别描述。遇到汇总与分项不一致时保留版本及口径，例如 [WebQueryTest 与 CodeNet](../benchmarks/code.md)、[FOLIO](../benchmarks/agents.md)。未确认的数据许可标作未知，暂不建议搬入任何评测分发包。ISO 等标准只使用可公开核对的目录、摘要或预览，不作付费条款解读和符合性声明。对外链校验区分出处内容核读与 URL 结构检查，未声称所有第三方链接未来都可访问。

离线阅读器内的章节链接指向同一文件。带 ◇ 的链接供原工作区查验，外部资料需联网。只有本研究的 Markdown 正文、导航、搜索和交互算例承诺单文件离线可读。
