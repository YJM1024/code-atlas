# 代码图谱 · 开发交接

## 接手时先看什么

这是一套面向业务问询的多仓代码事实分析系统。用户想知道某项功能受哪些规则和配置控制，改动后哪些人、哪些流程会受到影响。系统应给出能直接用于业务沟通的正式答复，工程人员可逐项核对依据。首轮使用公开业务样例，不依赖原工作环境、内部服务或历史聊天记录。

**当前已有本地实现。** 从 [README](README.md) 启动 Go 服务和 React + TypeScript 工作台。共享的 CLI 在 `cmd/atlas`，单机存储、审批与恢复在 `internal/app`，适配器与分析器分别在 `internal/resource`、`internal/analysis`。本次验收见 [CA-PRO-01](docs/changes/CA-PRO-01/r1/change.md)，使用与复现见[运行手册](docs/本地运行与验证.md)。原 HTML 保留方案演示。

| 你要做的事 | 阅读位置 |
| --- | --- |
| 接手 P0–P7、E06–E14 与整改复核 | [交付报告](docs/changes/CA-LOOP-01/README.md) · [Spec Kit](specs/005-engineering-loop/quickstart.md) · [验收与限制](docs/sdd/QUALITY.md) |
| 接手 E01–E05、M28–M36 | [指标及数据来源](docs/metrics/README.md) · [引擎边界](docs/代码智能分析引擎设计.md) · [构建与复验](specs/004-intelligence/quickstart.md) · [报告和未通过项](docs/changes/CA-INTEL-01/README.md)。本地候选，未切换运行站点。预处理与分析按问题分离。勿把回放当作新模型实测。下轮先补调度遗漏和错证误拦截标注，再融合专项调研升级指标及度量平台 |
| 接手 M22–M27 智能分析与评测 | [SDK 设计](docs/智能分析工作流设计.md) · [规格与计划](specs/003-sdk-workflow/plan.md) · [启动与复核](specs/003-sdk-workflow/quickstart.md) · [评测结论](docs/changes/CA-SDK-01/README.md)。服务端 `-sdk` 指定 Worker。工具和 RPC 在 `internal/raa`、`internal/sdk` 及 `scripts/sdk`，跨仓调度和证据进入 `internal/analysis` 与 `internal/app`。隔离验证，保留历史发布裁决 |
| 弄清用户原意、后来改口的地方 | [需求演变与设计决策](docs/需求演变与设计决策.md) |
| 开始工程变更或验收 | 先看[领域规范接入表](docs/sdd/README.md)，按改动选[规则 ID](docs/sdd/RULES.md)，再查[通用门禁](sdd/STANDARD.md)和[文件交接](sdd/WORKFLOW.md)。不必每次加载全部规范 |
| 查最新产品约束及验收用例 | [场景工作流与代码事实查阅设计](docs/场景工作流与代码事实查阅设计.md)。与原 HTML 重叠的规则以此为准 |
| 接入多仓环境、拉取代码或调用分析 Agent | [代码环境与适配层设计](docs/代码环境与适配层设计.md)，含接口、无目录时的发现路径和首期验收用例 |
| M19–M21 复跑单仓 Agent、核对运行时选择 | [设计](docs/单仓代码分析Agent设计.md) · [Spec Kit](specs/002-repository-agent/spec.md) · [运行约定](specs/002-repository-agent/quickstart.md) · [对比报告](docs/changes/CA-RAA-01/README.md)。执行入口为 `scripts/raa/agent.py`，只读工具在 `internal/raa`，Go 控制循环及 MCP 在 `cmd/raa`。未替换产品工作流 |
| 看完整方案 | [单页 HTML](docs/多仓代码事实分析系统-整体方案.html)，下载后在浏览器打开。源码托管网站可能只展示文本 |
| 改产品交互或外部 Agent 调用方式 | 方案 01–05、12、15、20 |
| 定义四层实体、表格引用、单仓流程 | 方案 06–09、16，结合验收手册的 E1–E5 复核引用层次 |
| 设计调度、上下文与持久化 | 方案 10–16、21 |
| 设计评测、监控和发布 | 方案 17–21 |
| 开始公开案例验证 | [订单限额验证手册](docs/订单限额验证手册.md) 和方案 22–24 |

