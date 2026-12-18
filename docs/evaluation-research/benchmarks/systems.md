# 八组运行、变更与数据基准

用于检验基础能力与实验设计。这里的“语言”区分实现接口与样本内容。许可说明只记录原始材料明确给出的范围，第三方数据、生成器、商标及正式成绩发布的条件要分开核实。

|标识及规模|任务、真值、计分|资源、语言与许可|迁移及局限|
|---|---|---|---|
|**SB01** [TPC-H 2.18.0](https://www.tpc.org/tpc_documents_current_versions/pdf/tpc-h_v2.18.0.pdf) 22 条查询|决策支持，按规范验证输出，分单流、多流与刷新，综合 QphH@Size|SQL，数据按比例生成，要求声明配置和规模。规范及工具受 TPC 条件约束|借用固定快照、校验答案后再测速度，不把改编任务称为官方成绩|
|**SB02** [TPC-DS 3.2.0](https://www.tpc.org/tpc_documents_current_versions/pdf/tpc-ds_v3.2.0.pdf) 99 个模板|复杂分析与数据维护，模板替换、校验、吞吐与维护阶段，见 §4 和指标章节|SQL，需数据生成和存储，遵循 TPC 工具及披露条款|同一模板改参数按一个题族分组，避免训练测试两侧共享模板|
|**SB03** [YCSB](https://github.com/brianfrankcooper/YCSB/wiki/Core-Workloads) A–F 六种核心负载|键值读写、扫描与读改写，配置操作比例，记录成功、吞吐和尾延迟|Java 驱动，记录数和操作数可调，工具 [Apache 2.0](https://github.com/brianfrankcooper/YCSB/blob/0.17.0/LICENSE.txt)|可借 50/50 等混合输入，须另建读后值真值。不能模拟问题推理|
|**SB04** [ClickBench](https://github.com/ClickHouse/ClickBench) 43 条查询|真实流量来源数据上的构造查询，比较装载、空间和逐查询耗时；需另验等价结果|SQL，多引擎与磁盘，仓库 [CC BY-NC-SA 4.0](https://github.com/ClickHouse/ClickBench/blob/main/LICENSE)，未推断独立数据权利|适合监控明细聚合。首轮和复用轮分列，勿按单一最快值承诺服务|
|**SB05** [LDBC SNB](https://ldbcouncil.org/benchmarks/snb/) 两大工作负载，取 Interactive v1|交互查询和更新负载，按参数和参考结果验证，再评吞吐与延迟|属性图、驱动和生成数据，按规模因子报告。[v1 驱动](https://github.com/ldbc/ldbc_snb_interactive_v1_driver) Apache 2.0|借用并发更新和邻域查询，社交关系不具程序语义|
|**SB06** [Graphalytics](https://ldbcouncil.org/benchmarks/graphalytics/) 六种核心算法|标准图及参考输出，先比对结果再测图处理性能|多图引擎，[驱动](https://github.com/ldbc/ldbc_graphalytics) Apache 2.0，各图单查许可和规模|适合检查图算法实现，输入边本身的错误仍需单测|
|**SB07** [NAB v1.1](https://github.com/numenta/NAB) 58 个时序文件|标注异常窗口，早发现和误报按不同损失偏好评分|Python、现实及人工时序，[软件许可](https://github.com/numenta/NAB/blob/master/LICENSE.txt) 为 MIT 文本，数据来源另核|借用时间窗与重复告警惩罚。代码变化的业务影响需要专家参考|
|**SB08** [Defects4J](https://github.com/rjust/defects4j) 查读版本含 854 个活跃缺陷，另有 10 个废弃|同一缺陷配修复前后版本和触发测试，可核实已知行为差异|Java 11、构建与依赖较重，框架 [MIT](https://github.com/rjust/defects4j/blob/master/license.txt)，项目许可各异|研究版本变更前后判别题。测试通过不保证所有业务条件相同|

## 构造一个低成本版本对照

选取同一业务问题，安排无语义改动、阈值改动、依赖改动、权限收紧四类版本对。每类同时标注应变与应保持的事实。按提交对固定数据，再把单流和并发、冷启动和缓存命中作为独立因素。运行失败保留在分母。先在候选和全量结果上各自比对真值，再比较二者差异。

这项设计借用 SB01 的正确性前置、SB05 的并发变化和 SB07 的窗口判分。它没有继承上述套件的结果或认证，也没有在本次研究中执行。
