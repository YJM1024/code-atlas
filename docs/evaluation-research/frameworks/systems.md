# 从数据契约到单位价值的十三份依据

按发布方的规范、工作组说明、开放模型和实践指南分别取证。以下为定向选取的版本，引用滚动文档时以页面标题及章节为准。方案列均为对代码图谱的建议。

|编号及一手入口|原文机制与定位|迁移选择及边界|
|---|---|---|
|**SF01** [W3C DQV](https://www.w3.org/TR/vocab-dqv/) 工作组说明|§6.1 将质量维度、度量定义、测量值分开|同一公式分别应用到不同版本，保留被测对象。词汇表不给行业合格线|
|**SF02** [PROV-DM](https://www.w3.org/TR/prov-dm/) 推荐标准|§5 实体、活动、主体、使用、生成和派生|将来源、运行与责任角色关联，同一次派生仍可能得出错误结论|
|**SF03** [PROV Constraints](https://www.w3.org/TR/prov-constraints/)|事件次序、唯一性和不可能情形|检查先使用后生成等矛盾。先定义可比较的事件偏序，避免跨主机时钟误判|
|**SF04** [DCAT 3](https://www.w3.org/TR/vocab-dcat-3/) 2024|Dataset series 与版本关系|基准家族、修订、分发文件分别标识。多个导出文件不增加样本数|
|**SF05** [SHACL](https://www.w3.org/TR/shacl/)|§3 验证报告，§4 约束组件|以形状表达必需关系和取值，报告具体焦点节点。合法图仍需独立语义检查|
|**SF06** [Data on the Web Best Practices](https://www.w3.org/TR/dwbp/) 2017|BP 5–8 涵盖来源、质量、版本标识与变更历史|阵列化保存修订和来源，私有证据只出受控引用。不要因发布最佳实践而公开源码|
|**SF07** [SLSA provenance v1.0](https://slsa.dev/spec/v1.0/provenance)|构建定义、解析依赖、执行信息和产物摘要|用构建摘要连接被测版本，模型和样本仍须另记。记录字段不代表获得认证|
|**SF08** [OpenLineage 对象模型](https://openlineage.io/docs/spec/object-model/)|Job、Run、Dataset 和 RunEvent|区分一次尝试和长期任务，补充输入输出版本。事件缺失需单独计量|
|**SF09** [W3C Trace Context](https://www.w3.org/TR/trace-context/)|§3.2 traceparent，§3.3 tracestate|用于跨进程定位。追踪 ID 不携带授权，也不承担业务唯一键|
|**SF10** [OpenTelemetry Trace API](https://opentelemetry.io/docs/specs/otel/trace/api/)|SpanContext、父子跨度及 Link|并行汇聚用链接保留多来源，抽样轨迹用于诊断，分母来自完整事件|
|**SF11** [Google SRE Workbook](https://sre.google/workbook/implementing-slos/)|SLI 规格与实现、目标与错误预算|对外可见的任务和内部调用各自定义好事件。关键错误不享有可用性预算|
|**SF12** [FinOps Framework](https://www.finops.org/framework/capabilities/unit-economics/)|单位经济性与[成本分配](https://www.finops.org/framework/capabilities/allocation/)|先定义业务单位、成本范围和分配政策。吞吐增加未必降低每个合格答案的成本|
|**SF13** [FOCUS 1.2](https://focus.finops.org/docs/specification/v1-2/)|成本和用量规范、账单对账及有效成本分析|分开账单金额、折算成本和内部估计，避免把推理用量估算当作现金支出|

数据源同时使用 PROV、DQV 和事件协议时，建议先映射字段，保留现有存储。只有多个生产者需要交换数据且名称冲突频繁时，再试点引入统一格式。[RFC 3339 §5.6](https://www.rfc-editor.org/rfc/rfc3339#section-5.6) 可用于记录绝对时间，单机历时另取单调时钟。
