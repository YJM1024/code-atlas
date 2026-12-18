# M32 跨仓契约静态模拟

本轮由跨仓岗在本地构造虚拟源码片段并模拟调查。只执行分析器 Go 测试。没有访问网络、模型、真实项目运行环境或留出样本。下述人工推演没有作为自动化结果计分。

## 人工推演

假定只读许可有效，两个仓都固定到请求提交，甲仓读回覆盖所示调用，乙仓先定位再按行读取。

|机制|甲仓线索|乙仓候选与反例|可以报告的范围|
|---|---|---|---|
|HTTP|甲 L1 fetch("/v4/events",{method:"POST"})|乙 L3 router.post("/v4/events",save)，同路径 GET 不配对|方法和路径相符。网关改写、域名指向未知|
|RPC|甲 L8 Invoke 的路径为 /desk.v1.Calendar/Open|乙 L4 RegisterCalendarServer 加 L6 同全名 ServiceDesc 内 Open 的 Handler，只有同名 Open 函数不足|生成描述与显式注册共同提供查找线索，未证明客户端连接、实例或请求参数|
|GraphQL|甲 L2 query { x: cards { title } }|乙 L7 Query.cards，可排除 Mutation.cards 与 Query.title|根字段匹配，别名及子字段不参与。解析器绑定未知|
|消息|甲 L5 subscribe("sync.v4",handle)|反查乙 L9 publish("sync.v4",body)，排除另一订阅方及 sync.v3|候选生产端，未证明投递、消费和处理成功|
|配置|甲 L1 os.Getenv("QUEUE_V4")|乙 env.properties L2 同名键，排除同名函数|只保留键与声明位置，覆盖顺序及生效值未知|

多个同等接收端保留候选及歧义。对端读回仅覆盖无关行时不能形成双端证据。跨仓岗不从契约推出响应字段、真实部署或业务结果。
