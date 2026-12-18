# 代码智能工具的可观测边界

这里选工具的标准是能把一种错误单独暴露出来。六个固定版本按仓库文件静态读取，复用了[既有项目库](../../research/projects/00.md)的部分版本线索。记录中的短哈希为 GitHub 返回的源文件 blob SHA 前 12 位，便于发现标签移动。测试写下的是维护者的预期，本次未运行任何工具。后十二项按项目 README 核对用途，不对默认分支作版本保证。观察方法是本文建议，详见[指标表](../metrics/code.md)。

## 六处源码如何改变评分

| 编号与版本 | 核对入口与源文件指纹 | 应留的观测量 | 首先排查的误差 |
|---|---|---|---|
| **CP01** Tree-sitter v0.25.3 | [tree.c](https://github.com/tree-sitter/tree-sitter/blob/v0.25.3/lib/src/tree.c#L55-L124) bb4511800062 | 编辑前后字节与点坐标、输入范围、增量树和全量树 | 同形标识符改名可能不改变句法范围 |
| **CP02** Go x/tools v0.30.0 | [rta.go](https://github.com/golang/tools/blob/v0.30.0/go/callgraph/rta/rta.go#L297-L355) b489b0178c84 | 根、可达函数、调用点目标、运行时类型 | 根缺失、未请求建图和真实空集混淆 |
| **CP03** WALA v1.6.10 | [Slicer.java](https://github.com/wala/WALA/blob/v1.6.10/core/src/main/java/com/ibm/wala/ipa/slicer/Slicer.java#L176-L266) 8041299c44e5 | 切片准则、方向、依赖选项、映回源码的语句身份 | 两份切片等长但所含控制条件相异 |
| **CP04** Zoekt 273b279f1963 | [index/eval.go](https://github.com/sourcegraph/zoekt/blob/273b279f1963225e474de2225f1867f2d3d45393/index/eval.go#L142-L303) 1a1920ba57de | 分片上限、取消、跳过的文件、最终次序 | 被截断的候选误作无相关结果 |
| **CP05** pySHACL v0.30.1 | [validator.py](https://github.com/RDFLib/pySHACL/blob/v0.30.1/pyshacl/validator.py#L160-L210) 6c5734094ece | 形状集、目标节点、推理模式、严重性、停止方式 | 首错即停导致违规数下偏 |
| **CP06** grpc-go v1.70.0 | [server.go](https://github.com/grpc/grpc-go/blob/v1.70.0/server.go#L1743-L1839) 9d5b2884d14e | 完整方法、服务注册、兜底、拦截和返回消费 | 匹配了接口却没进入实现 |

### 编辑后有两层变化

CP01 的 ts_tree_edit 对纳入范围的端点分支处理。编辑之后的端点按新旧末端差移动，落在被替换片段内的端点可截到编辑起点，再调用 ts_subtree_edit。ts_tree_get_changed_ranges 另算纳入范围差，再调用 [ts_subtree_get_changed_ranges](https://github.com/tree-sitter/tree-sitter/blob/v0.25.3/lib/src/get_changed_ranges.c#L379-L519)（b8130a12fb35）。左右迭代器匹配可跨过子树，可能不同时尝试下钻，长度差另补范围。[test_get_changed_ranges](https://github.com/tree-sitter/tree-sitter/blob/v0.25.3/cli/src/tests/tree_test.rs#L577-L684) 还检查逆向编辑。可照此设计编辑、撤销、重做三步，每步分别比较树和基于源码的符号表。树一致而符号索引仍返回旧名时，错误记在失效传播，不惩罚解析器。早停或退回重建须另记，避免把恢复路径当增量提速。

### 一个可达方法未必来自这个调用点

CP02 的 Analyze 无根返回 nil，buildCallGraph 关闭时仍可求可达集合。有根后反复消费新增函数。[visitFunc](https://github.com/golang/tools/blob/v0.30.0/go/callgraph/rta/rta.go#L238-L295) 对接口 invoke、静态目标和其余非内建动态调用分别处理，MakeInterface 让新类型进入后续匹配。[TestRTA](https://github.com/golang/tools/blob/v0.30.0/go/callgraph/rta/rta_test.go#L28-L135) 将 main 和 init 一起交给分析器，按 WANT 分列边、函数和类型。建议对同一接口在两个调用点放置不同构造路径。即使函数名单全对，把 A 点的实现放到 B 点也要计一次错边和一次漏边。工作区只有库包时把完整程序前提记缺失。

### 切片必须比较成员和理由

CP03 的 computeBackwardSlice 将单点包装成集合，computeSlice 拒绝 null 图。[SliceProblem](https://github.com/wala/WALA/blob/v1.6.10/core/src/main/java/com/ibm/wala/ipa/slicer/Slicer.java#L253-L318) 构造 SDGSupergraph，逆向查询再包装 BackwardsSupergraph，求解后返回到达的语句。取消不能记为无依赖。[testSlice1 和 testSlice2](https://github.com/wala/WALA/blob/v1.6.10/core/src/test/java/com/ibm/wala/core/tests/slicer/SlicerTest.java#L125-L190) 有计数断言，其中 testSlice2 预期 9 个普通语句。迁移时保留回归计数，同时比较每个语句的调用上下文、源码范围、控制或数据角色。切换堆依赖选项前后若减少三条，先核对消失的是否含目标字段最后一次赋值。

### 结果里少一个文件，先看搜索是否结束

CP04 的 indexData.Search 先筛分片并构建匹配树。循环内的仓级上限可逐文件跳过。取消或分片达到匹配上限时，把余量计入 FilesSkipped，只有取消且未同时达到分片上限时才累加 FilesSkippedDueToCancellation。留下的文档才按代价逐步调用 evalMatchTree。[TestSearch_ShardMaxMatchCountStats](https://github.com/sourcegraph/zoekt/blob/273b279f1963225e474de2225f1867f2d3d45393/index/eval_test.go#L409-L424) 在上限为 1 时断言跳过 1、因取消跳过 0。静态推论是取消子计数为零不足以排除并发取消。记录发起方取消事件和上限，主报实际交付 Recall@k，再对完整扫描子集诊断排序。不能把跳过的文件数直接当遗漏的相关文件数。

### 同一批三元组可以得出不同验证报告

CP05 的 Validator.run 取出 inference 选项。远程 SPARQL 模式请求预推理会报错，本地可先扩图。[形状循环](https://github.com/RDFLib/pySHACL/blob/v0.30.1/pyshacl/validator.py#L292-L324) 合并各形状报告，abort_on_first 可在首次不符合时停止。[test_inoculate.py](https://github.com/RDFLib/pySHACL/blob/v0.30.1/test/test_inoculate.py#L177-L229) 的数据集和本体样例同时检查不符合以及原图长度，原地模式下长度会变。比较候选时固定原始图摘要，显式保存推理后图和目标节点名单。准出可在首错时阻断，计算违规分布要遍历完。所有形状都通过也须另查真实边遗漏和来源支持。

### 服务名可解析仍可能提前返回

CP06 的 [Greeter 生成代码](https://github.com/grpc/grpc-go/blob/v1.70.0/examples/helloworld/helloworld/helloworld_grpc.pb.go#L36-L124)（1e31c83a88f8）将完整方法名传给 Invoke。服务端 handleStream 按最后一个斜杠拆名，查服务及方法后分派一元或流式处理器。未知方法可进入 unknownStreamDesc，未配置时返回 Unimplemented。即便命中普通方法，生成的 _Greeter_SayHello_Handler 也可因解码错误提前退出，或由拦截器决定是否调用回调。[TestGetServiceInfo](https://github.com/grpc/grpc-go/blob/v1.70.0/server_test.go#L87-L133) 只验证注册视图。给每条链分别记方法一致、目标实例可绑定、输入被接收、业务实现执行和调用方消费。缺少部署依据时，只能报告前几项静态可能性。

## 十二个可替换组件与对照

| 编号与一手入口 | 原项目能力 | 建议的配对观察 | 误差与停止推断的位置 |
|---|---|---|---|
| **CP07** [ANTLR 4](https://github.com/antlr/antlr4) | 从文法生成解析器，以监听器或访问者遍历解析树 | 在两套文法均支持的语料上比较归一后的声明、参数和分支 | 文法版本、错误恢复、匿名节点不同，不逐个比较原始树节点 |
| **CP08** [rust-analyzer](https://github.com/rust-lang/rust-analyzer) | Rust 语言服务，向编辑器提供语义功能 | 对同一工作区更换 feature 集，逐位置核对条件声明绑定 | 构建脚本和宏生成上下文缺失时单列不可判定 |
| **CP09** [Pyright](https://github.com/microsoft/pyright) | Python 类型检查，提供命令行与编辑器入口 | 隐去目标注解，固定桩和版本，分别报精确类型与兼容类型 | Any、动态属性、第三方桩只能支持有限结论 |
| **CP10** [Stack Graphs](https://github.com/github/stack-graphs) | 用图和栈表达名字解析规则，可按文件组合 | 交叉测试导入别名和同名遮蔽，计定义集合和未解率 | 项目 README 已声明 GitHub 不再支持或更新，保留为方法参照 |
| **CP11** [Soot](https://github.com/soot-oss/soot) | Java 分析框架，提供 Jimple 等中间表示 | 与 WALA 共用字节码和入口，在源码调用点对齐边集合 | 合成桥方法及不同指针抽象影响结果，维护者已介绍后继 SootUp |
| **CP12** [Apache Lucene](https://github.com/apache/lucene) | 提供文本索引和检索库 | 固定文件切分，比较保留全标识符与拆词的前 k 名 | 默认分析器可能拆掉符号，先审计索引词，再解释漏检 |
| **CP13** [trec_eval](https://github.com/usnistgov/trec_eval) | 比对查询相关性标注与系统排序文件 | 在有漏答、并列、未判条目的小集合逐题手算并校验 | 先锁定增益、截断、无结果查询及排序约定，库名不足以定义分数 |
| **CP14** [ColBERT](https://github.com/stanford-futuredata/ColBERT) | 查询和文档分别编码，再以词元级相似度交互 | 同候选池与词法排序比较别名组、标识符组的 nDCG 和延时 | 自然语言相关不能推出符号实体相同，索引开销另报 |
| **CP15** [RDFLib](https://github.com/RDFLib/rdflib) | RDF 解析、图存储、查询与序列化 | 在图往返转换前后检查带版本的端点和来源是否保全 | 空白节点标签可能重排，应按图同构或固定标识比较 |
| **CP16** [PyKEEN](https://github.com/pykeen/pykeen) | 知识图谱表示学习和链接预测评估 | 换用随机拆分和按时间拆分，分别报过滤排名 | 逆关系泄漏与采样负例可抬高名次，预测边仅作待审线索 |
| **CP17** [NetworkX](https://github.com/networkx/networkx) | 提供图结构与图算法 | 有向多重图保留同一端点间的不同关系，检查路径是否逐边有出处 | 普通可达性忽略作用域与调用返回匹配，不能直接作执行证明 |
| **CP18** [Buf](https://github.com/bufbuild/buf) | Protobuf 模块、编译和破坏性变更检查 | 固定规则与前后两版描述符，对比字段兼容性和端到端调用解释 | 协议兼容仍可能改变默认值的业务含义，也不能说明实际路由 |

## 复查顺序

遇到跨仓漏答，先从 CP06、CP18 对照协议和真实目标，再用 CP04、CP13 将候选缺失与排序靠后分开。文件被读到后，用 CP01 至 CP03 验证位置、接收者和实际影响，最后让 CP05 约束记录格式并独立核对来源。各层都保留失败原因。如果结果只剩一份生成摘要，前面任一层都无法由摘要反推为通过。
