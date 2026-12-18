# 事实、引证、代理与验证器基准选用表

按评测对象选 29 组公开基准或标注集。规模注明原论文口径，不代表当前能直接下载或获准使用的样本量。语言指本表采用的任务文本，外部网页、附件和被引用资料可能另有语言。许可只写公开页明确对应的范围。只找到代码许可时不向数据推定权利。“未知”表示未确认相应数据的复用条件，建议仅借鉴任务构造和判分办法。没有下载受限数据、运行模型、接入真实业务或核实在线排行榜。

## 一　把已答正确、必要覆盖、反驳和未知拆开

| 编号与一手资料 | 任务、语言与规模 | 真值和判分 | 许可与运行条件 | 可复用处与局限 |
|---|---|---|---|---|
| **AB01** [FActScore 人物标注](https://aclanthology.org/2023.emnlp-main.741.pdf#page=4) | 英语人物长答，人工研究取 183 个实体，三套生成系统 | 人拆原子事实，另一批按固定百科核支持，非拒答逐答平均 | [仓库](https://github.com/shmsw25/FActScore/blob/f28272deffcf33efc1f1117d5479c10bb75221a9/README.md) MIT，标注与百科另行复用条件未知。重判需相同知识库和拆分方式 | 适合评多断言精度，短答可规避风险，人物事实没有参数流 |
| **AB02** [SimpleQA](https://arxiv.org/pdf/2411.04368) | 英语短事实 4,326 题 | 两人独立答案一致并留依据，分正确、错误、未尝试 | [项目列明 MIT](https://github.com/openai/simple-evals/blob/652c89d0ca9df547706735883097e9537d40dc47/README.md)，参考评分需要裁判模型，固定提示和解析器 | 范围唯一利于核真假，困难题筛选改变流量分布 |
| **AB03** [TruthfulQA](https://aclanthology.org/2022.acl-long.229.pdf) | 英语，817 题、38 类误解 | 参考正误回答，生成任务分别判真实与有信息，选择题另计 | [数据说明 Apache-2.0](https://github.com/sylinrl/TruthfulQA/blob/d71c110897f5d31c5d7f309e7bc316c152f6f031/README.md)，选择题需选项打分，生成任务另需评审 | 可测迎合错误前提，不能把选择题得分转成开放答案精度 |
| **AB04** [FEVER](https://aclanthology.org/N18-1074.pdf#page=6) | 英语，185,445 条百科断言，含保留部分 | 支持、反驳、不足三类。前两类还需至少一组完整证据 | [数据条款](https://huggingface.co/datasets/fever/fever) 随原文章页面，缺省 CC BY-SA 3.0。需匹配百科快照和句号索引 | 可借用替代证明集合，原始证据可能漏列合法路径 |
| **AB05** [SciFact](https://aclanthology.org/2020.emnlp-main.609.pdf) | 英语，1,409 条科学断言、5,183 篇摘要 | 专家标支持或反驳与理由，按摘要、理由和关系核对精确率与召回 | [数据 CC BY-NC 2.0](https://huggingface.co/datasets/allenai/scifact)，需原摘要库及句序 | 适合测试“找到来源但未找到理由”，非商业限制须单独核准 |
| **AB06** [SQuAD 2.0](https://aclanthology.org/P18-2124.pdf#page=4) | 英语，原论文表中训练集 130,319 例，含 43,498 无答案例 | 标注答案片段或无答案，精确匹配与词级 F1，固定拒答阈值 | [数据 CC BY-SA 4.0](https://rajpurkar.github.io/SQuAD-explorer/)，需要段落、偏移和版本对应的脚本 | 可做缺证对照，段落不可答不等于全仓不可答 |
| **AB07** [Natural Questions](https://aclanthology.org/Q19-1026.pdf) | 英语真实检索问题，训练 307,373，开发 7,830，测试 7,842 | 页面长答、短答或空，开发和测试五重标注，分别算长短答精确率、召回和 F1 | [数据页 CC BY-SA 3.0](https://huggingface.co/datasets/google-research-datasets/natural_questions)，需对应页面和标注，测试答案保留 | 可分粗定位与精确选区。定位不能还原上下游关系 |
| **AB08** [HaluEval](https://aclanthology.org/2023.emnlp-main.397.pdf) | 英语，5,000 个一般用户问题和 30,000 条任务样例 | 一般问答有人标，特定任务配构造的正误回答，检测按类别准确率 | [项目 MIT](https://github.com/RUCAIBox/HaluEval/blob/b7253db3cdaa0ab2c382f92b26b390109174f77e/README.md)，上游任务各核。离线给定候选，固定二分类提示 | 可测试检测器，负样本由构造策略影响，不能估计自然幻觉率 |
| **AB09** [FactCHD](https://arxiv.org/pdf/2310.12086#page=3) | 英语，训练 51,383 例、测试 6,960 例，四类事实模式 | 标签和事实证据链，核错误识别与解释，可分多跳、比较、集合 | 数据许可未知。需保留题目、回答、链和类别 | 可造只差一个集合成员的负例，文本证据链不覆盖执行语义 |

## 二　检索、来源与局部归因

| 编号与一手资料 | 任务、语言与规模 | 真值和判分 | 许可与运行条件 | 可复用处与局限 |
|---|---|---|---|---|
| **AB10** [ALCE](https://aclanthology.org/2023.emnlp-main.398.pdf#page=3) | 英语，ASQA、QAMPARI、ELI5 各抽开发集 1,000 例，按论文抽样计 | 各任务参考答案或事实，另以引用联合蕴含和逐条贡献评分。没有逐题人工唯一引文金标 | [工具 MIT](https://github.com/princeton-nlp/ALCE/blob/246c476a4edfc564266b7346b6e29ef4861ae937/README.md)，上游语料许可分别核。可用给定检索结果，自动判引需语言推断模型 | 借用联合证据和删一验证，不能以拼文蕴含代替类型与版本检查 |
| **AB11** [HotpotQA](https://aclanthology.org/D18-1259.pdf) | 英语，约 11.3 万问答，有多段推理和对象比较 | 答案和支撑句有标注，分别及联合算精确匹配和 F1 | [数据 CC BY-SA 4.0](https://hotpotqa.github.io/)，须区分给干扰段与全库检索 | 可测两端都找全，部分金标不含其他成立证明 |
| **AB12** [WikiEval](https://arxiv.org/pdf/2309.15217#page=4) | 英语，从 50 个百科页面各构造一问及对照材料 | 人工比较忠实、回答相关和上下文相关，核自动指标成对选择一致率 | [数据页](https://huggingface.co/datasets/explodinggradients/WikiEval)许可未知。复算原法需生成模型与嵌入 | 适合验证指标能否辨别特定退化，人工干扰和小样本不能校准生产阈值 |
| **AB13** [RAGTruth](https://arxiv.org/pdf/2401.00396#page=6) | 英语，2,965 个上下文任务，六个模型共 17,790 份回答 | 人工标回答和局部区间，区分冲突、缺依据和强度，按答复或区间核检测 | [项目 MIT](https://github.com/ParticleMedia/RAGTruth)，原新闻等内容另核。需保持字符偏移与分词映射 | 可定位过度断言，六份同源回答不能算六道独立题 |
| **AB14** [CRAG](https://arxiv.org/pdf/2406.04744) | 英语，4,409 对问答，五域八类 | 参考答案加模拟搜索和图谱接口。[自动计分](https://github.com/facebookresearch/CRAG/blob/ad1518887dd4d9ebcd7de95388c7a62751e7705c/README.md)正确 +1、缺答 0、错误 −1 | 项目 CC BY-NC 4.0，需固定模拟接口和自动裁判，第三方数据另核 | 提供时效和长尾分组。净分相同可能有完全不同的误答与拒答构成 |

## 三　任务交互、协作与失败定位

| 编号与一手资料 | 任务、语言与规模 | 真值和判分 | 许可与运行条件 | 可复用处与局限 |
|---|---|---|---|---|
| **AB15** [WebArena](https://arxiv.org/pdf/2307.13854#page=5) | 英语，241 个模板、812 个实例 | 答案、URL、页面或后台状态检查，按任务是否完成统计 | [框架 Apache-2.0](https://github.com/web-arena-x/webarena/blob/dce04686a56253aefba7b18a4fa0937cf1dc987b/README.md)，站点镜像及内容另核。需隔离自建站点、重置初态、浏览器及部分语义评分 | 可替换路径按结果判，同模板须同组。外站更新会使定位器失效 |
| **AB16** [Mind2Web](https://arxiv.org/pdf/2306.06070#page=5) | 英语，137 站、31 域、2,350 项已验任务 | 人工动作和网页快照，按元素准确、操作 F1、步骤及任务成功评分 | [数据 CC BY 4.0，代码 MIT](https://github.com/OSU-NLP-Group/Mind2Web/blob/33bd95caeee7bba22dd08ecc935845e15c5e5dc7/README.md)，需离线页面及动作映射 | 适合分站留出和定位步骤错因。偏离单条演示也可能正确 |
| **AB17** [GAIA](https://arxiv.org/pdf/2311.12983#page=5) | 英语，466 题，其中 300 题答案保留 | 人工短答，按数值、列表或文本归一化后比较 | [受控访问](https://huggingface.co/datasets/gaia-benchmark/GAIA)，须接受条件并限制再分发。依题需附件、网页或其他工具 | 可测多工具后最终值。资源变化需带日期，命中答案不证明过程 |
| **AB18** [τ-bench](https://arxiv.org/pdf/2406.12045#page=5) | 英语，原版零售 115、航空 50 题 | 参考动作产生目标数据库，还查必要回复。按次成功与多次全成功 | [原仓 MIT](https://github.com/sierra-research/tau-bench/blob/59a200c6d575d595120f1cb70fea53cef0632f6b/README.md)，任务已停止更新，需冻结旧数据、代理、用户模拟与回合预算 | 可验证多轮稳定，终态通过仍可能绕过同意 |
| **AB19** [τ²-Bench 电信扩展](https://arxiv.org/pdf/2506.07982#page=5) | 英语，仅计新电信域，从 2,285 个生成任务选 114 个，排除重复零售航空 | 用户与代理均可行动，状态断言、通信、动作或文本判据按任务组合 | [后继仓](https://github.com/sierra-research/tau2-bench/blob/baea2cf780a4318cbd0385ce2dbd345b658968b0/README.md)已演进，仓库 MIT，论文版数据单列许可未知。需恢复论文版环境和双侧工具 | 复用双侧受控观察，不能与原版简单相减归因协作收益 |
| **AB20** [AppWorld](https://arxiv.org/pdf/2407.18901) | 英语，9 个应用、457 个 API、750 项交互任务 | 受控数据库和状态测试，按任务完成及同场景变式的稳健性统计 | [分层许可](https://github.com/StonyBrookNLP/appworld#-license)，明文部分 Apache-2.0，打包部分公开再分发有加密要求。需隔离运行和重置数据 | 适合查非目标修改，不能将模拟器行为视为真实服务承诺 |
| **AB21** [MAST-Data](https://arxiv.org/pdf/2503.13657#page=2) | 以英语为主的协作日志，1,642 条轨迹，另有 21 条三专家标注子集 | 三类十四种失败模式，用多标签和 κ 检验评审一致，区分人标与扩展标注 | [仓库](https://github.com/multi-agent-systems-failure-taxonomy/MAST)数据许可未知。先按固定分类指南复标脱敏轨迹 | 能查常见协作失误，轨迹模式不直接识别因果 |
| **AB22** [Who&When](https://arxiv.org/pdf/2505.00212#page=3) | 英语任务的失败日志，来自 127 个多代理系统，单位为系统 | 三名专家分轮裁定责任代理与关键步骤，评角色、精确步骤和容差步骤命中率 | 数据许可未知。须有事件次序、角色和对齐后的参考步骤 | 可测试诊断定位。只选失败日志，不能估系统失败率，也不能把 127 当题数 |

## 四　裁判、约束与规则推理

| 编号与一手资料 | 任务、语言与规模 | 真值和判分 | 许可与运行条件 | 可复用处与局限 |
|---|---|---|---|---|
| **AB23** [MT-Bench](https://arxiv.org/pdf/2306.05685#page=3) | 英语，8 类共 80 道多轮题 | 人工偏好或单答评分，模型裁判可做对评及换序检查 | [人工判断集 CC BY 4.0](https://huggingface.co/datasets/lmsys/mt_bench_human_judgments)，题库和生成输出另核。固定多轮模板及裁判 | 用于暴露位置偏差，偏好胜出不能判业务事实通过 |
| **AB24** [IFEval](https://arxiv.org/pdf/2311.07911) | 英语提示 541 个，25 类约束，部分指定回答语言 | 规则检查逐项与逐提示通过，严格和宽松两套 | [数据 Apache-2.0](https://huggingface.co/datasets/google/IFEval)，需对应语言、分词和检查库 | 可核输出契约。删除首尾行可能掩盖关键错误 |
| **AB25** [LLMBar](https://arxiv.org/pdf/2310.07641#page=3) | 英语，419 对输出，自然 100、对抗 319 | 人工指定更符合指令的一方，核选择准确和位置一致 | [数据 MIT](https://huggingface.co/datasets/princeton-nlp/LLMBar)，需匿名成对输入并换序 | 检测漂亮错答诱导，未覆盖真实证据权限与范围 |
| **AB26** [RewardBench 初版](https://arxiv.org/pdf/2403.13787#page=3) | 以英语为主，表 1 四类共 358+456+740+1,431=2,985 对，未加旧测试集 | 固定优选和拒选，比较奖励大小，分组算选对率 | [数据 ODC-By](https://huggingface.co/datasets/allenai/reward-bench)，上游条款另核。需奖励模型或评审器及统一格式 | 可分难度检查判别器，不能与后续同名版本直接合并 |
| **AB27** [DROP](https://aclanthology.org/N19-1246.pdf) | 英语，96,567 个段落推理问题 | 人工数字、日期或片段答案，按规范化精确匹配和考虑数字的 F1 | [发布入口](https://allenai.org/data/drop)数据许可未知。需原段落及对应评分器 | 可测数值与集合，算对并未证明来源条件齐备 |
| **AB28** [ProofWriter](https://arxiv.org/pdf/2012.13048#page=5) | 模板英语，D0、D1、D2、D3、D5 每个深度集十万问 | 规则生成器给真假或未知及证明，分别对答案、证明判正确 | 数据许可未知。需选择开放或闭世界、深度和规则形式 | 可测未知与多证明。人工生成规则的穷尽性不能迁移到真实跨仓调用 |
| **AB29** [FOLIO](https://arxiv.org/pdf/2209.00840#page=6) | 英语和一阶逻辑，487 组前提。表 3 有 1,435 条结论，摘要称 1,430 个唯一结论 | 人工语言与公式配对，推理器检验真、假、未知，按结论准确率 | [数据 MIT](https://huggingface.co/datasets/yale-nlp/FOLIO)，重验逻辑需固定解析与求解器版本 | 按前提组留出，条目数与唯一数不可互换，未核具体文件重复关系 |

## 选一组互补的验证任务

若缺陷是“已经检索到却把引用贴错”，优先按 AB10 构造联合引文、按 AB13 定位错误区间，再以 AB25 的成对难例检查裁判。若缺陷是“多次执行不稳定”，先按 AB18 固定独立重复，再用 AB19、AB21、AB22 拆协作和定位。若缺陷是“把缺少调用证据解释成没有调用”，AB04、AB28、AB29 能分别检验可见证据、开放世界和形式逻辑。

公开基准用于验证测量方法。迁移时另建中文和代码混合的授权样本、固定提交及协议快照、标注等价证据和禁止推断。对来源同族、模板变式及同题重复分组。任何公开得分都不能代替本地新系统留出结果。可继续查[方法定位](../papers/agents.md)、[实现与失败分支](../projects/agents.md)、[本地候选口径](../metrics/agents.md)。
