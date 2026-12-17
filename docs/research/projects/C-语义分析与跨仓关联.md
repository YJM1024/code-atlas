# C · 从业务条件追到跨仓实现

当限额从 100 改成 200，哪些订单会走不同路径？建议先证明阈值流向哪个判断、判断控制哪些出口，再查哪些调用者可能经过该判断。只找到同名方法，无法回答这个问题。

[交接约束](../../../HANDOFF.md)要求一个 Source 对应一仓、一提交、一入口，跨仓关系归 Evidence。[M18 验收记录](../../changes/CA-PRO-01/README.md)指出弱符号和协议匹配只提供线索，源码变化仍全查。以下是公开源码与文档审阅，没有执行项目、测量性能或评估产品得分。文中的试例、取舍与验收均为建议。链接固定到所读版本，Kythe、SCIP 使用可变分支，复现实验前须另存提交号。许可证按所引文件记录。

## 1. Tree-sitter · 哪些语法区域需要重算

### 源码追踪

v0.25.3，[MIT](https://github.com/tree-sitter/tree-sitter/blob/v0.25.3/LICENSE)。[lib/src/get_changed_ranges.c](https://github.com/tree-sitter/tree-sitter/blob/v0.25.3/lib/src/get_changed_ranges.c#L379-L519) 的 `ts_subtree_get_changed_ranges` 同步扫描新旧树。经 [iterator_compare](https://github.com/tree-sitter/tree-sitter/blob/v0.25.3/lib/src/get_changed_ranges.c#L314-L362) 比较，匹配则跳到子树终点，可能不同则尝试同时下钻，确定不同则标记变化，最后以 `ts_range_array_add` 收集区间，尾部还检查树长差异。这里比较的是语法结构。[Issue 397](https://github.com/tree-sitter/tree-sitter/issues/397) 还记录了调用方对列号按字节或字符计数的疑问。

### 接入与反例

把文本差异与结构差异取并集，映射到包围函数。将字面量 100 改为 200，即使节点类型、长度和结构全相同，也必须重算条件。给判断前加中文和表情，定位须能从同一提交回读到完整目标表达式。解析恢复区覆盖条件时标为未知，不能靠跳过错误节点得到完整路径。

## 2. Go x/tools · 从接口调用找可能执行的实现

### 源码追踪

v0.30.0，[BSD-3-Clause](https://github.com/golang/tools/blob/v0.30.0/LICENSE)。[go/callgraph/rta/rta.go 的 Analyze](https://github.com/golang/tools/blob/v0.30.0/go/callgraph/rta/rta.go#L297-L355) 要求完整 SSA 程序、依赖函数体、泛型实例化及 main、init 等根。空根返回 nil，只有请求建图才返回调用图。它以根初始化工作队列，反复扫描新可达函数直到不再增长。

[visitFunc](https://github.com/golang/tools/blob/v0.30.0/go/callgraph/rta/rta.go#L213-L295) 遍历基本块指令，静态目标直接加边，接口调用交给 `visitInvoke`，其他非内建动态调用交给 `visitDynCall`。函数值与动态调用点按签名配对，接口调用与可实现接口的运行时类型配对。新增类型也会[回查已见调用](https://github.com/golang/tools/blob/v0.30.0/go/callgraph/rta/rta.go#L417-L492)。[Go Issue 61162](https://github.com/golang/go/issues/61162) 记录了类型实现检查在一次 RTA 性能剖析中的开销，不能据此估计本项目时延。

### 接入与反例

先按完整构建求候选，再从所问业务入口裁剪。两个限额策略都被装箱，实际选择由租户配置决定时，保留两条候选并分别记录选择条件。缺依赖或只有库片段时，保留已解析局部调用并披露缺口。验收要区分“未建图”“无可用根”“已建图但未发现目标”。

## 3. Eclipse JDT Core · Java 同名与重载

R4_34，[ASTParser.java 文件头为 EPL-2.0](https://github.com/eclipse-jdt/eclipse.jdt.core/blob/R4_34/org.eclipse.jdt.core/dom/org/eclipse/jdt/core/dom/ASTParser.java#L1-L12)。[setEnvironment、setBindingsRecovery、setResolveBindings](https://github.com/eclipse-jdt/eclipse.jdt.core/blob/R4_34/org.eclipse.jdt.core/dom/org/eclipse/jdt/core/dom/ASTParser.java#L320-L488) 分别处理解析环境、残缺绑定恢复与绑定请求。传入字符数组时还要按源码目录给出 [setUnitName，再 createAST](https://github.com/eclipse-jdt/eclipse.jdt.core/blob/R4_34/org.eclipse.jdt.core/dom/org/eclipse/jdt/core/dom/ASTParser.java#L830-L930)。

建议保存构建路径摘要、绑定声明和恢复标记。给两个包各放一个 Policy，同类再重载 check(int) 与 check(String)。完整环境应定位到正确声明，撤掉依赖后不得按名称补出确定边。即便声明绑定成功，接口分派仍需独立分析。

## 4. WALA · 从拒单出口反查规则

### 源码追踪

v1.6.10，[EPL-2.0](https://github.com/wala/WALA/blob/v1.6.10/LICENSE)。[core/src/main/java/com/ibm/wala/ipa/slicer/Slicer.java](https://github.com/wala/WALA/blob/v1.6.10/core/src/main/java/com/ibm/wala/ipa/slicer/Slicer.java#L176-L266) 的 `computeBackwardSlice` 接收种子语句、调用图、指针分析及数据和控制依赖选项，以 ModRef 构造系统依赖图 SDG，调用 `computeSlice`。求解阶段建立 [SliceProblem](https://github.com/wala/WALA/blob/v1.6.10/core/src/main/java/com/ibm/wala/ipa/slicer/Slicer.java#L279-L318)，反向时翻转超图，交给部分平衡的表格求解器。空 SDG 会抛异常，求解也可取消。[依赖选项](https://github.com/wala/WALA/blob/v1.6.10/core/src/main/java/com/ibm/wala/ipa/slicer/Slicer.java#L44-L145) 允许排除堆或异常等关系。

### 接入与反例

以拒单返回语句为种子，分别找返回值的数据来源和决定能否到达此处的控制条件。若拒单返回固定字符串，只跟返回值会漏掉阈值判断。设置对象字段传值、异常兜底两组样例，对比完整与裁剪选项。裁剪掉的路径须显式披露，取消求解不得写成空影响。切片只说明可能依赖，互斥条件仍需按路径复核。

## 5. SCIP · 交换符号位置

[scip.proto](https://github.com/scip-code/scip/blob/main/scip.proto) 定义 Document、Occurrence、SymbolInformation 和 Relationship，符号有局部与全局之分。[位置编码定义](https://github.com/scip-code/scip/blob/main/scip.proto#L100-L150) 可区分 UTF-8 字节、UTF-16 和 UTF-32 码元偏移，也允许未指定值。[Apache-2.0](https://github.com/scip-code/scip/blob/main/LICENSE)。

优先尝试导入已有索引。全局符号附带仓库提交与依赖解析版本，局部符号再限定文档。测试两个文件均出现 local 0、同包两版本并存、表情后引用三种情形。未指定编码且无法回读验证时禁止生成正式定位。引用角色只能证明出现位置，不能直接推导控制流。

## 6. Kythe · 把调用位置与语义实体分开

[kythe/proto/storage.proto](https://github.com/kythe/kythe/blob/master/kythe/proto/storage.proto#L38-L121) 的 VName 含 signature、corpus、root、path、language，Entry 表达事实或带目标的边。[图模式](https://kythe.io/docs/schema/) 区分锚点、定义、普通引用与 ref/call。[Apache-2.0](https://github.com/kythe/kythe/blob/master/LICENSE)。

建议借用边类型，暂缓引入整套存储。用提交和构建上下文隔离 VName，在单仓 Source 内把调用点与目标声明分开。一个函数两次调用同一方法，首次失败即返回，第二次只在成功时执行。验收须保留两个锚点及各自前置条件，跨仓拼接只写入 Evidence。

## 7. Protocol Buffers · 契约能证明到哪一步

v29.3，[BSD-3-Clause](https://github.com/protocolbuffers/protobuf/blob/v29.3/LICENSE)。[src/google/protobuf/descriptor.proto](https://github.com/protocolbuffers/protobuf/blob/v29.3/src/google/protobuf/descriptor.proto#L62-L101) 在文件描述符中记录包、依赖和服务。[ServiceDescriptorProto 与 MethodDescriptorProto](https://github.com/protocolbuffers/protobuf/blob/v29.3/src/google/protobuf/descriptor.proto#L380-L402) 记录方法名称、输入输出类型及客户端和服务端流式标志。

建议构造“包名、服务名、方法名”候选键，再核对解析后的输入输出定义、流式方向、生成来源和版本。两个仓库都含同名 Check，包名不同应分开。同一全名但字段或流式方向改变，应记录版本差异并复核兼容性。契约相同只支持接口对应，下一步还要找到实际注册实现。

## 8. gRPC-Go · 从服务注册追到处理器

### 源码追踪

v1.70.0，[Apache-2.0](https://github.com/grpc/grpc-go/blob/v1.70.0/LICENSE)。[server.go 的 RegisterService 与 register](https://github.com/grpc/grpc-go/blob/v1.70.0/server.go#L721-L762) 将描述符和实现对象登记到服务表，区分普通方法和流式方法。[handleStream](https://github.com/grpc/grpc-go/blob/v1.70.0/server.go#L1743-L1839) 拆分最后一个斜杠前后的服务名和方法名，查服务表后分别转给 `processUnaryRPC` 或 `processStreamingRPC`。前者通过 [md.Handler](https://github.com/grpc/grpc-go/blob/v1.70.0/server.go#L1392-L1410) 传入实现、上下文、解码函数和拦截器。

服务或方法查不到时，有未知服务处理器则转入流式处理，否则返回 Unimplemented。[Issue 7919](https://github.com/grpc/grpc-go/issues/7919) 记录了使用者在兜底处理中获取 RPC 名称的实际需求。

### 接入与反例

客户端 Source 保留调用位置、完整方法名和目标配置，服务端 Source 保留注册点、处理器和业务实现，Evidence 逐项说明匹配依据。分别测试只生成存根未注册、拦截器提前拒绝和代理用兜底处理器转发。三种情况下均不得输出“请求一定执行本地业务函数”。如果两个实现由不同启动配置注册，分别给出成立条件。

## 9. OpenTelemetry Go · 运行观察的证明范围

### 源码追踪

v1.34.0，[Apache-2.0](https://github.com/open-telemetry/opentelemetry-go/blob/v1.34.0/LICENSE)。[propagation/trace_context.go](https://github.com/open-telemetry/opentelemetry-go/blob/v1.34.0/propagation/trace_context.go#L39-L130) 中 `TraceContext.Inject` 在上下文有效时写入传播头。`Extract` 调用 `extract` 解析版本、追踪标识、跨度标识及标志，成功时设置远端上下文。解析主头无效时返回原上下文，附加 tracestate 解析失败则可保留有效主头。

### 接入与反例

建议只在有授权观察数据时记录时间窗、环境、构建版本、父子跨度及端点。构造原上下文有效、入站主头无效的样例，提取后仍有有效标识也不能作跨仓传播成功的依据。同一追踪中并行访问两个服务，不能按时间顺序把两者串成调用。缺失跨度不能排除静态候选，单次观测不能代表所有租户。

## 10. Git · 重命名如何影响旧证据

### 源码追踪

v2.48.1，[GPL v2](https://github.com/git/git/blob/v2.48.1/COPYING)。[diffcore-rename.c 的 diffcore_rename_extended](https://github.com/git/git/blob/v2.48.1/diffcore-rename.c#L1469-L1610) 先找精确重命名，要求完全相同时可提前结束，其余候选可进入 [estimate_similarity](https://github.com/git/git/blob/v2.48.1/diffcore-rename.c#L132-L206) 内容相似度比较。[候选规模检查](https://github.com/git/git/blob/v2.48.1/diffcore-rename.c#L1089-L1129) 受重命名检测上限约束。[git diff 手册](https://git-scm.com/docs/git-diff) 说明了 -M 的相似度阈值及 -l 对穷举阶段的影响。

### 接入与反例

建议把更名结果作为旧位置迁移线索。完全相同的文件移入另一个包，仍需重新解析绑定。旧文件拆成两份时，从旧图查失效引用，从新图查新增调用者，取并集后反向追到入口和引用它们的结论。新增策略实现还需重查接口调用点，旧图里可能根本没有这条边。缺少依赖索引、构建配置变化无法定界或检测被截断时回退全查，保留旧审批版本。

### 综合验收建议

[M18 公开结果](../../changes/CA-PRO-01/README.md) 有 29/40 题仅依据共享符号补查，10/40 题出现跨仓协议候选。先补证据强度，再比较节省的扫描量。以下顺序可作为独立研究试验，不改变既有发布线。

| 顺序 | 试验与对照 | 记录与判定 |
| --- | --- | --- |
| 1 单仓 | 同一提交对照词法、绑定、调用图和切片。覆盖重载、接口、早退、异常和常量改值 | 逐个出口标注必要条件与取值来源，分别统计必要事实召回、错误确定边、未知数。未答留在分母 |
| 2 跨仓 | 对照同名匹配、契约匹配、注册和路由核验。单列运行观察 | 分开统计候选召回及确定关联精度。无确定输出时精度记不适用。把候选写成实际调用即失败 |
| 3 变更 | 同一前后提交分别运行全查与增量，增加配置变更、删除、更名及新增实现 | 对齐入口、条件、出口、未知项与证据位置。漏失效一项即回退全查。等价后再比较耗时、内存和重算范围 |

以整数金额、其他条件固定、拒绝条件为 amount > limit 为例，100 调到 200 后，101 到 200 才会改变该判断。测试 100、101、200、201，并加入先行拒绝分支。最终答复应区分“判断改变”“最终订单结果改变”和“已观察到用户受影响”。缺少后续分支或运行依据时，只回答已获支持的层次。
