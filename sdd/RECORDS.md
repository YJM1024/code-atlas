# 结构化记录与校验协议 · schema 1

默认文件版以一个变更修订目录 C 为输入。下列 JSON 链接都是可复制的完整样本。替换示例值，重算摘要。工具只读本地文件，输出 Markdown 追踪矩阵或摘要。手工记录与平台导出件择一维护。

## 通用约定

UTF-8、无 BOM。JSON 对象字段必须完整，不接受额外字段、重复键、空文本、重复 ID、缺失记录或错误类型。每个顶层对象都有整数 `schema=1`。ID 和 raw 下的单层文件名使用 ASCII 字母或数字起始，后续允许 ASCII 字母、数字、点、下划线和短横线。数组中的 ID 不重复。主体使用统一身份目录的稳定 ID。摘要用实际文件字节的 SHA-256 小写十六进制值，包括末尾换行。样例用 LF，导出端应固定换行。

## G0–G2　冻结的验证包

| 文件 | 字段与约束 |
| --- | --- |
| [change.md](example/change.md) | [变更模板](TEMPLATES.md#change)。记录原始要求到 AC 的来源，复核者先按原文查遗漏 |
| [scope.json](example/scope.json) | `change`、`revision`、`author` 为 ID，`mode` 为 standard 或 high，`baseline` 为带修订的来源，`criteria` 为非空数组 |
| 每个 criterion | `id` 是 AC 编号，`rule` 是稳定条款 ID，`domain` 是主责领域 ID。文本 `expect` 给出条件和可观察结果，`reject` 给出不同的错误结果或反例 |
| [design.md](example/design.md) | [设计模板](TEMPLATES.md#design)。每项条件要有对应的实施边界和验证办法 |
| [plan.json](example/plan.json) | `change`、`revision` 与范围相同，`tasks` 和 `checks` 均为非空数组 |
| 每个 task | `id`、`domain`、`owner` 为 ID，`criteria` 为非空 AC 编号数组，`depends` 为前置任务 ID 数组，可为空。非空 `outputs` 为实际可写位置的字符串数组，不能把同一位置分给两个任务 |
| 每个 check | `id` 和 `criterion` 为 ID，后者指向一个 AC。每个 AC 至少有 positive 和 negative 两类 `kind`，可追加 recovery、compatibility。文本 `procedure` 写明可复现步骤、输入、观察点或已固定版本的原生用例入口 |

每个 AC 都需要主责领域的任务，其他领域可共同覆盖。任务依赖必须能解析且无环。两个场景可调用同一套原生测试，结果仍按检查 ID 区分。高风险的额外核对由独立复核者按设计检查适用性，工具不会推断应有哪些故障或消费者。

## G3–G5　一次运行 F

| 文件 | 字段与约束 |
| --- | --- |
| [candidate.json](example/runs/demo-1/candidate.json) | `run` 等于目录 ID，`package_sha256` 绑定上面四个文件。文本 `artifact`、`environment`、`inputs` 分别定位不可变构建、环境及输入清单。非空 `contributors` 覆盖作者、任务负责人及其他参与者，包括设计、用例和构建人员 |
| [results.json](example/runs/demo-1/results.json) | `run`、`candidate_sha256` 绑定本次运行和候选文件，`runner` 为执行主体 ID。数组 `results` 必须逐项对应计划，不重不漏 |
| 每条 result | `id` 对应检查，`status` 可记录 pass、fail、skip、blocked。仅 pass 满足准出。文本 `observed` 写实测，`log` 是相对 F 的 `raw/<文件名>`，`sha256` 绑定该非空日志。同一日志可含多项检查，须能按 ID 分辨 |
| [decision.json](example/runs/demo-1/decision.json) | `candidate_sha256`、`results_sha256` 绑定实际文件。主体 `reviewer` 不能是参与人或执行者。文本 `probe` 记独立探针、实测及证据位置，`reason` 记范围、理由与限制，`verdict` 为 pass、reject 或 blocked。仅 pass 可继续 |
| [release.md](example/runs/demo-1/release.md) | [交付模板](TEMPLATES.md#release)。实际授权、交付、观察与回写由人和平台核实，离线程序不判 G6 |

## 操作与输出

从仓库根运行。把示例目录换成实际的 C，把 demo-1 换成实际运行 ID。

```sh
python3 -B sdd/check.py sdd/example
python3 -B sdd/check.py sdd/example --hashes
python3 -B sdd/check.py sdd/example --run demo-1 --hashes
python3 -B sdd/check.py sdd/example --run demo-1
python3 -B sdd/check.py sdd/example --run demo-1 --review
```

1. 首条按 scope 和 plan 生成计划矩阵。对照原始请求审定后冻结四份文件。第二条打印包摘要，写入候选。计算方式为依次对 `change.md`、`scope.json`、`design.md`、`plan.json` 取十六进制摘要，再对四串 ASCII 顺序拼接取 SHA-256。
2. 构建系统产生 candidate，执行器生成 raw 下的原始观测。第三条列出包和已存在的候选、日志、结果文件摘要，便于分步填入 results、decision。摘要模式只帮助取值，不作验收。
3. 第四条追加核验运行，末条再核对独立裁决。默认只检查请求的阶段，计划通过不能推出运行通过。矩阵一行一个检查，含规则、AC、任务及负责人、测试与证据。标准输出可作为 CI 视图，失败时丢弃临时导出，保留原始失败记录。退出码 0 表示所选检查成功，1 表示记录或文件缺口，2 表示命令参数有误。
4. 原始日志应包含候选、输入、时间、环境、命令或人工步骤、实际命中项、断言、结果和退出状态。工具检查文件关联与摘要。真实执行、用例是否有效、日志是否完整、运行身份、同一人使用别名、未登记的要求和路径别名冲突仍需平台或人工查验。禁止接受自行重新计算的摘要作为防篡改证明。将冻结版本和相关摘要存入受控评审系统，复核时从独立来源对照。

### 谁生成文件

本版提供校验和 RTM 输出。接入方由构建系统导出 candidate，测试运行器导出 raw 和 results，评审平台导出 decision。直接用文件时参照样例填写同样的字段。没有执行过的步骤不生成成功记录。已有平台只需按阶段导出临时校验副本，原始记录继续由对应平台管理。

过期或失败的记录保留在原 F，禁止原地替换结果来“修绿”。若平台用远程证据，使用受控导出或等效验证，避免把敏感日志提交到公共仓库。
