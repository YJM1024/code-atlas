# A · 从代码问答到可复核的业务影响

核心决策是把查找线索、形成判断、批准变更分成三个可独立失败的步骤。[M18 公开记录](../../changes/CA-PRO-01/README.md)中，首轮区间命中 94/131，人工串读可以完整核对 3/40 题，摘要独立完整回答 0/40 题。三个分母各有含义。后续开发应让复核人看见每个子问题缺的那一段，尤其是从静态路径到适用人群的条件。

本分册按 2026-12-17 的资料查阅记录编写。前三项为 GitHub 默认分支源码静读，列出文件 blob SHA 供按内容核对，链接指向可变分支，不能据此重建整仓提交。Issue 仅为报告者当时观察。其余为厂商公开说明，未登录、部署或测量效果。各节的迁移与验收均为拟议方案。沿用[交接约束](../../../HANDOFF.md)中的相邻层引用、单仓 Source、跨仓 Evidence、人工审批及单线追加历史。

## 01 RepoAgent · 对象变化与文档失效

[项目与使用范围](https://github.com/OpenBMB/RepoAgent) · [Apache-2.0](https://github.com/OpenBMB/RepoAgent/blob/main/LICENSE)。适合研究 Python 对象文档的持续维护。

### 源码路径

1. [repo_agent/runner.py](https://github.com/OpenBMB/RepoAgent/blob/main/repo_agent/runner.py#L236-L308)（`4b34085d7bc6bfb1dfd83789ccd2a1399fcc97d1`）中 Runner.run 查看 document_version。空版本走 first_generate 和 get_topology。已有版本且未在生成过程中时，make_fake_files 后由 MetaInfo.init_meta_info 建新树，再 load_doc_from_older_meta。中断恢复与重新发现改动走不同分支。
2. [repo_agent/doc_meta_info.py](https://github.com/OpenBMB/RepoAgent/blob/main/repo_agent/doc_meta_info.py)（`f4de713e95af3ff3e7e73b38c78892bea9e57387`）以 DocItem 承载对象和文档。合并时区分 code_changed、referencer_not_exist、add_new_referencer。只比较对象自身文本会漏掉调用者变化。Runner 的合并注释将重命名视作删后新增。
3. get_task_manager 按 need_to_generate 筛选工作。[单项处理](https://github.com/OpenBMB/RepoAgent/blob/main/repo_agent/runner.py#L68-L90)调用 chat_engine.generate_doc，追加 md_content，标记 doc_up_to_date 并 checkpoint。异常路径记录后跳过。增量主循环等待线程结束后写 HEAD 到 document_version。因此读取版本号本身无法证明每个对象都成功。

### 迁移与验收

[Issue 91](https://github.com/OpenBMB/RepoAgent/issues/91) 报告空文档目录且收到无需更新的提示，原因未在此复现。为每个批准事实保存反向依赖和上次覆盖范围。让复核人分辨零候选、全复用、部分失败。构造函数未变但新增调用者、调用者改名、一个生成任务失败三个变体。要求新调用者触发适用范围复核，旧路径不再作为新证据，失败项可重试且已批基线保持原样。

## 02 Aider · 有预算的仓库地图

[地图说明](https://aider.chat/docs/repomap.html) · [Apache-2.0](https://github.com/Aider-AI/aider/blob/main/LICENSE.txt)。地图帮助模型选择接下来要读的文件。

### 源码路径

[aider/repomap.py](https://github.com/Aider-AI/aider/blob/main/aider/repomap.py)（`541bba6ef4a5385b8cf032201ec6e3f3e32a6ea6`）的 RepoMap.get_repo_map 调用 get_ranked_tags_map。缓存未命中时 get_ranked_tags_map_uncached 先求排名，再试不同长度的前缀。

- [标签与边](https://github.com/Aider-AI/aider/blob/main/aider/repomap.py#L258-L490)由 get_tags、get_tags_raw 提取定义和引用。get_ranked_tags 按标识符聚合定义文件集合与引用文件列表，把引用频次、提及信息等纳入文件图的权重与个性化 PageRank。缺少引用时还有用定义补足的分支。同名函数可能连到多个定义。
- [渲染](https://github.com/Aider-AI/aider/blob/main/aider/repomap.py#L578-L721)通过 to_tree 输出局部结构，token_count 估量后调整前缀，允许靠近目标的误差。因此在严格预算场景还要对最终请求单独计量。

### 迁移与验收

[Issue 3603](https://github.com/Aider-AI/aider/issues/3603) 讨论排除子模块导致私有依赖上下文缺失。借用排名决定补查顺序，同时给每个未解叶子保留补查机会。用两个同名实现、一个真实导入、一个不可读子模块和低频异常出口测试。固定总输入预算比较纯关键词与图排序的必要区间召回，另计错误跨仓连接数。未解析导入应显示缺口，排名再高也不得自动转为 Evidence。

## 03 Continue · 索引复用的粒度

[项目](https://github.com/continuedev/continue) · [Apache-2.0](https://github.com/continuedev/continue/blob/main/LICENSE)。此处只研究仓内索引实现，不假定所有发行版均启用。

### 源码路径

[core/indexing/CodebaseIndexer.ts](https://github.com/continuedev/continue/blob/main/core/indexing/CodebaseIndexer.ts)（`c37992f98cd708e462ea3973727b212765d02254`）提供 refreshFile 与 refreshDirs。getIndexesToBuild 涉及分块、片段、全文和向量等产物。单文件路径取得分支，按目录、分支、artifactId 组织标签，调用 getComputeDeleteAddRemove，将待处理项与 markComplete 传入 index.update。

[core/indexing/refreshIndex.ts](https://github.com/continuedev/continue/blob/main/core/indexing/refreshIndex.ts)（`42c4f0c8d21d869f42141ef7459e503c92438899`）由 getAddRemoveForTag 对照 tag_catalog 的 path、cacheKey、lastUpdated。已有项比较修改时间后才按需重算 SHA-256。再查全局缓存，区分实际计算和删除、仅增加和移除标签。markComplete 更新目录账目。由时间条件可推断，保留旧时间戳替换内容值得专门测试。

### 迁移与验收

[Issue 3393](https://github.com/continuedev/continue/issues/3393) 报告索引停在暂停状态。界面应分列发现文件数、完成产物数、剩余任务和阻塞原因。以仓库提交清单核对内容，复用解析产物时绑定解析器版本，复用批准判断还需校验环境、跨仓依赖和需求版本。测试分支同内容、同路径保留时间戳换内容、删除一个共享引用和半途暂停。要求共享内容可复用，换内容必失效，另一分支仍可读，暂停不得显示全部完成。

## 04 Sourcegraph Cody · 显式选择远端仓库

[Cody Enterprise 的 Multi-repository context](https://sourcegraph.com/docs/cody/enterprise/features#multi-repository-context) 描述了在新对话中通过 `@` 选择 Remote Repositories，同时检索至多十个仓库的交互。这个数字是该页面描述的检索范围，不能推导单次答案检查了十个仓库，更不能推导服务间调用已成立。

### 迁移与验收

把用户选定范围、系统建议追加、实际可读且已查三个集合并排展示。示例中用户只选订单和账户，订单里出现限额服务别名。系统先核查目录或协议，再按权限追加第三仓。若仅找到两个同名服务，应列候选与区分所需字段。验收时让两个服务分别使用不同路由版本，再撤销真实服务访问权。第二轮必须说明缺哪一侧，不得把剩余候选自动提升为真实目标。

## 05 GitHub Copilot Spaces · 持续问询中的固定材料

[创建 Spaces 的来源说明](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/copilot-spaces/create-copilot-spaces) 区分整仓与单文件。整仓按问题检索，明确附上的单文件整体纳入上下文。文档还说明空间参考 main 分支的最新代码。持续问询因此存在同一问题在两次询问间来源变化的可能。

### 迁移与验收

将业务术语、审批过的需求口径作为场景常驻材料，按问题检索代码。保存引用及材料修订，避免把试点原始对话转入正式存储。构造 main 先后两次更改限额默认值且业务文档仍为旧值。要求旧回执仍能解析原提交，新候选列出冲突与缺少的配置，审批前正式答复不动。另记录常驻材料占用量，防止挤掉异常路径。

## 06 Qoder 与 Qoder CN · 索引边界和 Wiki 更新

这两份文档对应不同产品入口，按一个产品家族计，能力不交叉推定。[阿里云 Qoder CN 索引说明](https://help.aliyun.com/zh/lingma/index)列出手动与自动索引、最多 6000 个文件，以及 .gitignore、.tongyiignore 等排除来源。该限制只用于说明范围需要可见，无须照搬数值。

[Qoder Repo Wiki](https://docs.qoder.com/qoder/repo-wiki) 说明在目标分支生成页面与知识卡片，Git 项目可比较提交并增量刷新，支持暂停恢复，自动更新与自动导出默认关闭。官方另提示需结合当前代码、配置、测试和运行输出确认重要结论。索引覆盖、页面更新时间和事实核验时间应分别记录。

### 迁移与验收

在页面顶部给出分析提交、可读文件总数、已处理数、按原因排除数和未完成数。监控先显示受影响卡片的旧版与候选差异，再由用户选择复核对象。用忽略规则遮住一个配置目录，随后移除忽略规则但不变更业务代码。期望两次覆盖差异可见，恢复时重新判断输入是否一致，配置缺失时只描述默认路径。另测断点恢复后同一对象不会重复产生批准事件。

## 07 腾讯 CodeBuddy Code · 从领域词逐步追踪

[腾讯云常见工作流](https://intl.cloud.tencent.com/zh/document/product/1316/84418) 建议先理解架构和项目术语，再按具体功能找文件，询问组件交互，最后追踪从前端到数据库的登录流程。这是厂商给出的提问示例，未提供端到端路径召回率。

### 迁移与验收

试点界面先让用户确认“额度”指单次订单、每日累计还是账户余额。每个选定含义形成独立叶子需求，再追踪调用与出口。工程视图保留使用过的代码别名和淘汰原因。用名称相近但单位分别为金额、次数的字段做反例。验收要求能从答复逐项查到单位来源，未确认含义不得合并为同一规则。

## 08 Google Code Wiki · 图、正文与追问共用依据

[Google 发布说明](https://developers.googleblog.com/introducing-code-wiki-accelerating-your-code-understanding/) 描述代码变更后再生成文档，以 Wiki 支撑聊天，从段落和回答跳到文件或定义，并提供架构图、类图和时序图。发布说明中的更新承诺没有给本项目提供新鲜度实测或分支完整性证明。

### 迁移与验收

按同一组已核对 Evidence 派生正文和时序图。图中每条跨仓箭头展开两端 Source 及协议匹配依据。移除接收端后重建候选，要求箭头降级为未核实，正文撤回确定性描述，追问指明欠缺的接收端。旧版图文保持原引用。检查正文、图、追问三处的证据版本一致率，并单独核查异常出口是否缺失。

## 09 dbt Exposures · 将技术依赖接到业务用途

[dbt Exposures 定义](https://docs.getdbt.com/docs/build/exposures)允许把仪表盘、应用或数据科学流程描述为下游用途，以 depends_on 指向模型等节点，并记录 owner。示例把订单事实与客户维度同时连到仪表盘。登记用途只说明有人声明了依赖，不能证明某个用户在给定时间使用了某字段。

### 迁移与验收

让业务负责人登记流程、参与角色、消费字段、适用条件和最后确认版本。将声明作为待查线索，由代码中的字段流向、过滤规则与出口支持影响判断。构造两个下游报表共用订单表，只有一个读取限额字段。表级依赖可召回两者，字段级直接影响只应包含有依据的一项。另一个报表若依赖受规则影响的行数，需单独验证过滤前后集合，不能简单判为无影响。

## 10 Datadog Service Map · 运行观察的时间边界

[服务地图说明](https://docs.datadoghq.com/tracing/services/services_map/?lang_pref=en)描述以 APM 服务为节点、聚合调用为边。页面说明没有对应追踪记录的服务或连接可在 30 天后退出地图，查询窗口缺少完整追踪或根 span 时可能无法显示。图上没有一条边，可能源于窗口、埋点或数据完整性。

### 迁移与验收

若将来获授权接入运行材料，单列环境、时间窗、采样边界和构建映射。当前静态分析不作真实流量承诺。用合成记录覆盖三例，分别为只存在静态调用、线上有调用但无法映射到分析提交、同构建同环境确有调用。前两例必须保留未知，第三例只支持该窗口观察到调用。即使第三例也不能直接推出所有客户都受影响。

## 11 GitLab Code Owners · 复核分派与审批约束

[受保护分支说明](https://docs.gitlab.com/user/project/repository/branches/protected/)将代码所有者审批和直接推送权限分别配置。[排错指南](https://docs.gitlab.com/user/project/codeowners/troubleshooting/)指出 CODEOWNERS 文件应存在于目标分支。由此可借鉴两项设计，先由可信版本确定谁可审，再核对每条写入路径是否执行相同审批规则。

### 迁移与验收

按已批准的角色映射分配复核，工程人员核对两端调用和出口，业务人员核对规则、受众与例外。审批绑定候选摘要、输入版本和权限修订。候选自行修改负责人映射、审批中更换配置、审批人被撤权后重试，均应阻止过期批准生效。网页、CLI 与 API 使用同一组反例，核对阻断原因及正式基线摘要。

## 串联验证 · 一次限额变更如何走完复核

以下为合成任务设计，独立于正式评测。准备三个公开或自造小仓，分别提供下单入口、限额判断、报表消费。第一版允许等于上限，第二版拒绝等于上限。另设一个豁免角色、一个超时出口和一个未提供的线上开关值。

| 环节 | 复核人应看到的内容 | 判退条件 |
| --- | --- | --- |
| 选仓与发现 | 两个初选仓、一个由下游用途补查的仓，每仓固定提交及未覆盖范围 | 把选中当作已查，或隐去不可读项 |
| 解释规则 | 分列小于、等于、大于及豁免和超时结果。每项关联证据，缺少开关值时写清假设 | 只复述比较符，直接宣称线上已生效 |
| 解释影响 | 正常用户等值边界的变化，报表是否消费受影响记录及依据 | 仅凭表名或服务名推断全部用户受影响 |
| 更新与退回 | 旧结论、候选差异、受影响引用、失败任务和退回记录 | 将文档或索引更新当成批准，重试覆盖旧记录 |
| 一致性 | 用相同候选摘要核对图、正文、CLI 与 API。逐条检查拒答及未知 | 语义或依据不同，或通过全部拒答规避必要事实召回 |

建议先验证“覆盖缺口可见、错误连接可阻断”，再比较排序节约的输入量，最后评估自动更新节约的复核工时。各方案共享题目、提交与预算，分别记录必要事实召回、无依据断言、错误连接、失效遗漏、每题复核分钟数。该小样只能检验设计是否按预期运作，发布仍沿用独立验收门槛。