## 现在已经定下来的事

- **场景**是长期容器。执行中、已完成、已废弃属于具体版本。发布和流程回滚都升级场景版本。已发布后修改需求走需求变更。场景版本、阶段实例、运行、发布次数和各实体版本分别计数。
- **执行历史**单线追加，流转后旧节点冻结。退回到早先阶段要追加新节点。可以在一次试点中比较多个草案。
- **试点**可以从任何可用线索开始。预览只为讨论，原始试点对话、分析轨迹及草稿不进入正式存储。明确采纳的需求与产出设计才可转为生产输入。
- **双层工作流**。外层管理从讨论到监控的七个阶段，内层按发现追加仓库或接口分析任务。执行器统一调度，Agent 在需要理解与判断的节点工作。程序处理确定性任务，人工保留正式审批权。
- **资源接入与分析**。多个场景可复用代码环境，运行固定环境修订和仓库提交。首期由 GitHubAdapter 提供只读工作区，FileServiceCatalogAdapter 提供候选映射。允许不配目录，通过代码检索补查。工作流通过 `analyze_repository` 调用 AgentCodeAnalyzer，统一决定是否追加任务。
- **相邻层引用**。Requirement → Conclusion → Evidence → Source。需求可递归分组。场景或需求的直接子项不能混挂需求与结论，只有叶子需求直连结论。单句或单段恰好一条 Evidence，表格可按行、列、单元格引用。禁止从 Citation 跳到 Source。实体自带版本字段，同一对实体的引用版本不可回退。
- **单仓流程**。每个 Source 属于一个仓库、一个固定提交和一个入口。列出声明范围内的函数和控制流直至各个出口，保留未知与异常，不保存源码快照。跨仓连接归 Evidence。
- **入口一致**。网页与 CLI 共享后端和权限。用户可只与外部 Agent 对话。CLI 可读状态、提交动作、等待和取回结果，不得绕过审批。
- **评测与持续更新**。同时衡量答复质量、时间、成本和稳定性。被发布的事实是回归样本的候选，进入黄金集还要独立复核。监控检查成功结束后，按需启动分析。业务变化由代码分析判定，候选获批前保留原基线。

## SDD 规范的交付范围

[通用框架 1.0](sdd/README.md) 可独立复用。[项目扩展 1.0](docs/sdd/README.md) 定义领域约束、验证反例和评测交接。产品行为以相应设计原文为准。软件工程门禁、产品的外层业务流程和事实发布审批各自独立。

从仓库根运行 `python3 -B sdd/test_check.py` 和 `python3 -B docs/sdd/verify.py` 可复核规范样例。通用分页案例使用模拟回执。[订单计划](docs/sdd/orders/change.md) 只演示到 G2，包含 5 条验收条件和 12 项计划检查，尚未执行产品测试。查看单条证据索引用 `python3 -B docs/sdd/verify.py --id E2`。原型验收保留在 CA-DEV-01。当前项目使用 [Spec Kit 项目宪法](.specify/memory/constitution.md) 和 [001-universal-atlas](specs/001-universal-atlas/plan.md)。

## 当前交付状态

已执行到 M18。[三轮复验与未通过项](docs/changes/CA-PRO-01/README.md)须与实现一同查看。仅保留隔离预览，未获得专业版发布批准。继续开发时保留独立未见集，原盲测仅用于同题回归，任何失败不得通过修改判据消除。

## 接手重点

1. 先查[工作进度](specs/001-universal-atlas/tasks.md)与[公开试点](docs/changes/CA-PRO-01/public-index.md)。公开样本不能作为产品默认数据。测试样本、留出集与正式代码隔离。
2. 复核多问题、同组子需求、表格列、来源区间与单线回滚。引擎和本机模型只能提出候选，审批前必须核对语义。跨仓弱关联不证明调用。
3. 使用独立私有工作区。升级先备份，切换后核对基线、权限和未完成任务。未实现跨格式自动迁移、企业身份、多节点协调和线上运行时验证。局域网 Mac 联测与 Windows Edge 实机必须分开记录。
4. 本轮授权限本地开发与验证。提交、推送、上线、付费模型与真实业务审批另行核权。
