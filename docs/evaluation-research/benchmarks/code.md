# 代码理解基准的单位、真值和复用限制

按任务原始发布版本登记，后续数据卡有更名或修订时明确版本。这里的 25 个条目包括独立语料、评测集和组合套件，有来源重叠，禁止把规模相加。作者给出的任务、数据或评分与本文建议分列。“未知”表示本轮未确认数据本身的再使用条件或未发现统一评分，不能据此推定开放。可查到代码仓许可时另记，第三方源文件仍需逐项核对。除项目公开文件计数外，未下载整套语料或运行任务。

## 定位、跨文件与真实多仓

| 标识和原始版本 | 任务、规模及语言 | 真值与评分 | 运行条件和许可 | 可迁移部分与风险 |
|---|---|---|---|---|
| **CB01** [RepoQA SNF](https://arxiv.org/pdf/2406.06025#page=3) | 自然语言找函数，50 仓、500 题，Python、C++、Rust、Java、TypeScript | 从目标源码产生描述，生成函数需匹配目标并满足相似度阈值，表 1 取 0.8，报准确率 | 固定上下文长度、去注释模式、分词器和函数提取器。[仓库 Apache-2.0](https://github.com/evalplus/repoqa/blob/main/LICENSE)，各源仓另核 | 复用位置与注释扰动。近似函数匹配不能验引文 |
| **CB02** [RepoEval](https://arxiv.org/pdf/2303.12570#page=4) | Python 行补全 1,600 例、API 补全 1,600 例、函数体 373 例 | 原始后缀或函数体，行与 API 用完全匹配和编辑相似度，函数还可用测试 | 固定上下文和仓库依赖。[作者说明](https://github.com/microsoft/CodeT/tree/main/RepoCoder)函数级执行库未发布，数据许可未知 | 可比较首轮和迭代检索。自建执行器需报告与原版差异 |
| **CB03** [CrossCodeEval](https://arxiv.org/pdf/2310.11248#page=4) | 跨文件补全，Python 2,665、Java 2,139、TypeScript 3,356、C# 1,768 例，共 9,928 例 | 静态依赖筛选的源码后缀。代码 EM、编辑相似度，标识符 EM、F1 | 固定仓快照、检索库和是否提供参考。[项目 Apache-2.0](https://github.com/amazon-science/cceval)，原代码另核 | 复用导入依赖和同名干扰。跨文件不代表跨服务 |
| **CB04** [RepoBench 原论文](https://arxiv.org/pdf/2306.03091#page=5) | Python 和 Java。检索 R 每语言每难度首次使用 12,000、重复使用 6,000 例。全流程 P 分别 21,918、21,254 例 | 导入关联代码段和真实下一行。R 报前 k 命中，补全 C、P 报 EM 和编辑相似度 | 固定难度和 2k、8k 等设置。[项目 CC BY 4.0](https://github.com/Leolty/repobench/blob/main/LICENSE)，原仓另核 | 可拆开提名与利用。P 与 R、C 任务条件各异，勿按样本逐一拼接 |
| **CB05** [SWE-QA](https://arxiv.org/pdf/2604.24814#page=6) | 12 个 Python 仓，9,072 道选择题，含 4,584 道声明与调用题、4,488 道实体交互题 | 由仓内实体与关系系统生成选项及答案，按选择准确率分组 | 固定选项、参考上下文和仓版本。数据许可未知 | 适合测给定材料后推断，不能当开放式找证能力 |
| **CB06** [CrossSWE](https://arxiv.org/pdf/2611.01484#page=5) | 多仓联合变更，171 例、165 个不同仓、13 种编程语言 | 作者以完整和部分补丁组合验证跨仓必要性，候选须通过全部目标和回归测试，主报 Pass@1 | 同一 Docker 环境、逐仓基线和隐藏测试。资料许可未知 | 复用遮蔽一端的思想。补丁通过不能推出所有解释正确 |
| **CB07** [CodeRAG-Bench](https://arxiv.org/pdf/2406.14497#page=3) | 表 1 的 8 项以 Python 为主。HumanEval 164、MBPP 500、LiveCodeBench 400、DS-1000 1,000、ODEX 945、RepoEval 373、SWE-bench-Lite 300 题，CodeSearchNet-Py 检索 22,177 题 | 生成以测试执行，检索以匹配函数的 nDCG@10。部分有参考文档 | 锁定语料版本和执行环境。分项许可各异，合集统一授权未知 | 可分开检验有无关键材料。与 CB02 等重叠，参考资料不能进入盲检 |

## 搜索、分类和问答

[CodeXGLUE 项目](https://github.com/microsoft/CodeXGLUE#license)将本项目代码列为 MIT、数据列为 C-UDA。下列标为 C-UDA 的条目限该项目分发口径，原始语料许可、测试标签可得性和具体用途另核。MAP 为多查询平均精度均值，MRR 为平均倒数排名，EM 为完全匹配。

| 标识和原始版本 | 任务、规模及语言 | 真值与评分 | 运行条件和许可 | 可迁移部分与风险 |
|---|---|---|---|---|
| **CB08** [CodeSearchNet Challenge v1.0](https://arxiv.org/pdf/1909.09436#page=3) | 99 个自然语言查询、约 4,000 条专家相关度标注，语料约 600 万函数。Go、Java、JS、PHP、Python、Ruby | 专家分级相关，报告池内和全库 NDCG | 对齐函数 ID、语料和评审池。[代码及文档 MIT，数据随语言包附逐源许可](https://github.com/github/CodeSearchNet#licenses) | 可练习盲补标。未判候选不能默认全错 |
| **CB09** [CodeSearchNet AdvTest](https://arxiv.org/pdf/2102.04664#page=5) | 匿名化 Python 搜索，训练、验证、测试 251,820、9,604、19,210 对 | 函数与文档配对。测试全集检索，报 MRR | 统一匿名化与候选集合。CodeXGLUE 数据 C-UDA | 检测命名捷径。文档配对未穷尽同义实现 |
| **CB10** [WebQueryTest 发布版](https://github.com/microsoft/CodeXGLUE/tree/main/Text-Code/NL-code-search-WebQuery) | Bing 查询与 Python 代码相关性，测试 1,046 对，见下文核数 | 开发者判断代码能否回答查询。准确率与 F1 | 需要官方标签或可用评分服务。CodeXGLUE 数据 C-UDA | 真实短查询可构造歧义。公开文件无答案字段，不能以输入代标签 |
| **CB11** [CoSQA](https://aclanthology.org/2021.acl-long.442.pdf#page=5) | 20,604 个查询和 Python 代码配对标注 | 人工相关标签。检索用 MRR，问答二分类用准确率 | 需锁定候选池和 [CodeXGLUE 分发子集](https://github.com/microsoft/CodeXGLUE/tree/main/Text-Code/NL-code-search-WebQuery)，该分发口径 C-UDA | 测查询和注释的分布差。与 WebQueryTest 使用关系密切，不能当独立复验 |
| **CB12** [StaQC](https://arxiv.org/pdf/1803.09371#page=8) | Stack Overflow 问题与代码对，Python 147,546、SQL 119,519 | 单段回答、自动挖掘和人工筛选混合。原文 §6.3 用 SQL 数据训练检索器，每轮 1 个参考和 49 个干扰，20 轮取平均 MRR | 需按问题分组、保留来源，汇编再用许可未知 | 可挖掘短查询。多代码块可能只包含部分答案 |
| **CB13** [CoIR](https://arxiv.org/pdf/2407.02883#page=3) | 10 个数据集，4 类主要任务、8 类子任务、14 种主要编程语言，含 Python、Java、SQL | 各源配对及相关性标注，主报 nDCG@10 | 固定[套件](https://github.com/CoIR-team/coir)版本、子集、方向和采样。数据逐集核，统一许可未知 | 适合查跨方向稳健性。重复来源须按原题和原仓去重 |
| **CB14** [BEIR 原论文](https://arxiv.org/pdf/2104.08663#page=7) | 英语自然语言检索，9 类任务、18 个数据集，无特定编程语言 | 原数据集相关性判断，统一 nDCG@10 | 分别准备查询、语料和标注。各数据集单独许可，统一授权未知 | 只借鉴池外盲补标和域外比较，不能充作代码真值 |
| **CB15** [CodeQA](https://arxiv.org/pdf/2109.08365#page=7) | 自由问答，Java 119,778 对、Python 70,085 对 | 基于注释转换出的参考回答，BLEU、ROUGE、METEOR、EM、F1 | 固定问答构造、分词和语言，数据许可未知 | 可选条件、作用和操作类题源。注释与实现可能不一致 |
| **CB16** [CRUXEval](https://arxiv.org/pdf/2401.03065#page=2) | 800 个 Python 短函数，每个有输入预测和输出预测两种任务 | 给定函数和输入推断输出，或寻找能产生目标输出的输入。执行判定，报告 pass@k | 固定解释器、抽样及隔离执行。[项目声明 MIT](https://github.com/facebookresearch/cruxeval#license) | 复用多解判定。短函数结果无法代表长链路副作用 |

## 结构、类型、图与程序相似性

| 标识和原始版本 | 任务、规模及语言 | 真值与评分 | 运行条件和许可 | 可迁移部分与风险 |
|---|---|---|---|---|
| **CB17** [ManyTypes4Py 原论文](https://arxiv.org/pdf/2104.04706#page=3) | Python 5,382 个项目、869,825 个注解 | 开发者注解，数据论文无统一预测评分。建议遮蔽后算精确与兼容率 | 依作者去重清单、固定桩和归一化。数据许可未知 | 检查罕见类型。文件切分存在同仓重叠，分栏总量需复数 |
| **CB18** [Typilus 论文语料](https://arxiv.org/pdf/2004.10657#page=8) | Python 118,440 文件、5,997,459 个符号，排除 Any 和 None 后有注解者 252,470 个 | 隐去原注解预测，检查准确率与类型相容关系 | 固定去重和类型层级，使用作者所列项目快照。上游各仓许可另核 | 适合分长尾。无注解符号不属于已知答案 |
| **CB19** [PyCG 微型基准](https://arxiv.org/pdf/2103.00587#page=8) | 112 个 Python 小程序、16 类语言现象 | 每例源码、说明和 JSON 参考调用图。整例检查无假阳性、无假阴性 | 锁定论文版本和边标准化，单独数据许可未知 | 可定位闭包、装饰器、继承等漏边。小样本不外推到大仓 |
| **CB20** [POJ-104 的 CodeXGLUE 版本](https://arxiv.org/pdf/2102.04664#page=3) | C/C++ 同题检索，104 题各 500 份程序。按题 64、16、24 划分 | 查询程序同题其余 499 份为相关集，报 MAP | 排除自身，固定验证或测试池。CodeXGLUE 数据 C-UDA | 检查改名和不同写法。相同解题目标不保证算法或边界条件相同 |
| **CB21** [BigCloneBench 的 CodeXGLUE 子集](https://arxiv.org/pdf/2102.04664#page=3) | Java 9,134 个片段，训练、验证、测试分别 901,028、415,416、415,416 对 | 带标签的克隆与非克隆对，二分类 F1 | 固定配对和阈值。CodeXGLUE 数据 C-UDA | 可筛近重复污染。同一片段参与多对，不能把配对数当独立程序数 |
| **CB22** [Project CodeNet](https://github.com/IBM/Project_CodeNet) | 55 种语言，4,053 题、13,916,868 次提交，含 5 个空题 | 在线评判状态和题号。可做分类与相似度检索，无单一全库分数 | 固定被接受子集、语言及去重策略。[仓库 Apache-2.0](https://github.com/IBM/Project_CodeNet/blob/main/LICENSE)，数据包许可另核 | 复用功能同题和失败变体。接受状态受测试充分性限制 |
| **CB23** [ogbg-code2](https://ogb.stanford.edu/docs/graphprop/#ogbg-code2) | Python 13,587 个仓的 452,741 张方法 AST | 遮蔽方法名及递归定义，预测名称子词，用 F1 | OGB 至少 1.2.5，按项目拆分。卡片列 MIT，底层 CodeSearchNet 来源另核 | 适合查目标泄漏。旧 ogbg-code 暴露名称，不能混算 |
| **CB24** [WN18RR](https://arxiv.org/pdf/1707.01476#page=4) | 英语 WordNet 关系图，40,943 实体、11 关系、93,003 三元组，无编程语言 | 留出真实三元组，按补头尾的过滤排名算 MRR、Hits@k | 锁定拆分、过滤真三元组集合和并列规则。派生数据许可未知 | 测逆关系捷径，词义关系与源码调用边含义不同 |
| **CB25** [ogbl-wikikg2](https://ogb.stanford.edu/docs/linkprop/#ogbl-wikikg2) | Wikidata 图，2,500,604 实体、535 种关系、17,137,181 条边，非代码 | 2015 年 5、8、11 月时间切分。每例头尾各采 500 个负实体，算过滤 MRR | OGB 至少 1.2.4，固定官方负例。卡片列 CC-0 | 借用时序拆分和采样审计。旧版负例有误，采样排名也不能与全实体排名并表 |

## 三处必须保留的核数记录

- **发布文件优先。** [CodeXGLUE 论文第 5 页](https://arxiv.org/pdf/2102.04664#page=5)写 1,300 个标注实例，分项 254＋642＋422＝1,318，去除无搜索意图后分项和为 1,064。与项目 README 的 1,046 不一致。本轮只读解析[测试输入](https://github.com/microsoft/CodeXGLUE/blob/main/Text-Code/NL-code-search-WebQuery/data/test_webquery.json)，Git blob 为 b41d2897a201a009247450e731a007ca8a78e039，顶层数组长 1,046，首条键为 idx、doc、code。因此登记 1,046 个输入，不推定可评分标签数。
- **正文与表格分歧。** [CodeNet 原文](https://arxiv.org/pdf/2105.12655#page=6)对照表为 13,916,828，正文第 2 页和官方 README 是 13,916,868，相差 40。此处沿用正文与发布说明的数量，实际实验必须按下载清单重计。ManyTypes4Py 也存在分栏疑点，见[论文核查](../papers/code.md)。
- **套件重叠。** CB01 测函数找回，CB03 和 CB04 测跨文件补全，CB06 评跨仓联合修改。前两类不能填补跨仓真值。CB08、CB09、CB10、CB23 可能共享原函数。建议用仓库身份、提交、路径、规范化代码摘要和题目来源建立连通分组，再按组切分。去除重复题后重新报有效样本和语言覆盖。

## 先用哪些

先用 CB19 查调用图退化，CB01 和 CB03 分别查位置与跨文件使用，CB08 加候选并集盲评排序，CB06 只借鉴必要性对照。检验升级后的跨仓叙述仍要另建双端、协议、部署与消费证据齐备的独立题集。凡源数据未获准、原评估库不可得、真值混入输入或版本未锁定，只能保留方法参考，不能登记为已复现成绩。
