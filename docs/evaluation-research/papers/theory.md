# 方法研究证据索引

证据深度按本次实际核读范围标注。**正文**指打开论文全文并核读下列方法、图表或段落，未复现实验。**摘要**只用作者或出版机构公开说明。**节选**仅核到指明的正文片段。年份取所列会议、期刊或预印本版本。同一研究的不同发布形式只计一次。每条把原研究结果和本地建议分开，外部效应量不作本项目的目标值。

## 一、度量目的与组织决策

**TL01** Basili、Caldiera、Rombach，[The Goal Question Metric Approach](https://www.cs.umd.edu/~mvz/handouts/gqm.pdf)，1994，方法手册章。**正文**，图 1–3。作者用维护期变更请求周转时间演示怎样由经理视角分解到均值、离散和超限比例。案例给出拆分方法，未检验具体企业收益。迁移时把使用者与发布负责人的问题分写，同一事件可回答两个问题。

**TL02** Basili 等，[GQM+Strategies: A Comprehensive Methodology for Aligning Business Strategies with Software Measurement](https://arxiv.org/abs/1402.0292)，MetriKon 2007。**摘要**，方法动机与示例。把软件测量目标接到上层组织目标。作者用示例介绍方法，不能用来估计投资回报。迁移时要求每个性能指标对应一个上层决定。

**TL03** Basili 等，[Linking Software Development and Business Strategy Through Measurement](https://arxiv.org/pdf/1311.6224)，Computer 2010。**正文**，图 1、3、4 对应的 ABC 示例。盈利目标、发布频率与新功能数量之间依赖“新增能力能改善满意度”等假设。解释规则会根据下级结果回查策略。文中百分比属于示例。迁移时预写“协议候选增加、已证关系不变”时停止扩大派工。

**TL04** Münch 等，[The Effects of GQM+Strategies on Organizational Alignment](https://arxiv.org/abs/1311.6221)，MetriKon 2013。**摘要**，跨国专用设备研发组织案例。作者报告目标澄清与整合方面的改善。单组织案例难排除管理环境变化。迁移时先调查不同责任人是否对同一指标采取相同动作，不把会议共识折算成产品质量。

**TL05** Rodden、Hutchinson、Fu，[Measuring the User Experience on a Large Scale: User-Centered Metrics for Web Applications](https://research.google/pubs/measuring-the-user-experience-on-a-large-scale-user-centered-metrics-for-web-applications/)，CHI 2010。**节选**，[正文 HEART 分类段](https://research.google.com/pubs/archive/36299.pdf#page=3)及机构摘要。将体验目标映射到信号和度量，讨论活跃量混淆新老访客、点击增加可能源自困惑。网页行为不等于企业低频决策。迁移时用“准确找到反证并决定暂缓”检验任务成功。

## 二、研发工作与人的判断

**TL06** Forsgren 等，[The SPACE of Developer Productivity](https://www.microsoft.com/en-us/research/publication/the-space-of-developer-productivity-theres-more-to-it-than-you-think/)，ACM Queue 2021。**摘要**。提出多维理解开发者生产力，反对用活动量概括贡献。概念框架没有给出本项目五维权重。迁移时联合观测协作阻塞、负担和质量结果。

**TL07** Forsgren 等，[DevEx in Action: A Study of Its Tangible Impacts](https://www.microsoft.com/en-us/research/publication/devex-in-action-a-study-of-its-tangible-impacts/)，ACM Queue，机构页标 2024 年 1 月。**摘要**，研究缘起。论文讨论如何向业务方解释开发体验投入的价值。公开条目不足以核验效应大小。迁移时将感知反馈速度与实际等待分列，拒绝用单项问卷推断工时收益。

**TL08** Houck 等，[The SPACE of AI: Real-World Lessons on AI’s Impact on Developers](https://www.microsoft.com/en-us/research/publication/the-space-of-ai-real-world-lessons-on-ais-impact-on-developers/)，2025。**摘要**，样本与方法。超过 500 名开发者的问卷结合定性材料，研究 AI 使用感受。感知与计时可朝不同方向变化。迁移时保留调查回收率、任务类型和复核修订记录。

**TL09** Peng 等，[The Impact of AI on Developer Productivity: Evidence from GitHub Copilot](https://arxiv.org/pdf/2302.06590)，2023，预印本 v1。**正文**，第 3–6 页实验设计、图 6 对应结果段。95 位招募者参与的单一编码任务中，完成者处理组平均 71.17 分钟，对照 160.89 分钟，报告相对缩短 55.8%。时间比较以完成为条件，成功率另报。迁移时同时给全体完成率和完成者用时，避免把删失后的差异解释为全部任务节省。

**TL10** Becker 等，[Measuring the Impact of Early-2025 AI on Experienced Open-Source Developer Productivity](https://arxiv.org/pdf/2507.09089)，2025，预印本 v2。**正文**，图 1、附录表 4–5、E.3。16 位熟悉项目的开发者、246 个任务，按任务分配是否允许使用工具，研究估计耗时增加 19%。作者检查预估难度平衡，并披露早期区组分配与后续方案。时点、任务和开发者经验限制外推。与 TL09 一起提示按熟悉度和任务拆层，不能将两篇的百分数做简单平均。

## 三、数据集和判分可信度

**TL11** Gebru 等，[Datasheets for Datasets](https://arxiv.org/pdf/1803.09010)，2021，v8。**正文**，第 3 节，尤其 §3.7 及文末示例。说明维护主体、勘误、更新和旧版可得性应有记录。例中旧版差异可散见新版 README，文档并不保证可重建。迁移时单独保留样本、标注、裁决和分组版本。

**TL12** Mitchell 等，[Model Cards for Model Reporting](https://arxiv.org/pdf/1810.03993)，FAT* 2019。**正文**，图 1、§4.7、图 2–3。卡片把预期用途、评价数据和分组分析放在一起，两份示例展示如何报告局限。模型级材料缺少运行时权限与工具差异。迁移时把候选扩大到构建、策略、预算和输入清单的组合。

**TL13** Dehghani 等，[The Benchmark Lottery](https://arxiv.org/pdf/2107.07002)，2021，v1。**正文**，§3.1.3 表 1、附录 E 表 3。Long Range Arena 在总榜、单任务和去掉某任务后的前三名会变化，表中总榜首位 B，在仅文本任务变为 L。任务选择影响排行，不能据此说所有榜单都不可靠。迁移时报告去掉一个系统后的差值范围。

**TL14** Lee 等，[Deduplicating Training Data Makes Language Models Better](https://arxiv.org/pdf/2107.06499)，2022，v2。**正文**，表 2–3、表 7。区分命中样本比例和移除的文本单元比例，近重复文档与完全相同片段的识别对象不同。论文的数据与代码仓谱系不同。迁移时同时检查来源、连续相同片段、模板改写并人工复核疑似对。

**TL15** Kapoor、Narayanan，[Leakage and the Reproducibility Crisis in ML-based Science](https://arxiv.org/pdf/2207.07048)，2022，v1。**正文**，表 1 和分类 L3.1–L3.3。区分时间泄漏、训练测试非独立以及抽样偏差，判断取决于研究所声称的目标分布。本文讨论多领域科学研究。迁移时把“新提交”“同系统新题”“未见系统”分成三种外推声明。

**TL16** Ribeiro 等，[Beyond Accuracy: Behavioral Testing of NLP Models with CheckList](https://arxiv.org/pdf/2005.04118)，ACL 2020。**正文**，图 1 和测试类型段。能力与最小功能、保持不变、定向变化交叉设计。原文的情感例不能直接给出代码语义真值。迁移时做无影响改名与改变边界条件两种变体，各自先验明语义。

**TL17** Zheng 等，[Judging LLM-as-a-Judge with MT-Bench and Chatbot Arena](https://arxiv.org/pdf/2306.05685)，2023，v4。**正文**，表 2、§3.4。表中把换序一致、偏首项、偏次项、输出错误分列，提出交换位置重复判定。偏好判断不验证事实支撑。迁移时双向换位后按原候选身份还原，冲突与格式失败保留并交独立复核。

**TL18** Artstein、Poesio，[Inter-Coder Agreement for Computational Linguistics](https://aclanthology.org/J08-4004.pdf)，2008。**正文**，§3.2 表 7 及前文对标注者边际分布的讨论。常见类别占比和机会一致的建模会影响校正系数。不同系数有不同假设。迁移时先对齐断言粒度，再报告混淆矩阵、原始一致和机会校正结果，另查稀有关键错误。

## 四、统计与实验失真

**TL19** Reimers、Gurevych，[Reporting Score Distributions Makes a Difference](https://aclanthology.org/D17-1035.pdf)，EMNLP 2017。**正文**，图 2、表 1–2。表 1 中两种序列标注系统公布值与多随机种子的中位数排序不同，复跑次数也不同。训练时随机性和服务调用随机性来源不同。迁移时预定重复次数，保留每题分布及失败，不采最好一轮。

**TL20** Dror 等，[The Hitchhiker’s Guide to Testing Statistical Significance in Natural Language Processing](https://aclanthology.org/P18-1128.pdf)，ACL 2018。**正文**，第 5 页 McNemar 段及表 2–3。说明配对二分类列联表的零假设，并调查领域内统计检验使用情况。常用程度不能证明适合本项目。迁移时先区分二元通过、事实总量和成本，再指定配对及聚类单位。

**TL21** Koehn，[Statistical Significance Tests for Machine Translation Evaluation](https://aclanthology.org/W04-3250.pdf)，EMNLP 2004。**正文**，第 3 页分块实验。把三万句分成一百个各含三百个连续句子的块观察分数差异。语料级指标依赖测试集的构成，句子层级不能照搬成源代码事实层级。迁移时以独立系统为单位成对重抽，并在每次抽样内重算比率。

**TL22** Dmitriev 等，[A Dirty Dozen: Twelve Common Metric Interpretation Pitfalls in Online Controlled Experiments](https://www.microsoft.com/en-us/research/wp-content/uploads/2020/08/2017-08-KDDMetricInterpretationPitfalls.pdf)，KDD 2017。**正文**，第 3–4 页页面加载时间和模块点击率案例。作者描述人均点击率下降约四成时，点击和曝光两项都增长，曝光增长更快。产品事件变化与用户价值需要再辨。迁移时把成功数、发起数和失败数与比例一起出示。

**TL23** Fabijan 等，[Diagnosing Sample Ratio Mismatch in Online Controlled Experiments](https://www.microsoft.com/en-us/research/publication/diagnosing-sample-ratio-mismatch-in-online-controlled-experiments-a-taxonomy-and-rules-of-thumb-for-practitioners/)，KDD 2019。**摘要**及[作者团队的诊断说明](https://www.microsoft.com/en-us/research/articles/diagnosing-sample-ratio-mismatch-in-a-b-testing/)。分配比例异常可提示实验链条的数据问题。偏差检验本身不能识别具体原因。迁移时按随机单位在分配、实际曝光、日志入库和纳入分析四处分别对账。

**TL24** Cameron、Miller，[A Practitioner’s Guide to Cluster-Robust Inference](https://cameron.econ.ucdavis.edu/research/Cameron_Miller_JHR_2014_July_09.pdf)，2014 年作者稿。**摘要**。讨论组内相关、组间独立、少量聚类及多维聚类时的回归推断。原文围绕回归，并未验证本项目八系统下的区间覆盖率。迁移时把系统数、最大系统权重、去一系统敏感性与区间同报。

## 选读路径与反证

要解释“工具更快是否值得启用”，先读 TL09–TL10 的任务与分母，再用 TL03 写决策条件，用 TL22 检查分母变化。要解释“盲测高分为何还不能发布”，先沿 TL11、TL14、TL15 追题目来源，再用 TL17–TL18 检查裁决，最后用 TL13、TL19–TL24 排查选择与依赖。两条路径都必须回到同一个候选和对应原始观察。
