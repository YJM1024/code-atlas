# 测量框架选用表

**选用顺序**　先写利益相关者、场景和要做的决定。再选质量特性与风险，明确原始事件和指标算法，最后安排对照、复核、处置与复验。表中“用法”均是本项目的迁移方案。标准只核对发布机构公开摘要或预览，未读取付费条款，也未做符合性审计。年份固定本文采用的版本，动态网页标明采用的章节或快照日期。论文型框架的具体核读位置见[研究文献](../papers/theory.md)。

## 选对象、建度量、组织评价

|编号与一手来源|原框架处理什么|在本项目中可复用的做法|限制或易混点|
|---|---|---|---|
|**TF01** [ISO/IEC 25002:2024](https://www.iso.org/standard/78175.html)|质量模型的构成与使用|以产品、数据、使用情境分列，给每个属性挂上可检验问题。|属性层次本身不规定权重。|
|**TF02** [ISO/IEC 25010:2023](https://www.iso.org/standard/78176.html)|ICT 产品质量模型，九项特性|对分析器、工作台、审批服务分别写质量场景并检查遗漏。|项目 Q01–Q12 是本地分类，不能声称一一对应。|
|**TF03** [ISO/IEC 25019:2023](https://www.iso.org/standard/78177.html)|给定情境中的使用质量，三项特性|分开新用户查阅、专家复核、无对端权限三类任务。|换人群、权限或关键前提要重定使用情境。|
|**TF04** [ISO/IEC 25020:2019](https://www.iso.org/standard/72117.html)|质量测量框架与量的选取|每张指标卡标明信息需求、量的可靠性风险和替代观测。|容易收集的日志可能与需求无关。|
|**TF05** [ISO/IEC 25021:2012](https://www.iso.org/standard/55477.html)|质量度量元素及其说明格式|先存每题应答标记、已证标记、耗时和货币单位，再求比率。|不同实体的计数不能直接相除。|
|**TF06** [ISO/IEC 25022:2016](https://www.iso.org/standard/35746.html)|使用质量的度量|固定任务目标和角色，同时记录完成人数、时间和主观反馈。|旧版度量需对照新版模型重新映射，不能照搬评级线。|
|**TF07** [ISO/IEC 25023:2016](https://www.iso.org/standard/35747.html)|系统与软件产品质量的度量|记录测试条件和观测单位，区分端到端墙钟与阶段计时。|产品相关的可接受值需另定，不从标准推导本地秒数。|
|**TF08** [ISO/IEC 25040:2024](https://www.iso.org/standard/83467.html)|产品、数据和 IT 服务质量评价框架|把评价要求、候选制品、观察与裁决放在不同受控记录中。|评价完成不授予业务发布权限。|
|**TF09** [ISO/IEC 25012:2008](https://www.iso.org/standard/35736.html)|计算机系统中结构化数据的质量模型|分开检查题面元数据、仓库版本、证据对象与裁决记录。|字段齐备仍可能标错条件。|
|**TF10** [ISO/IEC 25024:2015](https://www.iso.org/standard/35749.html)|数据质量测量|以每批适用字段和可核实来源计算完整性、可追溯性。|数据集完整不能推出样本对目标人群有代表性。|
|**TF11** [ISO/IEC 25059:2023](https://www.iso.org/standard/80655.html)|SQuaRE 的 AI 系统特定扩展|在传统软件检查外加模型、提示、执行、证据和人工接管场景。|AI 系统范围广，本文的智能体试验为本地设计。|
|**TF12** [ISO/IEC/IEEE 15939:2017](https://www.iso.org/standard/71197.html)|从信息需要到测量过程的改进与有效性|为每项指标记录谁使用、做什么决定、何时停用。|测得精密仍可能答错管理问题。|
|**TF13** [ISO 9241-11:2018](https://www.iso.org/standard/63500.html)|可用性的概念和情境|指定对象、目标、操作条件与完成标准，联合看有效性、效率、满意度。|概念框架没有替本项目设计测试脚本。|

## 从目标到结果，选择能改变决策的指标

|编号与一手来源|复用方法|限制与触发动作|
|---|---|---|
|**TF14** [GQM，1994 手册章](https://www.cs.umd.edu/~mvz/handouts/gqm.pdf)|从目的、对象、质量议题、视角提出问题，再选可回答问题的量。把同一事件在不同视角下的解释并列。|当指标改善却答不出问题，退回问题层改写。|
|**TF15** [GQM+Strategies，2010 论文版](https://arxiv.org/pdf/1311.6224)|在目标之间写候选策略、情境、假设、解释规则。预先列下级达成而上级未达成时的处理。|策略链只形成待检验假设，需单独对照。|
|**TF16** [North Star Playbook，第 1 章网页，2026-12-18 查阅](https://www.amplitude.com/books/north-star/about-north-star-framework)|以一个体现用户获益的结果和少量可控输入组织讨论，另列不可抵消的风险。|厂商方法，不含本项目获益的证据。定期检验 N0 和正确决策是否同步。|
|**TF17** [HEART 与 Goals–Signals–Metrics，CHI 2010](https://research.google/pubs/measuring-the-user-experience-on-a-large-scale-user-centered-metrics-for-web-applications/)|从满意、参与、采用、留存、任务成功中按目标选维度，再把信号落到事件。|低频审批无需用每日活跃反推价值。|
|**TF18** [SPACE，2021](https://www.microsoft.com/en-us/research/publication/the-space-of-developer-productivity-theres-more-to-it-than-you-think/)|将满意与福祉、绩效、活动、沟通协作、效率与心流并读，解释返工和等待。|团队活动数据不得替代个人贡献评价。|
|**TF19** [DORA，2026-01-05 指南五指标版](https://dora.dev/guides/dora-metrics/)|按服务追踪变更前置时间、部署频率、失败部署恢复时间、变更失败率、部署返工率。|先匹配生产部署与事件，历史 MTTR 不能直接续接。|
|**TF20** [Google SRE Workbook，2018，第 2 章](https://sre.google/workbook/implementing-slos/)|先规定用户可感知的好事件和总事件，再定窗口、目标与错误预算策略。|越权和审批绕过按硬阻断处理，不能预算化。|

## 管理不确定性与证据

|编号与一手来源|复用方法|限制与触发动作|
|---|---|---|
|**TF21** [NIST AI RMF 1.0，2023](https://www.nist.gov/publications/artificial-intelligence-risk-management-framework-ai-rmf-10)|按治理、情境识别、测量和处置管理风险。各风险指定责任人、发现方式与收尾证据。|自愿框架，不代表认证。|
|**TF22** [NIST AI 600-1，2024](https://www.nist.gov/publications/artificial-intelligence-risk-management-framework-generative-artificial-intelligence)|按生成式 AI 使用场景列出无依据的确定表述、误导引用和信息外泄等风险，给出评估与处置。|具体严重度、准出阈值由业务负责人预先确认。|
|**TF23** [W3C PROV-DM，2013-04-30 推荐标准](https://www.w3.org/TR/prov-dm/)|把冻结数据和结果表示为实体，执行及裁决表示为活动，关联责任主体和派生关系。|有来源路径仍须复查语义、授权和版本。|
|**TF24** [Datasheets for Datasets，arXiv 1803.09010](https://arxiv.org/pdf/1803.09010)|数据说明记录动机、组成、采集、处理、用途、分发及维护，标明纠错和退役。|文档不能自行阻止集合穿透，需实际比对。|
|**TF25** [Model Cards，FAT* 2019](https://arxiv.org/pdf/1810.03993)|把预期用途、限制、评测数据、群组结果及不确定性随候选固定，扩展到工具与预算。|模型卡覆盖不了运行时变化，动态发现另记。|
|**TF26** [CheckList，ACL 2020](https://arxiv.org/pdf/2005.04118)|按能力设计最小功能、保持不变和定向变化试验，配对保留原例与变体。|变体是否真保持业务语义须复核。|
|**TF27** [NIST/SEMATECH 手册 §5.3.3.2，网页 2026-12-18 查阅](https://www.itl.nist.gov/div898/handbook/pri/section3/pri332.htm)|按可控干扰因素设区组，在区组内随机化处理顺序。|同一用户记住答案会产生顺序效应，需等价异题或不同组。|

**如何裁剪**　只验证正确解析时，先用 TF02、TF05、TF07 和 TF26。判断专家是否因此少返工，追加 TF03、TF13、TF17 和 TF27。准备在生产启用时，再连接 TF08、TF19–TF23 与独立裁决。保留同一事件 ID，不把同一个失败按框架数量重复扣分。
