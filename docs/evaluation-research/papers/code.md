# 代码理解研究的证据地图

这份定向综述按问题取样，围绕增量更新、绑定、程序依赖、排序、图质量和跨仓必要性追查原文。复用[早期检索线索](../../research/papers/论文与评测综述.md)，按标题和论文标识合并同一工作。A 表示本轮核对 PDF 正文中的具体算法、方法或表，B 表示只核对原文摘要或引言，不据此引用精细实验数字。等级只说明读取深度，不代表是否同行评审。位置按所链 PDF 的页面、章节或表号。两张表中的数值来自原作者，末列与下文的比较为本文判断。未重跑作者实验。

## 程序结构与依赖

| 编号与原文 | 证据位置与原作者做法 | 本文采用的边界 |
|---|---|---|
| **CL01** [Wagner、Graham，Efficient and Flexible Incremental Parsing](https://harmonia.cs.berkeley.edu/papers/twagner-parsing.pdf#page=5) | A，§3 及 PDF 第 27–28 页。保留编辑信息，以平衡序列避免线性长链拖累增量更新 | 单字符改动在扁平列表和深递归结构中成本不同，不能直接替现代解析器担保 |
| **CL02** [Falleri 等，Fine-grained and Accurate Source Code Differencing](https://notes.billmill.org/images/gumtree.pdf#page=4) | A，§3.1–3.2、算法 1–2。自顶向下找同形锚点，再自底向上按已配对后代重叠寻找容器 | 复制后改名使多个候选相似，应把节点身份配对同编辑脚本长度分开评 |
| **CL03** [Allamanis 等，Typilus](https://arxiv.org/pdf/2004.10657#page=8) | A，§6 数据及预测任务。去重后 118,440 个 Python 文件，252,470 个符号有排除 Any 和 None 后的注解，头十类约占一半 | 大类会掩盖项目私有类型。隐去目标注解，并按类型频次报告宏、微结果 |
| **CL04** [Mir 等，ManyTypes4Py](https://arxiv.org/pdf/2104.04706#page=3) | A，表 I、II。以 mypy 依赖筛项目，去重并按文件划分，正文报告 869,825 个类型注解 | 文件隔离仍可能共享包内定义，表 II 的 Types 分栏也不能无条件相加。复核时从发布切分快照数起 |
| **CL05** [Salis 等，PyCG](https://arxiv.org/pdf/2103.00587#page=9) | A，§V、表 I–IV。先求跨过程赋值关系再解析调用。112 个小程序分别判无假阳性、无假阴性 | 两个全图布尔值都不同于按边微平均。真实包需要额外人工核对 |
| **CL06** [Horwitz、Reps、Binkley，Interprocedural Slicing Using Dependence Graphs](https://www.cs.odu.edu/~cmo/classes/old/cs791sp05/readings/HorwitzRepsBinkley90.pdf#page=21) | A，§4、PDF 第 20–22 页。在系统依赖图上分两阶段逆向遍历，借助传递依赖信息约束跨过程进出 | 约束调用上下文不能替代对每个运行谓词求值，外部服务也缺少本地依赖图 |
| **CL07** [Reps、Horwitz、Sagiv，Precise Interprocedural Dataflow Analysis via Graph Reachability](https://www.cs.odu.edu/~cmo/classes/old/cs791sp05/readings/RepsHorwitzSagiv95.pdf#page=6) | A，§3–4。有限事实域、可分配传递函数下，把问题变成可实现路径可达性，表格算法记录路径边和摘要边 | 精确性相对所选抽象。任意复杂的数值关系不能直接套用 IFDS |
| **CL08** [Alon 等，code2seq](https://arxiv.org/pdf/1808.01400) | B，摘要和引言。用 AST 路径集编码代码，解码时选择相关路径 | 方法命名可作结构利用的代理任务，无法判定某个字段来自何处 |
| **CL09** [Guo 等，GraphCodeBERT](https://arxiv.org/pdf/2009.08366#page=2) | B，引言。引入变量值来源关系，设计边预测和变量对齐任务 | 能利用数据流的表示不自动产出可审核的完整数据流图 |

## 检索、知识图谱和仓库任务

| 编号与原文 | 证据位置与原作者做法 | 本文采用的边界 |
|---|---|---|
| **CL10** [Husain 等，CodeSearchNet Challenge](https://arxiv.org/pdf/1909.09436#page=6) | A，Metrics 段、表 4。同一排序器报告已标池 Within 和全库 All 的 NDCG | 两列同时改变候选和未判处理。差值不能直接算相关性损失 |
| **CL11** [Lu 等，CodeXGLUE](https://arxiv.org/pdf/2102.04664#page=5) | A，§3、表 1、5、9。区分程序对分类、同题检索、匿名化搜索和 Web 查询二分类 | 一个总分混合了候选池及标签性质。WebQueryTest 发布规模另核，见[基准表](../benchmarks/code.md) |
| **CL12** [Thakur 等，BEIR](https://arxiv.org/pdf/2104.08663#page=9) | A，表 2、PDF 第 9 页。对 TREC-COVID 漏标候选追加盲标，重新计算 nDCG@10 | 追加标注可能翻转系统次序。不把这一特定任务的增幅迁到代码搜索 |
| **CL13** [Li 等，CoIR](https://arxiv.org/pdf/2407.02883#page=3) | A，图 1、附录 C.1。将十个数据集归为四个主要方向、八项细任务，统一排序度量 | 查询可以是代码、文本或混合输入，需分别报告。合集与其子集不得重复计为独立观察 |
| **CL14** [Huang 等，CoSQA](https://aclanthology.org/2021.acl-long.442.pdf#page=5) | A，PDF 第 5 页任务定义。20,604 个查询与 Python 代码配对，检索用 MRR，是否能回答用准确率 | 二分类高准确率未必能把正确结果排到第一屏 |
| **CL15** [Yao 等，StaQC](https://arxiv.org/pdf/1803.09371#page=8) | A，表 4、§6.3。组合单代码回答、多段中挖出的代码和人工正例，另以 SQL 检索比较训练语料 | 回答被接受不等于内含每个代码块都能独立作答，宜分来源审计 |
| **CL16** [Feng 等，CodeBERT](https://arxiv.org/pdf/2002.08155) | B，摘要。以自然语言和程序语言的配对及单模态材料预训练 | 相似度可用于提名候选，不能据此合并两个声明 |
| **CL17** [Khattab、Zaharia，ColBERT](https://arxiv.org/pdf/2004.12832) | B，摘要和引言。查询与文档独立编码，延后到细粒度表示之间交互 | 原任务是文本搜索，应另测长标识符、字节预算和索引体积 |
| **CL18** [Dettmers 等，Convolutional 2D Knowledge Graph Embeddings](https://arxiv.org/pdf/1707.01476#page=4) | A，PDF 第 4–6 页、表 4。检查逆关系捷径，构建 WN18RR，并比较更难的关系预测 | 训练集出现反向边可泄漏测试答案。去掉逆边也不能保证所有捷径消失 |
| **CL19** [Hu 等，Open Graph Benchmark](https://arxiv.org/pdf/2005.00687) | B，摘要和图 2。把领域化拆分、任务和统一评测器配套提供 | 后续修订版单独核对数据卡。原论文数值不能直接作为新版代码图基线 |
| **CL20** [Puri 等，CodeNet](https://arxiv.org/pdf/2105.12655#page=2) | A，Scale and Statistics 与 PDF 第 6 页对照表。按题、提交、语言和评判结果组织数据 | 题目状态适合功能检索，不能为相同算法或调用关系背书。正文和表的总量有异 |
| **CL21** [Liu 等，RepoQA](https://arxiv.org/pdf/2406.06025#page=4) | A，§3、表 1。给自然语言描述寻找长上下文中的目标函数，既查最匹配对象，也查平滑 BLEU 门槛 | 表层近似允许少量差异，精确引文仍需固定版本和范围 |
| **CL22** [Zhang 等，RepoCoder](https://arxiv.org/pdf/2303.12570#page=6) | A，表 1、2。先按上下文检索，再用生成候选更新检索，分行、API、函数体评价 | 生成猜测可强化错误。诊断应记录各轮找到的新材料及失去的原始证据 |
| **CL23** [Ding 等，CrossCodeEval](https://arxiv.org/pdf/2310.11248#page=7) | A，表 1、2。静态筛选跨文件依赖，分无检索、普通检索和参考辅助组，分别量代码与标识符 | 参考辅助组接触目标信息，不能列入盲测候选 |
| **CL24** [Liu 等，RepoBench](https://arxiv.org/pdf/2306.03091#page=5) | A，表 1、2。拆为检索、给上下文补全、整段流程，并分首次跨文件使用、重复使用、文件内使用 | 重复使用可凭当前文件猜中，跨文件依赖应以首次使用组单报 |
| **CL25** [GraphCoder](https://arxiv.org/pdf/2406.07003#page=5) | A，图 2 附近方法段、图 8 消融。以切片后的上下文图粗筛，按带距离衰减的子图编辑距离精排 | 粗筛未召回的真实片段无法被精排恢复，应单报召回上限 |
| **CL26** [CodeRAG-Bench](https://arxiv.org/pdf/2406.14497#page=3) | A，表 1、§2。并列执行型生成任务与以 nDCG@10 评价的 CodeSearchNet-Py | 检索资料、执行测试、回答解释三个分母不同，不能混成一个正确率 |
| **CL27** [Liu、Wan，CodeQA](https://arxiv.org/pdf/2109.08365#page=7) | A，PDF 第 7 页比较表。由注释构造问答，报告 BLEU、ROUGE、METEOR、完全匹配及 F1，另给部分人工结果 | 参考措辞窄，人工改述也会丢完全匹配分，事实判定须回实现 |
| **CL28** [Gu 等，CRUXEval](https://arxiv.org/pdf/2401.03065#page=2) | A，PDF 第 2 页样本筛选、附录图 22–26。短 Python 函数上正向预测输出、逆向寻找满足结果的输入 | 多个输入可等价，比较字符串会误杀。单函数执行不含构建和远端依赖 |
| **CL29** [Elkoussy 等，SWE-QA](https://arxiv.org/pdf/2604.24814#page=6) | A，表 1。给出参考上下文后分别评单实体追踪和实体交互类选择题 | 选项和参考上下文均降低搜索难度。要做开放式复核须重新标最小依据 |
| **CL30** [Chen 等，CrossSWE](https://arxiv.org/pdf/2611.01484#page=5) | A，§3、PDF 第 5 页。固定 Docker 环境枚举 N 仓各自原版、修订版的组合，以测试筛选联合修改确有必要的任务 | 反事实针对作者指定的补丁和测试，不证明所有可能实现都必须改相同仓 |

## 从原表反推应记录什么

1. **无错边与无漏边是两个问题。** CL05 表 III 的 PyCG 无假阳性为 111/112，无假阴性为 103/112。即便两项都按整例计算，交集也只能由容斥限定在 102 到 103 例。没有逐例交叉表，无法报一个精确的“整图全对”数。给出边级 TP、FP、FN 后还要保存程序 ID。
2. **缺标能改变排序结论。** CL10 表 4 的 NBoW 双端模型 Within 为 0.574，All 为 0.340，差 0.234。CL12 另做了有力的对照，补标 980 对后 ANCE 在 TREC-COVID 的 nDCG@10 从 0.654 变成 0.735。第二项明确改变标注，第一项还改变评估池。实际复核应汇合各组独有命中、隐藏来源后补标，所有候选用同一版真值重算。
3. **相同均值可以对应相反干预。** CL21 表 1 在阈值 0.8 时，GPT-4o-2024-05-13 与 Gemini-1.5-Pro-Latest 均为 90.6%，去注释后分别为 93.2% 和 90.2%。差值为 +2.6 与 −0.4 个百分点。应配对冻结同一函数并分别考察注释内容和截断位置，去掉注释也改变可容纳的代码长度。
4. **检索轮数没有单调保证。** CL22 表 2 的 GPT-3.5-Turbo 行补全 EM 在前四轮为 55.31%、56.81%、57.00%、56.63%。边际变化依次为 +1.50、+0.19、−0.37 个百分点。单表不能判断差异显著。复验须留每题状态转移、累计读入字节和时间。
5. **命中与相似度可能分离。** CL23 表 2 的 StarCoder-15.5B 在 TypeScript 加普通检索后，代码 EM 从 6.35 到 8.31，编辑相似度从 51.22 到 44.87。若只优化其中一个数，无法知道是否错在导入目标、参数还是剩余文本。增加绑定身份和必需字段判据才能区分。
6. **跨仓测试先要证明另一端不可省。** CL30 的 171 个实例中 165 个涉及两仓，5 个三仓，1 个五仓。按逐实例完整组合数计算为 165×4＋5×8＋1×32＝732 个配置。这是据论文设计推算的组合数，未观测实际执行次数。只读解释可借用遮蔽关键端再判断是否还足以作答，不用更改源码。

## 证据冲突与迁移

CL04 表 II 中 Types 行的训练、验证、测试三列按 PDF 文本分别为 347,898、89,334、192,102，和为 629,334，与该行总计 869,825 不符。保留正文总量描述，任何拆分比较先核发布清单。CL11 与 CL20 的发布口径见[基准核对记录](../benchmarks/code.md)。这些差异本身不能证明模型表现有误。上面的数值均不作为代码图谱的验收阈值，项目要按需求、样本和预算另行预注册。
