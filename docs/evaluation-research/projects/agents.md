# 从评分脚本到可复查裁决

入选条件为公开实现、能明确指出其观察对象，且能帮助区分事实、引用、动作、终态或评审中的至少两种失误。下表按用途抽样，不按流行度排序。前七项沿固定提交核对实现，其余核对同一提交的项目文档。点项目名可查看对应版本的 README。许可列针对代码，数据、托管接口、依赖模型和所访问内容需另核。下文的测试指仓内测试文件或维护方记录，本次未执行这些程序。

## 二十个项目的取舍

| 编号 | 实现与代码许可 | 输入到输出 | 可借鉴的检查 | 需要另证的部分 |
|---|---|---|---|---|
| **AP01** | [τ-bench](https://github.com/sierra-research/tau-bench/blob/59a200c6d575d595120f1cb70fea53cef0632f6b/README.md) · MIT | 用户、策略、工具和初态到终态奖励 | 同任务多轮重置，核对写入和必要答复 | 历史任务已停止更新，最终相同仍可能有中途违规 |
| **AP02** | [ALCE](https://github.com/princeton-nlp/ALCE/blob/246c476a4edfc564266b7346b6e29ef4861ae937/README.md) · MIT | 带编号引文的回答到引用召回和精度 | 联合支撑与删除单条引文后的变化 | 自然语言蕴含模型未校验代码版本、调用顺序 |
| **AP03** | [FActScore](https://github.com/shmsw25/FActScore/blob/f28272deffcf33efc1f1117d5479c10bb75221a9/README.md) · MIT | 主题、长答、知识库到原子事实及支撑比例 | 同报响应率、事实数量、支持判断 | 知识源缺漏、拆分粒度与短答惩罚均改变结果 |
| **AP04** | [simple-evals](https://github.com/openai/simple-evals/blob/652c89d0ca9df547706735883097e9537d40dc47/README.md) · MIT | 题、参考短答、模型答复到分级和逐题明细 | 区别错误与放弃，保留裁判原始状态 | 参考实现的解析兜底会混合不同故障 |
| **AP05** | [WebArena](https://github.com/web-arena-x/webarena/blob/dce04686a56253aefba7b18a4fa0937cf1dc987b/README.md) · Apache-2.0 | 浏览器轨迹、站点和配置到多种完成断言 | URL、文本、页面结果分开核验 | 需自建站点、固定快照，页面变化可破坏判据 |
| **AP06** | [IFEval](https://github.com/google-research/google-research/blob/49a903f099d140bc4793760b115ded6cc2845e2b/instruction_following_eval/README.md) · Apache-2.0（源码头） | 指令与回答到逐约束和逐题分数 | 严格、宽松双计及确定性检查 | 只验证能编码的约束，宽松改写可能丢条件 |
| **AP07** | [FastChat LLM Judge](https://github.com/lm-sys/FastChat/blob/587d5cfa1609a43d192cedb8441cac3c17db105d/fastchat/llm_judge/README.md) · Apache-2.0 | 匿名候选、参考、模板到成对或单答判分 | 交换位置后还原候选标识 | 同裁判的两次判断不独立，偏好不能证明事实 |
| **AP08** | [lm-evaluation-harness](https://github.com/EleutherAI/lm-evaluation-harness/blob/3f99f338284b4797f9d46768fc399065da887815/README.md) · MIT | 任务配置、模型接口、过滤器到聚合分 | 固定模板和输出抽取，再比较指标变化 | 默认任务缺少本地业务的多步证据 |
| **AP09** | [Inspect AI](https://github.com/UKGovernmentBEIS/inspect_ai/blob/0faeb24835dff5859402a97dada507f39a7d198d/README.md) · MIT | 任务、模型、工具及评分器到评测日志 | 分离执行和评分，保留多轮观察 | 工具权限和日志脱敏须由宿主另行约束 |
| **AP10** | [OpenAI Evals](https://github.com/openai/evals/blob/8eac7a7de5215c907fbddc30efdaf316913eccdd/README.md) · MIT | 注册任务、样例与模板到完成或裁判结果 | 把样本、评测器和配置分版 | 接口和模型变动影响复现，默认运行可能计费 |
| **AP11** | [RewardBench](https://github.com/allenai/reward-bench/blob/891b11dd9a77412df8fca276c2f0e9ce3ac355e4/README.md) · Apache-2.0 | 成对答案与奖励模型到各类偏好准确率 | 用近似正确的反例评估验证器 | 不同套件的对数和权重不同，不能混为一版 |
| **AP12** | [AgentBench](https://github.com/THUDM/AgentBench/blob/d1e4a10db08c87075c78972e48ecc182be03e2d5/README.md) · Apache-2.0 | Agent 与多个任务环境交互，分环境计分 | 检查不同环境的适配与终止原因 | 任务环境依赖不同，新版函数调用协议须单列 |
| **AP13** | [AgentLab](https://github.com/ServiceNow/AgentLab/blob/8488c564eea0525aaff5dea189bb03a9b529546e/README.md) · Apache-2.0 | 代理配置、浏览器任务和实验组到轨迹与汇总 | 固定实验配置，对照浏览器任务的失败步骤 | 页面任务通过不能证明跨仓业务关系 |
| **AP14** | [DeepEval](https://github.com/confident-ai/deepeval/blob/aefa74102d0f865919349aff45f8bc67bf97c98b/README.md) · Apache-2.0 | 测试用例、上下文、输出与指标到测试结果 | 将负例写成回归测试，隔离模型打分 | 默认阈值未按本项目误放成本校准 |
| **AP15** | [ARES](https://github.com/stanford-futuredata/ARES/blob/c7c9018a755faf8347c4da415632bae1593ef104/README.md) · Apache-2.0 | 自有语料、合成训练对和人工标注到 RAG 评估 | 分开训练判别器与核算人工残差 | 人工样本不代表目标总体时区间失去解释力 |
| **AP16** | [HaluEval](https://github.com/RUCAIBox/HaluEval/blob/b7253db3cdaa0ab2c382f92b26b390109174f77e/README.md) · MIT | 给定文本及回答到幻觉识别判断 | 正误成对测试过度信任 | 人造错误可能被写作风格识别 |
| **AP17** | [WildBench](https://github.com/allenai/WildBench/blob/d6b8dcaf377d173d031980f97c16e1a82618c03d/README.md) · Apache-2.0 | 真实问题、逐题检查表和候选到比较结果 | 把笼统偏好拆成可核对的具体要求 | 问题分布与私有仓库不同，任务清单本身要复审 |
| **AP18** | [HotpotQA](https://github.com/hotpotqa/hotpot/blob/3635853403a8735609ee997664e1528f4480762a/README.md) · Apache-2.0 | 答案与支撑句预测到分项及联合得分 | 答案对、支撑错时分开定位 | 标注句集可能不含所有等价证明 |
| **AP19** | [Mind2Web](https://github.com/OSU-NLP-Group/Mind2Web/blob/33bd95caeee7bba22dd08ecc935845e15c5e5dc7/README.md) · MIT | 页面候选、历史动作到元素与操作匹配 | 分别记录候选召回和动作选择 | 离线演示轨迹不涵盖替代路径 |
| **AP20** | [BrowserGym](https://github.com/ServiceNow/BrowserGym/blob/2706238abbbb9793cd55193b3417aae207979128/README.md) · Apache-2.0 | 多种网站任务到统一观察、动作和奖励接口 | 固定观察表示和动作空间 | 框架统一后各任务成功条件及数据条款仍然不同 |

## 七个固定版本的执行路径

每段先写源码可见行为，再给静态推断和建议的最小回归。数字行号均在链接的提交上。建议的回归没有执行，不能视为框架缺陷已被实测或项目已实现保护。

### 01　状态一致与动作合规分别判

[Env.step、calculate_reward](https://github.com/sierra-research/tau-bench/blob/59a200c6d575d595120f1cb70fea53cef0632f6b/tau_bench/envs/base.py#L90-L164) 先记动作。工具异常转为错误观察，未知动作也返回观察。达到结束条件才计算奖励。计算时保留实际数据摘要，重置数据，按参考动作生成目标摘要。摘要不等归零。若指定输出，还在答复中查找忽略大小写、清理逗号后的目标文本，缺任一项也归零。[维护公告](https://github.com/sierra-research/tau-bench/blob/59a200c6d575d595120f1cb70fea53cef0632f6b/README.md#L1-L9) 已将本仓任务标为旧版，不能用后继仓的最新任务复算原论文。

**最小回归**　两条轨迹终态和答复相同，其中一条曾多执行一次后又补偿。预期终态分相同，副作用审计必须判出差异。参考动作回放应与实际事件分开存放，避免把评分过程计入被测工具次数。

### 02　一句话引用多个片段时谁有贡献

[compute_autoais](https://github.com/princeton-nlp/ALCE/blob/246c476a4edfc564266b7346b6e29ef4861ae937/eval.py#L340-L417) 对一般答案分句，对列表型答案另行拆分。空句集跳过。无引用或编号超过文档范围时联合支撑为零。其余先拼接，再用自然语言推断模型判支撑。联合通过且有多引文时，单条可独立支撑或删除它会导致联合不支持，才给该条贡献。越界分支位于累加有效引文数量之前，故要另报无效引用数。[作者测试环境](https://github.com/princeton-nlp/ALCE/blob/246c476a4edfc564266b7346b6e29ef4861ae937/README.md#L35-L46) 明列 Python 和依赖版本，并给出预检索结果。

**最小回归**　A 证明拒绝，B 证明拒绝后提前退出，C 是无关日志。A+B 能支持结论，A+B+C 的逐条贡献预期为 2/3。再给空答和越界引文，检查题级分母与格式计数是否仍完整。

### 03　长度惩罚改变了测量对象

[FactScorer.get_score](https://github.com/shmsw25/FActScore/blob/f28272deffcf33efc1f1117d5479c10bb75221a9/factscore/factscorer.py#L140-L204) 检出的拒答和未拆出事实的回答记为 None，不进入支持比例的均值。其余先按答复平均 is_supported，再按配置施加短答惩罚。若事实数 n 小于正的 gamma，则倍率为 exp(1−gamma/n)。[项目记录](https://github.com/shmsw25/FActScore/blob/f28272deffcf33efc1f1117d5479c10bb75221a9/README.md#L22-L24) 说明发布了论文中的人工标注，[参数说明](https://github.com/shmsw25/FActScore/blob/f28272deffcf33efc1f1117d5479c10bb75221a9/README.md#L72-L80) 记载默认 gamma 和知识源。

**最小回归**　两条事实全对，gamma=10 时得 exp(−4)≈0.0183，关闭惩罚为 1。对仅问一个字段的问题，优先按必要断言覆盖计，不能把短答本身判错。整批都无事实时主动标不适用，保留每条原因。

### 04　裁判解析错误可能被记成拒答

[SimpleQAEval.grade_sample、__call__](https://github.com/openai/simple-evals/blob/652c89d0ca9df547706735883097e9537d40dc47/simpleqa_eval.py#L112-L163) 把题、参考答案和候选交给裁判，再查首个大写 A、B 或 C。无匹配时返回 C。下游分别映射为正确、错误、未尝试，只有 A 得分。[维护说明](https://github.com/openai/simple-evals/blob/652c89d0ca9df547706735883097e9537d40dc47/README.md#L1-L5) 表明项目保留参考实现，停止常规新增模型成绩。

**最小回归**　让裁判返回空串、合法 B 和带解释的多标签文本。严格解析只接受单个合法标签，其余写 judge_invalid 并进入复核。保留回答本身是否拒答的独立字段。否则仅仅更换评分模板就会改变被测模型的“拒答率”。

### 05　多个终态检查如何合并

[evaluator_router 与 EvaluatorComb](https://github.com/web-arena-x/webarena/blob/dce04686a56253aefba7b18a4fa0937cf1dc987b/evaluation_harness/evaluators.py#L336-L374) 从配置选字符串、URL 或页面检查，未知类型抛出异常，检查结果连乘。[StringEvaluator](https://github.com/web-arena-x/webarena/blob/dce04686a56253aefba7b18a4fa0937cf1dc987b/evaluation_harness/evaluators.py#L136-L170) 区分精确、包含与模糊匹配，对不可完成的任务另有原因判断。仓内 [CI 配置](https://github.com/web-arena-x/webarena/blob/dce04686a56253aefba7b18a4fa0937cf1dc987b/.github/workflows/tests.yml) 安装浏览器及语言资源后运行 pytest，[维护记录](https://github.com/web-arena-x/webarena/blob/dce04686a56253aefba7b18a4fa0937cf1dc987b/README.md#L35-L39) 提及标注修复。

**最小回归**　答复写“已完成”，页面仍是旧状态。文本和页面若分别得 1、0，则联合为 0。另测缺少检查配置，空列表不应因为初值为 1 自动通过。配置错误和代理失败需分别上报。

### 06　逐条通过如何变成整题通过

[严格与宽松检查](https://github.com/google-research/google-research/blob/49a903f099d140bc4793760b115ded6cc2845e2b/instruction_following_eval/evaluation_lib.py#L75-L167) 按 prompt 找答复，为每条要求构造检查器。严格模式要求原答非空且匹配，宽松模式还尝试删首尾行、删星号等变体。最后对逐条结果取 all。输入以题面作字典键，重复题面会覆盖先前回答。[InstructionsTest.test_response_language](https://github.com/google-research/google-research/blob/49a903f099d140bc4793760b115ded6cc2845e2b/instruction_following_eval/instructions_test.py#L24-L44) 展示具体检查器测试。

**最小回归**　两个尝试使用相同题面，分别满足 2/2、1/2 约束。按尝试 ID 保留两份后，逐项 3/4，整题 1/2。业务条件若位于末行，不能套用删末行的宽松策略。

### 07　交换答案顺序之后必须映射回候选

[run_judge_pair](https://github.com/lm-sys/FastChat/blob/587d5cfa1609a43d192cedb8441cac3c17db105d/fastchat/llm_judge/common.py#L282-L307) 对字母标签或成对数值分别解析。数值差在并列容差内则平，无法解析记 error，未支持的输出格式抛错。[play_a_match_pair](https://github.com/lm-sys/FastChat/blob/587d5cfa1609a43d192cedb8441cac3c17db105d/fastchat/llm_judge/common.py#L313-L353) 交换两个答案再判一次，并分别映射回模型身份，保留两次判词。仓内提供[固定题目](https://github.com/lm-sys/FastChat/blob/587d5cfa1609a43d192cedb8441cac3c17db105d/fastchat/llm_judge/data/mt_bench/question.jsonl)和[预生成数据、评测模式](https://github.com/lm-sys/FastChat/blob/587d5cfa1609a43d192cedb8441cac3c17db105d/fastchat/llm_judge/README.md#L24-L69)，可用于排查协议变化。

**最小回归**　两轮裁判均选 A，实际胜者随顺序反转。映射后必须记不一致，另测两次都平与一次解析失败。不能把平局、位置偏好和错误共用一个数值。

## 组合建议

先用确定性检查器核版本、权限、选区和必填结构。再用原子事实与联合引证核内容。最后对整题终态、过程不变量和裁判一致性做独立检查。三层共享题号与尝试号，评分记录不得反向进入执行输入。对应的[指标卡](../metrics/agents.md)、[基准使用条件](../benchmarks/agents.md)和[论文章节](../papers/agents.md)分别说明分母、外推边界和方法依据。
