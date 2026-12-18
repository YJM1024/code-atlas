# 独立测试定位

[执行器](../run_probes.py)将合成程序作为测试数据加载，不改动产品包，不执行试点源码。测试输出见[摘录](../probe-results.txt)。带 PASS 的观测函数可能只打印结果，须按预定期望核对。

|范围|源码|独立探针|
|---|---|---|
|快照、缓存与失效|[cache.go](../../../../../internal/intel/cache.go)、[insight.go](../../../../../internal/analysis/insight.go)|[A 组](A_probe_test.go.txt)、[D 组](D_probe_test.go.txt)|
|符号身份与工具展示|[binding.go](../../../../../internal/semantic/binding.go)、[structured.go](../../../../../internal/raa/structured.go)|[同名与初始化](A_probe_test.go.txt)、[投影](A_sdk_projection_test.go.txt)|
|变体绑定及行为传播|[semantic](../../../../../internal/semantic)|[Go 类型检查对照](B_binding_flow_test.go.txt)、[工具返回](B_structured_test.go.txt)|
|协议与派工|[协议](../../../../../internal/analysis/contracts.go)、[调度](../../../../../internal/analysis/sdk_dispatch.go)、[排序](../../../../../internal/analysis/priority.go)|[多协议、双仓混合与深度](C_indc_test.go.txt)|
|错证、冲突、误拦截与更新|[校验](../../../../../internal/analysis/verification.go)、[发布检查](../../../../../internal/app/facts.go)|[回执复算后的真实验证路径](D_probe_test.go.txt)|
|聚合与模拟评分|[报告器](../../../../../scripts/intel/report.py)|[独立合成无证据记录](D_probe_report.py)|

M34 的四个待核错例涉及布尔条件、字符串、同义措辞和实际参数。两个正确却被拦截的例子分别通过局部变量返回、调换比较符两侧。M36 测试直接构造汇总输入，未通过历史原始导出的校验层，不能据此推断旧数据有误。
