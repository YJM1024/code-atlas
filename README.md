# 代码图谱 · Code Atlas

代码图谱是一套面向业务问询的多仓代码事实分析系统。从一个问题出发，跨仓库分析代码、接口与配置，给出业务结论和逐条可复核的代码依据。

## P0–P7 · 持续评测

参见[工程闭环设计](docs/持续评测与工程闭环设计.md)、[指标 2.0](docs/metrics/V2.md)、[交付和对照报告](docs/changes/CA-LOOP-01/README.md)及[离线度量台](docs/changes/CA-LOOP-01/measurement.html)。复验入口为 `python3 -B docs/sdd/verify.py --measurement-run rc1`。公开回归、合成挑战和生产终判分别记录。

## M36 · 历史离线候选

[代码智能引擎](docs/代码智能分析引擎设计.md)与[指标 V1.0](docs/metrics/README.md)已接入。可在运行结果中展开「分析依据与待核」，或通过 [atlas index 离线生成提交快照](specs/004-intelligence/quickstart.md)。[同条件对比](docs/changes/CA-INTEL-01/README.md)中，40 题有 35 题保留了全部必要位置，36 题启动了必要协作仓。后者未达 97% 目标，可信解答率未测，继续限制发布。

## 在本机运行

使用 macOS 或 Linux、Go 1.23+、Git、Node.js 22.18+ 和 npm。从仓库根目录执行以下命令。

```sh
npm ci --prefix web
npm --prefix web run build
mkdir -p bin
go build -o bin/atlas ./cmd/atlas
bin/atlas serve
```

打开[本地工作台](http://127.0.0.1:8080)，先在「代码环境」添加仓库与版本，再新建场景，填写问题、入口仓和可选线索。默认是空工作区。使用已有数据时请另选 `-data` 新目录，格式 2 与原型分开保留。支持 GitHub、GitLab.com、OpenDev 和 Android Gitiles 的公开仓库。默认本机静态分析，可选本机模型。

在「代码事实库」沿需求、结论、证据与来源核对判断、路径和未解项。负责人使用数据目录内的 `owner.key` 批准。业务发布仅在该工作区生效。另一个终端可使用 `bin/atlas health` 和 `bin/atlas state`。同局域网 Windows 访问、模型接入、接口、备份和恢复见[运行手册](docs/本地运行与验证.md)。

## 新会话从这里开始

1. 先读 [开发交接](HANDOFF.md)，了解当前进度、已定边界和下一步。
2. 阅读 [场景工作流与代码事实查阅设计](docs/场景工作流与代码事实查阅设计.md)，了解四个产品入口、单线历史、监控顺序、级联查阅和自动准出规则。文末有开发验收用例。
3. 阅读 [代码环境与适配层设计](docs/代码环境与适配层设计.md)，了解仓库拉取、服务定位、单仓 Agent 分析和跨仓调度怎样配合。
4. 查阅 [需求演变与设计决策](docs/需求演变与设计决策.md)，理解讨论中的修正、取舍和待定项。
5. 对照 [订单限额验证手册](docs/订单限额验证手册.md)，从真实的多仓代码位置复核首个候选案例。
6. M19–M21 见[单仓 Agent 设计](docs/单仓代码分析Agent设计.md)、[命令行使用](specs/002-repository-agent/quickstart.md)和[三种 Harness 同题评测](docs/changes/CA-RAA-01/README.md)。实验独立运行，不改变工作台默认分析方式与专业版发布结论。
7. M22–M27 见[SDK 工作流设计](docs/智能分析工作流设计.md)、[启用与回退](specs/003-sdk-workflow/quickstart.md)和[改进前后评测](docs/changes/CA-SDK-01/README.md)。静态分析仍是默认路径。仅在服务端明确启用 SDK 后，才会向模型提供获准的代码片段并产生 API 费用。

## 开发与验收规范

| 目的 | 入口 |
| --- | --- |
| 在本项目准备变更 | [代码图谱领域规范](docs/sdd/README.md) · [规则编号与反例](docs/sdd/RULES.md) · [事实评测](docs/sdd/QUALITY.md) |
| 确定谁读、谁写、如何交接 | [分步文件流转](sdd/WORKFLOW.md) · [16 个专业领域](sdd/DOMAINS.md) · [模板](sdd/TEMPLATES.md) |
| 在其他项目复用 | 复制 [sdd/](sdd/README.md) 整个目录，含许可、示例和离线检查器。项目专有内容留在 [docs/sdd/](docs/sdd/README.md) |

从仓库根运行 `python3 -B sdd/check.py docs/sdd/orders` 查看订单限额的需求追踪矩阵，运行 `python3 -B docs/sdd/verify.py` 检查条款与示例。需要 Python 3.10 或更高版本，无第三方依赖。两项检查都不会启动业务分析。

## 设计文档

[产品与技术整体方案](docs/多仓代码事实分析系统-整体方案.html) 保留原版单页 HTML。涉及场景工作流、事实查阅和适配层的更新，以对应的 Markdown 设计为准。将 HTML 保存在本地后用浏览器打开即可阅读，无需安装依赖或启动服务。访问文中的公开源码与参考资料需要联网。

| 阅读目的 | 章节 |
| --- | --- |
| 了解使用场景、产品功能树、网站与 CLI | 01–05 |
| 查看四层实体、引用约束和跨仓影响分析 | 06–09 |
| 阅读技术能力树、后端、两层工作流、接口和存储设计 | 10–16 |
| 评审质量、速度、成本、稳定性、审批及运行保障 | 17–21 |
| 核对订单限额案例、公开样例和实施路线 | 22–24 |

在页面内按 `Ctrl+K` 或 `⌘K` 搜索，点击示例中的证据编号可逐层追溯到代码位置。

本轮[专业版验收记录](docs/changes/CA-PRO-01/README.md)列明可用范围和未通过项。当前工程以 [CA-PRO-01](docs/changes/CA-PRO-01/r1/change.md) 为准。先读[项目宪法](.specify/memory/constitution.md)、[规格](specs/001-universal-atlas/spec.md)与[任务清单](specs/001-universal-atlas/tasks.md)。[CA-DEV-01](docs/changes/CA-DEV-01/r1/change.md) 保留原型验收历史。HTML 中的目标架构和容量指标用作设计参考。静态关联和模型草稿需按证据核对，不能直接推定部署结果。
