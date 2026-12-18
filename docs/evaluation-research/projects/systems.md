# 十一项数据质量、观测与成本工具

下面五项依据具体版本源码和测试做静态走读。文件链接按发行标签定位，末尾索引保留读取时 Git blob 标识。测试文件只证明维护方写过相应检查。其余六项按维护方材料比较。

## SP01 · Prometheus，为什么同一批请求有两个 P95

v2.55.1 的 [bucketQuantile](https://github.com/prometheus/prometheus/blob/v2.55.1/promql/quantile.go#L66-L153) 接收累积桶，排序、合并重复上界并处理小幅浮点偏差和计数单调性。有效样本按 q×N 定位桶，在桶内线性插值。空样本、缺少正无穷尾桶或桶数不足返回 NaN，落入无穷桶取上一个有限上界。[直方图测试](https://github.com/prometheus/prometheus/blob/v2.55.1/promql/promqltest/testdata/histograms.test#L125-L160) 同时覆盖经典与原生路径，本条只解释经典桶。

例如 20 次运行中 18 次各 1 秒，一次 1.1 秒，一次 4 秒。累计桶 (1,18)、(3,19)、(+∞,20)。P95 最近秩为第 19 项 1.1 秒，经典桶插值为 3 秒。用 2 秒作阈值会产生相反判决。验收保留逐题时长和分位数算法，监控可另用对齐阈值的桶计数。不可平均多分片 P95。

## SP02 · Deequ，完整性检查会放过空文本

2.0.7-spark-3.5 的 [Completeness](https://github.com/awslabs/deequ/blob/2.0.7-spark-3.5/src/main/scala/com/amazon/deequ/analyzers/Completeness.scala#L29-L60) 将条件选出的非空值转成整数求和，分母取对应条件计数，再从聚合行生成匹配数与总数。[AnalyzerTests](https://github.com/awslabs/deequ/blob/2.0.7-spark-3.5/src/test/scala/com/amazon/deequ/analyzers/AnalyzerTests.scala#L53-L101) 对同列全量给出 0.75，增加过滤后示例为 4/6，还检查缺列失败。

对四行证据 ID 取有效串、空字符串、空值、失效 ID，非空率 3/4，能解析到允许版本的比例只有 1/4。若先内连接来源再检查，可能被筛成 1/1。建议从冻结的需求清单左连接，把缺列、零行和语义不支持分开。只有批量数据已使用 Spark 时才优先考虑该工具。

## SP03 · OpenTelemetry Python，为什么轨迹不能代替分母

v1.29.0 的 [TraceIdRatioBased](https://github.com/open-telemetry/opentelemetry-python/blob/v1.29.0/opentelemetry-sdk/src/opentelemetry/sdk/trace/sampling.py#L255-L302) 拒绝超出 [0,1] 的比例，根据比例生成边界，取追踪 ID 的低位与边界比较，未采样时返回 DROP 并丢弃属性。[抽样测试](https://github.com/open-telemetry/opentelemetry-python/blob/v1.29.0/opentelemetry-sdk/tests/trace/test_sampling.py#L209-L265) 覆盖零、一和越界。部署时还可能有父跨度策略、导出丢失和下游过滤。

同一跟踪 ID 下的工具调用并非独立抽样。100 题即使计划采样十分之一，也不能将观察到的 1 个失败直接报成 10 个。全量运行台账给发起数和失败数，采样轨迹只用于定位故障。保存可审计的显式动作，不收集模型隐式推理。

## SP04 · OpenCost，空值和零成本的差别

v1.112.0 的 [TotalCost](https://github.com/opencost/opencost/blob/v1.112.0/core/pkg/opencost/allocation.go#L822-L838) 合并 CPU、GPU、内存、卷、网络、负载均衡、共享和外部费用，空对象直接返回零。[AggregateBy](https://github.com/opencost/opencost/blob/v1.112.0/core/pkg/opencost/allocation.go#L1395-L1447) 描述了先分离共享和空闲、计算系数再过滤与聚合的次序。[聚合测试](https://github.com/opencost/opencost/blob/v1.112.0/core/pkg/opencost/allocation_test.go#L601-L635) 与[共享成本测试](https://github.com/opencost/opencost/blob/v1.112.0/core/pkg/opencost/allocation_test.go#L1918-L1948) 提供复核入口。

将整个命名空间按月结账再筛场景，与先筛工作负载再给剩余场景分摊空闲，得到的单价会不同。保留池总额、系数与未分配差额。缺计量单独标记，不能沿用空对象的数值回退。单机工作台可先用资源秒与人工分钟，无需部署整套 Kubernetes 成本服务。

## SP05 · YCSB，一次操作可能消耗多次尝试

0.17.0 的 [CoreWorkload.doInsert](https://github.com/brianfrankcooper/YCSB/blob/0.17.0/core/src/main/java/site/ycsb/workloads/CoreWorkload.java#L587-L626) 对同一个键反复调用 insert，空状态和非成功状态进入重试判断。次数受上限控制，休眠引入随机变化，被中断时退出。最终返回布尔结果。[CoreWorkload 测试](https://github.com/brianfrankcooper/YCSB/blob/0.17.0/core/src/test/java/site/ycsb/workloads/TestCoreWorkload.java#L29-L79) 检查操作混合选择与非法参数，未据此断言重试路径已被该文件覆盖。

若前两次失败第三次成功，逻辑任务 1/1 成功，尝试成功 1/3，资源消耗三次均计入。代码图谱的审批写入还需检查幂等键和基线变化，不能只复用压测重试策略。

## 选型补充

|项目与证据|使用环节|最有价值的复用项|排除或补充条件|
|---|---|---|---|
|**SP06** [OpenLineage](https://github.com/OpenLineage/OpenLineage/blob/main/README.md)|生产侧事件|Job、Run、Dataset 分离，用扩展字段保留样本修订|无法自动补回缺失的生产者事件，需单列终态缺失率|
|**SP07** [Marquez](https://github.com/MarquezProject/marquez/blob/main/README.md)|消费侧血缘查阅|沿数据集查看作业依赖和历史|跨服务业务证据仍需核实调用语义，单一管线先保留文件清单|
|**SP08** [dbt data tests](https://docs.getdbt.com/docs/build/data-tests)|结构化评测明细|唯一、非空、取值域和外键测试，保存失败行|先有可信数据表。只查已写入行会漏掉从未产生的记录|
|**SP09** [DuckDB CSV 选项](https://github.com/duckdb/duckdb/blob/v1.2.2/src/execution/operator/csv_scanner/util/csv_reader_options.cpp#L226-L240)|离线核算|显式指定类型和采样策略，再关联导出与固定题集|自动推断可能改变带前导零的题号，审核前先校验键集和行数|
|**SP10** [Grafana k6](https://github.com/grafana/k6/blob/master/README.md)|入口负载|固定脚本、并发情境和阈值，区分接收成功与异步终态|不能从 HTTP 成功推导题目完成，负载环境禁止真实发布|
|**SP11** [Jaeger](https://github.com/jaegertracing/jaeger/blob/main/README.md)|追踪查阅|用 OTLP 接收跨进程跨度，定位串行等待与扇出|采样缺边不等于没有调用，路径延迟与业务判分另存|

## 源码身份

每对依次为实现和配套测试的 Git blob SHA-1。固定的是本次查读文件，未检出或执行上游程序。

- SP01　`7ddb76acba7f8235f73441a46d60357b0f9071cd` / `47cba799352ff9a0e3cb87f14f65bcdc386ba5f6`
- SP02　`3a262d7cc808d06fb5aa8f36427a1c78b0093922` / `be5bdc5a6aa4512386eff7a9ad8dceabea18fd99`
- SP03　`fb6990a00750d9fb1e8f058e64601f6ad5b7980f` / `09057ee1c15435bdcfcd859c648b69fccb5faa83`
- SP04　`1c0dc714ab14a6cf193bb888bd31743079a215ee` / `8bac1356ad0e783cb041bb14296d88347c60f39a`
- SP05　`7eee59672ee904ea1342d172a5111cc20c613ab9` / `8c1862d6410913bc93d442ec9d95ec4f6a4c2eb5`
