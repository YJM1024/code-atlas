# 附录 F　实验设计、局限和复现

**研究问题**　用同一份输入，先定位检索损失，再用有标签的调用点检查语法过滤的代价。五项实际运行的工具是 [ripgrep](https://github.com/BurntSushi/ripgrep/blob/master/GUIDE.md)、[SQLite FTS5](https://www.sqlite.org/fts5.html)、[Go 标准库 go/types](https://pkg.go.dev/go/types#Selection)、[Tree-sitter](https://tree-sitter.github.io/py-tree-sitter/classes/tree_sitter.Node.html) 和 [ast-grep](https://ast-grep.github.io/guide/api-usage/py-api)。后两者共享语法解析技术，不能按两个独立判断投票。没有运行被分析仓库中的程序，没有模型调用或外部 API 账单。机器为 Apple Silicon macOS，Python 3.12.16、Git 2.39.2、rg 16.0.0、SQLite 3.53.1。公开样本以[锁定清单](../../changes/CA-PRO-01/pilot-repos.md)和[题库摘要](../../changes/CA-PRO-01/public-index.md)为准。

## R1　文本召回与扩词

固定 [retrieval.py](retrieval.py)。每题给出所在系统的全部公开仓库，不让检索器读取参考文件路径、评分、题号或正确仓的标签。检索函数只拿语料、问题和提示，计分函数才使用参考。二者在同一离线进程，属于白盒诊断。题面与评分原件不随报告分发。21 个仓库只用 Git 的树和 blob 读取 21,184 个普通文件，跳过含零字节或超过 2 MiB 的 739 项，切成 328,244 个非空标识符窗口。跳过的内容不从参考分母排除。

文件按固定起点切成连续、不重叠的 12 行。以字母或下划线开头、总长至少 3 个 ASCII 标识符字符的匹配转小写。不拆驼峰，不分中文词，不用业务同义词，也不按题加规则。原题只有 7/40 能直接抽到这样的片段，因此“仅问题”只说明这套标识符抽取器对中文的局限。这里的线索来自公开样例，每题一条，与 M19 给协作仓隐藏提示的设置不同。

| 代号 | 提供给检索器的内容 | 排序 |
|---|---|---|
| q | 问题中能抽取的标识符 | FTS5 的 BM25，平分按窗口顺序 |
| rg | 同上加入口提示 | 对规范化窗口做整词匹配，再以不同命中词数排序，同分保持原序 |
| fts | 与 rg 同词集 | 内存 FTS5 倒排索引，按 BM25，平分按窗口顺序 |
| expand | 先跑 fts，再从每仓前两个结果提取额外词 | 取长度至少 6 的高频候选至多 40 个，保留至少两仓出现者，按总窗口频率从少到多选 6 个。原检索与扩词交替取结果，去重 |

分别取每仓前 1、5、20 个窗口。每个参考区间只需同仓、同文件、有一行相交即记一次命中。12 行窗口相交可能只碰到空行或注释。所有仓均参与搜索，扩大 K 会提升实际阅读成本。没有完整标注每个候选的相关性，因此不报告检索精确率。不按原模型问答成绩解释这些结果。

三轮分别记录 4.444、4.670、4.550 秒的语料构建时间，包括抽取、写临时文本和建内存索引。逐题时间从检索开始计到返回位置，排除构建与评分。rg 含启动进程并读临时文件，FTS 复用内存连接。测量反映两套调用方式，无法归因给某个库。系统缓存与本机并行负载未隔离。

## R2　Java 调用位置与反例

固定 [calls.py](calls.py)。仅使用上述清单中 Helidon 的 orders、payment、shipping 三个提交，遍历含测试目录在内的全部 136 个 Java 文件。给三个工具相同的目标方法名集合。按文件、方法标识符所在行、名字三元组去重。rg 查名称随后同一行出现左括号，Tree-sitter 与 ast-grep 查 method_invocation 的 name 字段。参照[订单手册](../../订单限额验证手册.md)事先标出 14 处直接调用，分布在 OrderResource、DefaultOrderProcessor、PaymentGrpc、DefaultPaymentService 和 ShippingResource。目标名来自已知案例，此项只测定位，不测从自然语言发现目标。

人工另构造 10 行以上的 Java 反例，声明、第 4 行注释、第 5 行字符串均不算直接调用。第 6 行直接调用、第 7 行跨行调用、第 9 行其他接收者、第 10 行不可达分支均是合法的调用语法。方法引用及通过其他名字执行的间接调用不在定义中。原始实测中，rg 取到第 2、4、5、6、9、10 行，另两种取到第 6、7、9、10 行。合成样本只说明这几个机制的区别。

每个工具重复五次，原始输入只读，输出统计在 [calls.json](calls.json)。rg 读取临时文件并创建进程，两种语法实现均从已有内存字节开始计时。首次运行因 macOS 临时路径别名与解析后路径比较不一致而在写入样本前停止。将临时根也解析到规范路径后保留范围检查，重新完整执行，首个失败未计入五次。

## R3　类型声明与可达性补充对照

R2 观察到不同接收者和不可达分支仍然命中，因此增加一个机制对照。这里换成 Go 的自包含合成样例，不能把结果外推到 Java。Go 1.27.4 只运行研究者写的[只读分析程序](_binding/main.go)，通过 go/parser 和 go/types 检查一个内存里的示例，未执行样例代码。六个调用点的实际接收者静态类型、被选择的声明与索引路径记录在 [binding.json](binding.json)。在本目录用本机工具链离线复跑，三次追加运行与初始 JSON 摘要完全一致。

```sh
GOTOOLCHAIN=local GOPROXY=off go run _binding/main.go
```

| 行 | 表达式的静态接收者 | 解析到的声明 | 该次能证明什么 |
|---|---|---|---|
| 9 | Live | Live.Authorize | 直接选中 Live 的方法 |
| 10 | TestDouble | TestDouble.Authorize | 同名方法可以区分 |
| 11 | Gateway | Gateway.Authorize | 接口选择，具体实现未定 |
| 12 | Live | Live.Authorize | 位于恒假条件之内，声明存在仍不能认定执行 |
| 13 | Wrapper | Live.Authorize | 提升方法，接收者名称不同，索引路径为 0、0 |
| 15 | 已保存的函数值 | 本次选择器查询无直接声明 | 必须沿方法值赋值回查 |

方法值由示例中的 Live 接收者赋给变量，不能从这次调用点的选择器结果直接读出。只看拼写会把五个同名调用混在一起，只看声明仍会将恒假分支计作可能影响。接收者、声明归属与执行条件必须分开保留。未试验 Go x/tools 的跨包分析或实际构建系统。

## 复算与重跑

只复算时从本目录运行下列第一条命令即可，不需要原题或额外依赖。其余命令用于已有授权公开评测目录的环境。PUBLIC_ROOT 指向同时包含 public-cases.json、pilots/index.json 和对应公开镜像的目录，INDEX 摘要还绑定镜像路径。路径变动需要重新取得并核对清单，脚本会拒绝不同摘要的输入。该约束避免将不同版本混入同一组数字。请在报告副本上重跑并保留原始文件。

```sh
python3 summarize.py
python3 -m venv .venv
.venv/bin/python -m pip install tree-sitter==0.25.2 tree-sitter-java==0.23.5 ast-grep-py==0.39.5
.venv/bin/python retrieval.py "$PUBLIC_ROOT" retrieval.json
.venv/bin/python retrieval.py "$PUBLIC_ROOT" retrieval-2.json
.venv/bin/python retrieval.py "$PUBLIC_ROOT" retrieval-3.json
.venv/bin/python -B calls.py "$PUBLIC_ROOT" calls.json
.venv/bin/python summarize.py
```

[首轮](retrieval.json)、[次轮](retrieval-2.json)、[三轮](retrieval-3.json) 含题号级指标及输入摘要。[汇总程序](summarize.py)按题比较去时延后的记录、分母与统计表，详见[逐题统计](逐题统计.md)。记录一致只能说明可见字段一致，不证明未保存的排序细节都一致。
