# 十一项系统研究如何解释评测失真

SL01–07 查读正文中的指定方法、公式或实验。SL08–11 依据作者摘要限定用途。以下没有在项目上重跑论文，不把论文生产规模移作本项目门槛。

## 按工作区实际故障选择读法

### SL01 [Automating Large-Scale Data Quality Verification](https://www.vldb.org/pvldb/vol11/p1781-schelter.pdf#page=4) · 2018

正文第 4 页列出完整性、唯一性等度量，将质量断言转成可组合的聚合测量。完整性以一列中非缺失值比例计算。适合对同一个冻结快照同时计算多种检查，保存计算口径和单项失败。对照 [SP02](../projects/systems.md)，非空只检验字段存在。若丢失的是整条运行记录，在已存在的行上检查每列都可能得到满分。应当先拿任务清单核对缺行，再检验行内字段。

### SL02 [The Dataflow Model](https://www.vldb.org/pvldb/vol8/p1792-Akidau.pdf#page=6) · 2015

第 3–6 页将事件时间和处理时间分开，水位是对输入进度的估计。迟到事件可以出现在水位之后，慢输入也会延迟整体结果。监控窗口先报初值，再按迟到上限发布修订值。一次延迟到达的配置变更不能回填到先前已经冻结的验收运行。若源端无法描述丢失事件，水位无法提供完整性保证。

### SL03 [MillWheel](https://www.vldb.org/pvldb/vol6/p1033-akidau.pdf#page=4) · 2013

第 4 页的低水位计算同时受本节点最早未完成工作和上游水位限制。设订单端已处理到 10 点，支付端只到 9 点，10 点的联合快照不能直接标成完整。适合为多仓检查给出每仓最后成功修订、挂起输入和超时状态。Git 提交图存在分叉和回退，不能把提交时间的最大值当成消费进度，另需比较提交身份。

### SL04 [Monarch](https://storage.googleapis.com/gweb-research2023-media/pubtools/6348.pdf#page=2) · 2020

第 2 页讨论为及时服务而容忍迟到写入丢弃和部分查询结果，同时向使用者表示数据可能不完整。第 11 页比较关闭不同层次的部分聚合。前者是数据缺失风险，后者是执行优化，两种 partial 不能混计。监控面板可以展示带覆盖率的分区结果，工程裁决则应对缺失必需分区返回未测。监控可用性和事实完整性采用不同失败策略。

### SL05 [MapReduce](https://storage.googleapis.com/gweb-research2023-media/pubtools/4449.pdf#page=10) · 2004

§3.6 描述接近结束时对拖尾任务做备份执行。§5.4、图 3(b) 的排序实验禁用备份后历时 1,283 秒，作者报告增加 44%。这里能借鉴的是对照方式。按题随机安排重复执行策略，记录最晚完成的必要仓、额外工作量及重复写入，保持资源池一致。模型调用存在费用和非确定性，批准操作还有不可重复的副作用，不能照搬论文比例或对审批竞速。

### SL06 [Spanner](https://www.usenix.org/system/files/conference/osdi12/osdi12-final-16.pdf#page=5) · 2012

§3 表 1 将绝对时间表示成包含真实时刻的区间。事件 A 的最晚界早于 B 的最早界时才可凭该界断言先后。代码图谱并未提供等价的授时保证。测同进程持续时间用单调时钟，跨服务次序优先看请求因果关系。跨主机绝对时间相减得到负队列时长需要留异常，不能改成零后加入均值。

### SL07 [Zanzibar](https://storage.googleapis.com/gweb-research2023-media/pubtools/5068.pdf#page=3) · 2019

§2.2–2.4 解释与内容版本一同保存的令牌怎样限制后续权限检查的快照下界，以及如何从 watch 进度恢复。移植为测试情境时，依次固定旧候选、改变权限、发布新内容、尝试旧审批，逐步核对每个读取及发布结果。只核对登录时的身份会遗漏撤权后的访问。这个方法依赖相应一致性协议，工作台只保存时间戳无法直接获得这种性质。

## 摘要级候选及补证要求

|研究|原作者摘要提供的机制|适配与尚须核实|
|---|---|---|
|**SL08** [Dapper](https://research.google/pubs/dapper-a-large-scale-distributed-systems-tracing-infrastructure/) 2010|低开销和广泛部署的分布式追踪|从固定入口关联跨服务跨度，缺失片段另用全量事件判断。摘要未提供我方丢样本率|
|**SL09** [The Tail at Scale](https://research.google/pubs/the-tail-at-scale/) 2013|服务规模与交互响应尾部的张力|测最后一个必要协作仓的完成时刻。节点相关时不能从单仓分位数推导整题分位数|
|**SL10** [Borg](https://research.google/pubs/large-scale-cluster-management-at-google-with-borg/) 2015|准入、装箱、共享和隔离共同影响利用率|比较吞吐前记载并发和资源限制。不能用高利用率代替用户等待时间|
|**SL11** [Data Validation for Machine Learning](https://research.google/pubs/data-validation-for-machine-learning/) 2019|在进入学习流程的数据中识别异常|在评测前检查语言分布、范围和字段变化。分布变动可代表引入新框架，需要人工判断真值是否失效|

## 可证伪的组合假设

若引入增量索引后等待时间下降，但未经检查的仓也更多，先固定每个修订的必查集合，联合比较快照完整率与延时。若只在丢失输入的批次更快，撤销“同质量下提速”的判断。若完整批仍快，再检查是否来自较少排队或热点缓存。这个判断同时用到水位、部分结果与配对实验三个机制。
