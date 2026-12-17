# B · 单仓分析智能体、定位与检索

[M18 验收记录](../../changes/CA-PRO-01/README.md)中，公开静态分析首轮命中 94/131 个参考区间，20/40 题覆盖全部区间。区间命中不代表解释正确。[M19–M21 设计](../../单仓代码分析Agent设计.md)改以单仓固定提交调查，再由工作流合并。建议先测**同样读取预算下，遗漏发生在候选召回、原文读取还是结果归纳**，再决定是否增加索引或更换引擎。

下文是公开代码静态审阅。项目链接固定到 Git 提交，函数顺序按所述分支简写。Issue 只证明有人报告过某种现象，不能推定所引版本仍有问题。所有接入与验收均为建议，未执行外部模型、下载被测仓库或查看盲题。许可按所链文件记录，未覆盖依赖、模型权重与服务条款。

## Aider · 用引用关系分配地图篇幅

[RepoMap 源码](https://github.com/Aider-AI/aider/blob/b8b521f143f06be420e0c3ea4fe0a7fddc8db0da/aider/repomap.py#L102-L157) · [Apache-2.0](https://github.com/Aider-AI/aider/blob/b8b521f143f06be420e0c3ea4fe0a7fddc8db0da/LICENSE.txt) · v0.86.1

- **路径**。get_repo_map 接收对话内外的文件及提及的标识符。缓存未命中时，get_ranked_tags_map_uncached 调用 get_ranked_tags，通过 get_tags 取得定义和引用，建立引用文件到定义文件的加权边，按个性化 PageRank 分配重要性，再把排序结果渲染成树。[排序与裁剪](https://github.com/Aider-AI/aider/blob/v0.86.1/aider/repomap.py#L346-L696)用二分搜索寻找接近篇幅目标的前缀。
- **上下文与失败**。地图供提示使用，文件标签缓存与对话记忆分开。长文本可抽样估算 token。没有聊天文件时允许扩展篇幅，递归出错时将 max_map_tokens 置零。历史报告 [#752](https://github.com/Aider-AI/aider/issues/752)涉及地图超出预期。预算应按实际装配后的请求复核。
- **验证**。构造同名接口、被大量调用的工具类和低频异常出口。固定阅读字节，比较纯文本和地图引导的异常出口覆盖率。即使地图失效也保留文本入口，记录降级。任何只有地图片段的结论均不能登记为原文证据。

## Serena · 让模型按需展开符号

[符号工具](https://github.com/oraios/serena/blob/15c49a362957deeb31adacabe482ec1e32b1667c/src/serena/tools/symbol_tools.py#L45-L237) · [记忆工具](https://github.com/oraios/serena/blob/15c49a362957deeb31adacabe482ec1e32b1667c/src/serena/tools/memory_tools.py) · [组件许可](https://github.com/oraios/serena/blob/15c49a362957deeb31adacabe482ec1e32b1667c/LICENSE)

- **路径**。可先用 GetSymbolsOverviewTool.apply 查层级，再由 FindSymbolTool.apply 把名称路径、文件范围、类型与是否含函数体传给 LspApi.find_symbol。FindReferencingSymbolsTool 和 FindImplementationsTool 可分别补引用与实现。这是调用方可选的调查顺序，各工具可单独调用。
- **上下文与失败**。工具描述提供参数语义，max_answer_chars 限单次响应，轮次及历史由客户端控制。独立的记忆读写工具无需随符号工具开放。[#1593](https://github.com/oraios/serena/issues/1593)报告 Clojure 符号信息陈旧，[#363](https://github.com/oraios/serena/issues/363)报告 Kotlin 工程请求超时。二者都可能让模型提前停止查找。
- **验证**。准备同路径两版代码并移动方法，强制旧服务响应，核对提交与行段哈希，失配时重建或退回文本。超时记未知。先审查语言服务是否启动构建、联网或写缓存。按所引版本，SolidLSP 为 MIT，Serena 应用为 GPL-3.0-or-later，组合发行需单独审查。

## LocAgent · 从关键词走到依赖图

[索引与启动](https://github.com/gersteinlab/LocAgent/blob/4935b557326c154bad8e8dcf3747cc8d32d1f387/README.md) · [搜索循环](https://github.com/gersteinlab/LocAgent/blob/4935b557326c154bad8e8dcf3747cc8d32d1f387/auto_search_main.py#L73-L284) · [进程与重试](https://github.com/gersteinlab/LocAgent/blob/4935b557326c154bad8e8dcf3747cc8d32d1f387/auto_search_main.py#L296-L417) · [Apache-2.0](https://github.com/gersteinlab/LocAgent/blob/4935b557326c154bad8e8dcf3747cc8d32d1f387/LICENSE)

- **路径**。可预建依赖图，另设 BM25 索引目录。run_localize 选函数调用或普通系统提示，按选项加入示例。get_task_instruction 的 include_pr 从 problem_statement 拆出标题与正文，不能据此推定引入了参考补丁。get_tools 可开关键词、实体和树结构遍历，子进程运行 auto_search_process，模型动作及观察回填消息。
- **上下文与失败**。部分模型分支把函数调用改写为文本交互。搜索函数默认上限 20 次迭代，外层 max_attempt_num 默认 1，父进程另有超时与结果队列处理。提示中要求不改文件，这条指令仍需由宿主工具权限落实。跨模型比较须记录工具描述、示例与协议转换。
- **验证**。给一个只含字段别名的公开例题，分别关掉关键词和图遍历。按入口、调用处、返回消费处记录首次出现轮次。图缺边时要求明确未解析关系，禁止据此排除候选实现。跨仓只返回待查调用点。

## SWE-agent · 观察、纠错与总预算

[单次执行](https://github.com/SWE-agent/SWE-agent/blob/0f3acafacabc0def8cc76b4e48acb4b6cf302cb9/sweagent/agent/agents.py#L965-L1248) · [重试器](https://github.com/SWE-agent/SWE-agent/blob/0f3acafacabc0def8cc76b4e48acb4b6cf302cb9/sweagent/agent/agents.py#L252-L327) · [MIT](https://github.com/SWE-agent/SWE-agent/blob/0f3acafacabc0def8cc76b4e48acb4b6cf302cb9/LICENSE) · v1.1.0

- **路径**。DefaultAgent.run 逐步调用 step，取经 history_processors 处理的消息，forward_with_handling 包装 forward，后者查询模型并处理动作。环境观察进入后续消息。格式错误可带纠错模板重新请求，终止性错误有自动提交路径。此处提交属于修复任务的候选补丁收集机制。
- **预算**。RetryAgent 根据累计费用与剩余额度调低下一次的实例上限，另检查超支。维护者[修复记录 #994](https://github.com/SWE-agent/SWE-agent/pull/994)涉及总费用超限处理。调用结束后才收到用量时，软件计数无法保证最后一步不超支。
- **验证**。只借用历史处理与分类终止。用模拟工具连续返回格式错误、超时和缺用量，检查纠错轮次也计入总账，未知账单保留预留，终止只输出部分发现。关闭执行命令、修改和自动交付路径。

## Agentless · 用固定阶段定位遗漏

[定位入口与参数](https://github.com/OpenAutoCoder/Agentless/blob/5ce5888b9f149beaace393957a55ea8ee46c9f71/agentless/fl/localize.py#L100-L359) · [MIT](https://github.com/OpenAutoCoder/Agentless/blob/5ce5888b9f149beaace393957a55ea8ee46c9f71/LICENSE)

localize_instance 先用 LLMFL.localize 猜文件，再从压缩骨架或原文定位函数，最后可用 localize_line_from_coarse_function_locs 展开行段。阶段间传预测位置和轨迹，提示输入可随阶段收窄。[参数](https://github.com/OpenAutoCoder/Agentless/blob/5ce5888b9f149beaace393957a55ea8ee46c9f71/agentless/fl/localize.py#L525-L575)中 top_n 默认 3，context_window 默认 10。前三级文件以外的目标可能无法进入后续步骤，skip_existing 还要求结果文件与输入版本对应。

**验证**。把关键定义放在候选第四位，比较固定前三与保留一次反向补查。分别记录文件入选、原文命中、解释成立三项。可将固定阶段作为自主策略的可解释对照组。

## Continue · 分开记录各类索引是否可用

[CodebaseIndexer](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/core/indexing/CodebaseIndexer.ts#L146-L205) · [目录更新](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/core/indexing/CodebaseIndexer.ts#L334-L643) · [Apache-2.0](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/LICENSE)

refreshCodebaseIndex 可进入 refreshDirs，后者调用 getIndexesToBuild。工厂支持分块、代码片段、全文和 LanceDB 嵌入索引。所查路径缺少嵌入模型或 IDE 设置时会提前返回空数组。这里的持久状态是索引，分块受模型上限约束，支持暂停与异常处理。没有任务提示、对话历史或总成本控制。

**验证**。独立提供无需嵌入的本地文本路径。用无模型、更新中断、索引就绪但无结果三种状态测试，前两种不能报告已核实无匹配。未经授权不启动远程嵌入，冷建成本与单题查询成本分列。

## LlamaIndex · 把向量结果还原为可检查的位置

[VectorIndexRetriever](https://github.com/run-llama/llama_index/blob/7735c135639c38700e7382420c993ac47a341cd2/llama-index-core/llama_index/core/indices/vector_store/retrievers/retriever.py#L92-L260) · [MIT](https://github.com/run-llama/llama_index/blob/7735c135639c38700e7382420c993ac47a341cd2/LICENSE)

_retrieve 按需生成查询向量，再组装 VectorStoreQuery。查询可带节点范围、过滤器和稀疏或混合检索参数。只返回 ID 的后端需要从文档库取回节点，随后生成 NodeWithScore。缺少节点和 ID 时可抛 ValueError，分数也可能为空。top_k 控制候选数，索引与文档库存储内容，任务提示、会话记忆和读取字节上限另由调用方控制。

**验证**。同一字段使用两个业务别名，并放入一份旧版近似文本。比较全文、向量及融合召回在相同候选量下的命中。强制后端返回过期 ID，检查读取层在取正文前验证仓库、提交、路径与权限。分数不得直接转换为结论置信度。

## Qwen Code · 国内开源终端智能体

[功能与工作方式](https://github.com/QwenLM/qwen-code/blob/4c2fcd2aeec5bc9842a42b69106b2248897a41ae/README.md#L169-L185) · [会话客户端](https://github.com/QwenLM/qwen-code/blob/4c2fcd2aeec5bc9842a42b69106b2248897a41ae/packages/core/src/core/client.ts#L4033-L4090) · [轮次检查](https://github.com/QwenLM/qwen-code/blob/4c2fcd2aeec5bc9842a42b69106b2248897a41ae/packages/core/src/core/client.ts#L5065-L5125) · [Apache-2.0](https://github.com/QwenLM/qwen-code/blob/4c2fcd2aeec5bc9842a42b69106b2248897a41ae/LICENSE)

通义千问团队的客户端提供自动记忆、技能、子智能体与 MCP。sendMessageStream 是流式输入入口，客户端维护会话计数、上下文压缩观察与循环检测相关状态。配置的最大轮次为正且已越界时可发出 MaxSessionTurns 事件。一次模型轮次可能触发多个工具，单看轮数无法确定读取量。

**验证**。将其作为提示与记忆隔离的参考。准备甲任务专属标记，在独立乙任务的请求和工具回放中搜索，要求零出现。禁用共享记忆、项目自动指令与自行派工，模拟上限事件并检查仍能返回未决问题。此建议不增加 M20 参评引擎。

## OpenHands · 从重复动作中止损

[前端与 Agent Server 分工](https://github.com/OpenHands/OpenHands/blob/c4c494a0bbb8472da8a44802b2c454f6c502dedc/README.md#L210-L235) · [前端仓 MIT](https://github.com/OpenHands/OpenHands/blob/c4c494a0bbb8472da8a44802b2c454f6c502dedc/LICENSE) · [SDK 会话配置](https://github.com/OpenHands/software-agent-sdk/blob/b8e0b9f0d7a57ca50096c5447bd957c98e96c770/openhands-sdk/openhands/sdk/conversation/impl/local_conversation.py#L318-L395) · [SDK MIT](https://github.com/OpenHands/software-agent-sdk/blob/b8e0b9f0d7a57ca50096c5447bd957c98e96c770/LICENSE)

所查版本将运行逻辑放在独立 SDK。[LocalConversation](https://github.com/OpenHands/software-agent-sdk/blob/b8e0b9f0d7a57ca50096c5447bd957c98e96c770/openhands-sdk/openhands/sdk/conversation/impl/local_conversation.py#L2939-L3065) 接收 send_message 追加的任务，run 推进 agent.step。会话可持久化事件与状态，支持每次运行的迭代限制、累计模型费用限制及 MCP 启动等待。[重复检测](https://github.com/OpenHands/software-agent-sdk/blob/b8e0b9f0d7a57ca50096c5447bd957c98e96c770/openhands-sdk/openhands/sdk/conversation/impl/local_conversation.py#L970-L1000)对重复动作报错可先提醒一次，再判断是否卡住。

**验证**。连续两次同参调用失败后只允许一次改策略机会，记录改变的参数、待查目标和新增行段。若仍无新证据则退出。恢复时核对权限与剩余额度，费用未知时禁止以完整预算重新启动。

## LangGraph · 按步骤汇合并行结果

[Pregel 执行循环](https://github.com/langchain-ai/langgraph/blob/4748a0f968a89d49985f1a5fdada93897e687afe/libs/langgraph/langgraph/pregel/main.py#L3108-L3180) · [MIT](https://github.com/langchain-ai/langgraph/blob/4748a0f968a89d49985f1a5fdada93897e687afe/LICENSE)

stream 路径用 loop.tick 推进步骤，先匹配已有缓存写入，再以 runner.tick 调度尚未写入的任务，传入 step_timeout。通道更新在步骤边界生效，超出递归上限可触发 GraphRecursionError。图节点自行定义提示与工具，检查点承载状态。步骤数无法约束同一步内的并行调用数。

**验证**。让两条路径同时发现同一下游，执行器以仓库、提交、权限范围、问题与调用条件去重。要求相同条件只派一次，不同条件分别保留。构造相互调用时既要限制深度，也要预留每个并发任务的最坏费用。恢复检查点不能恢复已被撤销的权限。

## M19–M21 · 三种运行时的证据边界

官方文档为动态来源，以下只说明可利用的接口。实际试点要记录二进制或依赖版本、配置摘要与运行日志。开源客户端许可不涵盖模型调用。

| 运行时与一手资料 | 控制路径、上下文与信号 | 必须由宿主验证的失败路径 |
| --- | --- | --- |
| [Codex CLI 非交互模式](https://developers.openai.com/codex/noninteractive/) · [Apache-2.0](https://github.com/openai/codex/blob/cca07d70f67e9b780f89a2d6fb81f755ba18b04c/LICENSE) | codex exec 接收任务，--json 导出 JSONL 事件，--output-schema 约束最终输出。独立配置目录与新会话承载本题提示 | 默认只读仍需验证目录可见性和原生工具清单。构造越界读取、事件流中断与子进程超时，要求零越界内容、无终态不计完成、停止后无遗留调用 |
| [Agents SDK Runner](https://openai.github.io/openai-agents-python/running_agents/) · [运行配置说明](https://openai.github.io/openai-agents-python/beta/running_agents/) · [MIT](https://github.com/openai/openai-agents-python/blob/459fa525129d34dbfebe025669888b609bea59de/LICENSE) | Runner.run 接收任务和工具，模型请求工具后回填结果，直至最终响应或终止。显式设置 max_turns 和 tracing_disabled，每题重建历史 | 模拟同轮多个工具，在第二次读取前撤权，要求拒绝后续调用并丢弃失权材料。检查追踪确实关闭，单独统计轮次、工具数和失败重试。测试版文档需按安装版本复核 |
| [Go SDK](https://github.com/openai/openai-go#retries) · [函数调用协议](https://developers.openai.com/api/docs/guides/function-calling) · [Apache-2.0](https://github.com/openai/openai-go/blob/7a720cb9c669a37a9fc170efecfc3f9a51fcdeba/LICENSE) | Responses.New 传提示、历史与函数定义，宿主验证调用并执行，按 call_id 回填 function_call_output，继续请求。历史、终止和凭据关联由宿主维护 | 所引客户端文档默认重试两次。外层已有重试时用 WithMaxRetries(0) 统一管理。模拟 429、断流与重复调用编号，核对请求次数、幂等和费用未知标记 |

**建议顺序**。先让三个适配器回放同一份公开模拟工具轨迹。能逐次审计权限、计量和终止的适配器再进入同题比较。若 CLI 原生工具不能经过统一授权与计量，单列诊断。SDK 适合验证工具协议，Go 适合检验现有执行器能否接管全部状态。这些是工程假设，尚无本项目胜负数据。

## 接入顺序与判定

| 优先级 | 最小改动与对照 | 验收指标 |
| --- | --- | --- |
| P0 | 每次候选、原文、发现记录关联 ID，先用公开合成样例回放异常 | 越权、撤权后回传、无凭据结论、未知费用填零均为 0 次。失败、截断、拒绝和已核实无匹配均可区分 |
| P1 | 同一文本基线分别增加地图、符号和一次反向补查 | 同预算逐题报告候选覆盖、原文覆盖、充分引证、错误及新增耗时。只有必要项净增且错误不增的方案进入下一轮 |
| P2 | 仅对自然语言与别名缺口试混合召回，单列建库成本 | 相同候选上限与读取量下，报告文本独有、向量独有和共同命中。若向量没有带来新增充分引证，暂缓引入 |

以上是研究筛选建议。分母按实际可评项报告，原题回归与未见样本分开。单仓发现仍由上层复核调用两端，保留 M18 原裁决。
