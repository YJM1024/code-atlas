# 代码智能分析领域调研

**从读懂一个仓库，到解释一条跨服务业务规则。** 本报告先研究外部项目，再把证据和取舍用于代码图谱的开发决策。

2026 年 12 月 18 日　·　V1.0　·　静态调研　·　[打开离线单页](report.html)

| 研究领域 | 项目与工具 | 源码走读 | 论文 |
|---|---|---|---|
| 16 | 145 | 20 | 44 |

## 先读这三个发现

1. **寻找代码、解释条件、证明结果是三件事。** [Sourcegraph](projects/P122.md) 可以把读者带到声明，[Go x/tools](projects/P034.md) 可以缩小候选实现。要回答“限额下降后还会不会配送”，还需把支付判定、调用方异常和后续出口接起来。[查看三仓案例](technologies/05.md)。
2. **同样叫图，能回答的问题差别很大。** [GitNexus](projects/P001.md) 组织代码关系，[GraphRAG](projects/P045.md) 归纳文档主题，[服务地图](projects/P144.md) 呈现时间范围内的运行观察。选型前先确认图中的边从何而来。[查看架构对照](comparisons/03.md)。
3. **最有用的交付是能被逐条复查的回答。** 调查工具要留下实际读取的位置、没核实的前提和可能推翻结论的例外。对代码图谱，优先打通协作仓定位、条件与副作用配对、错证阻断，再决定是否引入额外存储。[直接看选型表](atlas/02.md)。

## 八部分阅读路线

| 部分 | 主要问题 | 入口 |
|---|---|---|
| 一　行业全景 | 这个行业在解决什么，走到哪一步 | [全景](industry/01.md) · [演变](industry/02.md) · [国内外场景](industry/03.md) |
| 二　领域综述 | 每个领域有哪些代表和失败边界 | [从问答开始](domains/01.md) · [16 个领域速查](comparisons/01.md) |
| 三　项目全库 | 每个项目做什么，强弱在哪里，哪些值得借鉴 | [145 项完整目录](projects/00.md) |
| 四　核心技术专项 | 不同项目怎样处理同一技术问题 | [检索](technologies/01.md) · [语义](technologies/02.md) · [智能体](technologies/03.md) · [上下文](technologies/04.md) · [规则](technologies/05.md) · [跨仓](technologies/06.md) · [引证](technologies/07.md) · [更新](technologies/08.md) |
| 五　横向比较 | 相同目标下选择哪条路线 | [总览](comparisons/01.md) · [产品](comparisons/02.md) · [架构](comparisons/03.md) · [智能体](comparisons/04.md) · [分析](comparisons/05.md) · [成熟度](comparisons/06.md) · [许可](comparisons/07.md) · [综合](comparisons/08.md) |
| 六　论文研究 | 论文中的结论能迁移多远 | [44 篇论文与 7 处精读](papers/论文与评测综述.md) |
| 七　开发建设 | 代码图谱已有何基础，后续做什么 | [差距](atlas/01.md) · [决策](atlas/02.md) · [架构](atlas/03.md) · [组件](atlas/04.md) · [路线图](atlas/05.md) |
| 八　资料来源 | 如何核对项目、版本和原始实现 | [范围与索引](references/01.md) · [文件标识](references/02.md) · [术语](references/03.md) |

## 范围与复核

项目库由 121 个原始仓库及 24 个补充条目组成。S 级 20 项，A 级 48 项，B 级 77 项。级别表示调研深度。报告采用定向抽样，包含相邻领域的工具和标准，未统计市场份额。所有对外部产品的效果判断限于公开资料及静态分析。第七部分引用代码图谱已有记录。本次没有运行被调研产品、模型或基准。

[验收报告](acceptance.md) · [逐项目得分](quality/projects.md) · [冻结规则](quality/rubric.md) · [构建与核对](quality/rebuild.md)
