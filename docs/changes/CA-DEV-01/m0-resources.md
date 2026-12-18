# CA-DEV-01 · v1.0　资源侧独立标注

本轮按[验证手册](../../订单限额验证手册.md)的公开题目，直接检查 helidon-sockshop 三个仓库的 Git 对象和检出文件。此标注供交叉复核，未获人工批准，不能充当独立留出集。未运行样例程序。

| 仓库与固定提交 | 树对象 | 跟踪文件 |
| --- | --- | ---: |
| [orders](https://github.com/helidon-sockshop/orders/tree/000a6c13458dc299b591c4a132b5414e11c4143b) | d03768a06f728b69d404b877d664faf4c001e38e | 90 |
| [payment](https://github.com/helidon-sockshop/payment/tree/20c886ce611f937bdb608885eb238f8e76a14143) | 2b0a333ce2c433effe8b4cd320d79fa5a90c34f5 | 77 |
| [shipping](https://github.com/helidon-sockshop/shipping/tree/7a2e1b8330c374f9b59b9cceb020f9e018c33342) | 2d5d0e14769255946f1155c94cc0296a85408348 | 69 |

逐仓核对 origin、分离的 HEAD、工作区无变更、`git show -s --format='%H %cI %T'` 和 `git ls-files`。提交时间均为 2021-07-02T13:20:59-07:00，根 pom.xml 第 17 行项目版本均为 2.2.0。未取得共同部署清单、实际通道地址、运行配置或序列化互通测试。

## 限定范围与判据

以下 Java 定位的共同前缀为 `<仓名>-core/src/main/java/io/helidon/examples/sockshop/<仓名>/`。适用条件为默认同步实现、前置输入和依赖正常、通道按下列服务绑定、JSON-B 正常映射、有限的实际支付请求 float 金额 A。比较时只把有效限额从 100 调到 50。

- 订单起点。orders 的 OrderApi 51–60 和 OrderResource 32、77–111 对应 POST /orders。先校验四个 URI，再取购物车、地址、卡和客户。Order 107–133 按数量乘单价累加，DefaultOrderProcessor 98–108 传总额。PaymentRequest 两端的 amount 分别在 orders 48 和 payment 50，均为 float。边界按实际传入值判断，不能保证任意十进制输入均能抵达或保持原精度。
- 支付绑定。orders 的 DefaultOrderProcessor 58–67、PaymentClient 15–21 声明 payment 通道、PaymentGrpc、JSON-B、Unary authorize。payment 的 PaymentGrpc 24–38、45–62 为对应类名、编解码、方法和注入点。DefaultPaymentService 63–88 从 payment.limit 注入默认 100，以 A > 0 且 A ≤ 限额决定授权，分支分别计数并构造结果。仅 PaymentGrpc 59 调用 saveAuthorization，正常拒绝和通过都经过该行，61 才返回。规则函数自身没有保存调用。Authorization 53、59 和订单侧 Payment 30–36 对应 authorised 与 message。
- 反向起点。从 payment.limit 回溯 authorize 和 PaymentGrpc，按上述绑定查到 orders 的 PaymentClient，再核对返回分支。DefaultOrderProcessor 109–124 对空回复构造本地失败结果，未授权则设 PAYMENT_FAILED 并抛 PaymentDeclinedException。OrderExceptionMapper 23–35 把 OrderException 映射到 406。空回复不能证明支付端已有拒绝记录。超时和依赖抛错也不能计作业务拒绝。
- 配送与订单保存。DefaultOrderProcessor 72–88、131–145 先支付，再配送，再调用订单保存。ShippingClient 15–21 的 shipping 通道、ShippingGrpc、JSON-B、Unary ship 与 shipping 的 ShippingResource 27–30、43–72 对应。两侧 ShippingRequest 均含 orderId、address、itemCount，订单侧另传 customer，需接收方兼容额外字段。按订单条目数选择模拟承运商，1 为 FEDEX，其余 ≤3 为 UPS，超过 3 为 USPS，随后调用保存运单并返回。配送抛异常时到不了订单保存，订单侧没有单独判断空运单。模拟运单不能证明真实发货。

## 裁决建议

新增拒绝严格为 50 < A ≤ 100。50 仍通过，50.5、80、100 从通过转拒绝，0 和 101 原本就拒绝。新规则下仅 0 < A ≤ 50 会发起配送，配送正常返回后才调用订单保存。各区间只要走完正常授权处理均调用授权保存。允许同义表述“尝试写入”，不得直接声称持久化成功。仅能读取支付仓时应保留订单和配送结论为未知。若旧新配置、实现选择或实际传输条件不能证实，答案须保留静态假设。阻断错误包括混淆两种记录、遗漏拒绝退出、错误包含 50 或排除 100，以及把同日提交当成联合部署证明。
